package checker

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/daniel-juvito/gon/internal/gna"
	"github.com/daniel-juvito/gon/internal/preproc"
	"golang.org/x/tools/go/packages"
)

// The module overlay (EG1, docs/rfc-ephemeral-go.md §3).
//
// Every load of Go packages inside a module overlays the clean form of every
// main-module .gon at the path <stem>.go in its own directory, so an import of
// the main module is type-checked from its current .gon whether its .go is
// missing, stale or in sync. The files being checked keep their own overlay
// entries, which are added after these and win.

// ModuleOverlay returns the overlay of the module whose root is root: for every
// non-test .gon that `./...` from root reaches, its clean Go form keyed by the
// cleaned absolute path of its <stem>.go. It skips the directories `./...`
// skips (testdata, vendor, names that start with `_` or `.`, and directories
// below a nested go.mod) and *_test.gon. Build constraints are not decided
// here: the go command reads them from the overlaid content. A file or
// directory that cannot be read is left out (its .go on disk, if any, is read
// as before). root "" (no module) gives an empty overlay. Nothing is written.
func ModuleOverlay(root string) map[string][]byte {
	overlay := make(map[string][]byte)
	if root == "" {
		return overlay
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return overlay
	}
	abs = filepath.Clean(abs)
	_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && path != abs {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path == abs {
				return nil
			}
			if name == "testdata" || name == "vendor" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			if st, serr := os.Stat(filepath.Join(path, "go.mod")); serr == nil && !st.IsDir() {
				return filepath.SkipDir // a nested module
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(name, ".gon") || strings.HasSuffix(name, "_test.gon") {
			return nil
		}
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		res := preproc.Process(path, src)
		goPath := filepath.Join(filepath.Dir(path), strings.TrimSuffix(name, ".gon")+".go")
		overlay[filepath.Clean(goPath)] = res.Clean
		return nil
	})
	return overlay
}

// setMembership gives resolver, when it takes one, the go command's file
// membership of every package in the load whose roots are pkgs (§6): a source
// resolver then reads contracts only from the .gon files whose <stem>.go the go
// command put in the package, so contracts and types come from the same files.
func setMembership(resolver gna.Resolver, pkgs []*packages.Package) {
	ms, ok := resolver.(gna.MembershipSetter)
	if !ok || len(pkgs) == 0 {
		return
	}
	members := make(map[string]map[string]bool)
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if len(p.GoFiles) == 0 {
			return
		}
		for _, f := range p.GoFiles {
			dir := filepath.Clean(filepath.Dir(f))
			if members[dir] == nil {
				members[dir] = make(map[string]bool)
			}
			members[dir][filepath.Base(f)] = true
		}
	})
	ms.SetMembership(func(dir string) (map[string]bool, bool) {
		m, found := members[filepath.Clean(dir)]
		return m, found
	})
}
