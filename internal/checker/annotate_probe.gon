package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// The probe of gon annotate (docs/rfc-ai-annotate.md, AN2 and AN4).
//
// While a package is walked, the probe asks the checker's own questions about
// the positions that carry no `!` yet: would every `return` operand of a result
// pass the checks of a `!` result, would every argument of every call pass the
// checks of a `!` parameter, would every construction and every write of a field
// pass the checks of a `!` field. The answers use the same predicates as the
// checks themselves (probeAccepts), in the scopes of the walk, so a position the
// probe vouches for is one the checker would accept once it is written `!`.
//
// The probe never changes a diagnostic. It also records where the checker would
// report each kind of failure (Blame), so that gon annotate can give a
// diagnostic that appears after an annotation back to the annotation it comes
// from, and the evidence an author or a model reads: the nil comparisons of a
// position.
//
// Keys. A function is keyed by the position of its name ("file:offset", in the
// clean source of the file, under the file name the loader knows, which is the
// overlaid .go of a .gon); result i of it is "<func>#r<i>" and parameter i is
// "<func>#p<i>" (receiver excluded, as resolveCallParams counts). A field is
// keyed by the position of its name. A struct type is keyed by the position of
// the name of its type spec.

// AnnotateProbe is what the walk of one package learned for gon annotate.
type AnnotateProbe struct {
	PkgPath string
	PkgName string
	// Sites are the positions of the checked files that could take a `!`.
	Sites []*AnnotateSite
	// Uses counts, per key (a result, a parameter or a field), the operands the
	// probe saw flow into it and how many of them a `!` there would reject.
	Uses map[string]*ProbeCount
	// Expected counts, per key, the operands an AST pass over the checked files
	// finds; a key whose Uses saw fewer than that is not vouched for (a form of
	// the walk the probe does not see).
	Expected map[string]int
	// Escapes holds the functions used other than by a direct call (a function
	// value, a method value or a method expression).
	Escapes map[string]bool
	// Exposed holds the struct types a zero value of which can be made without a
	// construction the checker sees: the element of a slice, a map, a channel or
	// a type argument, by value.
	Exposed map[string]bool
	// Blame maps a position ("file:line:col", clean source) to the keys whose
	// operand is there.
	Blame map[string][]string
	// Constructions maps the position of a construction (a composite literal, a
	// variable declared without a value, new) to its struct type key.
	Constructions map[string]string
	// NilChecks maps a key to the positions where the code compares that
	// position's value with nil (M3 evidence; a contradicted suggestion).
	NilChecks map[string][]string
	// NilCheckAt maps the position of such a comparison to its key.
	NilCheckAt map[string]string
	// Derefs counts, per parameter or field key, the dereferences of it (`*p`,
	// `p.f` through a pointer), evidence only.
	Derefs map[string]int

	typesDone bool
	info      *types.Info
}

// ProbeCount is the tally of one key.
type ProbeCount struct {
	Seen   int
	Failed int
	// Why is the position of the first rejected operand and the reason.
	Why string
}

// AnnotateSite is one position that could take a `!`.
type AnnotateSite struct {
	// File is the file name the loader knows (the overlaid .go of a .gon).
	File string
	// Offset is the byte offset of the type expression in the clean source: where
	// the `!` goes.
	Offset    int
	Line, Col int
	Kind      string // "result", "param" or "field"
	// Owner is the function ("F", "T.M") or the struct type ("S").
	Owner string
	// Names are the names the type expression declares (a group `a, b *T` is one
	// site); empty for an unnamed result or parameter.
	Names []string
	// Index is the position of the first of them (results and parameters,
	// flattened, receiver excluded).
	Index int
	// Keys are the probe keys the site covers, one per name.
	Keys []string
	// OwnerKey is the function key, or the struct type key.
	OwnerKey string
	Type     string
	// Claim is why the position can only be a claim, whatever its operands:
	// "exported", "interface method", "struct tags" (decoded), ... Empty when the
	// rules of AN2 can prove it.
	Claim string
	// Exported reports whether the owner is visible outside its package.
	Exported bool
}

// SiteKey is the identity of a site: "file:offset".
func (s *AnnotateSite) SiteKey() string {
	return fmt.Sprintf("%s:%d", s.File, s.Offset)
}

func newAnnotateProbe(pkg *packages.Package) *AnnotateProbe {
	p := &AnnotateProbe{
		Uses:          make(map[string]*ProbeCount),
		Expected:      make(map[string]int),
		Escapes:       make(map[string]bool),
		Exposed:       make(map[string]bool),
		Blame:         make(map[string][]string),
		Constructions: make(map[string]string),
		NilChecks:     make(map[string][]string),
		NilCheckAt:    make(map[string]string),
		Derefs:        make(map[string]int),
	}
	if pkg != nil {
		p.PkgPath = pkg.PkgPath
		p.PkgName = pkg.Name
		p.info = pkg.TypesInfo
	}
	return p
}

// InternalOrMain reports whether nothing outside the module can import the
// package: a main package, or a package under an internal directory.
func (p *AnnotateProbe) InternalOrMain() bool {
	if p.PkgName == "main" {
		return true
	}
	for _, el := range strings.Split(p.PkgPath, "/") {
		if el == "internal" {
			return true
		}
	}
	return false
}

func (p *AnnotateProbe) note(key string, ok bool, why string) {
	pc := p.Uses[key]
	if pc == nil {
		pc = &ProbeCount{}
		p.Uses[key] = pc
	}
	pc.Seen++
	if !ok {
		pc.Failed++
		if pc.Why == "" {
			pc.Why = why
		}
	}
}

func (p *AnnotateProbe) blame(pos string, key string) {
	for _, k := range p.Blame[pos] {
		if k == key {
			return
		}
	}
	p.Blame[pos] = append(p.Blame[pos], key)
}

// posKey is "file:line:col" of pos in the clean source.
func (c *Checker) posKey(pos token.Pos) string {
	pp := c.fset.Position(pos)
	return fmt.Sprintf("%s:%d:%d", filepath.Clean(pp.Filename), pp.Line, pp.Column)
}

// objKey is "file:offset" of the declaration of obj, or "" when it has none.
func (c *Checker) objKey(obj types.Object) string {
	if obj == nil || !obj.Pos().IsValid() {
		return ""
	}
	pp := c.fset.Position(obj.Pos())
	if pp.Filename == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", filepath.Clean(pp.Filename), pp.Offset)
}

// probeAccepts reports whether e, flowing into a slot declared `!` of Go type
// slot, passes the checks the checker makes there (checkReturnStmt,
// checkCallExpr, checkAssignStmt, the construction checks): not nil, an
// interface value that satisfies `!I` (D3), a recognised source of the slot's
// type for the other nilable kinds (RFC explicit conversion, section 6.4).
func (c *Checker) probeAccepts(e ast.Expr, slot types.Type) bool {
	if e == nil || slot == nil || isNilIdent(unparenExpr(e)) {
		return false
	}
	src := c.staticTypeOf(e)
	if src == nil {
		return false
	}
	if _, isTuple := src.(*types.Tuple); isTuple {
		return false
	}
	if isInterfaceType(slot) {
		return !c.cannotSatisfyBangInterface(e, slot)
	}
	if !nilableNonInterfaceKind(slot) {
		return false
	}
	warn, _ := c.flowOutcome(e, slot)
	return !warn
}

// probeTupleAccepts is probeAccepts for result i of a multi-value call.
func (c *Checker) probeTupleAccepts(call *ast.CallExpr, i int, slot types.Type) bool {
	tup, ok := c.staticTypeOf(call).(*types.Tuple)
	if !ok || i >= tup.Len() || slot == nil {
		return false
	}
	results := c.resolveCallResults(call.Fun)
	if i >= len(results) || !results[i] {
		return false
	}
	return types.Identical(tup.At(i).Type(), slot)
}

// probeFuncKey is the key of a function declaration annotate may annotate, or
// "": a declaration with a body, no type parameters and no generic receiver.
func (c *Checker) probeFuncKey(d *ast.FuncDecl) string {
	if c.probe == nil || c.info == nil || d.Body == nil || d.Name == nil {
		return ""
	}
	if d.Type.TypeParams != nil && len(d.Type.TypeParams.List) > 0 {
		return ""
	}
	if d.Recv != nil && len(d.Recv.List) == 1 {
		switch t := d.Recv.List[0].Type.(type) {
		case *ast.StarExpr:
			switch t.X.(type) {
			case *ast.IndexExpr, *ast.IndexListExpr:
				return ""
			}
		case *ast.IndexExpr, *ast.IndexListExpr:
			return ""
		}
	}
	return c.objKey(c.info.Defs[d.Name])
}

// probeReturn records the operands of a `return` of the function being walked
// (not of a closure) against its results that are not `!` yet.
func (c *Checker) probeReturn(ret *ast.ReturnStmt) {
	if c.probe == nil || c.probeFn == "" {
		return
	}
	n := len(c.currentFuncReturns)
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("%s#r%d", c.probeFn, i)
		if c.currentFuncReturns[i] {
			// Already `!` (written, or applied by the gate): only where its operands
			// are, so that an error there is given back to it.
			switch {
			case len(ret.Results) == 0:
				c.probe.blame(c.posKey(ret.Pos()), key)
			case len(ret.Results) == 1 && n > 1:
				c.probe.blame(c.posKey(ret.Results[0].Pos()), key)
			case i < len(ret.Results):
				c.probe.blame(c.posKey(ret.Results[i].Pos()), key)
			}
			continue
		}
		var slot types.Type
		if i < len(c.currentFuncResultTypes) {
			slot = c.currentFuncResultTypes[i]
		}
		switch {
		case len(ret.Results) == 0:
			c.probe.note(key, false, c.posKey(ret.Pos())+": a bare return")
			c.probe.blame(c.posKey(ret.Pos()), key)
		case len(ret.Results) == 1 && n > 1:
			call, ok := unparenExpr(ret.Results[0]).(*ast.CallExpr)
			accepted := ok && c.probeTupleAccepts(call, i, slot)
			c.probe.note(key, accepted, c.posKey(ret.Results[0].Pos())+": "+types.ExprString(ret.Results[0]))
			c.probe.blame(c.posKey(ret.Results[0].Pos()), key)
		case i < len(ret.Results):
			r := ret.Results[i]
			c.probe.note(key, c.probeAccepts(r, slot), c.posKey(r.Pos())+": "+types.ExprString(r))
			c.probe.blame(c.posKey(r.Pos()), key)
		}
	}
}

// probeCallee returns the function a call calls directly and its key, or nil:
// a declared function or method, not a builtin, a conversion, a function value
// or a method expression.
func (c *Checker) probeCallee(fun ast.Expr) (*types.Func, string) {
	if c.info == nil {
		return nil, ""
	}
	var fn *types.Func
	switch f := unparenExpr(fun).(type) {
	case *ast.Ident:
		fn, _ = c.info.Uses[f].(*types.Func)
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[f]; ok {
			if s.Kind() != types.MethodVal {
				return nil, ""
			}
			fn, _ = s.Obj().(*types.Func)
		} else {
			fn, _ = c.info.Uses[f.Sel].(*types.Func)
		}
	}
	if fn == nil {
		return nil, ""
	}
	fn = fn.Origin()
	return fn, c.objKey(fn)
}

// probeCall records the arguments of a direct call against the parameters of
// the function it calls.
func (c *Checker) probeCall(call *ast.CallExpr) {
	if c.probe == nil {
		return
	}
	fn, key := c.probeCallee(call.Fun)
	if fn == nil || key == "" {
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return
	}
	n := sig.Params().Len()
	if len(call.Args) == 1 && n > 1 {
		if inner, ok := unparenExpr(call.Args[0]).(*ast.CallExpr); ok {
			if tup, isTuple := c.staticTypeOf(inner).(*types.Tuple); isTuple && tup.Len() > 1 {
				for i := 0; i < n && i < tup.Len(); i++ {
					if sig.Variadic() && i >= n-1 {
						break
					}
					pkey := fmt.Sprintf("%s#p%d", key, i)
					c.probe.note(pkey, c.probeTupleAccepts(inner, i, sig.Params().At(i).Type()), c.posKey(inner.Pos())+": "+types.ExprString(inner))
					c.probe.blame(c.posKey(inner.Pos()), pkey)
				}
				return
			}
		}
	}
	for i, arg := range call.Args {
		if i >= n || (sig.Variadic() && i >= n-1) {
			break
		}
		pkey := fmt.Sprintf("%s#p%d", key, i)
		c.probe.note(pkey, c.probeAccepts(arg, sig.Params().At(i).Type()), c.posKey(arg.Pos())+": "+types.ExprString(arg))
		c.probe.blame(c.posKey(arg.Pos()), pkey)
	}
}

// probeComposite records a composite literal of a struct type against every
// field of the struct: the value it gives the field, or none.
func (c *Checker) probeComposite(lit *ast.CompositeLit) {
	if c.probe == nil {
		return
	}
	t := c.staticTypeOf(lit)
	if t == nil {
		return
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return
	}
	if tk := c.structTypeKey(t); tk != "" {
		c.probe.Constructions[c.posKey(lit.Pos())] = tk
		if lit.Type != nil {
			c.probe.Constructions[c.posKey(lit.Type.Pos())] = tk
		}
	}
	keyed := len(lit.Elts) > 0
	if keyed {
		_, keyed = lit.Elts[0].(*ast.KeyValueExpr)
	}
	for j := 0; j < st.NumFields(); j++ {
		fv := st.Field(j)
		fkey := c.objKey(fv)
		if fkey == "" {
			continue
		}
		var val ast.Expr
		if keyed {
			for _, el := range lit.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if id, ok := kv.Key.(*ast.Ident); ok && id.Name == fv.Name() {
					val = kv.Value
				}
			}
		} else if j < len(lit.Elts) {
			val = lit.Elts[j]
		}
		if val == nil {
			c.probe.note(fkey, false, c.posKey(lit.Pos())+": a construction without "+fv.Name())
			continue
		}
		c.probe.note(fkey, c.probeAccepts(val, fv.Type()), c.posKey(val.Pos())+": "+types.ExprString(val))
		c.probe.blame(c.posKey(val.Pos()), fkey)
	}
}

// probeAssign records the writes of an assignment to struct fields.
func (c *Checker) probeAssign(assign *ast.AssignStmt) {
	if c.probe == nil || c.info == nil || assign.Tok == token.DEFINE {
		return
	}
	for i, lhs := range assign.Lhs {
		sel, ok := unparenExpr(lhs).(*ast.SelectorExpr)
		if !ok {
			continue
		}
		s, ok := c.info.Selections[sel]
		if !ok || s.Kind() != types.FieldVal {
			continue
		}
		fv, ok := s.Obj().(*types.Var)
		if !ok {
			continue
		}
		fkey := c.objKey(fv)
		if fkey == "" {
			continue
		}
		if assign.Tok != token.ASSIGN || len(assign.Lhs) != len(assign.Rhs) {
			c.probe.note(fkey, false, c.posKey(assign.Pos())+": "+types.ExprString(lhs)+" is written by "+assign.Tok.String())
			c.probe.blame(c.posKey(assign.Rhs[0].Pos()), fkey)
			continue
		}
		rhs := assign.Rhs[i]
		c.probe.note(fkey, c.probeAccepts(rhs, fv.Type()), c.posKey(rhs.Pos())+": "+types.ExprString(rhs))
		c.probe.blame(c.posKey(rhs.Pos()), fkey)
	}
}

// structTypeKey is the key of the named struct type t (or *t), or "".
func (c *Checker) structTypeKey(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	if _, ok := n.Underlying().(*types.Struct); !ok {
		return ""
	}
	return c.objKey(n.Origin().Obj())
}

// candidateType reports whether a `!` on a position of Go type t is one annotate
// may propose: a pointer, slice, map, channel, function or interface type, not
// error, no type parameter.
func candidateType(t types.Type) bool {
	if t == nil || mentionsTypeParam(t) {
		return false
	}
	if types.Identical(t, types.Universe.Lookup("error").Type()) {
		return false
	}
	return nilableNonInterfaceKind(t) || isInterfaceType(t)
}

// probeFile is the pass over one checked file after its walk: the sites it
// declares, the functions it uses as values, the constructions the walk does not
// count (zero values, new), the operands an AST pass expects, and the nil
// comparisons (evidence).
func (c *Checker) probeFile() {
	if c.probe == nil || c.info == nil {
		return
	}
	p := c.probe
	interfaceMethods := c.probeInterfaceMethodNames()
	paramKey := make(map[types.Object]string)
	for _, decl := range c.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			c.probeFuncSites(d, interfaceMethods, paramKey)
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						c.probeStructSites(ts)
					}
				}
			}
		}
	}
	c.probeUsesAndCounts(paramKey)
	if !p.typesDone {
		p.typesDone = true
		c.probeExposure()
	}
}

// probeInterfaceMethodNames are the names of the methods of every interface type
// written in the package: an unexported method of that name may be called through
// an interface of the package, so its parameters are claims.
func (c *Checker) probeInterfaceMethodNames() map[string]bool {
	names := make(map[string]bool)
	var files []*ast.File
	if c.pkg != nil {
		files = c.pkg.files
	} else {
		files = []*ast.File{c.file}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok || it.Methods == nil {
				return true
			}
			for _, m := range it.Methods.List {
				for _, nm := range m.Names {
					names[nm.Name] = true
				}
			}
			return true
		})
	}
	return names
}

func (c *Checker) probeFuncSites(d *ast.FuncDecl, interfaceMethods map[string]bool, paramKey map[types.Object]string) {
	fkey := c.probeFuncKey(d)
	if fkey == "" {
		return
	}
	owner := d.Name.Name
	exported := ast.IsExported(d.Name.Name)
	claim := ""
	if d.Recv != nil && len(d.Recv.List) == 1 {
		owner = recvTypeName(d.Recv) + "." + d.Name.Name
		exported = exported && ast.IsExported(recvTypeName(d.Recv))
		switch {
		case ast.IsExported(d.Name.Name):
			claim = "an exported method (callable through an interface)"
		case interfaceMethods[d.Name.Name]:
			claim = "a method an interface of the package declares"
		}
	} else if exported && !c.probe.InternalOrMain() {
		claim = "exported"
	}
	add := func(kind string, fields *ast.FieldList, keyKind string) {
		if fields == nil {
			return
		}
		idx := 0
		for _, field := range fields.List {
			count := len(field.Names)
			if count == 0 {
				count = 1
			}
			t := c.staticTypeOf(field.Type)
			_, variadic := field.Type.(*ast.Ellipsis)
			if t != nil && !variadic && candidateType(t) && !c.isNonNil(field.Type) {
				pp := c.fset.Position(field.Type.Pos())
				s := &AnnotateSite{
					File:     filepath.Clean(pp.Filename),
					Offset:   pp.Offset,
					Line:     pp.Line,
					Col:      pp.Column,
					Kind:     kind,
					Owner:    owner,
					Index:    idx,
					OwnerKey: fkey,
					Type:     c.typeString(t),
					Exported: exported,
				}
				if kind == "param" {
					s.Claim = claim
				}
				for _, nm := range field.Names {
					s.Names = append(s.Names, nm.Name)
				}
				for k := 0; k < count; k++ {
					s.Keys = append(s.Keys, fmt.Sprintf("%s#%s%d", fkey, keyKind, idx+k))
				}
				c.probe.Sites = append(c.probe.Sites, s)
			}
			if kind == "param" {
				for k, nm := range field.Names {
					if obj := c.info.Defs[nm]; obj != nil {
						paramKey[obj] = fmt.Sprintf("%s#p%d", fkey, idx+k)
					}
				}
			}
			idx += count
		}
	}
	add("result", d.Type.Results, "r")
	add("param", d.Type.Params, "p")
}

func (c *Checker) probeStructSites(ts *ast.TypeSpec) {
	st, ok := ts.Type.(*ast.StructType)
	if !ok || st.Fields == nil || (ts.TypeParams != nil && len(ts.TypeParams.List) > 0) {
		return
	}
	tkey := c.objKey(c.info.Defs[ts.Name])
	if tkey == "" {
		return
	}
	exported := ast.IsExported(ts.Name.Name)
	claim := ""
	for _, field := range st.Fields.List {
		if field.Tag != nil {
			claim = "a struct with tags (decoded)"
		}
	}
	if claim == "" && exported && !c.probe.InternalOrMain() {
		claim = "a field of an exported struct"
	}
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			continue // embedded
		}
		t := c.staticTypeOf(field.Type)
		if t == nil || !candidateType(t) || c.isNonNil(field.Type) {
			continue
		}
		pp := c.fset.Position(field.Type.Pos())
		s := &AnnotateSite{
			File:     filepath.Clean(pp.Filename),
			Offset:   pp.Offset,
			Line:     pp.Line,
			Col:      pp.Column,
			Kind:     "field",
			Owner:    ts.Name.Name,
			OwnerKey: tkey,
			Type:     c.typeString(t),
			Claim:    claim,
			Exported: exported,
		}
		for _, nm := range field.Names {
			s.Names = append(s.Names, nm.Name)
			s.Keys = append(s.Keys, c.objKey(c.info.Defs[nm]))
		}
		c.probe.Sites = append(c.probe.Sites, s)
	}
}

// probeUsesAndCounts is the AST pass over the file: functions used as values,
// what the walk is expected to have seen, the constructions that leave a field at
// its zero value, the field writes the walk does not check, nil comparisons and
// unguarded dereferences.
func (c *Checker) probeUsesAndCounts(paramKey map[types.Object]string) {
	p := c.probe
	callFun := make(map[ast.Expr]bool)
	selOf := make(map[*ast.Ident]*ast.SelectorExpr)
	ast.Inspect(c.file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			callFun[genericOrigin(unparenExpr(x.Fun))] = true
		case *ast.SelectorExpr:
			selOf[x.Sel] = x
		}
		return true
	})
	// Functions used as values.
	for id, obj := range c.info.Uses {
		fn, ok := obj.(*types.Func)
		if !ok || c.fset.Position(id.Pos()).Filename != c.fset.Position(c.file.Pos()).Filename {
			continue
		}
		var node ast.Expr = id
		if sel, ok := selOf[id]; ok {
			node = sel
			if s, found := c.info.Selections[sel]; found && s.Kind() == types.MethodExpr {
				p.Escapes[c.objKey(fn.Origin())] = true
				continue
			}
		}
		if !callFun[node] {
			p.Escapes[c.objKey(fn.Origin())] = true
		}
	}
	// What the walk must have seen, and what it does not check.
	for _, decl := range c.file.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if ok && d.Body != nil {
			if fkey := c.probeFuncKey(d); fkey != "" {
				n := c.resultCount(d)
				ast.Inspect(d.Body, func(nd ast.Node) bool {
					switch nd.(type) {
					case *ast.FuncLit:
						return false
					case *ast.ReturnStmt:
						for i := 0; i < n; i++ {
							p.Expected[fmt.Sprintf("%s#r%d", fkey, i)]++
						}
					}
					return true
				})
			}
		}
	}
	c.probeCallBoundLocals()
	ast.Inspect(c.file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			c.probeExpectCall(x)
			c.probeZeroNew(x)
		case *ast.CompositeLit:
			c.probeExpectComposite(x)
		case *ast.AssignStmt:
			c.probeExpectAssign(x)
		case *ast.ValueSpec:
			c.probeZeroVar(x)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				c.probeFieldUnchecked(x.X, "its address is taken")
			}
		case *ast.IncDecStmt:
			c.probeFieldUnchecked(x.X, "it is written by "+x.Tok.String())
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				c.probeFieldUnchecked(x.Key, "it is written by range")
				c.probeFieldUnchecked(x.Value, "it is written by range")
			}
		case *ast.BinaryExpr:
			c.probeNilCheck(x, paramKey)
		case *ast.StarExpr:
			c.probeDeref(x.X, paramKey)
		case *ast.SelectorExpr:
			if s, ok := c.info.Selections[x]; ok && len(s.Index()) > 0 {
				if _, isPtr := c.staticTypeOf(x.X).(*types.Pointer); isPtr {
					c.probeDeref(x.X, paramKey)
				}
			}
		}
		return true
	})
}

func (c *Checker) resultCount(d *ast.FuncDecl) int {
	obj, ok := c.info.Defs[d.Name].(*types.Func)
	if !ok {
		return 0
	}
	sig, ok := obj.Type().(*types.Signature)
	if !ok {
		return 0
	}
	return sig.Results().Len()
}

func (c *Checker) probeExpectCall(call *ast.CallExpr) {
	fn, key := c.probeCallee(call.Fun)
	if fn == nil || key == "" {
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return
	}
	n := sig.Params().Len()
	args := len(call.Args)
	if args == 1 && n > 1 {
		if tup, isTuple := c.staticTypeOf(call.Args[0]).(*types.Tuple); isTuple {
			args = tup.Len()
		}
	}
	for i := 0; i < args && i < n; i++ {
		if sig.Variadic() && i >= n-1 {
			break
		}
		c.probe.Expected[fmt.Sprintf("%s#p%d", key, i)]++
	}
}

func (c *Checker) probeExpectComposite(lit *ast.CompositeLit) {
	t := c.staticTypeOf(lit)
	if t == nil {
		return
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for j := 0; j < st.NumFields(); j++ {
		if k := c.objKey(st.Field(j)); k != "" {
			c.probe.Expected[k]++
		}
	}
}

func (c *Checker) probeExpectAssign(assign *ast.AssignStmt) {
	if assign.Tok == token.DEFINE {
		return
	}
	for _, lhs := range assign.Lhs {
		sel, ok := unparenExpr(lhs).(*ast.SelectorExpr)
		if !ok {
			continue
		}
		if s, ok := c.info.Selections[sel]; ok && s.Kind() == types.FieldVal {
			if k := c.objKey(s.Obj()); k != "" {
				c.probe.Expected[k]++
			}
		}
	}
}

// probeZeroNew counts new(T) of a struct T as a construction that sets no field.
func (c *Checker) probeZeroNew(call *ast.CallExpr) {
	id, ok := unparenExpr(call.Fun).(*ast.Ident)
	if !ok || len(call.Args) != 1 {
		return
	}
	if b, ok := c.info.Uses[id].(*types.Builtin); !ok || b.Name() != "new" {
		return
	}
	t := c.staticTypeOf(call.Args[0])
	if t == nil {
		return
	}
	c.probeZeroOf(t, c.posKey(call.Pos()), "new("+types.ExprString(call.Args[0])+")")
}

// probeZeroVar counts `var x T` without a value, T a struct (or an array of
// structs), as a construction that sets no field.
func (c *Checker) probeZeroVar(vs *ast.ValueSpec) {
	if len(vs.Values) > 0 || len(vs.Names) == 0 {
		return
	}
	obj := c.info.Defs[vs.Names[0]]
	if obj == nil {
		return
	}
	at := c.posKey(vs.Names[0].Pos())
	if vs.Type != nil {
		at = c.posKey(vs.Type.Pos())
	}
	c.probeZeroOf(obj.Type(), at, "var "+vs.Names[0].Name)
}

// probeZeroOf records a zero value of t at pos against every field of every
// struct t holds by value.
func (c *Checker) probeZeroOf(t types.Type, pos, what string) {
	seen := make(map[types.Type]bool)
	var visit func(t types.Type)
	visit = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch u := t.Underlying().(type) {
		case *types.Array:
			visit(u.Elem())
		case *types.Struct:
			if tk := c.structTypeKey(t); tk != "" {
				c.probe.Constructions[pos] = tk
			}
			for j := 0; j < u.NumFields(); j++ {
				fv := u.Field(j)
				if k := c.objKey(fv); k != "" {
					c.probe.note(k, false, pos+": "+what+" leaves "+fv.Name()+" nil")
					c.probe.Expected[k]++
				}
				visit(fv.Type())
			}
		}
	}
	visit(t)
}

// probeFieldUnchecked records a field written or reachable by a form the checker
// does not check against a `!` field (an address, ++, range).
func (c *Checker) probeFieldUnchecked(e ast.Expr, why string) {
	sel, ok := unparenExpr(e).(*ast.SelectorExpr)
	if !ok {
		return
	}
	s, ok := c.info.Selections[sel]
	if !ok || s.Kind() != types.FieldVal {
		return
	}
	if k := c.objKey(s.Obj()); k != "" {
		c.probe.note(k, false, c.posKey(sel.Pos())+": "+types.ExprString(sel)+": "+why)
		c.probe.Expected[k]++
	}
}

// probeKeyOf is the key of the position e reads: a parameter of a function
// annotate may annotate, a field, or the result a local was bound by. "" for
// anything else.
func (c *Checker) probeKeyOf(e ast.Expr, paramKey map[types.Object]string) string {
	switch x := unparenExpr(e).(type) {
	case *ast.Ident:
		obj := c.info.Uses[x]
		if k, ok := paramKey[obj]; ok {
			return k
		}
		if k, ok := c.probeBoundBy[obj]; ok {
			return k
		}
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[x]; ok && s.Kind() == types.FieldVal {
			return c.objKey(s.Obj())
		}
	case *ast.CallExpr:
		if fn, key := c.probeCallee(x.Fun); fn != nil && key != "" {
			return key + "#r0"
		}
	}
	return ""
}

func (c *Checker) probeNilCheck(b *ast.BinaryExpr, paramKey map[types.Object]string) {
	if b.Op != token.EQL && b.Op != token.NEQ {
		return
	}
	var x ast.Expr
	switch {
	case isNilIdent(unparenExpr(b.Y)):
		x = b.X
	case isNilIdent(unparenExpr(b.X)):
		x = b.Y
	default:
		return
	}
	k := c.probeKeyOf(x, paramKey)
	if k == "" {
		return
	}
	at := c.posKey(b.Pos())
	c.probe.NilChecks[k] = append(c.probe.NilChecks[k], at)
	c.probe.NilCheckAt[at] = k
}

func (c *Checker) probeDeref(e ast.Expr, paramKey map[types.Object]string) {
	if k := c.probeKeyOf(e, paramKey); k != "" && !strings.Contains(k, "#r") {
		c.probe.Derefs[k]++
	}
}

// probeCallBoundLocals finds the locals bound by a call (x := F(), var x = F(),
// x, err := F()) and blames every later assignment to such a local on the result
// it was bound by: when F's result is written `!`, the local is bound `!` by the
// return-value contract and an ordinary value assigned to it later is GN001 in
// the caller (docs/rfc-ai-annotate.md §6).
func (c *Checker) probeCallBoundLocals() {
	if c.probeBoundBy == nil {
		c.probeBoundBy = make(map[types.Object]string)
	}
	bind := func(names []ast.Expr, values []ast.Expr) {
		if len(values) != 1 {
			return
		}
		call, ok := unparenExpr(values[0]).(*ast.CallExpr)
		if !ok {
			return
		}
		fn, key := c.probeCallee(call.Fun)
		if fn == nil || key == "" {
			return
		}
		for i, nm := range names {
			id, ok := nm.(*ast.Ident)
			if !ok || id.Name == "_" {
				continue
			}
			if obj := c.info.Defs[id]; obj != nil {
				c.probeBoundBy[obj] = fmt.Sprintf("%s#r%d", key, i)
			}
		}
	}
	ast.Inspect(c.file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				bind(x.Lhs, x.Rhs)
			}
		case *ast.ValueSpec:
			names := make([]ast.Expr, len(x.Names))
			for i, nm := range x.Names {
				names[i] = nm
			}
			bind(names, x.Values)
		}
		return true
	})
	ast.Inspect(c.file, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || a.Tok != token.ASSIGN || (len(a.Lhs) != len(a.Rhs) && len(a.Rhs) != 1) {
			return true
		}
		for i, lhs := range a.Lhs {
			id, ok := unparenExpr(lhs).(*ast.Ident)
			if !ok {
				continue
			}
			k, ok := c.probeBoundBy[c.info.Uses[id]]
			if !ok {
				continue
			}
			if len(a.Lhs) == len(a.Rhs) {
				c.probe.blame(c.posKey(a.Rhs[i].Pos()), k)
			} else {
				// `a, b = f()`: the checker reports the call (reportTupleFlows).
				c.probe.blame(c.posKey(a.Rhs[0].Pos()), k)
			}
		}
		return true
	})
}

// probeExposure marks the struct types of which a zero value can be made where
// the checker sees no construction: by value in the element of a slice, a map
// or a channel, or in a type argument.
func (c *Checker) probeExposure() {
	seen := make(map[types.Type]bool)
	var mark func(t types.Type)
	mark = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch u := t.Underlying().(type) {
		case *types.Array:
			mark(u.Elem())
		case *types.Struct:
			if tk := c.structTypeKey(t); tk != "" {
				c.probe.Exposed[tk] = true
			}
			for j := 0; j < u.NumFields(); j++ {
				mark(u.Field(j).Type())
			}
		}
	}
	var scan func(t types.Type, depth int)
	scan = func(t types.Type, depth int) {
		if t == nil || depth > 8 {
			return
		}
		switch u := t.(type) {
		case *types.Slice:
			mark(u.Elem())
			scan(u.Elem(), depth+1)
		case *types.Map:
			mark(u.Key())
			mark(u.Elem())
			scan(u.Elem(), depth+1)
		case *types.Chan:
			mark(u.Elem())
			scan(u.Elem(), depth+1)
		case *types.Pointer:
			scan(u.Elem(), depth+1)
		case *types.Array:
			scan(u.Elem(), depth+1)
		case *types.Named:
			args := u.TypeArgs()
			for i := 0; i < args.Len(); i++ {
				mark(args.At(i))
				scan(args.At(i), depth+1)
			}
		}
	}
	for _, tv := range c.info.Types {
		scan(tv.Type, 0)
	}
	for _, obj := range c.info.Defs {
		if obj != nil {
			scan(obj.Type(), 0)
		}
	}
}

// SortSites orders sites by file and offset.
func SortSites(sites []*AnnotateSite) {
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].File != sites[j].File {
			return sites[i].File < sites[j].File
		}
		return sites[i].Offset < sites[j].Offset
	})
}
