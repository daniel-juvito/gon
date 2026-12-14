package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/daniel-juvito/gon/internal/preproc"
	"github.com/daniel-juvito/gon/transpiler"
)

// Fixtures of docs/rfc-ephemeral-go.md (accepted 2026-12-14): a module whose
// generated .go are not on disk, or are stale. Each fixture in
// testdata/ephemeral-go is one gon command run at the root of its tree.
//
// The want part, one fact a line:
//
//	exit N            the exit code
//	diag PATH:LINE C  a diagnostic; the set of diag lines must be exact
//	fresh PATH        PATH exists and is what gon transpiles its .gon to
//	same PATH         PATH is byte for byte the fixture's file (not rewritten)
//	absent PATH       PATH (nor PATH.exe) does not exist after the command
//	present PATH      PATH (or PATH.exe) exists after the command (a built binary)
//
// testdata/ephemeral-go/pending.txt lists the fixtures that wait for the
// implementation. A pending fixture must NOT hold on the current code, so a
// fixture cannot stay pending once it passes; the PR that implements a part
// removes its lines.

func egDir() string { return filepath.Join("..", "..", "testdata", "ephemeral-go") }

type egFixture struct {
	id    string
	cmd   []string
	want  []string
	files map[string][]byte
}

func loadEgFixtures(t *testing.T) []egFixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(egDir(), "*.txtar"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(paths)
	var out []egFixture
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		ar := txtar.Parse(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")))
		fx := egFixture{id: strings.TrimSuffix(filepath.Base(p), ".txtar"), files: map[string][]byte{}}
		for _, f := range ar.Files {
			switch f.Name {
			case "cmd":
				fx.cmd = strings.Fields(string(f.Data))
			case "want":
				for _, l := range strings.Split(string(f.Data), "\n") {
					if l = strings.TrimSpace(l); l != "" {
						fx.want = append(fx.want, l)
					}
				}
			default:
				fx.files[f.Name] = f.Data
			}
		}
		if len(fx.cmd) == 0 || len(fx.want) == 0 {
			t.Fatalf("%s: a fixture needs a cmd and a want part", fx.id)
		}
		out = append(out, fx)
	}
	return out
}

func egPending(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(egDir(), "pending.txt"))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			m[l] = true
		}
	}
	return m
}

// runEgFixture runs the fixture and returns every want line that does not hold
// (empty: the fixture holds). A setup error is fatal: it is never "pending".
func runEgFixture(t *testing.T, fx egFixture) []string {
	t.Helper()
	root := t.TempDir()
	for rel, data := range fx.files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	chdir(t, root)
	exit, _, errOut := captureRun(fx.cmd)

	var failed []string
	var wantDiags []string
	for _, w := range fx.want {
		kind, arg, _ := strings.Cut(w, " ")
		p := filepath.Join(root, filepath.FromSlash(arg))
		switch kind {
		case "exit":
			n, err := strconv.Atoi(arg)
			if err != nil {
				t.Fatalf("%s: bad want line %q", fx.id, w)
			}
			if exit != n {
				failed = append(failed, w+" (got exit "+strconv.Itoa(exit)+")")
			}
		case "diag":
			wantDiags = append(wantDiags, arg)
		case "absent":
			if exists(p) || exists(p+".exe") {
				failed = append(failed, w)
			}
		case "present":
			// go build names a binary app.exe on Windows
			if !exists(p) && !exists(p+".exe") {
				failed = append(failed, w)
			}
		case "same":
			got, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(got, fx.files[arg]) {
				failed = append(failed, w)
			}
		case "fresh":
			gonPath := strings.TrimSuffix(p, ".go") + ".gon"
			src, err := os.ReadFile(gonPath)
			if err != nil {
				t.Fatalf("%s: %s has no .gon in the fixture", fx.id, arg)
			}
			wantGo, err := transpiler.Transpile(preproc.Process(gonPath, src).Clean)
			if err != nil {
				t.Fatalf("%s: transpile %s: %v", fx.id, arg, err)
			}
			got, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(got, wantGo) {
				failed = append(failed, w)
			}
		default:
			t.Fatalf("%s: unknown want line %q", fx.id, w)
		}
	}
	sort.Strings(wantDiags)
	if got := diagLines(errOut); strings.Join(got, "\n") != strings.Join(wantDiags, "\n") {
		failed = append(failed, "diag set: got ["+strings.Join(got, ", ")+"]")
	}
	if len(failed) > 0 {
		failed = append(failed, "stderr:\n"+errOut)
	}
	return failed
}

func TestEphemeralGoFixtures(t *testing.T) {
	pending := egPending(t)
	fixtures := loadEgFixtures(t)
	known := map[string]bool{}
	for _, fx := range fixtures {
		known[fx.id] = true
	}
	for id := range pending {
		if !known[id] {
			t.Errorf("pending.txt names %s, which has no fixture", id)
		}
	}
	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.id, func(t *testing.T) {
			failed := runEgFixture(t, fx)
			switch {
			case pending[fx.id] && len(failed) == 0:
				t.Errorf("%s is pending but already holds; remove it from pending.txt", fx.id)
			case !pending[fx.id] && len(failed) > 0:
				t.Errorf("%s does not hold:\n%s", fx.id, strings.Join(failed, "\n"))
			}
		})
	}
}
