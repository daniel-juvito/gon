package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniel-juvito/gon/internal/preproc"
)

// Tests for `gon annotate` (docs/rfc-ai-annotate.md, AN0, AN1, AN2, AN4).

const annBasic = `package pk

type conf struct {
	name *string
	tags []string
}

func newConf() *conf {
	n := "x"
	return &conf{name: &n, tags: []string{"a"}}
}

func wrap() *conf {
	return newConf()
}

func maybe(b bool) *conf {
	if b {
		return nil
	}
	return newConf()
}

func use(c *conf) int {
	return len(*c.name)
}

func guarded(c *conf) int {
	if c == nil {
		return 0
	}
	return 1
}

func Run() int {
	c := wrap()
	if c == nil {
		return -1
	}
	return use(c) + guarded(newConf()) + len(maybe(false).tags)
}
`

func annRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAnnotatePreviewProvesResultsToAFixedPoint(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": annBasic})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "./..."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	for _, want := range []string{
		"+++ a.gon",
		"+func newConf() !*conf {",
		"+func wrap() !*conf {", // proven only once newConf is: the fixpoint
		"+\tname !*string",
		"+\ttags ![]string",
		"+func use(c !*conf) int {", // every caller passes a value bound by wrap()
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "func maybe(b bool) !*conf") {
		t.Errorf("maybe returns nil and must not be annotated\n%s", out)
	}
	if !strings.Contains(errOut, "contradicted: parameter c of guarded !*conf: the code compares it with nil") {
		t.Errorf("guarded's own nil check must make its parameter contradicted\n%s", errOut)
	}
	if !strings.Contains(errOut, "make 1 nil check(s) in callers always true or always false") {
		t.Errorf("the nil check of Run on wrap() is made redundant and must be counted\n%s", errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "a.gon")); err == nil {
		t.Fatal("a preview must write nothing")
	}
}

func TestAnnotateWriteIsInsertionOnlyAndChecks(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": annBasic})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "--write", "."})
	if exit != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q\n%s", exit, out, errOut)
	}
	if got := annRead(t, "a.go"); got != annBasic {
		t.Fatalf("a.go must be left as it is (it is a.gon's output)")
	}
	gon := annRead(t, "a.gon")
	// AN0: deleting the inserted `!` gives the original bytes back.
	if clean := preproc.Process("a.gon", []byte(gon)).Clean; string(clean) != annBasic {
		t.Fatalf("a.gon is not a.go with `!` inserted:\n%s", gon)
	}
	if strings.Count(gon, "!") != strings.Count(annBasic, "!")+5 {
		t.Fatalf("want 5 `!` inserted:\n%s", gon)
	}
	exit, _, errOut = captureRun([]string{"scan", "./..."})
	if exit != 0 || strings.Contains(errOut, " error ") {
		t.Fatalf("the annotated module must check without errors: exit %d\n%s", exit, errOut)
	}
	// A second run finds nothing new to prove.
	exit, out, errOut = captureRun([]string{"annotate", "."})
	if exit != 0 || strings.Contains(out, "+++") {
		t.Fatalf("second run: exit %d\n%s\n%s", exit, out, errOut)
	}
}

func TestAnnotateClaimsAreListedNotWritten(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"a.go": `package pk

type Box struct{ items map[string]int }

func Make() *Box { return &Box{items: map[string]int{}} }

func Size(b *Box) int { return len(b.items) }

func use() int { return Size(Make()) }
`,
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	if !strings.Contains(out, "+func Make() !*Box {") {
		t.Errorf("Make's result is proven\n%s", out)
	}
	for _, want := range []string{
		"claim, not written: parameter b of Size !*Box: exported",
		"claim, not written: field Box.items !map[string]int: a field of an exported struct",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("report lacks %q\n%s", want, errOut)
		}
	}
	if strings.Contains(out, "Size(b !*Box)") || strings.Contains(out, "items !map") {
		t.Errorf("a claim must not be in the diff\n%s", out)
	}
}

func TestAnnotateInternalPackageParameterIsProvenAcrossPackages(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"internal/box/box.go": "package box\n\ntype Box struct{ n int }\n\nfunc Size(b *Box) int { return b.n }\n",
		"app/app.go":          "package app\n\nimport \"pk/internal/box\"\n\nfunc Count() int { return box.Size(&box.Box{}) }\n",
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "./..."})
	if exit != 0 || !strings.Contains(out, "+func Size(b !*Box) int { return b.n }") {
		t.Fatalf("an exported function of an internal package whose callers all pass &T{} is proven: exit %d\n%s\n%s", exit, out, errOut)
	}
}

func TestAnnotateRejectsAResultThatBreaksACallersLocal(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"a.go": `package pk

type T struct{ n int }

func newT() *T { return &T{} }

func other() *T { return nil }

func Use() int {
	t := newT()
	t = other()
	if t == nil {
		return 0
	}
	return t.n
}
`,
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	if strings.Contains(out, "newT() !*T") {
		t.Errorf("newT's `!` would make the caller's reassignment GN001 (RFC §6)\n%s", out)
	}
	if !strings.Contains(errOut, "rejected: result 1 of newT !*T: a.go:11:6: GN001") {
		t.Errorf("the report must name the caller line\n%s", errOut)
	}
}

func TestAnnotateFieldsNeedEveryConstruction(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"a.go": `package pk

type full struct{ p *int }

type zeroed struct{ p *int }

type listed struct{ p *int }

func a() int {
	n := 1
	f := full{p: &n}
	var z zeroed
	z.p = &n
	ls := []listed{{p: &n}}
	return *f.p + *z.p + *ls[0].p
}
`,
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	if !strings.Contains(out, "+type full struct{ p !*int }") {
		t.Errorf("full.p is set by every construction\n%s", out)
	}
	if strings.Contains(out, "zeroed struct{ p !*int }") {
		t.Errorf("var z zeroed leaves z.p nil\n%s", out)
	}
	if !strings.Contains(errOut, "claim, not written: field listed.p !*int: zero values of the struct") {
		t.Errorf("a struct held by value in a slice is a claim\n%s", errOut)
	}
}

func TestAnnotateTestFileMakesAParameterAClaim(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"a.go":      "package pk\n\ntype T struct{ n int }\n\nfunc size(t *T) int { return t.n }\n\nfunc Use() int { return size(&T{}) }\n",
		"a_test.go": "package pk\n\nimport \"testing\"\n\nfunc TestSize(t *testing.T) { _ = size(nil) }\n",
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "."})
	if exit != 0 || strings.Contains(out, "size(t !*T)") || !strings.Contains(errOut, "claim, not written: parameter t of size !*T: a test or a generated file names the function") {
		t.Fatalf("exit %d\n%s\n%s", exit, out, errOut)
	}
}

func TestAnnotateGonFileInPlaceKeepsItsBangs(t *testing.T) {
	src := "package pk\n\ntype T struct{}\n\nfunc mk() !*T { return &T{} }\n\nfunc wrap() *T { return mk() }\n\nfunc Use() *T { return wrap() }\n"
	root := pkgModule(t, map[string]string{"a.gon": src})
	chdir(t, root)

	exit, _, errOut := captureRun([]string{"annotate", "--write", "a.gon"})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	got := annRead(t, "a.gon")
	want := strings.Replace(strings.Replace(src, "func wrap() *T", "func wrap() !*T", 1), "func Use() *T", "func Use() !*T", 1)
	if got != want {
		t.Fatalf("a.gon:\n%s\nwant:\n%s", got, want)
	}
}

func TestAnnotateJSON(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": annBasic})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "--json", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	var doc struct {
		Version int `json:"version"`
		Sites   []struct {
			File   string `json:"file"`
			Line   int    `json:"line"`
			Kind   string `json:"kind"`
			Owner  string `json:"owner"`
			Class  string `json:"class"`
			Reason string `json:"reason"`
		} `json:"sites"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	classes := map[string]string{}
	for _, s := range doc.Sites {
		classes[s.Kind+" "+s.Owner] = s.Class
	}
	if doc.Version != 1 || classes["result newConf"] != "proven" || classes["result maybe"] != "unproven" || classes["param guarded"] != "contradicted" {
		t.Fatalf("classes %v\n%s", classes, out)
	}
}

func TestAnnotateUsage(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": annBasic})
	chdir(t, root)
	for _, args := range [][]string{
		{"annotate"},
		{"annotate", "--bogus", "."},
		{"annotate", "missing"},
		{"annotate", "a_test.go"},
	} {
		if exit, _, errOut := captureRun(args); exit != 2 {
			t.Errorf("%v: exit %d, want 2\n%s", args, exit, errOut)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chdir(t, outside)
	if exit, _, errOut := captureRun([]string{"annotate", "."}); exit != 2 || !strings.Contains(errOut, "not in a module") {
		t.Errorf("outside a module: exit %d\n%s", exit, errOut)
	}
}

func TestAnnotateRefusesAModuleWithTypeErrors(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": "package pk\n\nfunc f() *int { return undefined }\n"})
	chdir(t, root)
	if exit, _, errOut := captureRun([]string{"annotate", "."}); exit != 1 || !strings.Contains(errOut, "nothing was written") {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
}
