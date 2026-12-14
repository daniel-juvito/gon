// Container aliases (docs/rfc-container-aliases.md, accepted 2026-12-13): the
// exact messages of CA1 and CA2, every level of section 3.2, the moves of section
// 3.1 and the explicit conversions of CA3. The conformance fixtures CA-* in
// testdata/conformance/container_aliases.txtar pin the positions.
package checker

import "testing"

func caDrop(value, valueType, place string) string {
	return "GN001 cannot use " + value + " (" + valueType + ") as " + place +
		": a write through " + place + " could put nil into its non-nil elements; declare the place " +
		valueType + ", or write " + conversionTypeText(place) + "(" + value + ") to drop the contract on purpose"
}

func caRestore(valueType, place string) string {
	return "GN001 cannot use value of type " + valueType + " as " + place +
		"; use (" + place + ")(x) to make an explicit claim"
}

// CA1 and CA2, with their messages.
func TestCA_Messages(t *testing.T) {
	ewWant(t, "func f(a []!*T, b []*T) {\n\tvar c []*T = a\n\tvar d []!*T = b\n\t_, _ = c, d\n}\n",
		caDrop("a", "[]!*T", "[]*T"), caRestore("[]*T", "[]!*T"))
}

func TestCA_Map(t *testing.T) {
	ewWant(t, "func f(m map[string]!*T, n map[string]*T) {\n\tvar x map[string]*T = m\n\tvar y map[string]!*T = n\n\t_, _ = x, y\n}\n",
		caDrop("m", "map[string]!*T", "map[string]*T"), caRestore("map[string]*T", "map[string]!*T"))
}

// Section 3.2: every level is compared, not only the first.
func TestCA_Levels(t *testing.T) {
	ewWant(t, `func f(gg [][]!*T, pa *[2]!*T, ch chan []!*T, as [2][]!*T, aa [2]!*T) {
	var h [][]*T = gg
	var pb *[2]*T = pa
	var c chan []*T = ch
	var b [2][]*T = as
	var a [2]*T = aa
	_, _, _, _, _ = h, pb, c, b, a
}
`,
		caDrop("gg", "[][]!*T", "[][]*T"),
		caDrop("pa", "*[2]!*T", "*[2]*T"),
		caDrop("ch", "chan []!*T", "chan []*T"),
		caDrop("as", "[2][]!*T", "[2][]*T"))
}

// Q3: an array copied by value may drop its own level; restoring it is CA2.
func TestCA_ArrayByValue(t *testing.T) {
	ewWant(t, "func f(aa [2]!*T, bb [2]*T, pa *[2]!*T) {\n\tvar a [2]*T = aa\n\tvar b [2]!*T = bb\n\tvar c [2]*T = *pa\n\t_, _, _ = a, b, c\n}\n",
		caRestore("[2]*T", "[2]!*T"))
}

// Section 3.1: the moves. A move inside a switch case is found too (S1).
func TestCA_Moves(t *testing.T) {
	ewWant(t, `type S struct{ items []*T }

func g(x []*T) {}

func v(xs ...*T) {}

func r(a []!*T) []*T { return a }

func f(a []!*T, k int, ch chan []*T, set func([]*T)) {
	switch k {
	case 1:
		g(a)
	case 2:
		v(a...)
	}
	set(a)
	_ = S{items: a}
	ch <- a
	func(x []*T) {}(a)
}
`,
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"),
		caDrop("a", "[]!*T", "[]*T"))
}

// CA3: a conversion written at the site is not a move; nil and the same
// contract are silent.
func TestCA_Conversions(t *testing.T) {
	ewWant(t, "type L []*T\n\nfunc f(a []!*T, b []*T) {\n\tc := []*T(a)\n\td := L(a)\n\te := ([]!*T)(b)\n\tvar n []!*T = nil\n\tvar s []!*T = a\n\t_, _, _, _, _ = c, d, e, n, s\n}\n")
}

// A named type is resolved to the container it denotes.
func TestCA_NamedTypes(t *testing.T) {
	ewWant(t, "type L []*T\ntype List []!*T\n\nfunc f(a []!*T, b []*T) {\n\tvar l L = a\n\tvar m List = b\n\t_, _ = l, m\n}\n",
		caDrop("a", "[]!*T", "L"), caRestore("[]*T", "List"))
}

// Q4 and the limits: a value whose container type is not known from a written
// type (here a local of a tuple declaration), a generic place and an interface
// are not checked.
func TestCA_OutOfScope(t *testing.T) {
	ewWant(t, `func two() ([]*T, error) { return nil, nil }

func set[E any](s []E, e E) {}

func f(a []!*T) {
	b, _ := two()
	var c []!*T = b
	set(a, nil)
	var x any = a
	_, _ = c, x
}
`)
}
