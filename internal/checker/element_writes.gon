package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Element writes (docs/rfc-element-writes.md, accepted 2026-12-12). An element
// contract (`[]!*T`, `[N]!*T`, `map[K]!*V`) binds a write into an element place of
// a container whose type carries it, and not only the construction of the
// container:
//
//   - W1: an assignment whose target is an element place, `s[i] = v`, `m[k] = v`,
//     also as the target of a tuple call, a comma-ok and a `range` assignment
//     (assignSlotType, S2 and S3);
//   - W2: each element passed to `append(s, v1, v2, ...)`;
//   - W3: `copy(dst, src)` and `append(dst, src...)` from a source with no element
//     contract, GN001, and `clear(s)` on a slice, GN002. `clear(m)` on a map removes
//     the entries and is accepted. Go's `clear` takes no array.
//
// An element place gets the checks a `!` variable of the element type gets (A2,
// D3a, D3b). An element read is not a source (element contracts E7), except into
// another element place (Q2): `s[i], s[j] = s[j], s[i]` is accepted, while
// `var x !*T = s[0]` stays GN001.
//
// The container of an element is found from the type expression written for it,
// without flow analysis (section 4): the declared type of a parameter, a result,
// a variable or a field; through a named type; and, for a local without a written
// type, the type expression of its initialiser (Q1). Containers declared in another
// package, and generics, are out of scope (Q5).

// elemDecl is what the declaration of one object says about its type: the type
// written for it, or the initialiser it takes its type from, or the `range`
// expression whose element it is. fn is set for a function or a method.
type elemDecl struct {
	typ    ast.Expr
	value  ast.Expr
	rangeX ast.Expr
	fn     *ast.FuncType
}

// maxElemDepth bounds the walk from a local to the type expression it was made
// from (`t := s`, `u := t[:1]`, ...). Declarations do not form cycles in valid Go;
// the bound only keeps a program that is not valid Go from looping.
const maxElemDepth = 32

// elemDeclarations indexes, by object, the declarations of the checked files (and
// of the other files of the package in package mode). It is built once.
func (c *Checker) elemDeclarations() map[types.Object]elemDecl {
	if c.elemDecls != nil {
		return c.elemDecls
	}
	decls := make(map[types.Object]elemDecl)
	c.elemDecls = decls
	if c.info == nil {
		return decls
	}
	files := []*ast.File{c.file}
	if c.pkg != nil {
		files = append(files, c.pkg.files...)
	}
	put := func(id *ast.Ident, d elemDecl) {
		if id == nil || id.Name == "_" {
			return
		}
		if obj := c.info.Defs[id]; obj != nil {
			decls[obj] = d
		}
	}
	for _, f := range files {
		if f == nil {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				put(x.Name, elemDecl{fn: x.Type})
			case *ast.Field:
				for _, name := range x.Names {
					put(name, elemDecl{typ: x.Type})
				}
			case *ast.ValueSpec:
				for i, name := range x.Names {
					switch {
					case x.Type != nil:
						put(name, elemDecl{typ: x.Type})
					case len(x.Values) == len(x.Names):
						put(name, elemDecl{value: x.Values[i]})
					}
				}
			case *ast.AssignStmt:
				if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
					for i, lhs := range x.Lhs {
						if id, ok := lhs.(*ast.Ident); ok {
							put(id, elemDecl{value: x.Rhs[i]})
						}
					}
				}
			case *ast.RangeStmt:
				if x.Tok == token.DEFINE {
					if id, ok := x.Value.(*ast.Ident); ok {
						put(id, elemDecl{rangeX: x.X})
					}
				}
			}
			return true
		})
	}
	return decls
}

// valueTypeExpr returns the type expression that the value of e was declared or
// made with (section 4), or nil when there is none in the checked files.
func (c *Checker) valueTypeExpr(e ast.Expr, depth int) ast.Expr {
	if c.info == nil || e == nil || depth > maxElemDepth {
		return nil
	}
	switch x := unparenExpr(e).(type) {
	case *ast.Ident:
		return c.objectTypeExpr(c.info.Uses[x], depth)
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[x]; ok {
			if s.Kind() != types.FieldVal {
				return nil
			}
			return c.objectTypeExpr(s.Obj(), depth)
		}
		return c.objectTypeExpr(c.info.Uses[x.Sel], depth) // pkg.V
	case *ast.IndexExpr:
		elt, _ := c.containerElemOf(c.valueTypeExpr(x.X, depth+1))
		return elt
	case *ast.SliceExpr:
		return c.valueTypeExpr(x.X, depth+1)
	case *ast.StarExpr:
		if p, ok := unparenExpr(c.valueTypeExpr(x.X, depth+1)).(*ast.StarExpr); ok {
			return p.X
		}
		return nil
	case *ast.CompositeLit:
		return x.Type
	case *ast.CallExpr:
		if tv, ok := c.info.Types[x.Fun]; ok && tv.IsType() {
			return x.Fun // a conversion T(v)
		}
		if id, ok := unparenExpr(x.Fun).(*ast.Ident); ok {
			if b, isBuiltin := c.info.Uses[id].(*types.Builtin); isBuiltin {
				switch b.Name() {
				case "append":
					if len(x.Args) > 0 {
						return c.valueTypeExpr(x.Args[0], depth+1)
					}
				case "make":
					if len(x.Args) > 0 {
						return x.Args[0]
					}
				}
				return nil
			}
		}
		fn, ok := c.calleeObject(x.Fun).(*types.Func)
		if !ok || fn == nil {
			return nil
		}
		ft := c.elemDeclarations()[fn].fn
		if ft == nil || ft.Results == nil || len(ft.Results.List) != 1 || len(ft.Results.List[0].Names) > 1 {
			return nil
		}
		return ft.Results.List[0].Type
	}
	return nil
}

// objectTypeExpr is valueTypeExpr for a variable or a field.
func (c *Checker) objectTypeExpr(obj types.Object, depth int) ast.Expr {
	if _, ok := obj.(*types.Var); !ok || obj == nil {
		return nil
	}
	d := c.elemDeclarations()[obj]
	switch {
	case d.typ != nil:
		return d.typ
	case d.value != nil:
		return c.valueTypeExpr(d.value, depth+1)
	case d.rangeX != nil:
		// the value of `range` over an array, a slice or a map
		elt, _ := c.containerElemOf(c.valueTypeExpr(d.rangeX, depth+1))
		return elt
	}
	return nil
}

// calleeObject returns the object a call's function expression names: a function,
// or a method through its selection.
func (c *Checker) calleeObject(fun ast.Expr) types.Object {
	switch f := unparenExpr(fun).(type) {
	case *ast.Ident:
		return c.info.Uses[f]
	case *ast.SelectorExpr:
		if s, ok := c.info.Selections[f]; ok {
			return s.Obj()
		}
		return c.info.Uses[f.Sel]
	}
	return nil
}

// containerElemOf resolves a type expression to the element (or map value) type
// expression of the array, slice or map it denotes: through parentheses, named
// types and aliases declared in the checked files, and at most one pointer to an
// array (`pa[i]` indexes `*pa`). It is nil for anything else.
func (c *Checker) containerElemOf(te ast.Expr) (ast.Expr, bool) {
	seen := make(map[*ast.TypeSpec]bool)
	derefs := 0
	for te != nil {
		switch t := unparenExpr(te).(type) {
		case *ast.ArrayType:
			return t.Elt, false
		case *ast.MapType:
			if derefs > 0 {
				return nil, false
			}
			return t.Value, true
		case *ast.StarExpr:
			if derefs > 0 {
				return nil, false
			}
			derefs++
			te = t.X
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

// elementPlace reports whether e is an element place (section 3.1): an index
// expression into a container whose element type is written `!E` with E a nilable
// kind. It returns the index expression, the element type expression and whether
// the container is a map.
func (c *Checker) elementPlace(e ast.Expr) (*ast.IndexExpr, ast.Expr, bool, bool) {
	ix, ok := unparenExpr(e).(*ast.IndexExpr)
	if !ok || c.info == nil {
		return nil, nil, false, false
	}
	if tv, ok := c.info.Types[ix.X]; !ok || !tv.IsValue() {
		return nil, nil, false, false // an instantiation f[T], not an index
	}
	elt, isMap := c.containerElem(ix.X)
	if elt == nil || !c.isNonNil(elt) || !c.elemTypeIsNilable(elt) {
		return nil, nil, false, false
	}
	return ix, elt, isMap, true
}

// containerElem returns the element type expression of the container that e
// denotes, and whether it is a map; nil when its contract is not known.
func (c *Checker) containerElem(e ast.Expr) (ast.Expr, bool) {
	return c.containerElemOf(c.valueTypeExpr(e, 0))
}

// hasElementContract reports whether e denotes a container whose element type is
// written `!E` with E a nilable kind.
func (c *Checker) hasElementContract(e ast.Expr) bool {
	elt, _ := c.containerElem(e)
	return elt != nil && c.isNonNil(elt) && c.elemTypeIsNilable(elt)
}

// elementPlaceName names an element place in a message: "element of s" or "map
// value of m".
func elementPlaceName(ix *ast.IndexExpr, isMap bool) string {
	if isMap {
		return "map value of " + types.ExprString(ix.X)
	}
	return "element of " + types.ExprString(ix.X)
}

// checkElementWrite checks one value written into one element place (W1).
func (c *Checker) checkElementWrite(lhs, rhs ast.Expr) {
	ix, elt, isMap, ok := c.elementPlace(lhs)
	if !ok || rhs == nil {
		return
	}
	place := elementPlaceName(ix, isMap)
	if isNilIdent(unparenExpr(rhs)) {
		c.addError(rhs.Pos(), "GN001", fmt.Sprintf("cannot assign nil to non-nil %s", place))
		return
	}
	if _, _, _, read := c.elementPlace(rhs); read {
		return // Q2: from an element place into an element place
	}
	slot := c.staticTypeOf(elt)
	if isInterfaceType(slot) {
		if c.cannotSatisfyBangInterface(rhs, slot) {
			c.addError(rhs.Pos(), "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil %s", place))
		}
		return
	}
	c.reportOrdinaryFlow(rhs, slot)
}

// checkElementBuiltins checks the built-ins that write elements: append (W2, and
// W3 for a spread), copy and clear (W3).
func (c *Checker) checkElementBuiltins(call *ast.CallExpr) {
	if c.info == nil || len(call.Args) == 0 {
		return
	}
	id, ok := unparenExpr(call.Fun).(*ast.Ident)
	if !ok {
		return
	}
	b, ok := c.info.Uses[id].(*types.Builtin)
	if !ok {
		return
	}
	dst := call.Args[0]
	switch b.Name() {
	case "append":
		elt, isMap := c.containerElem(dst)
		if isMap || elt == nil || !c.isNonNil(elt) || !c.elemTypeIsNilable(elt) {
			return
		}
		name := types.ExprString(dst)
		if call.Ellipsis.IsValid() {
			if len(call.Args) == 2 && !c.spreadSourceAccepted(call.Args[1]) {
				c.addError(call.Args[1].Pos(), "GN001", fmt.Sprintf(
					"cannot append the elements of %s, which have no element contract, to %s, whose elements are non-nil",
					types.ExprString(call.Args[1]), name))
			}
			return
		}
		slot := c.staticTypeOf(elt)
		for _, arg := range call.Args[1:] {
			switch {
			case isNilIdent(unparenExpr(arg)):
				c.addError(arg.Pos(), "GN001", fmt.Sprintf("cannot append nil to %s, whose elements are non-nil", name))
			case c.isElementRead(arg):
				// Q2: from an element place into an element place
			case isInterfaceType(slot):
				if c.cannotSatisfyBangInterface(arg, slot) {
					c.addError(arg.Pos(), "GN001", fmt.Sprintf("cannot append ordinary interface value to %s, whose elements are non-nil", name))
				}
			default:
				c.reportOrdinaryFlow(arg, slot)
			}
		}
	case "copy":
		if len(call.Args) != 2 || !c.hasElementContract(dst) {
			return
		}
		if _, isMap := c.containerElem(dst); isMap {
			return
		}
		if !c.spreadSourceAccepted(call.Args[1]) {
			c.addError(call.Args[1].Pos(), "GN001", fmt.Sprintf(
				"cannot copy the elements of %s, which have no element contract, into %s, whose elements are non-nil",
				types.ExprString(call.Args[1]), types.ExprString(dst)))
		}
	case "clear":
		if len(call.Args) != 1 || !c.hasElementContract(dst) {
			return
		}
		t := c.staticTypeOf(dst)
		if t == nil {
			return
		}
		if _, isSlice := t.Underlying().(*types.Slice); !isSlice {
			return // a map: clear removes the entries
		}
		c.addError(call.Pos(), "GN002", fmt.Sprintf(
			"clear sets the non-nil elements of %s to their zero value, nil", types.ExprString(dst)))
	}
}

// isElementRead reports whether e reads an element place (Q2).
func (c *Checker) isElementRead(e ast.Expr) bool {
	_, _, _, ok := c.elementPlace(e)
	return ok
}

// spreadSourceAccepted reports whether the elements of src may be copied or
// spread into a container with an element contract: src has the contract too, or
// it is a string (copy into []byte) or the nil literal.
func (c *Checker) spreadSourceAccepted(src ast.Expr) bool {
	if isNilIdent(unparenExpr(src)) {
		return true
	}
	if t := c.staticTypeOf(src); t != nil {
		if bt, ok := t.Underlying().(*types.Basic); ok && bt.Info()&types.IsString != 0 {
			return true
		}
	}
	return c.hasElementContract(src)
}
