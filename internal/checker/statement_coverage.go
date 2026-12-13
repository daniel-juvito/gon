package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Statement coverage, S2 and S3 (docs/rfc-statement-coverage.md, accepted
// 2026-12-12): a comma-ok assignment and a `range` assignment write a value into
// a place that exists, and that value is never a recognised source.

// checkCommaOkAssign checks `v, ok = e` where e is a map index, a receive or a
// type assertion in its comma-ok form: v receives an ordinary value of the first
// type of the pair (S2). ok is not a nilable place.
func (c *Checker) checkCommaOkAssign(assign *ast.AssignStmt) {
	if c.info == nil || len(assign.Lhs) != 2 || len(assign.Rhs) != 1 || assign.Tok != token.ASSIGN {
		return
	}
	if _, isCall := unparenExpr(assign.Rhs[0]).(*ast.CallExpr); isCall {
		return
	}
	tup, ok := c.info.TypeOf(assign.Rhs[0]).(*types.Tuple)
	if !ok || tup.Len() != 2 {
		return
	}
	c.reportUnrecognisedFlow(assign.Lhs[0], tup.At(0).Type(), assign.Rhs[0].Pos())
}

// checkRangeAssign checks `for k, v = range x`: k and v each receive an ordinary
// value (S3). A range value is never a recognised source (element contracts E7).
func (c *Checker) checkRangeAssign(s *ast.RangeStmt) {
	if c.info == nil {
		return
	}
	key, val := rangeTypes(c.info.TypeOf(s.X))
	if s.Key != nil && key != nil {
		c.reportUnrecognisedFlow(s.Key, key, s.Key.Pos())
	}
	if s.Value != nil && val != nil {
		c.reportUnrecognisedFlow(s.Value, val, s.Value.Pos())
	}
}

// reportUnrecognisedFlow reports a value of type src, which is not a recognised
// source, written into lhs: a `!` variable, a `!` field, a local bound by Part B
// or an element place (assignSlotType; the element place is W1 of
// docs/rfc-element-writes.md, in the positions of S2 and S3). Into a `!I` place the interface contract decides:
// an ordinary interface value is GN001 (D3b), a concrete value is accepted (D3a).
// Anything else is GN001 with the message of A2 and, for a bound local, its hint.
func (c *Checker) reportUnrecognisedFlow(lhs ast.Expr, src types.Type, pos token.Pos) {
	slot := c.assignSlotType(lhs)
	if slot == nil {
		return
	}
	if isInterfaceType(slot) {
		if _, ok := src.Underlying().(*types.Interface); !ok {
			return
		}
		switch x := unparenExpr(lhs).(type) {
		case *ast.Ident:
			c.addError(pos, "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil variable !%s", x.Name))
		case *ast.SelectorExpr:
			c.addError(pos, "GN001", fmt.Sprintf("cannot assign ordinary interface value to non-nil field %s", x.Sel.Name))
		case *ast.IndexExpr:
			if ix, _, isMap, ok := c.elementPlace(x); ok {
				c.addError(pos, "GN001", "cannot assign ordinary interface value to non-nil "+elementPlaceName(ix, isMap))
			}
		}
		return
	}
	if !c.flowDecision(src, false, slot) {
		return
	}
	c.addError(pos, "GN001", fmt.Sprintf(
		"cannot use value of type %s as !%s; use (!%s)(x) to make an explicit claim",
		c.typeString(src), c.typeString(slot), c.typeString(slot))+c.boundHint(lhs))
}

// rangeTypes returns the types of the key and the value of `range x`, nil where
// there is none.
func rangeTypes(t types.Type) (types.Type, types.Type) {
	if t == nil {
		return nil, nil
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		return types.Typ[types.Int], u.Elem()
	case *types.Array:
		return types.Typ[types.Int], u.Elem()
	case *types.Pointer:
		if a, ok := u.Elem().Underlying().(*types.Array); ok {
			return types.Typ[types.Int], a.Elem()
		}
	case *types.Map:
		return u.Key(), u.Elem()
	case *types.Chan:
		return u.Elem(), nil
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			return types.Typ[types.Int], types.Typ[types.Rune]
		}
		if u.Info()&types.IsInteger != 0 {
			return t, nil
		}
	case *types.Signature:
		if u.Params().Len() == 1 {
			if yield, ok := u.Params().At(0).Type().Underlying().(*types.Signature); ok {
				var k, v types.Type
				if yield.Params().Len() > 0 {
					k = yield.Params().At(0).Type()
				}
				if yield.Params().Len() > 1 {
					v = yield.Params().At(1).Type()
				}
				return k, v
			}
		}
	}
	return nil, nil
}
