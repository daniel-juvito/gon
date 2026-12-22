package checker

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/daniel-juvito/gon/internal/gna"
	"github.com/daniel-juvito/gon/internal/preproc"
)

func batchTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func batchFiles(t *testing.T, dir string) []PackageFile {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []PackageFile
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".gon") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		r := preproc.Process(p, src)
		out = append(out, PackageFile{Path: p, Clean: r.Clean, NonNilOffsets: r.NonNilOffsets})
	}
	return out
}

var batchModule = map[string]string{
	"go.mod":     "module bm\n\ngo 1.21\n",
	"lib/a.gon":  "package lib\n\ntype T struct{ P !*int }\n\nfunc Make() !*T { n := 1; return &T{P: &n} }\n\nfunc Take(p !*T) {}\n",
	"lib/b.gon":  "package lib\n\nfunc use() { Take(nil) }\n",
	"app/m.gon":  "package app\n\nimport \"bm/lib\"\n\nfunc Run() {\n\tlib.Take(nil)\n\tt := lib.Make()\n\tif t == nil {\n\t\treturn\n\t}\n\t_ = lib.T{}\n}\n",
	"tool/x.gon": "package main\n\nfunc main() { var p *int; _ = p }\n",
}

// CheckPackages loads the module once and checks every package exactly as
// CheckPackage does one at a time.
func TestCheckPackagesMatchesCheckPackage(t *testing.T) {
	root := batchTree(t, batchModule)
	dirs := []string{"lib", "app", "tool"}
	var reqs []PackageRequest
	var want []*PackageResult
	for _, d := range dirs {
		dir := filepath.Join(root, d)
		files := batchFiles(t, dir)
		res, err := CheckPackage(dir, files, gna.DefaultChain(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, res)
		reqs = append(reqs, PackageRequest{Dir: dir, Files: files, Resolver: gna.DefaultChain(root, dir)})
	}
	got := CheckPackages(reqs)
	for i := range dirs {
		if got[i].Err != nil {
			t.Fatalf("%s: %v", dirs[i], got[i].Err)
		}
		g, w := diagStrings(got[i].Result), diagStrings(want[i])
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s:\nbatch  %q\nsingle %q", dirs[i], g, w)
		}
		if len(w) == 0 && dirs[i] != "tool" {
			t.Errorf("%s: the fixture should have diagnostics", dirs[i])
		}
		if got[i].Result.Probe != nil {
			t.Errorf("%s: no probe was asked for", dirs[i])
		}
	}
}

func diagStrings(res *PackageResult) []string {
	var out []string
	for _, f := range res.Files {
		for _, d := range f.Diagnostics {
			out = append(out, filepath.Base(f.Path)+":"+d.String())
		}
	}
	out = append(out, res.TypeErrors...)
	return out
}

// The probe vouches for what a `!` would accept, with the checker's own
// predicates, and changes no diagnostic.
func TestAnnotateProbe(t *testing.T) {
	root := batchTree(t, map[string]string{
		"go.mod": "module bp\n\ngo 1.21\n",
		"p/a.gon": `package p

type S struct{ f *int }

func mk() *S { n := 1; return &S{f: &n} }

func orNil(b bool) *S {
	if b {
		return nil
	}
	return mk()
}

func take(s *S) int { return *s.f }

func Use() int {
	v := take(mk())
	if s := orNil(true); s == nil {
		return v
	}
	return v
}
`,
	})
	dir := filepath.Join(root, "p")
	files := batchFiles(t, dir)
	plain, err := CheckPackage(dir, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := CheckPackages([]PackageRequest{{Dir: dir, Files: files, Probe: true}})
	if out[0].Err != nil {
		t.Fatal(out[0].Err)
	}
	res := out[0].Result
	if !reflect.DeepEqual(diagStrings(res), diagStrings(plain)) {
		t.Fatalf("the probe changed the diagnostics: %q vs %q", diagStrings(res), diagStrings(plain))
	}
	p := res.Probe
	if p == nil {
		t.Fatal("no probe")
	}
	sites := map[string]*AnnotateSite{}
	for _, s := range p.Sites {
		sites[s.Kind+" "+s.Owner] = s
	}
	verdict := func(kind, owner string) (seen, failed int) {
		s := sites[kind+" "+owner]
		if s == nil {
			t.Fatalf("no site %s %s", kind, owner)
		}
		u := p.Uses[s.Keys[0]]
		if u == nil {
			return 0, 0
		}
		if u.Seen < p.Expected[s.Keys[0]] {
			t.Errorf("%s %s: seen %d of %d", kind, owner, u.Seen, p.Expected[s.Keys[0]])
		}
		return u.Seen, u.Failed
	}
	if seen, failed := verdict("result", "mk"); seen != 1 || failed != 0 {
		t.Errorf("mk: %d/%d", seen, failed)
	}
	// return nil fails, and so does return mk() while mk is not `!` (the fixpoint
	// of gon annotate proves mk first).
	if seen, failed := verdict("result", "orNil"); seen != 2 || failed != 2 {
		t.Errorf("orNil: %d/%d", seen, failed)
	}
	// take(mk()): mk() is not `!` yet, so the argument fails until mk is annotated.
	if seen, failed := verdict("param", "take"); seen != 1 || failed != 1 {
		t.Errorf("take: %d/%d", seen, failed)
	}
	if seen, failed := verdict("field", "S"); seen != 1 || failed != 0 {
		t.Errorf("S.f: %d/%d", seen, failed)
	}
	// s == nil on a local bound by orNil(): evidence on orNil's result.
	if checks := p.NilChecks[sites["result orNil"].Keys[0]]; len(checks) != 1 {
		t.Errorf("nil checks of orNil: %v", checks)
	}
}
