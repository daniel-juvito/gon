package checker

import (
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"github.com/daniel-juvito/gon/internal/gna"
	"golang.org/x/tools/go/packages"
)

// NewWithAnnotations is like New but attaches a .gna annotation resolver.
// Type-check failure is non-fatal: local and package-function checks still
// run; method resolution is simply unavailable when types info is missing.
//
// resolver may be nil (no external annotations), a *gna.Registry, a
// *gna.Chain, or any other gna.Resolver.
func NewWithAnnotations(filename string, cleanSrc []byte, nonNilOffsets map[int]bool, resolver gna.Resolver) (*Checker, error) {
	c, err := New(filename, cleanSrc, nonNilOffsets)
	if err != nil {
		return nil, err
	}
	c.resolver = resolver
	c.imports = make(map[string]string)
	c.resolved = make(map[string]*gna.File)
	c.resolvedMiss = make(map[string]bool)
	c.importPkgs = make(map[string]*types.Package)
	c.importPos = make(map[string]token.Pos)
	c.typeCheck()
	// Imports from the (possibly replaced) AST.
	c.collectImports()
	return c, nil
}

func (c *Checker) collectImports() {
	c.imports = make(map[string]string)
	if c.importPos == nil {
		c.importPos = make(map[string]token.Pos)
	}
	for _, imp := range c.file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		c.importPos[path] = imp.Pos()
		name := ""
		if imp.Name != nil {
			name = imp.Name.Name
			if name == "_" || name == "." {
				continue
			}
		} else {
			if i := strings.LastIndex(path, "/"); i >= 0 {
				name = path[i+1:]
			} else {
				name = path
			}
		}
		c.imports[name] = path
	}
}

// typeCheck populates c.info. Prefers go/packages (module-aware) so external
// imports resolve; falls back to go/types.Check with importer.Default().
func (c *Checker) typeCheck() {
	if c.typeCheckPackages() {
		return
	}
	c.typeCheckFallback()
}

// typeCheckPackages uses go/packages with an Overlay so in-memory clean
// source is type-checked against the real module graph. On success it
// replaces c.file with the package AST so Selections keys match.
func (c *Checker) typeCheckPackages() bool {
	if len(c.cleanSrc) == 0 {
		return false
	}
	start := "."
	if c.filename != "" {
		if abs, err := filepath.Abs(c.filename); err == nil {
			start = filepath.Dir(abs)
		}
	}
	if wd, err := os.Getwd(); err == nil && start == "." {
		start = wd
	}
	root := findModuleRoot(start)
	// In a module, every main-module .gon is overlaid as its .go (EG1).
	overlay := ModuleOverlay(root)
	if root == "" {
		root = start
	}

	// Place overlay under a synthetic package dir inside the module so
	// go/packages treats it as a loadable package (root-level file=
	// patterns are unreliable across toolchains).
	overlayPath := filepath.Join(root, "__gon_overlay__", "check.go")

	cfg := &packages.Config{
		Mode: packages.NeedName |
			packages.NeedTypes |
			packages.NeedTypesInfo |
			packages.NeedSyntax |
			packages.NeedImports |
			packages.NeedDeps |
			packages.NeedFiles,
		Fset:    c.fset,
		Dir:     root,
		Overlay: overlay,
		Tests:   false,
	}
	overlay[filepath.Clean(overlayPath)] = c.cleanSrc
	pkgs, err := packages.Load(cfg, "file="+overlayPath)
	if err != nil || len(pkgs) == 0 {
		return false
	}
	setMembership(c.resolver, pkgs)
	pkg := pkgs[0]
	if pkg.TypesInfo == nil || len(pkg.Syntax) == 0 {
		return false
	}
	var file *ast.File
	for _, syn := range pkg.Syntax {
		pos := c.fset.Position(syn.Pos())
		if filepath.Clean(pos.Filename) == filepath.Clean(overlayPath) {
			file = syn
			break
		}
	}
	if file == nil {
		file = pkg.Syntax[0]
	}
	// file is non-nil: found in pkg.Syntax, or pkg.Syntax[0] (len(pkg.Syntax) > 0 above).
	c.file = (*ast.File)(file)
	c.info = pkg.TypesInfo
	c.collectImportPkgs(pkg.Types)
	return true
}

// collectImportPkgs records the direct imports of the checked package for M5a
// validation. Best-effort: an import go/types could not resolve is skipped.
func (c *Checker) collectImportPkgs(tpkg *types.Package) {
	if tpkg == nil {
		return
	}
	if c.importPkgs == nil {
		c.importPkgs = make(map[string]*types.Package)
	}
	for _, imp := range tpkg.Imports() {
		if imp != nil {
			c.importPkgs[imp.Path()] = imp
		}
	}
}

func (c *Checker) typeCheckFallback() {
	info := &types.Info{
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Types:      make(map[ast.Expr]types.TypeAndValue),
	}
	conf := types.Config{
		Importer: importer.Default(),
		Error:    func(err error) {},
	}
	if len(c.cleanSrc) > 0 {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, c.filename, c.cleanSrc, parser.AllErrors)
		if err == nil {
			// fset is fresh and f is the file ParseFile returned without an error.
			c.fset = (*token.FileSet)(fset)
			c.file = (*ast.File)(f)
		}
	}
	pkgPath := "main"
	if c.file.Name != nil {
		pkgPath = c.file.Name.Name
	}
	tpkg, err := conf.Check(pkgPath, c.fset, []*ast.File{c.file}, info)
	if err != nil {
		if len(info.Selections) == 0 {
			return
		}
	}
	c.info = info
	c.collectImportPkgs(tpkg)
}

func findModuleRoot(start string) string {
	dir := start
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return ""
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !st.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// resolvePackage asks the resolver for importPath, caching results.
// Returns (nil, nil) when unannotated. Returns error on malformed .gna.
func (c *Checker) resolvePackage(importPath string) (*gna.File, error) {
	if c.resolver == nil || importPath == "" {
		return nil, nil
	}
	if c.resolved == nil {
		c.resolved = make(map[string]*gna.File)
	}
	if c.resolvedMiss == nil {
		c.resolvedMiss = make(map[string]bool)
	}
	if f, ok := c.resolved[importPath]; ok {
		return f, nil
	}
	if c.resolvedMiss[importPath] {
		return nil, nil
	}
	f, err := c.resolver.Resolve(importPath)
	if err != nil {
		// v1.14 (C6b): a module-local package whose .gon sources cannot be
		// read applies no contract, with no fallback to a .gna. The error is
		// reported once per import by reportSourceContracts, not at each use.
		var se *gna.SourceError
		if errors.As(err, &se) {
			if c.sourceErrs == nil {
				c.sourceErrs = make(map[string]error)
			}
			c.sourceErrs[importPath] = se
			c.resolvedMiss[importPath] = true
			return nil, nil
		}
		return nil, err
	}
	if f == nil {
		c.resolvedMiss[importPath] = true
		return nil, nil
	}
	c.resolved[importPath] = f
	return f, nil
}

// resolveCallParams returns non-nil param flags and a display name for diagnostics.
// Order: method selection (go/types) → package-level function (.gna) → local function.
func (c *Checker) resolveCallParams(fun ast.Expr) ([]bool, string) {
	// Function values F1 (docs/rfc-function-values.md): a call through a function value takes the value's contract.
	if c.isFuncValueCall(fun) {
		return c.funcValueCallParams(fun)
	}
	// v1.8 / M3 (G5): `F[T](…)` resolves to F's declaration.
	switch f := genericOrigin(fun).(type) {
	case *ast.Ident:
		params, ok := c.funcParams[f.Name]
		if !ok {
			return nil, ""
		}
		return params, f.Name

	case *ast.SelectorExpr:
		if params, display, ok := c.resolveMethodParams(f); ok {
			return params, display
		}
		pkgIdent, ok := f.X.(*ast.Ident)
		if !ok || c.resolver == nil {
			return nil, ""
		}
		pkgPath, ok := c.imports[pkgIdent.Name]
		if !ok {
			return nil, ""
		}
		file, err := c.resolvePackage(pkgPath)
		if err != nil {
			c.addError(f.Pos(), "GN003", "malformed .gna for "+pkgPath+": "+err.Error())
			return nil, ""
		}
		if file == nil {
			return nil, ""
		}
		sig, ok := file.Functions[f.Sel.Name]
		if !ok {
			// A file derived from .gon sources lists the whole surface (v1.14,
			// C4): GW002 ("the .gna forgot this symbol") never applies to it.
			if !file.SourceDerived {
				c.addWarning(f.Pos(), "GW002", "no .gna annotation for "+pkgPath+"."+f.Sel.Name+"; treating as ordinary")
			}
			return nil, ""
		}
		if c.contractDropped(pkgPath, f.Sel.Name) {
			return nil, "" // M5a: arity mismatch — treat as ordinary
		}
		return sig.Params, pkgPath + "." + f.Sel.Name

	default:
		return nil, ""
	}
}

// resolveCallResults returns non-nil flags for each result position of the
// called function/method. Used by return-value contracts (v1.1): an annotated
// "!T" result position becomes a non-nil source at the immediate use site.
//
// Order matches resolveCallParams: method (go/types) → package function (.gna)
// → local function (funcReturns from !T in source).
//
// Returns nil when no result contracts are known (all ordinary).
func (c *Checker) resolveCallResults(fun ast.Expr) []bool {
	// Function values F2 (docs/rfc-function-values.md): a call through a function value takes the value's contract.
	if c.isFuncValueCall(fun) {
		return c.funcValueCallResults(fun)
	}
	switch f := genericOrigin(fun).(type) {
	case *ast.Ident:
		return c.funcReturns[f.Name]

	case *ast.SelectorExpr:
		if results, ok := c.resolveMethodResults(f); ok {
			return results
		}
		pkgIdent, ok := f.X.(*ast.Ident)
		if !ok || c.resolver == nil {
			return nil
		}
		pkgPath, ok := c.imports[pkgIdent.Name]
		if !ok {
			return nil
		}
		file, err := c.resolvePackage(pkgPath)
		if err != nil || file == nil {
			return nil
		}
		sig, ok := file.Functions[f.Sel.Name]
		if !ok || sig == nil {
			return nil
		}
		if c.contractDropped(pkgPath, f.Sel.Name) {
			return nil // M5a: arity mismatch — treat as ordinary
		}
		return sig.Results

	default:
		return nil
	}
}

// resolveMethodResults is the results counterpart of resolveMethodParams.
// ok=false means "not a method we can resolve".
func (c *Checker) resolveMethodResults(selExpr *ast.SelectorExpr) (results []bool, ok bool) {
	// v1.11 / M7: a `!` written on the method's own declaration (in the checked
	// files) wins over `.gna`.
	if m, found := c.sourceMethodFor(selExpr); found {
		return m.results, true
	}
	if c.info == nil || c.resolver == nil {
		return nil, false
	}
	sel, found := c.info.Selections[selExpr]
	if !found || (sel.Kind() != types.MethodVal && sel.Kind() != types.MethodExpr) {
		return nil, false
	}
	fn, isFunc := sel.Obj().(*types.Func)
	if !isFunc {
		return nil, false
	}
	sig, isSig := fn.Type().(*types.Signature)
	if !isSig || sig.Recv() == nil {
		return nil, false
	}

	recvType := sig.Recv().Type()
	if p, isPtr := recvType.(*types.Pointer); isPtr {
		recvType = p.Elem()
	}
	named, isNamed := recvType.(*types.Named)
	if !isNamed {
		return nil, false
	}

	typeName := named.Obj().Name()
	pkgPath := ""
	pkgName := ""
	if pkg := named.Obj().Pkg(); pkg != nil {
		pkgPath = pkg.Path()
		pkgName = pkg.Name()
	}
	if pkgPath == "" {
		pkgPath = c.file.Name.Name
		pkgName = pkgPath
	}

	file, err := c.resolvePackage(pkgPath)
	if err != nil {
		return nil, true
	}
	if file == nil && pkgName != "" && pkgName != pkgPath {
		file, err = c.resolvePackage(pkgName)
		if err != nil {
			return nil, true
		}
	}
	if file == nil {
		return nil, true
	}

	methodName := fn.Name()
	msig, found := file.Methods[typeName+"."+methodName]
	if !found || msig == nil {
		return nil, true
	}
	if c.contractDropped(pkgPath, typeName+"."+methodName) {
		return nil, true // M5a: arity mismatch — treat as ordinary
	}
	return msig.Results, true
}

// resolveMethodParams uses go/types selection info to map a call to
// TypeName.MethodName in the .gna registry. ok=false means "not a method
// we can resolve" (caller may try package-function path).
//
// go/types is used only for identity. Nilability still comes solely from .gna.
func (c *Checker) resolveMethodParams(selExpr *ast.SelectorExpr) (params []bool, display string, ok bool) {
	// v1.11 / M7: see resolveMethodResults.
	if m, found := c.sourceMethodFor(selExpr); found {
		return m.params, m.display, true
	}
	if c.info == nil || c.resolver == nil {
		return nil, "", false
	}
	sel, found := c.info.Selections[selExpr]
	if !found || (sel.Kind() != types.MethodVal && sel.Kind() != types.MethodExpr) {
		return nil, "", false
	}
	fn, isFunc := sel.Obj().(*types.Func)
	if !isFunc {
		return nil, "", false
	}
	sig, isSig := fn.Type().(*types.Signature)
	if !isSig || sig.Recv() == nil {
		return nil, "", false
	}

	recvType := sig.Recv().Type()
	if p, isPtr := recvType.(*types.Pointer); isPtr {
		recvType = p.Elem()
	}
	named, isNamed := recvType.(*types.Named)
	if !isNamed {
		return nil, "", false
	}

	typeName := named.Obj().Name()
	pkgPath := ""
	pkgName := ""
	if pkg := named.Obj().Pkg(); pkg != nil {
		pkgPath = pkg.Path()
		pkgName = pkg.Name()
	}
	if pkgPath == "" {
		pkgPath = c.file.Name.Name
		pkgName = pkgPath
	}

	// Resolve by import path first; fall back to package name so local tests
	// that annotate package: main still match when go/packages loads the
	// overlay as <module>/__gon_overlay__.
	file, err := c.resolvePackage(pkgPath)
	if err != nil {
		c.addError(selExpr.Pos(), "GN003", "malformed .gna for "+pkgPath+": "+err.Error())
		return nil, "", true
	}
	resolvedAs := pkgPath
	if file == nil && pkgName != "" && pkgName != pkgPath {
		file, err = c.resolvePackage(pkgName)
		if err != nil {
			c.addError(selExpr.Pos(), "GN003", "malformed .gna for "+pkgName+": "+err.Error())
			return nil, "", true
		}
		if file != nil {
			resolvedAs = pkgName
		}
	}
	if file == nil {
		return nil, "", true
	}

	methodName := fn.Name()
	msig, found := file.Methods[typeName+"."+methodName]
	if !found {
		if !file.SourceDerived { // v1.14, C4: see resolveCallParams
			c.addWarning(selExpr.Pos(), "GW002",
				fmt.Sprintf("no .gna annotation for %s.%s.%s; treating as ordinary", resolvedAs, typeName, methodName))
		}
		return nil, "", true
	}
	if c.contractDropped(resolvedAs, typeName+"."+methodName) {
		return nil, "", true // M5a: arity mismatch — treat as ordinary
	}
	display = resolvedAs + "." + typeName + "." + methodName
	return msig.Params, display, true
}

// reportSourceContracts reports, once per import declaration of this file
// (v1.14 / M10, C5 and C6b), what the source resolver found for a module-local
// import: GN003 at the import when its .gon sources cannot be read (and no
// contract applies), or GW005 at the import when a .gna for the same path was
// ignored because the .gon sources are authoritative. The unit is the pair
// (file being checked, import path): however many selectors or .gon files,
// at most one diagnostic per pair. Imports are visited in sorted order.
func (c *Checker) reportSourceContracts() {
	if c.resolver == nil {
		return
	}
	for _, path := range sortedKeys(c.importPos) {
		file, _ := c.resolvePackage(path)
		pos := c.importPos[path]
		if err := c.sourceErrs[path]; err != nil {
			c.addError(pos, "GN003", err.Error())
			continue
		}
		if file != nil && file.SourceDerived && file.ShadowedGNA {
			c.addWarning(pos, "GW005",
				fmt.Sprintf(".gna for %s is ignored: the package has .gon sources, which are authoritative", path))
		}
	}
}
