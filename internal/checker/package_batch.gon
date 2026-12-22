package checker

import (
	"fmt"
	"go/token"
	"path/filepath"
	"sort"
	"strings"

	"github.com/daniel-juvito/gon/internal/gna"
	"golang.org/x/tools/go/packages"
)

// PackageRequest is one package of a CheckPackages call: what CheckPackage takes,
// and whether to collect the probe of gon annotate (Probe).
type PackageRequest struct {
	Dir      string
	Files    []PackageFile
	Resolver gna.Resolver
	Probe    bool
}

// PackageOutcome is the result of one PackageRequest, as CheckPackage returns it.
type PackageOutcome struct {
	Result *PackageResult
	Err    error
}

// CheckPackages checks several packages of one module with a single load of the
// go command: the dependencies they share are type-checked once, where
// CheckPackage loads them again for every package. Each package is then checked
// exactly as CheckPackage checks it (finishPackage), with the same overlay: the
// module overlay (EG1) and the files of every request. Requests outside a module,
// or in different modules, and a load that fails as a whole, fall back to
// CheckPackage one package at a time. The outcomes are in the order of reqs.
func CheckPackages(reqs []PackageRequest) []PackageOutcome {
	out := make([]PackageOutcome, len(reqs))
	if len(reqs) == 0 {
		return out
	}
	one := func(i int) {
		r := reqs[i]
		res, err := checkPackage(r.Dir, r.Files, r.Resolver, r.Probe)
		out[i] = PackageOutcome{Result: res, Err: err}
	}
	type prepared struct {
		dirAbs string
		sorted []PackageFile
	}
	preps := make([]prepared, len(reqs))
	root := ""
	batch := true
	for i, r := range reqs {
		if len(r.Files) == 0 {
			batch = false
			break
		}
		dirAbs, err := filepath.Abs(r.Dir)
		if err != nil {
			batch = false
			break
		}
		dirAbs = filepath.Clean(dirAbs)
		rr := findModuleRoot(dirAbs)
		if rr == "" || (root != "" && rr != root) {
			batch = false
			break
		}
		root = rr
		sorted := append([]PackageFile(nil), r.Files...)
		sort.Slice(sorted, func(a, b int) bool { return sorted[a].Path < sorted[b].Path })
		preps[i] = prepared{dirAbs: dirAbs, sorted: sorted}
	}
	if !batch {
		for i := range reqs {
			one(i)
		}
		return out
	}

	overlay := ModuleOverlay(root)
	queries := make([]string, 0, len(reqs))
	for _, p := range preps {
		op := overlayPathIn(p.dirAbs)
		for _, f := range p.sorted {
			overlay[op(f)] = f.Clean
		}
		queries = append(queries, p.dirAbs)
	}
	fset := token.NewFileSet()
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo |
			packages.NeedSyntax | packages.NeedImports | packages.NeedDeps |
			packages.NeedFiles,
		Fset:    fset,
		Dir:     root,
		Overlay: overlay,
		Tests:   false,
	}
	pkgs, err := packages.Load(cfg, queries...)
	if err != nil {
		for i := range reqs {
			one(i)
		}
		return out
	}
	byDir := make(map[string]*packages.Package, len(pkgs))
	for _, p := range pkgs {
		if p.Dir != "" {
			byDir[filepath.Clean(p.Dir)] = p
		}
	}
	for i, r := range reqs {
		pkg := byDir[preps[i].dirAbs]
		if pkg == nil {
			out[i] = PackageOutcome{Err: fmt.Errorf("loading package %s: not in the load", r.Dir)}
			continue
		}
		setMembership(r.Resolver, pkgs)
		res, err := finishPackage(loadedPackage{
			dir: r.Dir, dirAbs: preps[i].dirAbs, inModule: true, sorted: preps[i].sorted,
			overlay: overlay, overlayPath: overlayPathIn(preps[i].dirAbs), fset: fset,
			resolver: r.Resolver, probe: r.Probe,
		}, pkg)
		out[i] = PackageOutcome{Result: res, Err: err}
	}
	return out
}

// overlayPathIn is the overlay path of a file of the package in dirAbs: a .gon is
// overlaid as its <stem>.go, a .go is its own overlay (gon scan).
func overlayPathIn(dirAbs string) func(PackageFile) string {
	return func(f PackageFile) string {
		base := filepath.Base(f.Path)
		if strings.HasSuffix(base, ".gon") {
			base = strings.TrimSuffix(base, ".gon") + ".go"
		}
		return filepath.Clean(filepath.Join(dirAbs, base))
	}
}
