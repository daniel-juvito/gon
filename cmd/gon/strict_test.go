package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Tests for --strict (decided 2026-12-13, docs/backlog.md; Diagnostic Protocol
// v1 §7): any warning diagnostic makes exit 1, for gon check, gon vet and gon
// scan. Only the exit code changes: the human lines and the --json document
// are the same as without the flag.

const (
	strictWarnGon  = "package main\n\nfunc f(x !*int) {\n\tif x == nil {\n\t}\n}\n"
	strictCleanGon = "package main\n\nfunc main() {\n\tn := 1\n\tvar x !*int = &n\n\t_ = x\n}\n"
	strictErrorGon = "package main\n\nfunc f(x !*int) {}\n\nfunc main() {\n\tf(nil)\n}\n"
)

func TestStrictCheckFileWarning(t *testing.T) {
	dir := t.TempDir()
	path := writeTempGon(t, dir, "warn.gon", strictWarnGon)

	exit, out, errOut := captureRun([]string{"check", path})
	if exit != 0 || !strings.Contains(errOut, "warning GW001") {
		t.Fatalf("without --strict: exit %d, stdout %q\nstderr %q", exit, out, errOut)
	}
	for _, args := range [][]string{
		{"check", "--strict", path},
		{"check", path, "--strict"}, // a flag may follow the operands
		{"vet", "--strict", path},
	} {
		sExit, sOut, sErr := captureRun(args)
		if sExit != 1 {
			t.Fatalf("%v: exit %d, want 1\nstderr %q", args, sExit, sErr)
		}
		if sOut != out || sErr != errOut {
			t.Fatalf("%v: output changed\nstdout %q (was %q)\nstderr %q (was %q)", args, sOut, out, sErr, errOut)
		}
	}
}

func TestStrictCheckJSONKeepsSeverity(t *testing.T) {
	dir := t.TempDir()
	path := writeTempGon(t, dir, "warn.gon", strictWarnGon)

	exit, out, _ := captureRun([]string{"check", "--json", path})
	if exit != 0 {
		t.Fatalf("without --strict: exit %d", exit)
	}
	sExit, sOut, sErr := captureRun([]string{"check", "--json", "--strict", path})
	if sExit != 1 {
		t.Fatalf("--strict: exit %d, want 1\nstderr %q", sExit, sErr)
	}
	if sOut != out {
		t.Fatalf("--strict changed the document:\n%s\nwas\n%s", sOut, out)
	}
	env := decodeProtocolEnvelope(t, sOut)
	assertEnvelopeBasics(t, env)
	if len(env.Diagnostics) != 1 || env.Diagnostics[0].Code != "GW001" || env.Diagnostics[0].Severity != "warning" {
		t.Fatalf("want one GW001 warning, got %+v", env.Diagnostics)
	}
}

func TestStrictCleanAndErrorUnchanged(t *testing.T) {
	dir := t.TempDir()
	clean := writeTempGon(t, dir, "clean.gon", strictCleanGon)
	bad := writeTempGon(t, dir, "bad.gon", strictErrorGon)

	if exit, out, errOut := captureRun([]string{"check", "--strict", clean}); exit != 0 || out != "ok\n" || errOut != "" {
		t.Fatalf("clean: exit %d, stdout %q\nstderr %q", exit, out, errOut)
	}
	if exit, _, errOut := captureRun([]string{"check", "--strict", bad}); exit != 1 || !strings.Contains(errOut, "error GN001") {
		t.Fatalf("error: exit %d\nstderr %q", exit, errOut)
	}
	if exit, _, errOut := captureRun([]string{"check", "--strict", "--bogus", clean}); exit != 2 || !strings.Contains(errOut, "unknown flag: --bogus") {
		t.Fatalf("unknown flag: exit %d\nstderr %q", exit, errOut)
	}
}

func TestStrictCheckPackage(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"w/a.gon": "package w\n\nfunc F(x !*int) bool {\n\treturn x != nil\n}\n",
		"c/b.gon": "package c\n\nfunc G() int { return 1 }\n",
	})
	chdir(t, root)

	if exit, _, errOut := captureRun([]string{"check", "./..."}); exit != 0 || !strings.Contains(errOut, "warning GW001") {
		t.Fatalf("without --strict: exit %d\nstderr %q", exit, errOut)
	}
	if exit, _, errOut := captureRun([]string{"check", "--strict", "./..."}); exit != 1 || !strings.Contains(errOut, "warning GW001") {
		t.Fatalf("./... --strict: exit %d\nstderr %q", exit, errOut)
	}
	if exit, out, errOut := captureRun([]string{"check", "--strict", "./c"}); exit != 0 || out != "ok\n" {
		t.Fatalf("./c --strict: exit %d, stdout %q\nstderr %q", exit, out, errOut)
	}
	exit, out, _ := captureRun([]string{"check", "--json", "--strict", "./w"})
	if exit != 1 {
		t.Fatalf("./w --json --strict: exit %d", exit)
	}
	env := decodeProtocolEnvelope(t, out)
	if len(env.Diagnostics) != 1 || env.Diagnostics[0].Severity != "warning" || filepath.Base(env.Diagnostics[0].File) != "a.gon" {
		t.Fatalf("want a.gon's GW001 warning, got %+v", env.Diagnostics)
	}
}

// The go command's "matched no packages" warning is a message, not a
// diagnostic: --strict does not count it.
func TestStrictIgnoresPatternWarning(t *testing.T) {
	root := pkgModule(t, map[string]string{"q/b.gon": "//go:build ignore\n\npackage q\n"})
	chdir(t, root)
	exit, _, errOut := captureRun([]string{"check", "--strict", "./..."})
	if exit != 0 || errOut != "gon: warning: \"./...\" matched no packages with .gon files in the build\n" {
		t.Fatalf("exit %d\nstderr %q", exit, errOut)
	}
}

// SC4 of docs/rfc-gon-scan.md: --strict applies to scan too.
func TestStrictScan(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": scanRebind, "c/c.go": "package c\n\n" + strings.TrimPrefix(scanClean, "package main\n\n")})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"scan", "./..."})
	if exit != 0 || !strings.Contains(errOut, "a.go:7:5: warning GW001") {
		t.Fatalf("without --strict: exit %d\nstderr %q", exit, errOut)
	}
	sExit, sOut, sErr := captureRun([]string{"scan", "--strict", "./..."})
	if sExit != 1 || sOut != out || sErr != errOut {
		t.Fatalf("--strict: exit %d, stdout %q (was %q)\nstderr %q (was %q)", sExit, sOut, out, sErr, errOut)
	}
	if exit, _, _ := captureRun([]string{"scan", "--json", "--strict", "a.go"}); exit != 1 {
		t.Fatalf("a.go --json --strict: exit %d, want 1", exit)
	}
	if exit, out, errOut := captureRun([]string{"scan", "--strict", "./c"}); exit != 0 || out != "ok\n" {
		t.Fatalf("./c --strict: exit %d, stdout %q\nstderr %q", exit, out, errOut)
	}
}
