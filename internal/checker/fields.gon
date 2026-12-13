package checker

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

func (c *Checker) fieldsFromStructAST(st *ast.StructType) map[string]bool {
	fields := make(map[string]bool)
	if st == nil || st.Fields == nil {
		return fields
	}
	for _, field := range st.Fields.List {
		isNN := c.isNonNil(field.Type)
		if len(field.Names) == 0 {
			continue
		}
		for _, name := range field.Names {
			fields[name.Name] = isNN
		}
	}
	return fields
}

func (c *Checker) reportMissingFromStructAST(pos token.Pos, st *ast.StructType, provided map[string]bool, pathPrefix string) {
	if st == nil || st.Fields == nil {
		return
	}
	for _, field := range st.Fields.List {
		isNN := c.isNonNil(field.Type)
		if len(field.Names) == 0 {
			switch ft := field.Type.(type) {
			case *ast.Ident:
				name := ft.Name
				p := pathPrefix
				if p != "" {
					p = p + "." + name
				} else {
					p = name
				}
				if provided == nil || !provided[name] {
					c.reportMissingNonNilFields(pos, ft, nil, p)
				}
			case *ast.StructType:
				c.reportMissingFromStructAST(pos, ft, nil, pathPrefix)
			case *ast.StarExpr:
			}
			continue
		}
		for _, name := range field.Names {
			p := name.Name
			if pathPrefix != "" {
				p = pathPrefix + "." + name.Name
			}
			if isNN && (provided == nil || !provided[name.Name]) {
				c.addError(pos, "GN002", fmt.Sprintf("missing required non-nil field %s", p))
			}
			if provided == nil || !provided[name.Name] {
				c.reportMissingNonNilFields(pos, field.Type, nil, p)
			}
		}
	}
}

func (c *Checker) reportMissingNonNilFields(pos token.Pos, typExpr ast.Expr, provided map[string]bool, pathPrefix string) {
	if typExpr == nil {
		return
	}
	switch t := genericOrigin(typExpr).(type) {
	case *ast.Ident:
		// A named array type of this package (`type Slots [4]!*T`).
		if named := c.arrayTypeOf(t); named != nil {
			c.reportMissingNonNilFields(pos, named, nil, pathPrefix)
			return
		}
		fields, ok := c.structFields[t.Name]
		if ok {
			for _, name := range c.orderedFieldNames(t.Name, fields) {
				nn := fields[name]
				p := name
				if pathPrefix != "" {
					p = pathPrefix + "." + name
				}
				if nn && (provided == nil || !provided[name]) {
					c.addError(pos, "GN002", fmt.Sprintf("missing required non-nil field %s", p))
				}
			}
		}
		st := c.lookupStructAST(t.Name)
		if st != nil {
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					if id, ok := field.Type.(*ast.Ident); ok {
						name := id.Name
						if provided != nil && provided[name] {
							continue
						}
						p := pathPrefix
						if p != "" {
							p = p + "." + name
						} else {
							p = name
						}
						c.reportMissingNonNilFields(pos, field.Type, nil, p)
					}
					continue
				}
				for _, name := range field.Names {
					if provided != nil && provided[name.Name] {
						continue
					}
					p := pathPrefix
					if p != "" {
						p = p + "." + name.Name
					} else {
						p = name.Name
					}
					if fields != nil && fields[name.Name] {
						continue
					}
					c.reportMissingNonNilFields(pos, field.Type, nil, p)
				}
			}
		}
	case *ast.StructType:
		c.reportMissingFromStructAST(pos, t, provided, pathPrefix)
	case *ast.ArrayType:
		if t.Len == nil {
			return
		}
		c.reportZeroValuedArray(pos, t, pathPrefix, nil)
		c.reportMissingNonNilFields(pos, t.Elt, nil, pathPrefix)
	case *ast.StarExpr, *ast.MapType, *ast.ChanType, *ast.InterfaceType, *ast.FuncType:
		return
	case *ast.SelectorExpr:
		c.reportExternalTypeFields(pos, t, provided)
	}
}

func (c *Checker) lookupStructAST(name string) *ast.StructType {
	if st := structASTIn(c.file, name); st != nil {
		return st
	}
	if c.pkg != nil { // a struct declared in a sibling file of the package
		for _, f := range c.pkg.files {
			if f == c.file {
				continue
			}
			if st := structASTIn(f, name); st != nil {
				return st
			}
		}
	}
	return nil
}

func structASTIn(file *ast.File, name string) *ast.StructType {
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name == nil || ts.Name.Name != name {
				continue
			}
			if st, ok := ts.Type.(*ast.StructType); ok {
				return st
			}
		}
	}
	return nil
}

func (c *Checker) reportExternalTypeFields(pos token.Pos, sel *ast.SelectorExpr, provided map[string]bool) {
	if c.resolver == nil || sel == nil || sel.X == nil || sel.Sel == nil {
		return
	}
	// Through go/types (so an alias finds the type it denotes, v1.14), by the
	// written name otherwise.
	typeAnn := c.selectorTypeAnnotation(sel)
	if typeAnn == nil {
		return
	}
	for _, name := range sortedKeys(typeAnn.Fields) {
		nn := typeAnn.Fields[name]
		if nn && (provided == nil || !provided[name]) {
			c.addError(pos, "GN002", fmt.Sprintf("missing required non-nil field %s.%s", sel.Sel.Name, name))
		}
	}
}

func (c *Checker) checkBinaryExprNil(expr *ast.BinaryExpr) {
	if expr.Op != token.EQL && expr.Op != token.NEQ {
		return
	}
	var x ast.Expr
	if isNilIdent(expr.X) {
		x = expr.Y
	} else if isNilIdent(expr.Y) {
		x = expr.X
	} else {
		return
	}
	if id, ok := x.(*ast.Ident); ok {
		nn, exists := c.lookup(id.Name)
		if !exists || !nn {
			return
		}
		if expr.Op == token.EQL {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always false", id.Name))
		} else {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always true", id.Name))
		}
		return
	}
	if c.funcValueCallIsNonNil(x) {
		// Function values F2 (docs/rfc-function-values.md): a call through a function value with a `!` result.
		name := types.ExprString(unparenExpr(x))
		if expr.Op == token.EQL {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always false", name))
		} else {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always true", name))
		}
		return
	}
	if sel, ok := x.(*ast.SelectorExpr); ok {
		if !c.selectorFieldIsNonNil(sel) {
			return
		}
		name := sel.Sel.Name
		if expr.Op == token.EQL {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always false", name))
		} else {
			c.addWarning(expr.Pos(), "GW001", fmt.Sprintf("%s is non-nil; comparison with nil is always true", name))
		}
	}
}

func (c *Checker) selectorFieldIsNonNil(sel *ast.SelectorExpr) bool {
	fieldName := sel.Sel.Name
	if nn, ok := c.localFieldContract(sel); ok {
		return nn
	}
	if c.info != nil {
		if tv, ok := c.info.Types[sel.X]; ok && tv.Type != nil {
			// E3: an external named type is resolved exactly against its
			// `.gna` `types:` entry (own + one-hop embedded). No fall-through
			// to the local name-only heuristic across the boundary.
			if named := namedOf(tv.Type); named != nil && named.Obj() != nil &&
				named.Obj().Pkg() != nil && !c.isLocalStructName(named.Obj().Name()) {
				return c.externalFieldNonNil(named, fieldName)
			}
			if c.namedTypeFieldNonNil(tv.Type, fieldName) {
				return true
			}
		}
	}
	for _, fields := range c.structFields {
		if fields[fieldName] {
			return true
		}
	}
	return false
}

// localFieldContract judges sel by the struct that declares the selected field
// (go/types), never by the field's name: a `!` field of one struct says nothing
// about a field of the same name in another. ok is false when type information
// cannot tell, or the field belongs to another package; the caller then keeps
// its older rules. A package-qualified name (os.Stdout) is not a field.
func (c *Checker) localFieldContract(sel *ast.SelectorExpr) (nonNil bool, ok bool) {
	if c.info == nil || sel == nil {
		return false, false
	}
	if id, isIdent := unparenExpr(sel.X).(*ast.Ident); isIdent {
		if _, isPkg := c.info.Uses[id].(*types.PkgName); isPkg {
			return false, true
		}
	}
	s, found := c.info.Selections[sel]
	if !found || s == nil || s.Kind() != types.FieldVal {
		return false, false
	}
	v, isVar := s.Obj().(*types.Var)
	if !isVar || v == nil {
		return false, false
	}
	v = v.Origin()
	if c.fieldContracts == nil {
		c.collectFieldContracts()
	}
	if nn, known := c.fieldContracts[v]; known {
		return nn, true
	}
	// A field of this package that no package-level struct declares (an
	// anonymous struct, a type declared inside a function) carries no contract.
	if c.fieldPkg != nil && v.Pkg() == c.fieldPkg {
		return false, true
	}
	return false, false
}

// collectFieldContracts fills fieldContracts from the package-level structs of
// structFields, through their go/types objects. A defined type (type B A) and
// an instance of a generic struct reach the same field objects (Origin), so
// they keep the contracts of the struct that declares the fields.
func (c *Checker) collectFieldContracts() {
	contracts := make(map[*types.Var]bool)
	c.fieldContracts = contracts
	if c.info == nil {
		return
	}
	for id, obj := range c.info.Defs {
		tn, isTN := obj.(*types.TypeName)
		if !isTN || tn == nil || tn.IsAlias() || tn.Pkg() == nil || tn.Parent() != tn.Pkg().Scope() {
			continue
		}
		fields, declared := c.structFields[id.Name]
		if !declared {
			continue
		}
		st, isStruct := tn.Type().Underlying().(*types.Struct)
		if !isStruct {
			continue
		}
		c.fieldPkg = tn.Pkg()
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			contracts[f] = fields[f.Name()]
		}
	}
}

func (c *Checker) namedTypeFieldNonNil(typ types.Type, fieldName string) bool {
	if typ == nil {
		return false
	}
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	switch t := typ.(type) {
	case *types.Named:
		if fields, ok := c.structFields[t.Obj().Name()]; ok {
			if fields[fieldName] {
				return true
			}
		}
		return c.namedTypeFieldNonNil(t.Underlying(), fieldName)
	case *types.Struct:
		for i := 0; i < t.NumFields(); i++ {
			f := t.Field(i)
			if f.Name() == fieldName {
				for _, fields := range c.structFields {
					if fields[fieldName] {
						return true
					}
				}
				return false
			}
			if f.Embedded() && c.namedTypeFieldNonNil(f.Type(), fieldName) {
				return true
			}
		}
	}
	return false
}

// orderedFieldNames returns the keys of fields in a deterministic order: the
// struct's declaration order when its AST is available, then any remaining
// names alphabetically. Diagnostics must not depend on Go's randomised map
// iteration order.
func (c *Checker) orderedFieldNames(typeName string, fields map[string]bool) []string {
	names := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	if st := c.lookupStructAST(typeName); st != nil && st.Fields != nil {
		for _, f := range st.Fields.List {
			for _, n := range f.Names {
				if _, ok := fields[n.Name]; ok && !seen[n.Name] {
					seen[n.Name] = true
					names = append(names, n.Name)
				}
			}
		}
	}
	var rest []string
	for n := range fields {
		if !seen[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	return append(names, rest...)
}
