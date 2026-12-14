// Element writes (docs/rfc-element-writes.md, accepted 2026-12-12): one test per
// row of sections 3.1, 4 and 5, with the exact messages. The conformance fixtures
// EW-* in testdata/conformance/element_writes.txtar pin the positions.
package checker

import (
	"strings"
	"testing"
)

const ewPre = `package main

type T struct{}
type I interface{ M() }
type C struct{}

func (C) M() {}

func ord() *T { return nil }
func nn() !*T { return &T{} }
func oi() I  { return nil }

`

func ewMessages(t *testing.T, body string) []string {
	t.Helper()
	var out []string
	for _, d := range checkTyped(t, ewPre+body) {
		out = append(out, d.Code+" "+d.Message)
	}
	return out
}

func ewWant(t *testing.T, body string, want ...string) {
	t.Helper()
	got := ewMessages(t, body)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const a2 = "GN001 cannot use value of type *T as !*T; use (!*T)(x) to make an explicit claim"

// §3.1, `!*T` element: nil, an ordinary value, a source.
func TestEW_SliceElement(t *testing.T) {
	ewWant(t, "func f(s []!*T, p *T) {\n\ts[0] = nil\n\ts[0] = p\n\ts[0] = ord()\n\ts[0] = nn()\n\ts[0] = &T{}\n\ts[0] = (!*T)(p)\n}\n",
		"GN001 cannot assign nil to non-nil element of s", a2, a2)
}

func TestEW_MapValue(t *testing.T) {
	ewWant(t, "func f(m map[string]!*T, p *T) {\n\tm[\"k\"] = nil\n\tm[\"k\"] = p\n\tm[\"k\"] = nn()\n}\n",
		"GN001 cannot assign nil to non-nil map value of m", a2)
}

// §3.1, `!I` element: D3a accepts a concrete value, D3b rejects an ordinary
// interface value.
func TestEW_InterfaceElement(t *testing.T) {
	ewWant(t, "func f(is []!I, m map[int]!I) {\n\tis[0] = C{}\n\tis[0] = oi()\n\tm[1] = oi()\n\tis[0] = nil\n}\n",
		"GN001 cannot assign ordinary interface value to non-nil element of is",
		"GN001 cannot assign ordinary interface value to non-nil map value of m",
		"GN001 cannot assign nil to non-nil element of is")
}

// §3.2: a local bound non-nil by its initialiser (Part B) is a source.
func TestEW_BoundLocalIsASource(t *testing.T) {
	ewWant(t, "func f(s []!*T) {\n\tr := &T{}\n\ts[0] = r\n}\n")
}

// W2: each argument of append on its own.
func TestEW_Append(t *testing.T) {
	ewWant(t, "func f(s []!*T, is []!I, p *T) {\n\ts = append(s, nil, p, nn())\n\tis = append(is, C{}, oi())\n\t_, _ = s, is\n}\n",
		"GN001 cannot append nil to s, whose elements are non-nil", a2,
		"GN001 cannot append ordinary interface value to is, whose elements are non-nil")
}

// W3: copy and spread from a source with no contract; a source with the contract,
// a string and nil are accepted, and so is copying out of a contracted slice.
func TestEW_CopyAndSpread(t *testing.T) {
	ewWant(t, "func f(s, u []!*T, t []*T, b []byte) {\n\tcopy(s, t)\n\ts = append(s, t...)\n\tcopy(s, u)\n\ts = append(s, u...)\n\tcopy(s, nil)\n\tcopy(t, s)\n\tcopy(b, \"x\")\n\t_ = s\n}\n",
		"GN001 cannot copy the elements of t, which have no element contract, into s, whose elements are non-nil",
		"GN001 cannot append the elements of t, which have no element contract, to s, whose elements are non-nil")
}

// W3: clear on a contracted slice is GN002; on a map it removes the entries.
func TestEW_Clear(t *testing.T) {
	ewWant(t, "func f(s []!*T, m map[int]!*T, t []*T) {\n\tclear(s)\n\tclear(m)\n\tclear(t)\n}\n",
		"GN002 clear sets the non-nil elements of s to their zero value, nil")
}

// Q2: an element read is accepted into an element place only; E7 holds
// everywhere else (EW-SWAP-02).
func TestEW_ElementReadOnlyIntoAnElement(t *testing.T) {
	ewWant(t, "func f(s, u []!*T, t []*T) !*T {\n\ts[0], s[1] = s[1], s[0]\n\ts[0] = u[1]\n\ts = append(s, u[0])\n\ts[0] = t[0]\n\tvar x !*T = s[0]\n\treturn x\n}\n",
		a2, a2)
}

// §4: the containers that carry the contract, and the ones that do not.
func TestEW_Containers(t *testing.T) {
	ewWant(t, `type List []!*T
type Box struct{ items []!*T }

var global []!*T

func mk() []!*T { return []!*T{nn()} }

func f(a [2]!*T, pa *[2]!*T, g [][]!*T, l List, b *Box, p *T) {
	pa[0] = p
	(*pa)[0] = p
	g[0][0] = p
	l[0] = p
	b.items[0] = p
	global[0] = p
	s := mk()
	s[0] = p
	t := s[1:]
	t[0] = p
	v := make([]!*T, 0, 1)
	v[0] = p
	w := List(nil)
	w[0] = p
	for _, row := range g {
		row[0] = p
	}
	a[0] = p
}
`, a2, a2, a2, a2, a2, a2, a2, a2, a2, a2, a2, a2)
}

func TestEW_NotElementPlaces(t *testing.T) {
	ewWant(t, `func gen[E any](s []E, e E) { s[0] = e }

func f(g [][]!*T, t []*T, p *T, ints []int) {
	g[0] = nil
	var u []*T = g[0]
	u[0] = nil
	t[0] = p
	ints[0] = 0
	g2 := g
	g2 = [][]!*T{}
	_ = g2
}
`, "GN001 cannot use g[0] ([]!*T) as []*T: a write through []*T could put nil into its non-nil elements; declare the place []!*T, or write []*T(g[0]) to drop the contract on purpose")
	// Since container aliases (CA1), the alias `var u []*T = g[0]` is reported
	// itself; the writes through u stay silent.
}

// A local's contract is fixed at its declaration (flow-insensitive).
// Since container aliases, `u = s` is CA1 itself.
func TestEW_ContractFixedAtDeclaration(t *testing.T) {
	ewWant(t, "func f(t []*T, p *T) {\n\ts := []!*T{nn()}\n\tu := t\n\tu = s\n\tu[0] = p\n\ts[0] = p\n}\n",
		"GN001 cannot use s ([]!*T) as []*T: a write through []*T could put nil into its non-nil elements; declare the place []!*T, or write []*T(s) to drop the contract on purpose", a2)
}

// The tuple form names the call, as for a `!` variable.
func TestEW_TupleTarget(t *testing.T) {
	ewWant(t, "func pair() (*T, error) { return nil, nil }\n\nfunc f(s []!*T) {\n\tvar err error\n\ts[0], err = pair()\n\t_ = err\n}\n", a2)
}
