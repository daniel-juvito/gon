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

// A local bound by Part B and written in a clause gets the GN001 with the hint, as
// it does in an if.
func TestStatementCoverage_BoundLocalInAClauseKeepsTheHint(t *testing.T) {
	for name, body := range map[string]string{
		"switch case":   "func f(k int) {\n\tx := &T{}\n\tswitch k {\n\tcase 1:\n\t\tx = nil\n\t}\n\t_ = x\n}\n",
		"select clause": "func f(ch chan int) {\n\tx := &T{}\n\tselect {\n\tcase <-ch:\n\t\tx = nil\n\t}\n\t_ = x\n}\n",
		"labeled loop":  "func f() {\n\tx := &T{}\nL:\n\tfor {\n\t\tx = nil\n\t\tbreak L\n\t}\n\t_ = x\n}\n",
	} {
		diags := checkTyped(t, scPre+body)
		if got := countCode(diags, "GN001"); got != 1 {
			t.Errorf("%s: want 1 GN001: %v", name, diags)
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

// S2 and S3: a comma-ok value and a range value written into a local bound by Part B
// get the GN001 of A2 with the hint, so gon convert can tell them apart.
func TestStatementCoverage_CommaOkAndRangeIntoABoundLocalKeepTheHint(t *testing.T) {
	for name, stmt := range map[string]string{
		"map index":       "x, ok = m[\"k\"]",
		"receive":         "x, ok = <-ch",
		"type assertion":  "x, ok = i.(*T)",
		"range value":     "for _, x = range a {\n\t}",
		"range over chan": "for x = range ch {\n\t}",
	} {
		diags := checkTyped(t, scPre+"func f(m map[string]*T, ch chan *T, i any, a []*T) {\n\tx := &T{}\n\tvar ok bool\n\t"+stmt+"\n\t_, _ = x, ok\n}\n")
		if got := countCode(diags, "GN001"); got != 1 {
			t.Errorf("%s: want 1 GN001: %v", name, diags)
			continue
		}
		m := bnMessage(diags, "GN001")
		for _, want := range []string{"cannot use value of type *T as !*T", "x was bound non-nil by its initialiser at 8:2"} {
			if !strings.Contains(m, want) {
				t.Errorf("%s: the message lacks %q: %q", name, want, m)
			}
		}
	}
}

// S2 and S3 are not rules for element writes: an element on the left of a comma-ok
// or as a range target stays where the register's section 2.2 has it. This test
// pins today's silence so that S2 and S3 do not change it by accident; replace it
// when the register's element-write row is decided.
func TestStatementCoverage_ElementTargetsAreNotS2OrS3(t *testing.T) {
	diags := checkTyped(t, scPre+"func f(xs []*T, a []!*T, m map[string]!*T, ch chan *T) {\n\tfor _, a[0] = range xs {\n\t}\n\tfor _, m[\"k\"] = range xs {\n\t}\n\tvar ok bool\n\ta[1], ok = <-ch\n\tm[\"k\"], ok = <-ch\n\t_ = ok\n}\n")
	if len(diags) != 0 {
		t.Fatalf("want no diagnostic from S2 or S3 on an element: %v", diags)
	}
}
