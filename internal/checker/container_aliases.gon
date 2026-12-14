package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Container aliases (docs/rfc-container-aliases.md, accepted 2026-12-13). A slice,
// a map, a pointer to an array and a channel share their elements with every name
// they are moved to, so an element contract is kept when a container moves:
//
//   - CA1 (drop): a value whose container type has `!` on an element level, moved
//     into a place whose written type has the same level without it, is GN001;
//   - CA2 (restore): a value whose container type has no `!` on a level, moved into
//     a place that has one there, is GN001 with the A2 message;
//   - CA3: a conversion written at the site is not a move, so `[]*T(a)` drops and
//     `([]!*T)(b)` claims on purpose (Q2).
//
// A level of an array that is copied with the value (an array moved by value, and
// the arrays inside it) may drop its contract, and only that level (Q3). The
// container type of a value comes from element writes' section 4 (valueTypeExpr);
// a value whose type is not known there is not checked. Places of another package,
// generic places and interfaces are out of scope (Q4).

// containerShape resolves te through parentheses and the named types of the checked
// files to the array, slice, map, pointer or channel type expression it denotes, or
// nil for anything else.
func (c *Checker) containerShape(te ast.Expr) ast.Expr {
	seen := make(map[*ast.TypeSpec]bool)
	for te != nil {
		switch t := unparenExpr(te).(type) {
		case *ast.ArrayType, *ast.MapType, *ast.StarExpr, *ast.ChanType:
			return t
		case *ast.Ident:
			ts := c.typeSpecOf(t)
			if ts == nil || seen[ts] || ts.TypeParams != nil {
				return nil
			}
			seen[ts] = true
			te = ts.Type
		default:
			return nil
		}
	}
	return nil
}

// elemHasContract reports whether an element type expression is written `!E` with
// E a nilable kind.
func (c *Checker) elemHasContract(elt ast.Expr) bool {
	return elt != nil && c.isNonNil(elt) && c.elemTypeIsNilable(elt)
}

// aliasMismatch reports the first element level at which a value of container type
// v, moved into a place of container type p, would drop a contract (drop true) or
// restore one (drop false). byValue says whether the level reached is copied with
// the value (an array moved by value, and arrays inside it).
func (c *Checker) aliasMismatch(v, p ast.Expr, byValue bool, depth int) (bool, bool) {
	if depth > maxElemDepth {
		return false, false
	}
	vs, ps := c.containerShape(v), c.containerShape(p)
	if vs == nil || ps == nil {
		return false, false
	}
	var ve, pe ast.Expr
	copied := false
	next := false
	switch vt := vs.(type) {
	case *ast.ArrayType:
		pt, ok := ps.(*ast.ArrayType)
		if !ok || (vt.Len == nil) != (pt.Len == nil) {
			return false, false
		}
		ve, pe = vt.Elt, pt.Elt
		if vt.Len != nil {
			copied = byValue
			next = byValue
		}
	case *ast.MapType:
		pt, ok := ps.(*ast.MapType)
		if !ok {
			return false, false
		}
		ve, pe = vt.Value, pt.Value
	case *ast.ChanType:
		pt, ok := ps.(*ast.ChanType)
		if !ok {
			return false, false
		}
		ve, pe = vt.Value, pt.Value
	case *ast.StarExpr:
		pt, ok := ps.(*ast.StarExpr)
		if !ok {
			return false, false
		}
		// a pointer shares what it points to: no level of its own
		return c.aliasMismatch(vt.X, pt.X, false, depth+1)
	default:
		return false, false
	}
	vb, pb := c.elemHasContract(ve), c.elemHasContract(pe)
	switch {
	case vb && !pb && !copied:
		return true, true
	case !vb && pb:
		return false, true
	}
	return c.aliasMismatch(ve, pe, next, depth+1)
}

// containerTypeText writes a container type expression with its `!` marks.
func (c *Checker) containerTypeText(te ast.Expr) string {
	t := unparenExpr(te)
	var s string
	switch x := t.(type) {
	case *ast.ArrayType:
		if x.Len == nil {
			s = "[]" + c.containerTypeText(x.Elt)
		} else if el, ok := x.Len.(*ast.Ellipsis); ok && el.Elt == nil {
			s = "[...]" + c.containerTypeText(x.Elt)
		} else {
			s = "[" + types.ExprString(x.Len) + "]" + c.containerTypeText(x.Elt)
		}
	case *ast.MapType:
		s = "map[" + types.ExprString(x.Key) + "]" + c.containerTypeText(x.Value)
	case *ast.StarExpr:
		s = "*" + c.containerTypeText(x.X)
	case *ast.ChanType:
		switch x.Dir {
		case ast.SEND:
			s = "chan<- "
		case ast.RECV:
			s = "<-chan "
		default:
			s = "chan "
		}
		s += c.containerTypeText(x.Value)
	default:
		s = types.ExprString(t)
	}
	if c.isNonNil(te) {
		s = "!" + s
	}
	return s
}

// aliasSourceType is the container type expression of a value moved into a place,
// or nil when it is not known (then the move is not checked).
func (c *Checker) aliasSourceType(value ast.Expr) ast.Expr {
	v := unparenExpr(value)
	if isNilIdent(v) {
		return nil
	}
	if u, ok := v.(*ast.UnaryExpr); ok {
		switch u.Op {
		case token.ARROW:
			if ch, isChan := c.chanTypeOf(c.valueTypeExpr(u.X, 0)); isChan {
				return ch.Value
			}
		case token.AND:
			// &x shares x: a pointer to x's type
			if te := c.valueTypeExpr(u.X, 0); te != nil {
				return &ast.StarExpr{Star: u.Pos(), X: te}
			}
		}
		return nil
	}
	return c.valueTypeExpr(v, 0)
}

// checkContainerMove reports value, moved into a place whose written type is place,
// when the move drops (CA1) or restores (CA2) an element contract.
func (c *Checker) checkContainerMove(value, place ast.Expr) {
	if value == nil || place == nil || c.info == nil {
		return
	}
	if t := c.info.TypeOf(value); t == nil || mentionsTypeParam(t) {
		return
	}
	if t := c.info.TypeOf(place); t != nil && mentionsTypeParam(t) {
		return
	}
	src := c.aliasSourceType(value)
	if src == nil {
		return
	}
	drop, found := c.aliasMismatch(src, place, true, 0)
	if !found {
		return
	}
	valueText := types.ExprString(unparenExpr(value))
	srcText := c.containerTypeText(src)
	placeText := c.containerTypeText(place)
	if drop {
		c.addError(value.Pos(), "GN001", fmt.Sprintf(
			"cannot use %s (%s) as %s: a write through %s could put nil into its non-nil elements; declare the place %s, or write %s(%s) to drop the contract on purpose",
			valueText, srcText, placeText, placeText, srcText, conversionTypeText(placeText), valueText))
		return
	}
	c.addError(value.Pos(), "GN001", fmt.Sprintf(
		"cannot use value of type %s as %s; use (%s)(x) to make an explicit claim",
		srcText, placeText, placeText))
}

// conversionTypeText puts a type in parentheses where a conversion needs them.
func conversionTypeText(s string) string {
	if strings.HasPrefix(s, "*") || strings.HasPrefix(s, "<-") || strings.HasPrefix(s, "chan") || strings.HasPrefix(s, "!") {
		return "(" + s + ")"
	}
	return s
}

// checkContainerMovesIn runs CA1 and CA2 over one declaration and puts what they
// report in line order among the diagnostics from start on.
func (c *Checker) checkContainerMovesIn(decl ast.Node, start int) {
	c.insertInLineOrder(start, func() { c.checkContainerMoves(decl) })
}

// checkContainerMoves visits every move of a value into a place with a written type
// in decl: a declaration, an assignment, a return, an argument, a composite literal
// and a send.
func (c *Checker) checkContainerMoves(decl ast.Node) {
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
					c.checkContainerMove(v, x.Type)
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.ASSIGN && len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "_" {
						continue
					}
					c.checkContainerMove(x.Rhs[i], c.valueTypeExpr(lhs, 0))
				}
			}
		case *ast.ReturnStmt:
			c.checkContainerReturn(x, stack)
		case *ast.CallExpr:
			c.checkContainerArgs(x)
		case *ast.CompositeLit:
			c.checkContainerElems(x)
		case *ast.SendStmt:
			if ch, isChan := c.chanTypeOf(c.valueTypeExpr(x.Chan, 0)); isChan {
				c.checkContainerMove(x.Value, ch.Value)
			}
		}
		return true
	})
}

// fieldTypeList flattens a field list to one type expression per name.
func fieldTypeList(fl *ast.FieldList) []ast.Expr {
	var out []ast.Expr
	if fl == nil {
		return out
	}
	for _, field := range fl.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			out = append(out, field.Type)
		}
	}
	return out
}

func (c *Checker) checkContainerReturn(ret *ast.ReturnStmt, stack []ast.Node) {
	var ft *ast.FuncType
	for i := len(stack) - 1; i >= 0 && ft == nil; i-- {
		switch f := stack[i].(type) {
		case *ast.FuncDecl:
			ft = f.Type
		case *ast.FuncLit:
			ft = f.Type
		}
	}
	if ft == nil {
		return
	}
	results := fieldTypeList(ft.Results)
	if len(ret.Results) != len(results) {
		return
	}
	for i, v := range ret.Results {
		c.checkContainerMove(v, results[i])
	}
}

// calleeParams returns the written parameter types of the function a call goes
// to: a function literal called in place, a function or method declared in the
// checked files, or a function value whose type is written there.
func (c *Checker) calleeParams(fun ast.Expr) []ast.Expr {
	if lit, ok := unparenExpr(fun).(*ast.FuncLit); ok {
		return fieldTypeList(lit.Type.Params)
	}
	if sel, ok := unparenExpr(fun).(*ast.SelectorExpr); ok {
		if s, has := c.info.Selections[sel]; has && s.Kind() == types.MethodExpr {
			return nil // T.M takes the receiver first
		}
	}
	if fn, ok := c.calleeObject(fun).(*types.Func); ok && fn != nil {
		if ft := c.elemDeclarations()[fn].fn; ft != nil {
			return fieldTypeList(ft.Params)
		}
		return nil
	}
	if ft, _ := c.funcTypeOf(c.valueTypeExpr(fun, 0)); ft != nil {
		return fieldTypeList(ft.Params)
	}
	return nil
}

func (c *Checker) checkContainerArgs(call *ast.CallExpr) {
	if tv, ok := c.info.Types[call.Fun]; ok && (tv.IsType() || tv.IsBuiltin()) {
		return // a conversion is not a move (CA3); built-ins are element writes'
	}
	params := c.calleeParams(call.Fun)
	if len(params) == 0 {
		return
	}
	last := len(params) - 1
	variadic, _ := params[last].(*ast.Ellipsis)
	for i, arg := range call.Args {
		switch {
		case variadic != nil && i >= last && call.Ellipsis.IsValid():
			// v(a...): the slice itself becomes the variadic parameter
			c.checkContainerMove(arg, &ast.ArrayType{Lbrack: variadic.Pos(), Elt: variadic.Elt})
		case variadic != nil && i >= last:
			c.checkContainerMove(arg, variadic.Elt)
		case i < len(params):
			c.checkContainerMove(arg, params[i])
		}
	}
}

func (c *Checker) checkContainerElems(lit *ast.CompositeLit) {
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
		c.checkContainerElemList(lit, t.Elt)
	case *ast.MapType:
		c.checkContainerElemList(lit, t.Value)
	case *ast.StructType:
		var names []string
		var fieldTypes []ast.Expr
		for _, field := range t.Fields.List {
			if len(field.Names) == 0 {
				names = append(names, "")
				fieldTypes = append(fieldTypes, field.Type)
				continue
			}
			for _, name := range field.Names {
				names = append(names, name.Name)
				fieldTypes = append(fieldTypes, field.Type)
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
						c.checkContainerMove(kv.Value, fieldTypes[j])
					}
				}
			} else if i < len(fieldTypes) {
				c.checkContainerMove(elt, fieldTypes[i])
			}
		}
	}
}

func (c *Checker) checkContainerElemList(lit *ast.CompositeLit, elt ast.Expr) {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		if _, nested := e.(*ast.CompositeLit); nested {
			continue // an elided literal type takes the element type itself
		}
		c.checkContainerMove(e, elt)
	}
}
