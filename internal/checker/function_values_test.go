// Function values (docs/rfc-function-values.md, accepted 2026-12-13): cases next
// to the conformance fixtures FV-*, for the edges the fixtures leave out.
package checker

import (
	"strings"
	"testing"
)

const fvPre = `package main

type T struct{}

func nn() !*T { return &T{} }
func ord() *T { return nil }
func sink(p !*T) {}

`

func fvWant(t *testing.T, body string, want ...string) {
	t.Helper()
	diags := checkTyped(t, fvPre+body)
	if len(diags) != len(want) {
		t.Fatalf("got %d diagnostics, want %d: %v", len(diags), len(want), diags)
	}
	for i, w := range want {
		if got := diags[i].String(); !strings.Contains(got, w) {
			t.Errorf("diagnostic %d = %q, want it to contain %q", i, got, w)
		}
	}
}

func TestFuncValueSelfReferentialTypeEnds(t *testing.T) {
	fvWant(t, `
type F func(!*T) F
func step(p !*T) F { return nil }
func f() {
	var a F = step
	var b func(*T) F = step
	_, _ = a, b
}`, "GN001: cannot use step (func(!*T) F) as func(*T) F: parameter 1 is non-nil")
}

func TestFuncValueVariadicArgument(t *testing.T) {
	fvWant(t, `
func all(fs ...func() !*T) {}
func f() {
	all(nn, ord)
}`, "GN001: cannot use ord (func() *T) as func() !*T: result 1 may be nil")
}

func TestFuncValueSendAndMapElement(t *testing.T) {
	fvWant(t, `
func f(ch chan func() !*T, m map[string]func(!*T)) {
	ch <- ord
	ch <- nn
	m["a"] = sink
	m["b"] = func(p *T) {}
	_ = map[string]func() !*T{"x": ord}
}`,
		"GN001: cannot use ord (func() *T) as func() !*T",
		"GN001: cannot use ord (func() *T) as func() !*T")
}

func TestFuncValueRangeAndMethodExpression(t *testing.T) {
	fvWant(t, `
type Q struct{}
func (*Q) Push(p !*T) {}
func f(fs []func(!*T), q *Q) {
	for _, g := range fs {
		g(nil)
	}
	push := (*Q).Push
	push(q, nil)
	var h func(*Q, *T) = (*Q).Push
	_ = h
}`,
		"GN001: cannot pass nil as non-nil argument 1 to g",
		"GN001: cannot pass nil as non-nil argument 2 to push",
		"GN001: cannot use (*Q).Push (func(*Q, !*T)) as func(*Q, *T): parameter 2 is non-nil")
}

func TestFuncValueReturnInsideLiteral(t *testing.T) {
	fvWant(t, `
func f() func() func() !*T {
	return func() func() !*T {
		return ord
	}
}`, "GN001: cannot use ord (func() *T) as func() !*T")
}

func TestFuncValueOutOfScopeStaySilent(t *testing.T) {
	// A method value from an interface and a generic function value carry no
	// contract (§6); `nn() == nil` on a direct call is not changed (§7).
	fvWant(t, `
type I interface{ Put(p !*T) }
func id[X any](x X) X { return x }
func f(i I) {
	var a func(*T) = i.Put
	b := id(ord)
	_, _ = a, b
	if nn() == nil {
	}
}`)
}

func TestFuncValueOtherPackageWithoutAnnotation(t *testing.T) {
	// A function of another package with no .gna signature has no `!`: silent
	// into a plain place, and no GW002, since a value is not a call.
	diags := checkTyped(t, `package main

import "strings"

func f() {
	var g func(string) string = strings.TrimSpace
	_ = g
}`)
	if len(diags) != 0 {
		t.Fatalf("want no diagnostics, got %v", diags)
	}
}

func TestFuncValueResultOfCallThroughValueIsSource(t *testing.T) {
	fvWant(t, `
func use(p !*T) {}
func f(mk func() func() !*T) {
	use(mk()())
	g := mk()
	if g() != nil {
	}
}`, "GW001: g() is non-nil; comparison with nil is always true")
}

// Package mode: a named function type and a function declared in a sibling file
// carry their `!`, read against that file's own offsets.
func TestFuncValueAcrossFilesInPackageMode(t *testing.T) {
	dir := pkgDir(t, map[string]string{
		"a.gon": "package pk\n\ntype T struct{}\ntype Sink func(!*T)\n\nfunc sink(p !*T) {}\nfunc nn() !*T { return &T{} }\n",
		"b.gon": "package pk\n\nfunc use(s Sink) {\n\ts(nil)\n\tvar g func(*T) = sink\n\th := nn\n\tif h() == nil {\n\t}\n\t_ = g\n}\n",
	})
	res, err := checkPkg(t, dir, "a.gon", "b.gon")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(pkgCodes(res, "b.gon"), ",")
	if got != "GN001,GN001,GW001" {
		t.Fatalf("b.gon: %s (a.gon: %v)", got, pkgCodes(res, "a.gon"))
	}
	if a := pkgCodes(res, "a.gon"); len(a) != 0 {
		t.Fatalf("a.gon should be clean: %v", a)
	}
}
