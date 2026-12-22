package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The protocol of the AI layer (docs/rfc-ai-annotate.md, AN3, Q1): gon never runs
// a model. `gon annotate --facts` writes what a model, an agent or a person reads
// (every position annotate considered, what AN2 proved or why not, and the
// evidence of the code), and `gon annotate --suggestions file.json` reads a list
// of positions to add. A suggestion goes through the same gate as AN2's own
// positions (AN4): one that AN2 proves is proven and written with --write, one the
// module allows but AN2 does not derive is a claim (listed, never written, Q3), one
// that adds an error is rejected and one that turns a nil check of the code into
// GW001 is contradicted (Q4). The evidence of a suggestion is shown to the author
// and never interpreted.

// annSuggestion is one entry of a suggestions file, and of the list of the ones
// that name no position annotate can take.
type annSuggestion struct {
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Position string `json:"position"`
	Evidence string `json:"evidence,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// readSuggestions reads a suggestions file: a JSON array of entries, or an
// object with the array under "suggestions".
func readSuggestions(path string) ([]annSuggestion, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []annSuggestion
	if err := json.Unmarshal(data, &list); err != nil {
		var doc struct {
			Suggestions []annSuggestion `json:"suggestions"`
		}
		if err2 := json.Unmarshal(data, &doc); err2 != nil {
			return nil, fmt.Errorf("%s: not a list of suggestions: %v", path, err)
		}
		list = doc.Suggestions
	}
	for i, s := range list {
		if s.File == "" || s.Position == "" {
			return nil, fmt.Errorf("%s: suggestion %d needs a file and a position", path, i+1)
		}
	}
	return list, nil
}

// position is the name of a site that a suggestion uses: "result 1 of F",
// "parameter p of T.M" (or "parameter 2 of T.M"), "field S.f".
func (s *annSite) position() string {
	switch s.Kind {
	case "result":
		return fmt.Sprintf("result %d of %s", s.Index+1, s.Owner)
	case "param":
		if len(s.Names) > 0 {
			return fmt.Sprintf("parameter %s of %s", s.Names[0], s.Owner)
		}
		return fmt.Sprintf("parameter %d of %s", s.Index+1, s.Owner)
	default:
		if len(s.Names) > 0 {
			return fmt.Sprintf("field %s.%s", s.Owner, s.Names[0])
		}
		return "field " + s.Owner
	}
}

// positionNames are every name a suggestion may use for the site: each name of a
// group, by name or by number.
func (s *annSite) positionNames() []string {
	var out []string
	count := len(s.Names)
	if count == 0 {
		count = 1
	}
	for k := 0; k < count; k++ {
		switch s.Kind {
		case "result":
			out = append(out, fmt.Sprintf("result %d of %s", s.Index+k+1, s.Owner))
			if k < len(s.Names) {
				out = append(out, fmt.Sprintf("result %s of %s", s.Names[k], s.Owner))
			}
		case "param":
			out = append(out, fmt.Sprintf("parameter %d of %s", s.Index+k+1, s.Owner))
			if k < len(s.Names) {
				out = append(out, fmt.Sprintf("parameter %s of %s", s.Names[k], s.Owner))
			}
		default:
			if k < len(s.Names) {
				out = append(out, fmt.Sprintf("field %s.%s", s.Owner, s.Names[k]))
			}
		}
	}
	return out
}

// normPosition is a position with its words and spaces normalised.
func normPosition(p string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(p)), " ")
}

// matchSuggestions marks the sites the suggestions name and returns the
// suggestions that name none (rejected: no file is touched for them). A file is
// matched by its path as written or relative to the current directory, its .go
// and its .gon being one file.
func (m *annModule) matchSuggestions(all []*annSite, sugg []annSuggestion) []annSuggestion {
	if len(sugg) == 0 {
		return nil
	}
	byFile := make(map[string]map[string]*annSite)
	for _, s := range all {
		if byFile[s.File] == nil {
			byFile[s.File] = make(map[string]*annSite)
		}
		for _, n := range s.positionNames() {
			byFile[s.File][n] = s
		}
	}
	var unmatched []annSuggestion
	for _, sg := range sugg {
		p := sg.File
		if !filepath.IsAbs(p) {
			p = filepath.Join(m.wd, filepath.FromSlash(p))
		}
		p = filepath.Clean(p)
		abs := strings.TrimSuffix(strings.TrimSuffix(p, ".gon"), ".go") + ".go"
		f := m.byAbs[abs]
		switch {
		case f == nil:
			sg.Reason = "no file of the module that annotate reads"
		case !f.scope:
			sg.Reason = "the file is not in the operands"
		default:
			s := byFile[abs][normPosition(sg.Position)]
			if s == nil {
				sg.Reason = "no such position that can take a `!` (a nilable result, parameter or field without one, not error, not generic)"
				break
			}
			s.suggested = true
			if s.evidence == "" {
				s.evidence = sg.Evidence
			} else if sg.Evidence != "" {
				s.evidence += "; " + sg.Evidence
			}
			continue
		}
		unmatched = append(unmatched, sg)
	}
	return unmatched
}

// reason2 is why AN2 does not derive a site: its claim, or the first operand the
// probe rejects.
func (s *annSite) reason2(t *annTables) string {
	if s.claim != "" {
		return s.claim
	}
	if ok, why := t.vouched(s); !ok {
		return why
	}
	return "it depends on a position that is not proven"
}

// posText is a position recorded by the probe ("abs:line:col", clean source) as
// the file and the line and column the author sees.
func (m *annModule) posText(pos string) string {
	i := strings.LastIndex(pos, ":")
	if i < 0 {
		return pos
	}
	j := strings.LastIndex(pos[:i], ":")
	if j < 0 {
		return pos
	}
	line, err1 := strconv.Atoi(pos[j+1 : i])
	col, err2 := strconv.Atoi(pos[i+1:])
	f := m.byAbs[pos[:j]]
	if f == nil || err1 != nil || err2 != nil {
		return pos
	}
	if f.gon {
		l0, c0 := mapCleanPosToGon(f.src, line, col)
		line, col = l0+1, c0+1
	}
	return fmt.Sprintf("%s:%d:%d", m.rel(f.path), line, col)
}

type annFactEvidence struct {
	// Operands is how many values flow into the position in the module (return
	// operands, call arguments, constructions and writes); Rejected how many of
	// them a `!` there would reject, and FirstRejected the first one.
	Operands      int      `json:"operands"`
	Rejected      int      `json:"rejected"`
	FirstRejected string   `json:"firstRejected,omitempty"`
	NilChecks     []string `json:"nilChecks,omitempty"`
	Derefs        int      `json:"derefs,omitempty"`
}

type annFact struct {
	File     string          `json:"file"`
	Line     int             `json:"line"`
	Column   int             `json:"column"`
	Position string          `json:"position"`
	Kind     string          `json:"kind"`
	Owner    string          `json:"owner"`
	Names    []string        `json:"names,omitempty"`
	Type     string          `json:"type"`
	Exported bool            `json:"exported"`
	Class    string          `json:"class"`
	Reason   string          `json:"reason,omitempty"`
	Evidence annFactEvidence `json:"evidence"`
}

type annFacts struct {
	Version int       `json:"version"`
	Module  string    `json:"module"`
	Checks  int       `json:"checks"`
	Facts   []annFact `json:"facts"`
}

// writeAnnotateFacts prints the facts document (AN3): every position annotate
// considered, its class after AN2 and the gate, and the evidence of the code as it
// is (t0, the probe of the unannotated module).
func writeAnnotateFacts(m *annModule, all []*annSite, t0 *annTables, rounds int) error {
	out := annFacts{Version: 1, Module: m.rel(m.root), Checks: rounds, Facts: []annFact{}}
	for _, s := range all {
		line, col := s.file.origPos(s.Offset)
		ev := annFactEvidence{}
		var checks []string
		for _, k := range s.Keys {
			if u := t0.uses[k]; u != nil {
				ev.Operands += u.Seen
				ev.Rejected += u.Failed
				if ev.FirstRejected == "" && u.Why != "" {
					ev.FirstRejected = m.whyText(u.Why)
				}
			}
			for _, c := range t0.nilChecks[k] {
				checks = append(checks, m.posText(c))
			}
			ev.Derefs += t0.derefs[k]
		}
		sort.Strings(checks)
		ev.NilChecks = checks
		out.Facts = append(out.Facts, annFact{
			File: m.rel(s.file.path), Line: line, Column: col, Position: s.position(),
			Kind: s.Kind, Owner: s.Owner, Names: s.Names, Type: "!" + s.Type, Exported: s.Exported,
			Class: s.class, Reason: m.whyText(s.reason), Evidence: ev,
		})
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// whyText rewrites the position a probe reason starts with ("abs:line:col: ...")
// as the author sees it.
func (m *annModule) whyText(why string) string {
	parts := strings.SplitN(why, ": ", 2)
	if len(parts) != 2 || !filepath.IsAbs(parts[0]) {
		return why
	}
	return m.posText(parts[0]) + ": " + parts[1]
}
