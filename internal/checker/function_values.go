package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Function values (docs/rfc-function-values.md, accepted 2026-12-13). A `!` written
// in a function type is a contract of every value of that type, not only of the
// function declared with it:
//
//   - F1: a call through a function value checks its arguments against the `!`
//     parameters of the value's type, as a direct call does (resolveCallParams);
//   - F2: a `!` result of such a call is a non-nil source (resolveCallResults), and
//     `== nil` on it is GW001 (checkBinaryExprNil);
//   - F3: a function value moved into a place of function type (a declaration with
//     a written type, an assignment, an argument, a `return`, a field, an element,
//     a send) is GN001 when the place has a `!` result the value lacks (results are
//     covariant), or the value has a `!` parameter the place lacks (parameters are
//     contravariant). Function types nested in a parameter or a result are compared
//     by the same rule, with the direction flipped inside a parameter (Q5).
//
// The contract of a value comes from a type expression, never from flow (§6): a
// declared function or method, a function literal, a written type (a parameter, a
// `var`, a field, an element, a call result), a named function type, a conversion
// (the explicit claim, Q4), and, for a local without a written type, the value it
// was declared with (Q1). A value with no contract found has no `!` anywhere.

// fnContract is the contract signature of a function type: the `!` flag of each
// parameter and each result, and the contract of those that are function types.
type fnContract struct {
	params  []fnSlot
	results []fnSlot
	text    string // the type as written, with its `!`; "" when not from source
}

type fnSlot struct {
	bang bool
	fn   *fnContract // the contract of a parameter or result of function type
}

func (k *fnContract) paramFlags() []bool {
	flags := make([]bool, len(k.params))
	for i, s := range k.params {
		flags[i] = s.bang
	}
	return flags
}

func (k *fnContract) resultFlags() []bool {
	flags := make([]bool, len(k.results))
	for i, s := range k.results {
		flags[i] = s.bang
	}
	return flags
}

func contractFromFlags(params, results []bool) *fnContract {
	k := &fnContract{}
	for _, b := range params {
		k.params = append(k.params, fnSlot{bang: b})
	}
	for _, b := range results {
		k.results = append(k.results, fnSlot{bang: b})
	}
	return k
}

// funcTypeOf resolves a type expression to the function type it denotes, through
// parentheses and named types declared in the checked files, and returns the
// type spec it went through first (nil for a function type written in place).
func (c *Checker) funcTypeOf(te ast.Expr) (*ast.FuncType, *ast.TypeSpec) {
	var first *ast.TypeSpec
	seen := make(map[*ast.TypeSpec]bool)
	for te != nil {
		switch t := unparenExpr(te).(type) {
		case *ast.FuncType:
			return t, first
		case *ast.Ident:
			ts := c.typeSpecOf(t)
			if ts == nil || seen[ts] || ts.TypeParams != nil {
				return nil, nil
			}
			seen[ts] = true
			if first == nil {
				first = ts
			}
			te = ts.Type
		default:
			return nil, nil
		}
	}
	return nil, nil
}

// contractOfTypeExpr is the contract of a function type written as te, or nil when
// te is not a function type of the checked files.
func (c *Checker) contractOfTypeExpr(te ast.Expr) *fnContract {
	ft, ts := c.funcTypeOf(te)
	if ft == nil {
		return nil
	}
	if ts == nil {
		k := c.contractOfFuncType(ft)
		k.text = c.funcTypeText(te)
		return k
	}
	if k, ok := c.fnContracts[ts]; ok {
		return k
	}
	if c.fnContracts == nil {
		c.fnContracts = make(map[*ast.TypeSpec]*fnContract)
	}
	// Registered before it is filled, so that a type that mentions itself
	// (`type F func() F`) ends at the same contract.
	k := &fnContract{text: ts.Name.Name}
	c.fnContracts[ts] = k
	built := c.contractOfFuncType(ft)
	k.params, k.results = built.params, built.results
	return k
}

func (c *Checker) contractOfFuncType(ft *ast.FuncType) *fnContract {
	k := &fnContract{}
	k.params = c.contractSlots(ft.Params)
	k.results = c.contractSlots(ft.Results)
	return k
}

func (c *Checker) contractSlots(fl *ast.FieldList) []fnSlot {
	var slots []fnSlot
	if fl == nil {
		return slots
	}
	for _, field := range fl.List {
		te := field.Type
		if el, ok := te.(*ast.Ellipsis); ok {
			te = el.Elt
		}
		s := fnSlot{bang: c.isNonNil(field.Type), fn: c.contractOfTypeExpr(te)}
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			slots = append(slots, s)
		}
	}
	return slots
}

// funcTypeText writes a function type with its `!`, without parameter names.
func (c *Checker) funcTypeText(te ast.Expr) string {
	t := unparenExpr(te)
	var s string
	if ft, ok := t.(*ast.FuncType); ok {
		s = "func(" + strings.Join(c.fieldTexts(ft.Params), ", ") + ")"
		results := c.fieldTexts(ft.Results)
		switch {
		case len(results) == 1 && (len(ft.Results.List[0].Names) == 0):
			s += " " + results[0]
		case len(results) > 0:
			s += " (" + strings.Join(results, ", ") + ")"
		}
	} else if el, ok := t.(*ast.Ellipsis); ok {
		s = "..." + c.funcTypeText(el.Elt)
	} else {
		s = types.ExprString(t)
	}
	if c.isNonNil(te) {
		s = "!" + s
	}
	return s
}

func (c *Checker) fieldTexts(fl *ast.FieldList) []string {
	var out []string
	if fl == nil {
		return out
	}
	for _, field := range fl.List {
		text := c.funcTypeText(field.Type)
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			out = append(out, text)
		}
	}
	return out
}

// valueContract returns the contract of the function value e (§6), or nil when
// none is found.
func (c *Checker) valueContract(e ast.Expr, depth int) *fnContract {
	if c.info == nil || e == nil || depth > maxElemDepth {
		return nil
	}
	switch x := unparenExpr(e).(type) {
	case *ast.FuncLit:
		k := c.contractOfFuncType(x.Type)
		k.text = c.funcTypeText(x.Type)
		return k
	case *ast.Ident:
		switch obj := c.info.Uses[x].(type) {
		case *types.Func:
			return c.declaredFuncContract(obj, false)
		case *types.Var:
			return c.varContract(obj, depth)
		}
		return nil
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[x]; ok {
			switch s.Kind() {
			case types.MethodVal, types.MethodExpr:
				fn, isFunc := s.Obj().(*types.Func)
				if !isFunc {
					return nil
				}
				if _, isIface := s.Recv().Underlying().(*types.Interface); isIface {
					return nil // a method value from an interface: out of scope
				}
				return c.declaredFuncContract(fn, s.Kind() == types.MethodExpr)
			case types.FieldVal:
				return c.contractOfTypeExpr(c.objectTypeExpr(s.Obj(), depth))
			}
			return nil
		}
		switch obj := c.info.Uses[x.Sel].(type) { // pkg.F, pkg.V
		case *types.Func:
			return c.declaredFuncContract(obj, false)
		case *types.Var:
			return c.varContract(obj, depth)
		}
		return nil
	case *ast.CallExpr:
		if tv, ok := c.info.Types[x.Fun]; ok && tv.IsType() {
			return c.contractOfTypeExpr(x.Fun) // the explicit claim (Q4)
		}
		if k := c.contractOfTypeExpr(c.valueTypeExpr(x, depth)); k != nil {
			return k
		}
		if !c.isFuncValueCall(x.Fun) {
			return nil
		}
		callee := c.valueContract(x.Fun, depth+1)
		if callee == nil || len(callee.results) != 1 {
			return nil
		}
		return callee.results[0].fn
	}
	return c.contractOfTypeExpr(c.valueTypeExpr(e, depth))
}

// varContract is the contract of a variable: its written type, or the value it was
// declared with when it has none (Q1).
func (c *Checker) varContract(obj *types.Var, depth int) *fnContract {
	d := c.elemDeclarations()[obj]
	switch {
	case d.typ != nil:
		return c.contractOfTypeExpr(d.typ)
	case d.value != nil:
		return c.valueContract(d.value, depth+1)
	case d.rangeX != nil:
		elt, _ := c.containerElemOf(c.valueTypeExpr(d.rangeX, depth+1))
		return c.contractOfTypeExpr(elt)
	}
	return nil
}

// declaredFuncContract is the contract of a declared function or method used as a
// value: from its declaration in the checked files, else from its `.gna`
// signature. A method expression `T.M` takes the receiver as its first parameter.
func (c *Checker) declaredFuncContract(fn *types.Func, methodExpr bool) *fnContract {
	fn = fn.Origin()
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
		return nil // a generic function value: out of scope
	}
	var k *fnContract
	if ft := c.elemDeclarations()[fn].fn; ft != nil {
		k = c.contractOfFuncType(ft)
		k.text = c.funcTypeText(ft)
	} else {
		k = c.gnaContract(fn, sig)
	}
	if k == nil || !methodExpr {
		return k
	}
	withRecv := &fnContract{results: k.results}
	withRecv.params = append([]fnSlot{{}}, k.params...)
	if strings.HasPrefix(k.text, "func(") && sig.Recv() != nil {
		rest := k.text[len("func("):]
		if !strings.HasPrefix(rest, ")") {
			rest = ", " + rest
		}
		withRecv.text = "func(" + c.typeString(sig.Recv().Type()) + rest
	}
	return withRecv
}

// gnaContract reads the `!` flags of a function or method of another package from
// its `.gna` signature, quietly: a function used as a value is not a call, so a
// missing annotation is not GW002 here.
func (c *Checker) gnaContract(fn *types.Func, sig *types.Signature) *fnContract {
	if c.resolver == nil || fn.Pkg() == nil || fn.Pkg() == c.localTypesPackage() {
		return nil
	}
	key := fn.Name()
	isMethod := sig.Recv() != nil
	if isMethod {
		rt := sig.Recv().Type()
		if p, isPtr := rt.(*types.Pointer); isPtr {
			rt = p.Elem()
		}
		named, isNamed := rt.(*types.Named)
		if !isNamed {
			return nil
		}
		key = named.Obj().Name() + "." + fn.Name()
	}
	pkgPath := fn.Pkg().Path()
	file, err := c.resolvePackage(pkgPath)
	if err == nil && file == nil && fn.Pkg().Name() != pkgPath {
		pkgPath = fn.Pkg().Name()
		file, err = c.resolvePackage(pkgPath)
	}
	if err != nil || file == nil || c.contractDropped(pkgPath, key) {
		return nil
	}
	table := file.Functions
	if isMethod {
		table = file.Methods
	}
	s, found := table[key]
	if !found || s == nil {
		return nil
	}
	return contractFromFlags(s.Params, s.Results)
}

// isFuncValueCall reports whether fun, the function expression of a call, is a
// function value rather than the name of a declared function, a method selector,
// a type or a builtin (F1, §3).
func (c *Checker) isFuncValueCall(fun ast.Expr) bool {
	if c.info == nil {
		return false
	}
	switch f := unparenExpr(fun).(type) {
	case *ast.Ident:
		_, ok := c.info.Uses[f].(*types.Var)
		return ok
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[f]; ok {
			return s.Kind() == types.FieldVal
		}
		_, ok := c.info.Uses[f.Sel].(*types.Var)
		return ok
	case *ast.IndexExpr:
		// `F[T]` instantiates a generic function; `fs[i]` is an element.
		_, isSig := c.info.TypeOf(f.X).(*types.Signature)
		return !isSig
	case *ast.CallExpr, *ast.FuncLit, *ast.StarExpr:
		return true
	}
	return false
}

// funcValueCallParams is resolveCallParams for a call through a function value.
func (c *Checker) funcValueCallParams(fun ast.Expr) ([]bool, string) {
	k := c.valueContract(fun, 0)
	if k == nil {
		return nil, ""
	}
	return k.paramFlags(), types.ExprString(unparenExpr(fun))
}

// funcValueCallResults is resolveCallResults for a call through a function value.
func (c *Checker) funcValueCallResults(fun ast.Expr) []bool {
	k := c.valueContract(fun, 0)
	if k == nil {
		return nil
	}
	return k.resultFlags()
}

// funcValueCallIsNonNil reports whether x is a call through a function value whose
// single result is `!` (F2: `g() == nil` is GW001).
func (c *Checker) funcValueCallIsNonNil(x ast.Expr) bool {
	call, ok := unparenExpr(x).(*ast.CallExpr)
	if !ok || !c.isFuncValueCall(call.Fun) {
		return false
	}
	results := c.funcValueCallResults(call.Fun)
	return len(results) == 1 && results[0]
}

// F3 ---------------------------------------------------------------------------

// checkFuncValueMovesIn runs F3 over one declaration and puts what it reports in
// line order among the diagnostics from start on, which keep their own order.
func (c *Checker) checkFuncValueMovesIn(decl ast.Node, start int) {
	c.insertInLineOrder(start, func() { c.checkFuncValueMoves(decl) })
}

// insertInLineOrder runs check and moves what it reports in among the diagnostics
// from start on, in line order.
func (c *Checker) insertInLineOrder(start int, check func()) {
	before := len(c.diagnostics)
	check()
	added := append([]*Diagnostic(nil), c.diagnostics[before:]...)
	c.diagnostics = c.diagnostics[:before]
	for _, d := range added {
		at := len(c.diagnostics)
		for i := start; i < len(c.diagnostics); i++ {
			e := c.diagnostics[i]
			if e.File == d.File && (e.Line > d.Line || e.Line == d.Line && e.Col > d.Col) {
				at = i
				break
			}
		}
		c.diagnostics = append(c.diagnostics, nil)
		copy(c.diagnostics[at+1:], c.diagnostics[at:])
		c.diagnostics[at] = d
	}
}

// checkFuncValueMoves reports each function value moved into a place of function
// type that it could break (F3), in decl.
func (c *Checker) checkFuncValueMoves(decl ast.Node) {
	if c.info == nil || decl == nil {
		return
	}
	var stack []ast.Node
	ast.Inspect(decl, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		switch x := n.(type) {
		case *ast.ValueSpec:
			if x.Type != nil && len(x.Values) == len(x.Names) {
				for _, v := range x.Values {
					c.checkFuncValueMove(v, c.contractOfTypeExpr(x.Type), c.info.TypeOf(x.Type))
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.ASSIGN && len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "_" {
						continue
					}
					c.checkFuncValueMove(x.Rhs[i], c.valueContract(lhs, 0), c.info.TypeOf(lhs))
				}
			}
		case *ast.ReturnStmt:
			c.checkFuncValueReturn(x, stack)
		case *ast.CallExpr:
			c.checkFuncValueArgs(x)
		case *ast.CompositeLit:
			c.checkFuncValueElems(x)
		case *ast.SendStmt:
			t, ok := underlyingOf(c.info.TypeOf(x.Chan)).(*types.Chan)
			if !ok {
				break
			}
			var place *fnContract
			if ch, isChan := c.chanTypeOf(c.valueTypeExpr(x.Chan, 0)); isChan {
				place = c.contractOfTypeExpr(ch.Value)
			}
			c.checkFuncValueMove(x.Value, place, t.Elem())
		}
		return true
	})
}

func underlyingOf(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	return t.Underlying()
}

func (c *Checker) chanTypeOf(te ast.Expr) (*ast.ChanType, bool) {
	seen := make(map[*ast.TypeSpec]bool)
	for te != nil {
		switch t := unparenExpr(te).(type) {
		case *ast.ChanType:
			return t, true
		case *ast.Ident:
			ts := c.typeSpecOf(t)
			if ts == nil || seen[ts] || ts.TypeParams != nil {
				return nil, false
			}
			seen[ts] = true
			te = ts.Type
		default:
			return nil, false
		}
	}
	return nil, false
}

func (c *Checker) checkFuncValueReturn(ret *ast.ReturnStmt, stack []ast.Node) {
	var ft *ast.FuncType
	for i := len(stack) - 1; i >= 0 && ft == nil; i-- {
		switch f := stack[i].(type) {
		case *ast.FuncDecl:
			ft = f.Type
		case *ast.FuncLit:
			ft = f.Type
		}
	}
	if ft == nil || ft.Results == nil {
		return
	}
	var resultTypes []ast.Expr
	for _, field := range ft.Results.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			resultTypes = append(resultTypes, field.Type)
		}
	}
	if len(ret.Results) != len(resultTypes) {
		return
	}
	for i, v := range ret.Results {
		c.checkFuncValueMove(v, c.contractOfTypeExpr(resultTypes[i]), c.info.TypeOf(resultTypes[i]))
	}
}

func (c *Checker) checkFuncValueArgs(call *ast.CallExpr) {
	if tv, ok := c.info.Types[call.Fun]; ok && (tv.IsType() || tv.IsBuiltin()) {
		return
	}
	sig, ok := underlyingOf(c.info.TypeOf(call.Fun)).(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return
	}
	callee := c.valueContract(call.Fun, 0)
	n := sig.Params().Len()
	for i, arg := range call.Args {
		if call.Ellipsis.IsValid() && i == len(call.Args)-1 {
			break
		}
		pi := i
		var placeT types.Type
		if sig.Variadic() && pi >= n-1 {
			pi = n - 1
			s, isSlice := sig.Params().At(pi).Type().(*types.Slice)
			if !isSlice {
				return
			}
			placeT = s.Elem()
		} else if pi < n {
			placeT = sig.Params().At(pi).Type()
		} else {
			return
		}
		var place *fnContract
		if callee != nil && pi < len(callee.params) {
			place = callee.params[pi].fn
		}
		c.checkFuncValueMove(arg, place, placeT)
	}
}

func (c *Checker) checkFuncValueElems(lit *ast.CompositeLit) {
	if lit.Type == nil {
		return
	}
	te := lit.Type
	seen := make(map[*ast.TypeSpec]bool)
	for {
		id, ok := unparenExpr(te).(*ast.Ident)
		if !ok {
			break
		}
		ts := c.typeSpecOf(id)
		if ts == nil || seen[ts] || ts.TypeParams != nil {
			return
		}
		seen[ts] = true
		te = ts.Type
	}
	switch t := unparenExpr(te).(type) {
	case *ast.ArrayType:
		c.checkFuncValueElemList(lit, t.Elt)
	case *ast.MapType:
		c.checkFuncValueElemList(lit, t.Value)
	case *ast.StructType:
		var names []string
		var types_ []ast.Expr
		for _, field := range t.Fields.List {
			if len(field.Names) == 0 {
				names = append(names, "")
				types_ = append(types_, field.Type)
				continue
			}
			for _, name := range field.Names {
				names = append(names, name.Name)
				types_ = append(types_, field.Type)
			}
		}
		for i, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				key, isIdent := kv.Key.(*ast.Ident)
				if !isIdent {
					continue
				}
				for j, name := range names {
					if name == key.Name {
						c.checkFuncValueMove(kv.Value, c.contractOfTypeExpr(types_[j]), c.info.TypeOf(types_[j]))
					}
				}
			} else if i < len(types_) {
				c.checkFuncValueMove(elt, c.contractOfTypeExpr(types_[i]), c.info.TypeOf(types_[i]))
			}
		}
	}
}

func (c *Checker) checkFuncValueElemList(lit *ast.CompositeLit, elt ast.Expr) {
	place := c.contractOfTypeExpr(elt)
	placeT := c.info.TypeOf(elt)
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		c.checkFuncValueMove(e, place, placeT)
	}
}

// checkFuncValueMove reports value, moved into a place of function type placeT
// whose contract is place (nil: no `!` anywhere), when it could break it.
func (c *Checker) checkFuncValueMove(value ast.Expr, place *fnContract, placeT types.Type) {
	if value == nil || placeT == nil || isNilIdent(value) {
		return
	}
	if _, ok := placeT.Underlying().(*types.Signature); !ok {
		return
	}
	valueT := c.info.TypeOf(value)
	if valueT == nil {
		return
	}
	if _, ok := valueT.Underlying().(*types.Signature); !ok {
		return
	}
	if mentionsTypeParam(placeT) || mentionsTypeParam(valueT) {
		return
	}
	k := c.valueContract(value, 0)
	failures := compareFuncContracts(k, place, "", make(map[[2]*fnContract]bool))
	if len(failures) == 0 {
		return
	}
	valueText := types.ExprString(unparenExpr(value))
	_, isLit := unparenExpr(value).(*ast.FuncLit)
	if isLit {
		valueText = "func literal"
	}
	valueTypeText := c.typeString(valueT)
	if k != nil && k.text != "" {
		valueTypeText = k.text
	}
	placeText := c.typeString(placeT)
	if place != nil && place.text != "" {
		placeText = place.text
	}
	for _, f := range failures {
		var msg string
		if f.result && isLit {
			msg = fmt.Sprintf("cannot use %s (%s) as %s: %s may be nil",
				valueText, valueTypeText, placeText, f.where)
		} else if f.result {
			msg = fmt.Sprintf("cannot use %s (%s) as %s: %s may be nil; use (%s)(%s) to make an explicit claim",
				valueText, valueTypeText, placeText, f.where, placeText, valueText)
		} else {
			msg = fmt.Sprintf("cannot use %s (%s) as %s: %s is non-nil, and a call through %s may pass nil",
				valueText, valueTypeText, placeText, f.where, placeText)
		}
		c.addError(value.Pos(), "GN001", msg)
	}
}

type contractFailure struct {
	where  string // "result 1", "parameter 2", "parameter 1 of result 1", ...
	result bool   // a `!` result missing (else a `!` parameter not kept)
}

// compareFuncContracts lists the positions at which a value with contract from,
// moved into a place with contract to, could break it (§5). A nil contract has no
// `!` anywhere.
func compareFuncContracts(from, to *fnContract, suffix string, seen map[[2]*fnContract]bool) []contractFailure {
	if from == nil && to == nil {
		return nil
	}
	pair := [2]*fnContract{from, to}
	if seen[pair] {
		return nil
	}
	seen[pair] = true
	var out []contractFailure
	if to != nil {
		for i, ts := range to.results {
			var fs fnSlot
			if from != nil && i < len(from.results) {
				fs = from.results[i]
			}
			where := fmt.Sprintf("result %d%s", i+1, suffix)
			if ts.bang && !fs.bang {
				out = append(out, contractFailure{where: where, result: true})
			}
			if ts.fn != nil || fs.fn != nil {
				out = append(out, compareFuncContracts(fs.fn, ts.fn, " of "+where, seen)...)
			}
		}
	} else if from != nil {
		for i, fs := range from.results {
			if fs.fn != nil {
				where := fmt.Sprintf("result %d%s", i+1, suffix)
				out = append(out, compareFuncContracts(fs.fn, nil, " of "+where, seen)...)
			}
		}
	}
	if from != nil {
		for i, fs := range from.params {
			var ts fnSlot
			if to != nil && i < len(to.params) {
				ts = to.params[i]
			}
			where := fmt.Sprintf("parameter %d%s", i+1, suffix)
			if fs.bang && !ts.bang {
				out = append(out, contractFailure{where: where})
			}
			if ts.fn != nil || fs.fn != nil {
				out = append(out, compareFuncContracts(ts.fn, fs.fn, " of "+where, seen)...)
			}
		}
	} else if to != nil {
		for i, ts := range to.params {
			if ts.fn != nil {
				where := fmt.Sprintf("parameter %d%s", i+1, suffix)
				out = append(out, compareFuncContracts(ts.fn, nil, " of "+where, seen)...)
			}
		}
	}
	return out
}
