// A field's `!` contract belongs to the struct that declares the field, not to
// its name (docs/rfc-field-contracts.md: "A !T field is an invariant of its
// declared storage location"). A field of another struct that only shares the
// name is an ordinary field: writing nil to it is not GN001, and comparing it
// with nil is not GW001.
//
// Before the fix, a selector was matched against every local struct by field
// name, so `type M struct{ RC !*C }` made `d.RC` on an unrelated
// `type D struct{ RC *C }` look non-nil.
package checker

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// lineCodes renders diagnostics as sorted "LINE CODE" entries.
func lineCodes(diags []*Diagnostic) string {
	var out []string
	for _, d := range diags {
		out = append(out, fmt.Sprintf("%d %s", d.Line, d.Code))
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func wantLineCodes(t *testing.T, diags []*Diagnostic, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := lineCodes(diags); got != strings.Join(want, ", ") {
		t.Fatalf("diagnostics = [%s], want [%s]\nall: %v", got, strings.Join(want, ", "), diags)
	}
}

func TestFieldOwner_SameNameOtherStruct(t *testing.T) {
	diags := checkTyped(t, `package p

type C struct{}

type M struct{ RC !*C }

type D struct{ RC *C }

func f(m *M, d *D) {
	_ = d.RC != nil
	d.RC = nil
	_ = m.RC != nil
	m.RC = nil
}
`)
	wantLineCodes(t, diags, "12 GW001", "13 GN001")
}

func TestFieldOwner_ValueReceiverAndLiteralOperand(t *testing.T) {
	diags := checkTyped(t, `package p

type C struct{}

type M struct{ RC !*C }

type D struct{ RC *C }

func f(d D) bool {
	d.RC = nil
	return D{}.RC == nil
}
`)
	wantLineCodes(t, diags)
}

func TestFieldOwner_PromotedThroughEmbedding(t *testing.T) {
	diags := checkTyped(t, `package p

type C struct{}

type M struct{ RC !*C }

type D struct{ RC *C }

type HasM struct{ M }

type HasD struct{ *D }

func f(a *HasM, b *HasD) {
	a.RC = nil
	b.RC = nil
	_ = b.RC == nil
}
`)
	wantLineCodes(t, diags, "14 GN001")
}

func TestFieldOwner_DefinedTypeKeepsContract(t *testing.T) {
	// type M2 M has M's fields, contracts included.
	diags := checkTyped(t, `package p

type C struct{}

type M struct{ RC !*C }

type M2 M

type D struct{ RC *C }

func f(m *M2, d *D) {
	m.RC = nil
	d.RC = nil
}
`)
	wantLineCodes(t, diags, "12 GN001")
}

func TestFieldOwner_Generic(t *testing.T) {
	diags := checkTyped(t, `package p

type G[T any] struct{ X !*T }

type H[T any] struct{ X *T }

func f(g *G[int], h *H[int]) {
	g.X = nil
	h.X = nil
	_ = h.X == nil
}
`)
	wantLineCodes(t, diags, "8 GN001")
}

func TestFieldOwner_AnonymousStruct(t *testing.T) {
	diags := checkTyped(t, `package p

type C struct{}

type M struct{ RC !*C }

func f() {
	var v struct{ RC *C }
	v.RC = nil
	_ = v.RC == nil
}
`)
	wantLineCodes(t, diags)
}

func TestFieldOwner_PackageQualifiedVar(t *testing.T) {
	// os.Stdout is a package variable, not a field of a local struct.
	diags := checkTyped(t, `package p

import "os"

type Out struct{ Stdout !*os.File }

func f() {
	os.Stdout = nil
	_ = os.Stdout == nil
}
`)
	wantLineCodes(t, diags)
}

func TestFieldOwner_SiblingFiles(t *testing.T) {
	dir := pkgDir(t, map[string]string{
		"m.gon": `package p

type C struct{}

type M struct{ RC !*C }
`,
		"d.gon": `package p

type D struct{ RC *C }

func f(m *M, d *D) {
	d.RC = nil
	m.RC = nil
}
`,
	})
	res := mustPkg(t, dir, "m.gon", "d.gon")
	wantCodes(t, res, "d.gon", "GN001")
	for _, f := range res.Files {
		for _, d := range f.Diagnostics {
			if d.Line != 7 {
				t.Fatalf("GN001 must be on m.RC (line 7), got %v", d)
			}
		}
	}
}
