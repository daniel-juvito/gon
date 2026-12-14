package checker

import (
	"strings"
	"testing"
)

// Statement coverage (docs/rfc-statement-coverage.md, accepted 2026-12-12): the
// checker walks every statement, under Go's scope rules. The conformance fixtures
// (testdata/conformance/statements.txtar) hold the cases; these tests hold what a
// fixture's want lines cannot say: message text and sources.

const scPre = `package main

type T struct{}

func ord() *T { return nil }

`

// The variable of a type switch is ordinary in every clause: its value comes out
// of an interface, which is never a recognised source.
func TestStatementCoverage_TypeSwitchVariableIsNotASource(t *testing.T) {
	diags := checkTyped(t, scPre+"func f(i any) !*T {\n\tswitch v := i.(type) {\n\tcase *T:\n\t\treturn v\n\t}\n\treturn &T{}\n}\n")
	if got := countCode(diags, "GN001"); got != 1 {
		t.Fatalf("want 1 GN001 for return v: %v", diags)
	}
}

// A write in a clause is seen as in an if. An inferred local written nil there is
// not bound (R1 of docs/rfc-part-b-reassigned.md): no error. A written claim
// (!T)(e) stays bound (R2) and its GN001 keeps the hint.
func TestStatementCoverage_BoundLocalInAClauseKeepsTheHint(t *testing.T) {
	for name, body := range map[string]string{
		"switch case":   "func f(k int) {\n\tx := INIT\n\tswitch k {\n\tcase 1:\n\t\tx = nil\n\t}\n\t_ = x\n}\n",
		"select clause": "func f(ch chan int) {\n\tx := INIT\n\tselect {\n\tcase <-ch:\n\t\tx = nil\n\t}\n\t_ = x\n}\n",
		"labeled loop":  "func f() {\n\tx := INIT\nL:\n\tfor {\n\t\tx = nil\n\t\tbreak L\n\t}\n\t_ = x\n}\n",
	} {
		if diags := checkTyped(t, scPre+strings.Replace(body, "INIT", "&T{}", 1)); len(diags) != 0 {
			t.Errorf("%s: an inferred local written nil is not bound: %v", name, diags)
		}
		diags := checkTyped(t, scPre+strings.Replace(body, "INIT", "(!*T)(&T{})", 1))
		if got := countCode(diags, "GN001"); got != 1 {
			t.Errorf("%s: want 1 GN001 for the written claim: %v", name, diags)
			continue
		}
		if m := bnMessage(diags, "GN001"); !strings.Contains(m, "x was bound non-nil by its initialiser at 8:2") {
			t.Errorf("%s: the message lacks the hint: %q", name, m)
		}
	}
}

// The init of an if or a for declares in that statement only: after it, the outer
// variable of the same name keeps its contract.
func TestStatementCoverage_InitScopeEndsWithTheStatement(t *testing.T) {
	for name, stmt := range map[string]string{
		"if":     "if x := ord(); x != nil {\n\t}",
		"for":    "for x := ord(); x != nil; x = nil {\n\t}",
		"switch": "switch x := ord(); {\n\tcase x != nil:\n\t}",
	} {
		diags := checkTyped(t, scPre+"func f() {\n\tvar x !*T = &T{}\n\t"+stmt+"\n\tx = nil\n\t_ = x\n}\n")
		if len(diags) != 1 || diags[0].Code != "GN001" || !strings.Contains(diags[0].Message, "nil") {
			t.Errorf("%s: want one GN001 on x = nil after the statement, got %v", name, diags)
		}
	}
}

// S2 and S3: a comma-ok value and a range value written into a local. An inferred
// local is then not bound (R1 of docs/rfc-part-b-reassigned.md), and a later flow of it
// into a ! slot names that write (R3). A written claim (!T)(e) stays bound (R2): the
// write is the GN001 of A2 with the hint.
func TestStatementCoverage_CommaOkAndRangeIntoABoundLocalKeepTheHint(t *testing.T) {
	for name, c := range map[string]struct{ stmt, at string }{
		"map index":       {"x, ok = m[\"k\"]", "10:2"},
		"receive":         {"x, ok = <-ch", "10:2"},
		"type assertion":  {"x, ok = i.(*T)", "10:2"},
		"range value":     {"for _, x = range a {\n\t}", "10:9"},
		"range over chan": {"for x = range ch {\n\t}", "10:6"},
	} {
		src := func(init, tail string) string {
			return scPre + "func use(p !*T) {}\n\nfunc f(m map[string]*T, ch chan *T, i any, a []*T) {\n\tx := " + init +
				"\n\tvar ok bool\n\t" + c.stmt + "\n\t" + tail + "\n}\n"
		}
		// scPre and use take 8 lines: x is declared at 10:2 and the write is on line 12.
		at := "12:" + strings.SplitN(c.at, ":", 2)[1]
		diags := checkTyped(t, src("&T{}", "use(x)\n\t_ = ok"))
		if got := countCode(diags, "GN001"); got != 1 {
			t.Errorf("%s: want 1 GN001 on use(x): %v", name, diags)
		} else if m := bnMessage(diags, "GN001"); !strings.Contains(m, "x is nilable: it is not bound by its initialiser because of its use at "+at) {
			t.Errorf("%s: the message does not name the write at %s: %q", name, at, m)
		}
		diags = checkTyped(t, src("(!*T)(&T{})", "_, _ = x, ok"))
		if got := countCode(diags, "GN001"); got != 1 {
			t.Errorf("%s: want 1 GN001 for the written claim: %v", name, diags)
			continue
		}
		m := bnMessage(diags, "GN001")
		for _, want := range []string{"cannot use value of type *T as !*T", "x was bound non-nil by its initialiser at 10:2"} {
			if !strings.Contains(m, want) {
				t.Errorf("%s: the message lacks %q: %q", name, want, m)
			}
		}
	}
}

// An element place on the left of a comma-ok or as a range target receives an
// ordinary value: GN001 by W1 of docs/rfc-element-writes.md, in the positions of
// S2 and S3. Until the element-writes RFC this test pinned the silence.
func TestStatementCoverage_ElementTargetsAreW1(t *testing.T) {
	diags := checkTyped(t, scPre+"func f(xs []*T, a []!*T, m map[string]!*T, ch chan *T) {\n\tfor _, a[0] = range xs {\n\t}\n\tfor _, m[\"k\"] = range xs {\n\t}\n\tvar ok bool\n\ta[1], ok = <-ch\n\tm[\"k\"], ok = <-ch\n\t_ = ok\n}\n")
	if got := countCode(diags, "GN001"); got != 4 || len(diags) != 4 {
		t.Fatalf("want 4 GN001, one per element target: %v", diags)
	}
}
