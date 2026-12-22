package gna

import (
	"path/filepath"
	"testing"
)

// Virtual sources (gon annotate, docs/rfc-ai-annotate.md §4.4): a .gon held in
// memory is read in place of the disk, and a directory of plain .go gains it.
func TestSourceVirtualFilesAreRead(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":      "module ex\n\ngo 1.27\n",
		"lib/lib.go":  "package lib\n\ntype T struct{}\n\nfunc Make() *T { return &T{} }\n",
		"lib/old.gon": "package lib\n\nfunc Old() *T { return nil }\n",
		"app/main.go": "package main\n",
	})
	plain := &SourceResolver{StartDir: filepath.Join(root, "app")}
	f, err := plain.Resolve("ex/lib")
	if err != nil || f == nil || f.Functions["Make"] != nil {
		t.Fatalf("without virtual files only old.gon is read: %+v %v", f, err)
	}
	virt := &SourceResolver{StartDir: filepath.Join(root, "app"), Virtual: map[string][]byte{
		filepath.Join(root, "lib", "lib.gon"): []byte("package lib\n\ntype T struct{}\n\nfunc Make() !*T { return &T{} }\n"),
		filepath.Join(root, "lib", "old.gon"): []byte("package lib\n\nfunc Old() !*T { return nil }\n"),
	}}
	f, err = virt.Resolve("ex/lib")
	if err != nil || f == nil {
		t.Fatalf("Resolve: %v", err)
	}
	for _, fn := range []string{"Make", "Old"} {
		sig := f.Functions[fn]
		if sig == nil || len(sig.Results) != 1 || !sig.Results[0] {
			t.Errorf("%s: want a `!` result from the virtual source, got %+v", fn, sig)
		}
	}
}
