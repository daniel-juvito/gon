package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Tests for the protocol of the AI layer (docs/rfc-ai-annotate.md, AN3):
// --facts out, --suggestions in, the same gate for both.

func TestAnnotateFacts(t *testing.T) {
	root := pkgModule(t, map[string]string{"a.go": annBasic})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "--facts", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	var doc struct {
		Version int `json:"version"`
		Facts   []struct {
			File     string `json:"file"`
			Line     int    `json:"line"`
			Position string `json:"position"`
			Type     string `json:"type"`
			Class    string `json:"class"`
			Reason   string `json:"reason"`
			Evidence struct {
				Operands      int      `json:"operands"`
				Rejected      int      `json:"rejected"`
				FirstRejected string   `json:"firstRejected"`
				NilChecks     []string `json:"nilChecks"`
			} `json:"evidence"`
		} `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	byPos := map[string]int{}
	for i, f := range doc.Facts {
		byPos[f.Position] = i
	}
	maybe := doc.Facts[byPos["result 1 of maybe"]]
	if maybe.Class != "unproven" || maybe.Evidence.Operands != 2 || maybe.Evidence.Rejected != 2 || !strings.HasPrefix(maybe.Evidence.FirstRejected, "a.go:19:10: nil") {
		t.Errorf("maybe: %+v", maybe)
	}
	guarded := doc.Facts[byPos["parameter c of guarded"]]
	if guarded.Class != "contradicted" || len(guarded.Evidence.NilChecks) != 1 || guarded.Evidence.NilChecks[0] != "a.go:29:5" {
		t.Errorf("guarded: %+v", guarded)
	}
	wrap := doc.Facts[byPos["result 1 of wrap"]]
	if wrap.Class != "proven" || wrap.Type != "!*conf" || len(wrap.Evidence.NilChecks) != 1 {
		t.Errorf("wrap (its caller compares the local it binds with nil): %+v", wrap)
	}
	if _, err := os.Stat("a.gon"); err == nil {
		t.Fatal("--facts must write nothing")
	}
	if exit, _, _ := captureRun([]string{"annotate", "--facts", "--write", "."}); exit != 2 {
		t.Errorf("--facts with --write: exit %d, want 2", exit)
	}
}

func TestAnnotateSuggestionsAreGated(t *testing.T) {
	root := pkgModule(t, map[string]string{
		"a.go": annBasic + "\nfunc Exported(c *conf) int { return use(c) }\n",
		"s.json": `[
 {"file":"a.go","position":"result 1 of maybe","evidence":"returns the conf"},
 {"file":"a.go","position":"parameter c of guarded","evidence":"always newConf()"},
 {"file":"a.go","position":"parameter c of Exported","evidence":"callers never pass nil"},
 {"file":"a.go","position":"result 1 of wrap"},
 {"file":"a.go","position":"field conf.missing"},
 {"file":"nope.go","position":"result 1 of x"}
]`,
	})
	chdir(t, root)

	exit, out, errOut := captureRun([]string{"annotate", "--suggestions", "s.json", "."})
	if exit != 0 {
		t.Fatalf("exit %d\n%s", exit, errOut)
	}
	for _, want := range []string{
		`a.go: gon annotate: rejected suggestion "field conf.missing": no such position`,
		`nope.go: gon annotate: rejected suggestion "result 1 of x": no file of the module`,
		"rejected: result 1 of maybe !*conf: a.go:19:10: GN001: cannot return nil",
		"contradicted: parameter c of guarded !*conf: the code compares it with nil",
		"claim, not written: parameter c of Exported !*conf: exported (suggested: callers never pass nil)",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("report lacks %q\n%s", want, errOut)
		}
	}
	// What AN2 proves is proven whether suggested or not; claims and rejected
	// suggestions are not in the diff.
	if !strings.Contains(out, "+func wrap() !*conf {") || strings.Contains(out, "maybe(b bool) !*conf") || strings.Contains(out, "Exported(c !*conf)") {
		t.Errorf("diff:\n%s", out)
	}
	if exit, _, errOut := captureRun([]string{"annotate", "--suggestions", "missing.json", "."}); exit != 2 {
		t.Errorf("a missing suggestions file: exit %d\n%s", exit, errOut)
	}
	if err := os.WriteFile("bad.json", []byte(`[{"position":"result 1 of wrap"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if exit, _, errOut := captureRun([]string{"annotate", "--suggestions=bad.json", "."}); exit != 2 || !strings.Contains(errOut, "needs a file and a position") {
		t.Errorf("an entry with no file: exit %d\n%s", exit, errOut)
	}
}
