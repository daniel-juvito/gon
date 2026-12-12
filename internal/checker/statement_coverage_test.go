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
