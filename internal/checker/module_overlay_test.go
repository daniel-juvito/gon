package checker

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// TestModuleOverlaySelection pins which .gon files the module overlay covers
// (docs/rfc-ephemeral-go.md §3.2): the `./...` walk from the module root, no
// *_test.gon, nothing below a nested module, and each file at <stem>.go with its
// clean form.
func TestModuleOverlaySelection(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module ex\n\ngo 1.21\n")
	write("root.gon", "package ex\n")
	write("a/a.gon", "package a\n\nfunc New() !*int { v := 1; return &v }\n")
	write("a/a_test.gon", "package a\n")
	write("a/plain.go", "package a\n")
	write("a/b/b.gon", "package b\n")
	write("testdata/t.gon", "package t\n")
	write("vendor/v/v.gon", "package v\n")
	write("_skip/s.gon", "package s\n")
	write(".hidden/h.gon", "package h\n")
	write("nested/go.mod", "module ex/nested\n\ngo 1.21\n")
	write("nested/n.gon", "package n\n")
	write("nested/deeper/d.gon", "package d\n")

	overlay := ModuleOverlay(root)
	var got []string
	for p := range overlay {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.ToSlash(rel))
	}
	sort.Strings(got)
	want := []string{"a/a.go", "a/b/b.go", "root.go"}
	if len(got) != len(want) {
		t.Fatalf("overlay paths: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("overlay paths: got %v, want %v", got, want)
		}
	}
	clean := string(overlay[filepath.Join(root, "a", "a.go")])
	if want := "package a\n\nfunc New() *int { v := 1; return &v }\n"; clean != want {
		t.Fatalf("a/a.go overlay:\ngot  %q\nwant %q", clean, want)
	}
	for _, p := range []string{"a/a.go", "a/b/b.go", "root.go"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); !os.IsNotExist(err) {
			t.Fatalf("%s: the overlay must not write files (stat err %v)", p, err)
		}
	}
}

func TestModuleOverlayNoModule(t *testing.T) {
	if got := ModuleOverlay(""); len(got) != 0 {
		t.Fatalf("ModuleOverlay(\"\") = %v, want empty", got)
	}
}
