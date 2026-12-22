// Package checker performs Gon nil-safety analysis on clean Go source (v1.x).
package checker

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/daniel-juvito/gon/internal/gna"
)

type Checker struct {
	fset          *token.FileSet
	file          *ast.File
	filename      string
	cleanSrc      []byte
	nonNilOffsets map[int]bool

	funcParams   map[string][]bool
	funcReturns  map[string][]bool
	structFields map[string]map[string]bool

	// scopes contain lexical bindings. The value is true only for !T bindings;
	// false is also stored so a nullable shadowing declaration hides an outer !T.
	scopes []map[string]bool
	// inferred holds the locals bound `!` by the form of their initialiser (Part B),
	// with the position of the variable, for the hint of an error on them; addrTaken the
	// variables whose address is taken (P1).
	inferred  map[types.Object]token.Pos
	addrTaken map[types.Object]bool
	// partB caches the Part B fixpoint of the file (which candidates stay bound).
	partB              *partBResult
	currentFuncReturns []bool
	// currentFuncNamedBang is the name of the first named result of the function being
	// walked that is declared `!T`, or "" (rule C2: a bare return is GN002).
	currentFuncNamedBang string
	// currentFuncResultTypes holds Go types of the current function's results
	// (parallel to currentFuncReturns). Used by interface contracts for D3d
	// same-type identity checks on !I returns.
	currentFuncResultTypes []types.Type

	// resolver supplies external package nilability contracts from .gna files.
	// Set via NewWithAnnotations; nil means no external annotations.
	resolver gna.Resolver
	// imports maps local import name -> package import path.
	imports map[string]string
	// info holds go/types selection data for method identity resolution.
	// nil when type-checking was skipped or failed.
	info *types.Info
	// fieldContracts maps each field of a package-level local struct to its
	// contract (true for a `!` field), keyed by the field's go/types object, so a
	// selector is judged by the struct that declares the field, not by its name.
	// Built on first use from info; fieldPkg is the package those fields belong to.
	fieldContracts map[*types.Var]bool
	fieldPkg       *types.Package
	// resolved caches successful Resolve results for this check run.
	resolved map[string]*gna.File
	// resolvedMiss caches import paths known to be unannotated.
	resolvedMiss map[string]bool
	// importPkgs maps import path -> *types.Package for the file's direct
	// imports, when go/types resolved them. Used by validateAnnotations (M5a).
	importPkgs map[string]*types.Package
	// importPos maps import path -> the position of its import spec, for
	// anchoring .gna validation diagnostics.
	importPos map[string]token.Pos
	// droppedContracts[pkgPath][symbol] is set when M5a arity validation
	// discards an entry (GN003); resolveCall{Params,Results} then treat that
	// symbol as ordinary.
	droppedContracts map[string]map[string]bool

	// pkg is non-nil when this checker is one file of a package checked
	// together (CheckPackage, RFC rfc-package-check.md). It carries what the
	// files share; nil keeps the single-file behaviour exactly.
	pkg *packageShared

	// methodContracts indexes, by object, the `!` contracts written on the
	// methods declared in the checked files (v1.11 / M7); built lazily.
	methodContracts map[*types.Func]*sourceMethod

	// sourceErrs holds, per import path, a module-local package whose .gon
	// sources could not be read (v1.14 / M10, C6b).
	sourceErrs map[string]error

	// elemDecls indexes the declarations of the checked files by object, for
	// finding the container type of an element write (element_writes.gon); built
	// lazily.
	elemDecls map[types.Object]elemDecl

	// fnContracts holds the contract signature of each named function type
	// (function_values.gon), so that a type that mentions itself is built once.
	fnContracts map[*ast.TypeSpec]*fnContract

	// probe, when set, collects what gon annotate asks of the walk
	// (annotate_probe.gon); probeFn is the key of the function declaration whose
	// body is being walked ("" in a closure or a function annotate skips), and
	// probeBoundBy the locals bound by a call, with the result key.
	probe        *AnnotateProbe
	probeFn      string
	probeBoundBy map[types.Object]string

	diagnostics []*Diagnostic
}

func New(filename string, cleanSrc []byte, nonNilOffsets map[int]bool) (*Checker, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, cleanSrc, parser.AllErrors)
	if err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}
	return &Checker{
		fset:          (*token.FileSet)(fset),
		file:          (*ast.File)(file), // non-nil: ParseFile returned no error
		filename:      filename,
		cleanSrc:      cleanSrc,
		nonNilOffsets: nonNilOffsets,
		funcParams:    make(map[string][]bool),
		funcReturns:   make(map[string][]bool),
		structFields:  make(map[string]map[string]bool),
	}, nil
}

// Check runs both phases for a single file: collect its declarations, then
// walk it. CheckPackage runs collect() on every file of a package before any
// file is walked, so contracts declared in one file are visible to the others.
func (c *Checker) Check() []*Diagnostic {
	c.collect()
	return c.walk()
}

// collect records this file's declaration contracts (function parameters and
// results, struct field contracts) in the checker's tables. In package mode the
// tables are shared, so after every file has been collected they hold the whole
// package's contracts.
func (c *Checker) collect() {
	c.collectDecls()
}

// walk checks this file against the collected contracts.
func (c *Checker) walk() []*Diagnostic {
	c.reportSourceContracts()
	c.validateAnnotations()
	c.checkNonNilTypeKinds()
	c.checkBangInTypeArgsAndConstraints()
	c.pushScope() // package scope
	c.registerPackageVars()
	c.checkPackageLevelComposites()
	for _, decl := range c.file.Decls {
		if _, ok := decl.(*ast.GenDecl); ok {
			c.checkFuncValueMovesIn(decl, 0)
			c.checkContainerMovesIn(decl, 0)
		}
	}
	for _, decl := range c.file.Decls {
		if d, ok := decl.(*ast.FuncDecl); ok {
			start := len(c.diagnostics)
			c.checkFuncDecl(d)
			c.checkFuncValueMovesIn(d, start)
			c.checkContainerMovesIn(d, start)
		}
	}
	c.popScope()
	return c.diagnostics
}

func (c *Checker) isNonNil(typeExpr ast.Expr) bool {
	if typeExpr == nil {
		return false
	}
	p := c.fset.Position(typeExpr.Pos())
	if c.pkg != nil {
		// `!` positions are byte offsets into ONE file's clean source, so in
		// package mode they are looked up by the file the node belongs to; a
		// type expression of a sibling file must not be read against this
		// file's offsets.
		return c.pkg.offsets[filepath.Clean(p.Filename)][p.Offset]
	}
	return c.nonNilOffsets[p.Offset]
}

func (c *Checker) addError(pos token.Pos, code, msg string) {
	c.addDiagnostic(SeverityError, pos, code, msg, nil)
}

func (c *Checker) addWarning(pos token.Pos, code, msg string) {
	c.addDiagnostic(SeverityWarning, pos, code, msg, nil)
}

func (c *Checker) addErrorTrace(pos token.Pos, code, msg string, trace *ContractTrace) {
	c.addDiagnostic(SeverityError, pos, code, msg, trace)
}

func (c *Checker) addDiagnostic(sev Severity, pos token.Pos, code, msg string, trace *ContractTrace) {
	p := c.fset.Position(pos)
	name := c.filename
	if name == "" {
		name = p.Filename
	}
	c.diagnostics = append(c.diagnostics, &Diagnostic{
		Severity: sev,
		Code:     code,
		Message:  msg,
		File:     filepath.Base(name),
		Line:     p.Line,
		Col:      p.Column,
		Trace:    trace,
	})
}

func isNilIdent(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "nil"
}

func formatType(expr ast.Expr) string {
	if expr == nil {
		return "T"
	}
	switch t := expr.(type) {
	case *ast.StarExpr:
		return "*" + formatType(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + formatType(t.Elt)
		}
		return "[...]" + formatType(t.Elt)
	case *ast.MapType:
		return fmt.Sprintf("map[%s]%s", formatType(t.Key), formatType(t.Value))
	case *ast.ChanType:
		switch t.Dir {
		case ast.SEND:
			return "chan<- " + formatType(t.Value)
		case ast.RECV:
			return "<-chan " + formatType(t.Value)
		default:
			return "chan " + formatType(t.Value)
		}
	case *ast.SelectorExpr:
		return formatType(t.X) + "." + t.Sel.Name
	case *ast.FuncType:
		return "func(...)"
	case *ast.InterfaceType:
		return "interface{...}"
	default:
		return "T"
	}
}

func (c *Checker) collectDecls() {
	for _, decl := range c.file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			c.collectGenDecl(d)
		case *ast.FuncDecl:
			c.collectFuncDecl(d)
		}
	}
}

func (c *Checker) collectGenDecl(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			structType, ok := s.Type.(*ast.StructType)
			if !ok {
				continue
			}
			fields := make(map[string]bool)
			for _, field := range structType.Fields.List {
				isNN := c.isNonNil(field.Type)
				for _, name := range field.Names {
					fields[name.Name] = isNN
				}
			}
			c.structFields[s.Name.Name] = fields
		}
	}
}

func (c *Checker) collectFuncDecl(d *ast.FuncDecl) {
	// funcParams / funcReturns resolve calls written with a bare identifier,
	// which can only name a plain function. A method is reached through a
	// selector, and several types may share a method name (or a method may
	// share a plain function's name), so methods must not enter name-keyed
	// tables: the declaration seen last would silently replace the others.
	if d.Recv != nil {
		return
	}
	c.funcParams[d.Name.Name] = nonNilFlags(c, d.Type.Params)
	c.funcReturns[d.Name.Name] = nonNilFlags(c, d.Type.Results)
}

// nonNilFlags returns one `!` flag per parameter / result position of a field
// list (an unnamed field is one position, `a, b !*T` is two).
func nonNilFlags(c *Checker, fl *ast.FieldList) []bool {
	var flags []bool
	if fl == nil {
		return flags
	}
	for _, field := range fl.List {
		isNN := c.isNonNil(field.Type)
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			flags = append(flags, isNN)
		}
	}
	return flags
}

func (c *Checker) registerPackageVars() {
	for _, decl := range c.file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			nn := vs.Type != nil && c.isNonNil(vs.Type)
			for _, name := range vs.Names {
				c.define(name.Name, nn)
			}
			if nn {
				for i, val := range vs.Values {
					if i >= len(vs.Names) {
						continue
					}
					if isNilIdent(val) {
						c.addError(val.Pos(), "GN001", fmt.Sprintf("cannot assign nil to non-nil type !%s", formatType(vs.Type)))
					} else if c.cannotSatisfyBangInterface(val, c.staticTypeOf(vs.Type)) {
						c.addError(val.Pos(), "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil type !%s", formatType(vs.Type)))
					} else {
						c.reportOrdinaryFlow(val, c.staticTypeOf(vs.Type))
					}
				}
			}
			if nn && len(vs.Names) > 1 && len(vs.Values) == 1 {
				if call, ok := unparenExpr(vs.Values[0]).(*ast.CallExpr); ok {
					slots := make([]types.Type, len(vs.Names))
					for i := range slots {
						slots[i] = c.staticTypeOf(vs.Type)
					}
					c.reportTupleFlows(call, slots)
				}
			}
			if vs.Type != nil && len(vs.Values) == 0 {
				c.reportMissingNonNilFields(vs.Type.Pos(), vs.Type, nil, "")
				if nn {
					c.reportZeroValueNilableVar(vs.Names, vs.Type)
				}
			}
		}
	}
}

func (c *Checker) checkPackageLevelComposites() {
	for _, decl := range c.file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, val := range vs.Values {
				ast.Inspect(val, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CompositeLit:
						c.checkCompositeLit(x)
					case *ast.CallExpr:
						c.checkNewConstruction(x)
					}
					return true
				})
			}
		}
	}
}

func (c *Checker) checkFuncDecl(d *ast.FuncDecl) {
	prev := c.currentFuncReturns
	prevTypes := c.currentFuncResultTypes
	prevNamedBang := c.currentFuncNamedBang
	c.currentFuncNamedBang = c.firstNamedBangResult(d.Type.Results)
	// The body's own `return` contract comes from THIS declaration, never from
	// a name-keyed table shared with other functions and methods.
	c.currentFuncReturns = nonNilFlags(c, d.Type.Results)
	c.currentFuncResultTypes = nil
	prevProbeFn := c.probeFn
	c.probeFn = c.probeFuncKey(d)
	if c.info != nil && d.Name != nil {
		if obj := c.info.Defs[d.Name]; obj != nil {
			if fn, ok := obj.(*types.Func); ok {
				if sig, ok := fn.Type().(*types.Signature); ok {
					res := sig.Results()
					c.currentFuncResultTypes = make([]types.Type, res.Len())
					for i := 0; i < res.Len(); i++ {
						c.currentFuncResultTypes[i] = res.At(i).Type()
					}
				}
			}
		}
	}
	c.pushScope()

	if d.Recv != nil {
		for _, field := range d.Recv.List {
			nn := c.isNonNil(field.Type)
			for _, name := range field.Names {
				c.define(name.Name, nn)
			}
		}
	}
	if d.Type.Params != nil {
		for _, field := range d.Type.Params.List {
			nn := c.isNonNil(field.Type)
			for _, name := range field.Names {
				c.define(name.Name, nn)
			}
		}
	}

	// A named result declared `!T` is a `!` variable in the body, like a parameter
	// (rule C1 of the RFC on local backdoors, accepted 2026-11-25). A function literal
	// has always done this; a declaration did not.
	if d.Type.Results != nil {
		for _, field := range d.Type.Results.List {
			nn := c.isNonNil(field.Type)
			for _, name := range field.Names {
				c.define(name.Name, nn)
			}
		}
	}

	if d.Body != nil {
		c.checkBlockScope(d.Body)
	}

	c.popScope()
	c.currentFuncReturns = prev
	c.currentFuncResultTypes = prevTypes
	c.currentFuncNamedBang = prevNamedBang
	c.probeFn = prevProbeFn
}

// checkFuncLit checks a function literal as the function it is: its parameters
// are defined in a scope of their own (so a closure parameter shadows an outer
// one of the same name, as in Go), its `return` statements answer to ITS result
// contract, and its body is walked as statements. Before v1.13 the body was only
// scanned for calls and composite literals, in the enclosing function's scope and
// with the enclosing function's result contract, so a closure parameter could be
// mistaken for the outer `!` parameter it shadows, and a `return nil` in a closure
// with a `!` result was never reported.
func (c *Checker) checkFuncLit(lit *ast.FuncLit) {
	prev := c.currentFuncReturns
	prevTypes := c.currentFuncResultTypes
	prevNamedBang := c.currentFuncNamedBang
	c.currentFuncNamedBang = c.firstNamedBangResult(lit.Type.Results)
	c.currentFuncReturns = nonNilFlags(c, lit.Type.Results)
	c.currentFuncResultTypes = nil
	prevProbeFn := c.probeFn
	c.probeFn = "" // a closure's returns are not its enclosing function's
	if c.info != nil {
		if tv, ok := c.info.Types[lit]; ok {
			if sig, ok := tv.Type.(*types.Signature); ok {
				res := sig.Results()
				c.currentFuncResultTypes = make([]types.Type, res.Len())
				for i := 0; i < res.Len(); i++ {
					c.currentFuncResultTypes[i] = res.At(i).Type()
				}
			}
		}
	}
	c.pushScope()
	if lit.Type.Params != nil {
		for _, field := range lit.Type.Params.List {
			nn := c.isNonNil(field.Type)
			for _, name := range field.Names {
				c.define(name.Name, nn)
			}
		}
	}
	// A named result is a variable of the closure too (an unnamed one has no name
	// to define; `_` is ignored by define).
	if lit.Type.Results != nil {
		for _, field := range lit.Type.Results.List {
			nn := c.isNonNil(field.Type)
			for _, name := range field.Names {
				c.define(name.Name, nn)
			}
		}
	}
	if lit.Body != nil {
		c.checkBlockScope(lit.Body)
	}
	c.popScope()
	c.currentFuncReturns = prev
	c.currentFuncResultTypes = prevTypes
	c.currentFuncNamedBang = prevNamedBang
	c.probeFn = prevProbeFn
}

func (c *Checker) checkBlockScope(block *ast.BlockStmt) {
	c.pushScope()
	for _, stmt := range block.List {
		c.checkStmt(stmt)
	}
	c.popScope()
}

func (c *Checker) checkStmt(stmt ast.Stmt) {
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		c.checkBlockScope(s)
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok {
			c.checkLocalVarDecl(gd)
		}
	case *ast.AssignStmt:
		c.checkAssignStmt(s)
	case *ast.ReturnStmt:
		c.checkReturnStmt(s)
	case *ast.ExprStmt:
		c.checkExpr(s.X)
	case *ast.IfStmt:
		// The statement is an implicit block: the names of its init are
		// seen in the condition and both branches, and not after it.
		c.pushScope()
		if s.Init != nil {
			c.checkStmt(s.Init)
		}
		c.checkExpr(s.Cond)
		c.checkBlockScope(s.Body)
		if s.Else != nil {
			c.checkStmt(s.Else)
		}
		c.popScope()
	case *ast.ForStmt:
		c.pushScope()
		if s.Init != nil {
			c.checkStmt(s.Init)
		}
		c.checkExpr(s.Cond)
		c.checkBlockScope(s.Body)
		if s.Post != nil {
			c.checkStmt(s.Post)
		}
		c.popScope()
	case *ast.RangeStmt:
		c.pushScope()
		if s.Tok == token.ASSIGN {
			// `for k, v = range x` writes places that exist (S3).
			c.checkRangeAssign(s)
		} else {
			if s.Key != nil {
				c.registerRangeIdent(s.Key)
			}
			if s.Value != nil {
				c.registerRangeIdent(s.Value)
			}
		}
		c.checkExpr(s.X)
		c.checkBlockScope(s.Body)
		c.popScope()
	case *ast.LabeledStmt:
		c.checkStmt(s.Stmt)
	case *ast.SwitchStmt:
		c.checkSwitchStmt(s)
	case *ast.TypeSwitchStmt:
		c.checkTypeSwitchStmt(s)
	case *ast.SelectStmt:
		c.checkSelectStmt(s)
	default:
		ast.Inspect(s, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				c.checkExpr(e)
				return false
			}
			return true
		})
	}
}

// checkSwitchStmt checks a switch statement (docs/rfc-statement-coverage.md, S1).
// The statement is an implicit block for its init, and each clause is an
// implicit block of its own.
func (c *Checker) checkSwitchStmt(s *ast.SwitchStmt) {
	c.pushScope()
	if s.Init != nil {
		c.checkStmt(s.Init)
	}
	if s.Tag != nil {
		c.checkExpr(s.Tag)
	}
	for _, cl := range s.Body.List {
		cc, ok := cl.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, e := range cc.List {
			c.checkExpr(e)
		}
		c.checkClauseBody(cc.Body)
	}
	c.popScope()
}

// checkTypeSwitchStmt checks a type switch. The variable of `switch v :=
// x.(type)` is defined in each clause, ordinary: its type differs by clause and
// its value comes out of an interface, which is never a recognised source.
func (c *Checker) checkTypeSwitchStmt(s *ast.TypeSwitchStmt) {
	c.pushScope()
	if s.Init != nil {
		c.checkStmt(s.Init)
	}
	bound := ""
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		if len(a.Lhs) == 1 {
			if id, ok := a.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
				bound = id.Name
			}
		}
		for _, r := range a.Rhs {
			c.checkExpr(r)
		}
	case *ast.ExprStmt:
		c.checkExpr(a.X)
	}
	for _, cl := range s.Body.List {
		cc, ok := cl.(*ast.CaseClause)
		if !ok {
			continue
		}
		c.pushScope()
		if bound != "" {
			c.define(bound, false)
		}
		for _, st := range cc.Body {
			c.checkStmt(st)
		}
		c.popScope()
	}
	c.popScope()
}

// checkSelectStmt checks a select statement. Each clause is an implicit block;
// its communication (`case x = <-ch:`, `case v, ok := <-ch:`, `case ch <- e:`)
// is checked as a statement in that block.
func (c *Checker) checkSelectStmt(s *ast.SelectStmt) {
	for _, cl := range s.Body.List {
		cc, ok := cl.(*ast.CommClause)
		if !ok {
			continue
		}
		c.pushScope()
		if cc.Comm != nil {
			c.checkStmt(cc.Comm)
		}
		for _, st := range cc.Body {
			c.checkStmt(st)
		}
		c.popScope()
	}
}

// checkClauseBody checks the statements of one clause in a scope of their own.
func (c *Checker) checkClauseBody(body []ast.Stmt) {
	c.pushScope()
	for _, st := range body {
		c.checkStmt(st)
	}
	c.popScope()
}

func (c *Checker) registerRangeIdent(expr ast.Expr) {
	if id, ok := expr.(*ast.Ident); ok && id.Name != "_" {
		c.define(id.Name, false)
	}
}

func (c *Checker) checkLocalVarDecl(d *ast.GenDecl) {
	if d.Tok != token.VAR {
		return
	}
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		// Explicit type wins: !T in source makes the binding non-nil.
		if vs.Type != nil {
			nn := c.isNonNil(vs.Type)
			for i, name := range vs.Names {
				c.define(name.Name, nn)
				if nn && i < len(vs.Values) {
					if isNilIdent(vs.Values[i]) {
						c.addError(vs.Values[i].Pos(), "GN001", fmt.Sprintf("cannot assign nil to non-nil type !%s", formatType(vs.Type)))
					} else if c.cannotSatisfyBangInterface(vs.Values[i], c.staticTypeOf(vs.Type)) {
						c.addError(vs.Values[i].Pos(), "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil type !%s", formatType(vs.Type)))
					} else {
						c.reportOrdinaryFlow(vs.Values[i], c.staticTypeOf(vs.Type))
					}
				}
			}
			if len(vs.Values) == 0 {
				c.reportMissingNonNilFields(vs.Type.Pos(), vs.Type, nil, "")
				if nn {
					c.reportZeroValueNilableVar(vs.Names, vs.Type)
				}
			}
			if nn && len(vs.Names) > 1 && len(vs.Values) == 1 {
				if call, ok := unparenExpr(vs.Values[0]).(*ast.CallExpr); ok {
					slots := make([]types.Type, len(vs.Names))
					for i := range slots {
						slots[i] = c.staticTypeOf(vs.Type)
					}
					c.reportTupleFlows(call, slots)
				}
			}
			for _, val := range vs.Values {
				c.checkExpr(val)
			}
			continue
		}
		// No explicit type: the initializers are still ordinary expressions
		// (composite literals, new(T), calls) and must be checked.
		for _, val := range vs.Values {
			c.checkExpr(val)
		}
		// Promote from annotated call results (v1.1),
		// same rule as short declaration. Immediate use site only.
		if len(vs.Values) == 1 {
			if call, ok := vs.Values[0].(*ast.CallExpr); ok {
				results := c.resolveCallResults(call.Fun)
				for i, name := range vs.Names {
					nn := i < len(results) && results[i]
					if len(vs.Names) == 1 && c.bindsByInference(name, call) {
						nn = true
					}
					c.define(name.Name, nn)
				}
				continue
			}
		}
		for i, name := range vs.Names {
			nn := false
			if i < len(vs.Values) {
				if call, ok := vs.Values[i].(*ast.CallExpr); ok {
					results := c.resolveCallResults(call.Fun)
					if len(results) > 0 && results[0] {
						nn = true
					}
				}
				if len(vs.Names) == len(vs.Values) && c.bindsByInference(name, vs.Values[i]) {
					nn = true
				}
			}
			c.define(name.Name, nn)
		}
	}
}

func (c *Checker) checkAssignStmt(assign *ast.AssignStmt) {
	c.probeAssign(assign)
	// `a, b = f()`: the results of one call flow into several slots, by position.
	if len(assign.Rhs) == 1 && len(assign.Lhs) > 1 && assign.Tok != token.DEFINE {
		if call, ok := unparenExpr(assign.Rhs[0]).(*ast.CallExpr); ok {
			slots := make([]types.Type, len(assign.Lhs))
			for i, lhs := range assign.Lhs {
				slots[i] = c.assignSlotType(lhs)
			}
			c.reportTupleFlows(call, slots)
		}
	}
	c.checkCommaOkAssign(assign)
	// `s[i] = v`, `m[k] = v`: a value into an element place (element writes, W1).
	if assign.Tok == token.ASSIGN && len(assign.Lhs) == len(assign.Rhs) {
		for i, lhs := range assign.Lhs {
			c.checkElementWrite(lhs, assign.Rhs[i])
		}
	}
	for i, lhs := range assign.Lhs {
		if i >= len(assign.Rhs) {
			break
		}
		if id, ok := lhs.(*ast.Ident); ok {
			if nn, exists := c.lookup(id.Name); exists && nn {
				if isNilIdent(assign.Rhs[i]) {
					c.addError(assign.Rhs[i].Pos(), "GN001", fmt.Sprintf("cannot assign nil to non-nil variable !%s", id.Name)+c.boundHint(id))
				} else if assign.Tok != token.DEFINE {
					// `:=` creates a fresh (shadowing) binding, so a value flows
					// into an existing `!I` only on plain assignment (D3b).
					var target types.Type
					if c.info != nil {
						if obj := c.info.ObjectOf(id); obj != nil {
							target = obj.Type()
						}
					}
					if c.cannotSatisfyBangInterface(assign.Rhs[i], target) {
						c.addError(assign.Rhs[i].Pos(), "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil variable !%s", id.Name))
					} else {
						c.reportOrdinaryFlowHint(assign.Rhs[i], target, c.boundHint(id))
					}
				}
			}
		}
		if sel, ok := lhs.(*ast.SelectorExpr); ok {
			if c.selectorFieldIsNonNil(sel) {
				if isNilIdent(assign.Rhs[i]) {
					c.addError(assign.Rhs[i].Pos(), "GN001", fmt.Sprintf("cannot assign nil to non-nil field %s", sel.Sel.Name))
				} else if ft := c.selectorFieldType(sel); isInterfaceType(ft) && c.cannotSatisfyBangInterface(assign.Rhs[i], ft) {
					// M4b E8/§4.5: ordinary interface value into a `!I` field.
					c.addError(assign.Rhs[i].Pos(), "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil field %s", sel.Sel.Name))
				} else {
					c.reportOrdinaryFlow(assign.Rhs[i], c.selectorFieldType(sel))
				}
			}
		}
	}

	// v1.1 return-value contracts: on short declaration (:=), promote
	// explicitly annotated result positions to non-nil sources.
	// No propagation from other RHS forms (idents, conversions, assertions).
	if assign.Tok == token.DEFINE {
		c.defineFromCallResults(assign)
	}

	for _, rhs := range assign.Rhs {
		c.checkExpr(rhs)
	}
}

// defineFromCallResults implements the core of return-value contracts.
// Only CallExpr RHS contributes non-nil sources, and only for result
// positions annotated "!T". All other short-decl names are defined as
// ordinary so they correctly shadow outer !T bindings.
func (c *Checker) defineFromCallResults(assign *ast.AssignStmt) {
	// Multi-value form: f, err := pkg.Open()  → single CallExpr RHS
	if len(assign.Rhs) == 1 {
		if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
			results := c.resolveCallResults(call.Fun)
			for i, lhs := range assign.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				nn := i < len(results) && results[i]
				if len(assign.Lhs) == 1 && c.bindsByInference(id, call) {
					nn = true
				}
				c.define(id.Name, nn)
			}
			return
		}
	}

	// 1:1 form: x := foo()  or  x, y := a, b
	for i, lhs := range assign.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		nn := false
		if i < len(assign.Rhs) {
			if call, ok := assign.Rhs[i].(*ast.CallExpr); ok {
				results := c.resolveCallResults(call.Fun)
				if len(results) > 0 && results[0] {
					nn = true
				}
			}
			if len(assign.Lhs) == len(assign.Rhs) && c.bindsByInference(id, assign.Rhs[i]) {
				nn = true
			}
		}
		c.define(id.Name, nn)
	}
}

func (c *Checker) checkReturnStmt(ret *ast.ReturnStmt) {
	c.probeReturn(ret)
	// Rule C2: a bare return hands back a named `!T` result as it is, possibly still nil.
	if len(ret.Results) == 0 && c.currentFuncNamedBang != "" {
		c.addError(ret.Pos(), "GN002", fmt.Sprintf(
			"bare return in a function with the named non-nil result %s: it may still be at its zero value, nil; return the results explicitly",
			c.currentFuncNamedBang))
	}
	// `return f()`: the results of one call flow into the results of this function.
	if len(ret.Results) == 1 && len(c.currentFuncReturns) > 1 {
		if call, ok := unparenExpr(ret.Results[0]).(*ast.CallExpr); ok {
			slots := make([]types.Type, len(c.currentFuncReturns))
			for i := range slots {
				if c.currentFuncReturns[i] && i < len(c.currentFuncResultTypes) {
					slots[i] = c.currentFuncResultTypes[i]
				}
			}
			c.reportTupleFlows(call, slots)
		}
	}
	for i, result := range ret.Results {
		if i >= len(c.currentFuncReturns) || !c.currentFuncReturns[i] {
			continue
		}
		if isNilIdent(result) {
			c.addError(result.Pos(), "GN001", "cannot return nil from function with non-nil return type")
		} else {
			var target types.Type
			if i < len(c.currentFuncResultTypes) {
				target = c.currentFuncResultTypes[i]
			}
			if c.cannotSatisfyBangInterface(result, target) {
				c.addError(result.Pos(), "GN001", "cannot return ordinary interface value from function with non-nil return type")
			} else {
				c.reportOrdinaryFlow(result, target)
			}
		}
	}
	// The operands of a return are expressions like any other: calls (GN001 for a
	// nil to a `!` parameter, method contracts of v1.11), composite literals
	// (struct fields, and the v1.7 element contracts), comparisons (GW001) and
	// type assertions are all checked here. Until v1.13 this walk was skipped (only
	// the element checks ran), an oversight of coverage, not a design exception:
	// every other statement form was already walked, and `_ = Box{P: nil}` was
	// reported while `return Box{P: nil}` was not.
	for _, result := range ret.Results {
		c.checkExpr(result)
	}
}

func (c *Checker) checkCallExpr(call *ast.CallExpr) {
	c.probeCall(call)
	c.checkNewConstruction(call)
	c.checkElementBuiltins(call)

	params, display := c.resolveCallParams(call.Fun)
	if params == nil {
		return
	}
	argOffset := 0
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && c.info != nil {
		if s, found := c.info.Selections[sel]; found && s.Kind() == types.MethodExpr {
			argOffset = 1
		}
	}
	// `g(f())`: the results of one call are the arguments of another, by position.
	if len(call.Args) == 1 {
		if inner, ok := unparenExpr(call.Args[0]).(*ast.CallExpr); ok {
			if tup, isTuple := c.staticTypeOf(inner).(*types.Tuple); isTuple && tup.Len() > 1 {
				// Result ti is argument ti; for a method expression the first argument
				// is the receiver, so the parameter index is shifted exactly as for the
				// arguments below.
				slots := make([]types.Type, tup.Len())
				for ti := range slots {
					pi := ti - argOffset
					if pi >= 0 && pi < len(params) && params[pi] && !c.declaredParamIsTypeParam(call.Fun, pi) {
						slots[ti] = c.callArgParamType(call.Fun, pi)
					}
				}
				c.reportTupleFlows(inner, slots)
			}
		}
	}
	for i, arg := range call.Args {
		pi := i - argOffset
		if pi < 0 || pi >= len(params) || !params[pi] {
			continue
		}
		if isNilIdent(arg) {
			c.addError(arg.Pos(), "GN001", fmt.Sprintf("cannot pass nil as non-nil argument %d to %s", pi+1, display))
		} else if c.cannotSatisfyBangInterface(arg, c.callArgParamType(call.Fun, pi)) {
			c.addError(arg.Pos(), "GN001", fmt.Sprintf("cannot pass ordinary interface value as non-nil argument %d to %s", pi+1, display))
		} else if !c.declaredParamIsTypeParam(call.Fun, pi) {
			c.reportOrdinaryFlow(arg, c.callArgParamType(call.Fun, pi))
		}
	}
}

func (c *Checker) checkCompositeLit(lit *ast.CompositeLit) {
	c.probeComposite(lit)
	c.checkCompositeLitConstruction(lit)
}

func (c *Checker) checkBinaryExpr(expr *ast.BinaryExpr) {
	c.checkBinaryExprNil(expr)
}

func (c *Checker) checkExpr(expr ast.Expr) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			// A closure is a function: check it in its own context and do not
			// let this walk descend into it with the enclosing one.
			c.checkFuncLit(x)
			return false
		case *ast.CallExpr:
			c.checkCallExpr(x)
		case *ast.CompositeLit:
			c.checkCompositeLit(x)
		case *ast.BinaryExpr:
			c.checkBinaryExpr(x)
		case *ast.TypeAssertExpr:
			c.checkTypeAssert(x)
		}
		return true
	})
}

func (c *Checker) pushScope() { c.scopes = append(c.scopes, make(map[string]bool)) }
func (c *Checker) popScope() {
	if len(c.scopes) > 0 {
		c.scopes = c.scopes[:len(c.scopes)-1]
	}
}
func (c *Checker) define(name string, nn bool) {
	if name != "_" && len(c.scopes) > 0 {
		c.scopes[len(c.scopes)-1][name] = nn
	}
}
func (c *Checker) lookup(name string) (bool, bool) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if v, ok := c.scopes[i][name]; ok {
			return v, true
		}
	}
	return false, false
}
