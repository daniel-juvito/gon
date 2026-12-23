package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/daniel-juvito/gon/internal/checker"
	"github.com/daniel-juvito/gon/internal/gna"
	"github.com/daniel-juvito/gon/internal/preproc"
)

// `gon annotate` (docs/rfc-ai-annotate.md, AN0, AN1, AN2 and AN4): it writes into
// the source the `!` that the checker's own rules prove, and nothing else.
//
// AN0. The only edit is a `!` inserted at the start of a type expression: deleting
// it gives the original bytes back, so the clean Go of every file is unchanged and
// the program that runs is the program that was there. Every file is checked for
// this before it is checked or written.
//
// AN2. A least fixpoint over the whole module: a result, a parameter or a field is
// proposed when the probe of the walk (internal/checker/annotate_probe.gon) says
// that every operand that flows into it would pass the checks of a `!` there, under
// the `!` already proposed. A parameter or a field that code gon does not check
// could reach (exported outside an internal or main package, used as a function
// value, named in a test or a generated file, a struct with tags or whose zero
// values a slice, a map or a channel can hold) is at most a claim.
//
// AN4. Every proposal is applied in memory and the whole module is checked again,
// every package, because a `!` written in one package is enforced in its
// importers. A new error is given back to the position it comes from (the probe
// records where each operand is) and that position is rejected; a new GW001 on a
// parameter's or a field's own nil check rejects it as contradicted (the code
// defends against nil there). Rejected positions are dropped and the module is
// checked again, until nothing changes. What is left is proven.
//
// Claims are then checked the same way on top of the proven set and listed, never
// written. With --write the proven `!` are written: a .gon in place, a plain .go
// as a new .gon of the same name next to it (the .go is left as it is: it is
// already that .gon's output).
//
// Exit codes: 0 done (a preview that shows changes is 0), 1 the module cannot be
// annotated safely (a Go type error, an edit that is not a `!` alone), 2 usage or
// input.

type annFile struct {
	path    string // the file as discovered
	abs     string // the overlay path: <abs dir>/<stem>.go
	gonPath string // the absolute path of the .gon it is or becomes
	gon     bool
	src     []byte
	clean   []byte
	offsets map[int]bool
	c2o     []int // clean offset to original offset (nil: identity)
	scope   bool  // in the operands: annotate may write into it
}

type annPkg struct {
	dir   string
	files []*annFile
}

type annModule struct {
	root   string
	wd     string
	pkgs   []*annPkg
	byAbs  map[string]*annFile
	byPath map[string]*annFile
	// unchecked are the identifiers of the module's test and generated files.
	unchecked map[string]bool
}

type annDiag struct {
	pos  string // abs:line:col (clean)
	key  string // pos and code
	d    *checker.Diagnostic
	file *annFile
}

type annRound struct {
	diags  []*annDiag
	probes []*checker.AnnotateProbe
}

// annSite is a site with the verdict of the gate.
type annSite struct {
	*checker.AnnotateSite
	file   *annFile
	claim  string // why it can only be a claim ("" for a provable site)
	class  string // "proven", "claim", "rejected", "contradicted", "unproven"
	reason string
	// redundant counts the nil checks in callers that a proven result makes
	// always true or always false (GW001 in a caller: dead code, reported).
	redundant int
	// fixes are the diagnostics of the baseline that disappear with it.
	fixes []string
	// suggested is set when an outside suggestion names the site (AN3), with
	// its evidence, which gon shows and never interprets.
	suggested bool
	evidence  string
}

type annOptions struct {
	write       bool
	json        bool
	facts       bool   // AN3: print the facts document a model reads
	suggestions string // AN3: a file of outside suggestions to gate
}

func runAnnotate(args []string) int {
	var opts annOptions
	var ops []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--write":
			opts.write = true
		case a == "--json":
			opts.json = true
		case a == "--facts":
			opts.facts = true
		case a == "--suggestions":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "gon: annotate: --suggestions needs a file")
				return 2
			}
			i++
			opts.suggestions = args[i]
		case strings.HasPrefix(a, "--suggestions="):
			opts.suggestions = strings.TrimPrefix(a, "--suggestions=")
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "gon: annotate: unknown flag %s\n", a)
			return 2
		default:
			ops = append(ops, a)
		}
	}
	if len(ops) == 0 {
		fmt.Fprintln(os.Stderr, "gon: annotate requires a directory, a pattern (dir/...) or a file (a preview is printed; --write applies it)")
		return 2
	}
	if opts.facts && (opts.write || opts.json) {
		fmt.Fprintln(os.Stderr, "gon: annotate: --facts prints the facts and writes nothing; it does not go with --write or --json")
		return 2
	}
	var suggestions []annSuggestion
	if opts.suggestions != "" {
		var err error
		suggestions, err = readSuggestions(opts.suggestions)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: annotate: %v\n", err)
			return 2
		}
	}
	m, code := loadAnnModule(ops)
	if m == nil {
		return code
	}
	return annotateModule(m, opts, suggestions)
}

// loadAnnModule reads the module the operands are in: every package of it (the
// re-check scope), with the files of the operands marked as the files annotate
// may write into.
func loadAnnModule(ops []string) (*annModule, int) {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "gon: %v\n", err)
		return nil, 2
	}
	scopeDirs := make(map[string]bool)
	scopeFiles := make(map[string]bool)
	root := ""
	setRoot := func(dir string) bool {
		abs, err := filepath.Abs(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: %v\n", err)
			return false
		}
		r := findGoModRoot(abs)
		if r == "" {
			fmt.Fprintf(os.Stderr, "gon: annotate: %s is not in a module (annotate checks the whole module again)\n", dir)
			return false
		}
		if root != "" && r != root {
			fmt.Fprintf(os.Stderr, "gon: annotate: the operands are in different modules (%s, %s)\n", root, r)
			return false
		}
		root = r
		return true
	}
	for _, op := range ops {
		if pr, ok := patternRoot(op); ok {
			dirs, err := scanDirsUnder(pr)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gon: %v\n", err)
				return nil, 2
			}
			if len(dirs) == 0 {
				fmt.Fprintf(os.Stderr, "gon: no Go files found under %s\n", op)
				return nil, 2
			}
			for _, d := range dirs {
				if !setRoot(d) {
					return nil, 2
				}
				abs, _ := filepath.Abs(d)
				scopeDirs[filepath.Clean(abs)] = true
			}
			continue
		}
		fi, err := os.Stat(op)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: %v\n", err)
			return nil, 2
		}
		if !setRoot(op) {
			return nil, 2
		}
		abs, _ := filepath.Abs(op)
		if fi.IsDir() {
			scopeDirs[filepath.Clean(abs)] = true
			continue
		}
		if !strings.HasSuffix(op, ".go") && !strings.HasSuffix(op, ".gon") {
			fmt.Fprintf(os.Stderr, "gon: annotate input must be a .go or .gon file, got %s\n", op)
			return nil, 2
		}
		scopeFiles[filepath.Clean(abs)] = true
	}

	m := &annModule{root: root, wd: wd, byAbs: make(map[string]*annFile), byPath: make(map[string]*annFile)}
	dirs, err := scanDirsUnder(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gon: %v\n", err)
		return nil, 2
	}
	found := make(map[string]bool)
	for _, d := range dirs {
		files, err := scanFilesIn(d)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: read %s: %v\n", d, err)
			return nil, 2
		}
		dirAbs := filepath.Clean(d)
		p := &annPkg{dir: d}
		for _, sf := range files {
			src, err := os.ReadFile(sf.path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gon: read %s: %v\n", sf.path, err)
				return nil, 2
			}
			base := filepath.Base(sf.path)
			stem := strings.TrimSuffix(strings.TrimSuffix(base, ".gon"), ".go")
			f := &annFile{
				path:    sf.path,
				abs:     filepath.Join(dirAbs, stem+".go"),
				gonPath: filepath.Join(dirAbs, stem+".gon"),
				gon:     sf.gon,
				src:     src,
				clean:   src,
			}
			if sf.gon {
				r := preproc.Process(sf.path, src)
				f.clean = r.Clean
				f.offsets = r.NonNilOffsets
				f.c2o = r.CleanToOrig
			}
			pathAbs := filepath.Clean(sf.path)
			f.scope = scopeDirs[dirAbs] || scopeFiles[pathAbs] || scopeFiles[f.gonPath] || scopeFiles[f.abs]
			if f.scope {
				found[pathAbs] = true
			}
			p.files = append(p.files, f)
			m.byAbs[f.abs] = f
			m.byPath[sf.path] = f
		}
		if len(p.files) > 0 {
			m.pkgs = append(m.pkgs, p)
		}
	}
	for f := range scopeFiles {
		af := m.byAbs[strings.TrimSuffix(strings.TrimSuffix(f, ".gon"), ".go")+".go"]
		if af == nil || !af.scope {
			fmt.Fprintf(os.Stderr, "gon: %s is not annotated by annotate (a test file, a generated file, or the output of a .gon)\n", f)
			return nil, 2
		}
	}
	m.unchecked = uncheckedNames(root)
	return m, 0
}

// uncheckedNames collects the identifiers of the files of the module gon does not
// check: tests and generated files. A parameter or a field whose name, or whose
// function or struct name, appears there may be reached by code with no checker,
// so it is at most a claim.
func uncheckedNames(root string) map[string]bool {
	names := make(map[string]bool)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root {
				name := d.Name()
				if name == "testdata" || name == "vendor" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				if fi, err := os.Stat(filepath.Join(path, "go.mod")); err == nil && !fi.IsDir() {
					return filepath.SkipDir
				}
			}
			return nil
		}
		n := d.Name()
		test := strings.HasSuffix(n, "_test.go") || strings.HasSuffix(n, "_test.gon")
		if !test && !(strings.HasSuffix(n, ".go") && isGeneratedGo(path)) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if strings.HasSuffix(n, ".gon") {
			src = preproc.Process(path, src).Clean
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if f == nil {
			return nil
		}
		ast.Inspect(f, func(nd ast.Node) bool {
			if id, ok := nd.(*ast.Ident); ok {
				names[id.Name] = true
			}
			return true
		})
		return nil
	})
	return names
}

// withBangs returns the source of f with a `!` inserted at every clean offset of
// offs (AN0: an insertion and nothing else).
func (f *annFile) withBangs(offs []int) []byte {
	orig := make([]int, 0, len(offs))
	for _, o := range offs {
		if f.c2o != nil && o < len(f.c2o) {
			orig = append(orig, f.c2o[o])
		} else {
			orig = append(orig, o)
		}
	}
	sort.Ints(orig)
	var b bytes.Buffer
	last := 0
	for _, o := range orig {
		if o < last || o > len(f.src) {
			continue
		}
		b.Write(f.src[last:o])
		b.WriteByte('!')
		last = o
	}
	b.Write(f.src[last:])
	return b.Bytes()
}

// origPos is the line and column of a clean offset in the file as written.
func (f *annFile) origPos(off int) (int, int) {
	o := off
	if f.c2o != nil && off < len(f.c2o) {
		o = f.c2o[off]
	}
	line, col := 1, 1
	for i := 0; i < o && i < len(f.src); i++ {
		if f.src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func (m *annModule) rel(p string) string {
	if r, err := filepath.Rel(m.wd, p); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(p)
}

// check checks the whole module with the `!` of active added, in memory, and
// returns its diagnostics and probes. The error is a reason the module cannot be
// annotated at all.
func (m *annModule) check(active map[string]*annSite) (*annRound, error) {
	byFile := make(map[string][]int)
	for _, s := range active {
		byFile[s.File] = append(byFile[s.File], s.Offset)
	}
	virtual := make(map[string][]byte)
	offsetsOf := make(map[string]map[int]bool)
	for abs, offs := range byFile {
		f := m.byAbs[abs]
		if f == nil {
			return nil, fmt.Errorf("no file for %s", abs)
		}
		text := f.withBangs(offs)
		r := preproc.Process(f.gonPath, text)
		if !bytes.Equal(r.Clean, f.clean) {
			return nil, fmt.Errorf("%s: the annotated source is not the original with `!` inserted (AN0)", m.rel(f.path))
		}
		for _, o := range offs {
			if !r.NonNilOffsets[o] {
				return nil, fmt.Errorf("%s: a `!` inserted at offset %d is not read as a type modifier (AN0)", m.rel(f.path), o)
			}
		}
		virtual[f.gonPath] = text
		offsetsOf[abs] = r.NonNilOffsets
	}
	reqs := make([]checker.PackageRequest, 0, len(m.pkgs))
	for _, p := range m.pkgs {
		var pfs []checker.PackageFile
		for _, f := range p.files {
			offs := f.offsets
			if o, ok := offsetsOf[f.abs]; ok {
				offs = o
			}
			pfs = append(pfs, checker.PackageFile{Path: f.path, Clean: f.clean, NonNilOffsets: offs})
		}
		dirAbs := filepath.Clean(p.dir)
		chain := gna.DefaultChain(m.wd, dirAbs)
		if src, ok := chain.Resolvers[0].(*gna.SourceResolver); ok {
			src.Virtual = virtual
		}
		reqs = append(reqs, checker.PackageRequest{Dir: p.dir, Files: pfs, Resolver: chain, Probe: true})
	}
	outs := checker.CheckPackages(reqs)
	round := &annRound{}
	var typeErrs []string
	for i, o := range outs {
		if o.Err != nil {
			if _, excluded := o.Err.(*checker.ExcludedError); excluded {
				continue
			}
			return nil, fmt.Errorf("%s: %v", m.rel(m.pkgs[i].dir), o.Err)
		}
		res := o.Result
		typeErrs = append(typeErrs, res.TypeErrors...)
		for _, inv := range res.InvalidFiles {
			typeErrs = append(typeErrs, fmt.Sprintf("%s: %s", inv.Path, inv.Reason))
		}
		if res.Probe != nil {
			round.probes = append(round.probes, res.Probe)
		}
		for _, fd := range res.Files {
			f := m.byPath[fd.Path]
			if f == nil {
				continue
			}
			for _, d := range fd.Diagnostics {
				pos := fmt.Sprintf("%s:%d:%d", f.abs, d.Line, d.Col)
				round.diags = append(round.diags, &annDiag{pos: pos, key: pos + " " + d.Code, d: d, file: f})
			}
		}
	}
	if len(typeErrs) > 0 {
		return nil, fmt.Errorf("Go type errors: %s", strings.Join(typeErrs, "; "))
	}
	return round, nil
}

// annTables are the probes of one round, merged.
type annTables struct {
	uses          map[string]*checker.ProbeCount
	expected      map[string]int
	escapes       map[string]bool
	exposed       map[string]bool
	blame         map[string][]string
	constructions map[string]string
	nilCheckAt    map[string]string
	nilChecks     map[string][]string
	derefs        map[string]int
}

func mergeProbes(probes []*checker.AnnotateProbe) *annTables {
	t := &annTables{
		uses:          make(map[string]*checker.ProbeCount),
		expected:      make(map[string]int),
		escapes:       make(map[string]bool),
		exposed:       make(map[string]bool),
		blame:         make(map[string][]string),
		constructions: make(map[string]string),
		nilCheckAt:    make(map[string]string),
		nilChecks:     make(map[string][]string),
		derefs:        make(map[string]int),
	}
	for _, p := range probes {
		for k, u := range p.Uses {
			pc := t.uses[k]
			if pc == nil {
				pc = &checker.ProbeCount{}
				t.uses[k] = pc
			}
			pc.Seen += u.Seen
			pc.Failed += u.Failed
			if pc.Why == "" {
				pc.Why = u.Why
			}
		}
		for k, n := range p.Expected {
			t.expected[k] += n
		}
		for k := range p.Escapes {
			t.escapes[k] = true
		}
		for k := range p.Exposed {
			t.exposed[k] = true
		}
		for k, v := range p.Blame {
			t.blame[k] = append(t.blame[k], v...)
		}
		for k, v := range p.Constructions {
			t.constructions[k] = v
		}
		for k, v := range p.NilCheckAt {
			t.nilCheckAt[k] = v
		}
		for k, v := range p.NilChecks {
			t.nilChecks[k] = append(t.nilChecks[k], v...)
		}
		for k, n := range p.Derefs {
			t.derefs[k] += n
		}
	}
	return t
}

// vouched reports whether every operand of every key of s passes the checks of a
// `!` there, and why not.
func (t *annTables) vouched(s *annSite) (bool, string) {
	for _, k := range s.Keys {
		u := t.uses[k]
		if u == nil || u.Seen == 0 {
			switch s.Kind {
			case "result":
				return false, "no return statement"
			case "param":
				return false, "no call in the module"
			default:
				return false, "no construction in the module"
			}
		}
		if u.Failed > 0 {
			return false, u.Why
		}
		if u.Seen < t.expected[k] {
			return false, "an operand the probe did not see"
		}
	}
	return true, ""
}

func (m *annModule) siteName(s *annSite) string {
	what := s.Owner
	switch s.Kind {
	case "result":
		what = fmt.Sprintf("result %d of %s", s.Index+1, s.Owner)
		if len(s.Names) > 0 {
			what = fmt.Sprintf("result %s of %s", strings.Join(s.Names, ", "), s.Owner)
		}
	case "param":
		what = fmt.Sprintf("parameter %d of %s", s.Index+1, s.Owner)
		if len(s.Names) > 0 {
			what = fmt.Sprintf("parameter %s of %s", strings.Join(s.Names, ", "), s.Owner)
		}
	case "field":
		what = fmt.Sprintf("field %s.%s", s.Owner, strings.Join(s.Names, ", "))
	}
	return what
}

func (m *annModule) sitePos(s *annSite) string {
	line, col := s.file.origPos(s.Offset)
	return fmt.Sprintf("%s:%d:%d", m.rel(s.file.path), line, col)
}

func (m *annModule) diagText(d *annDiag) string {
	line, col := d.d.Line, d.d.Col
	if d.file.gon {
		l0, c0 := mapCleanPosToGon(d.file.src, line, col)
		line, col = l0+1, c0+1
	}
	return fmt.Sprintf("%s:%d:%d: %s: %s", m.rel(d.file.path), line, col, d.d.Code, d.d.Message)
}

// gate is AN4 for a set: starting from active, check the module, give every new
// diagnostic back to the site it comes from, drop the rejected sites, and check
// again until no new error is left. propose, when set, adds the sites the probe
// vouches for after a round with nothing to reject (the fixpoint of AN2). It
// returns the last round.
func (m *annModule) gate(active map[string]*annSite, base map[string]int, all []*annSite, propose func(*annTables) []*annSite, latest []*annSite, rounds *int, log func(string)) (*annRound, *annTables, error) {
	// Only the sites of the set being gated can be rejected: in the second pass
	// (claims), the proven sites are the baseline.
	gated := make(map[*annSite]bool)
	for _, s := range all {
		gated[s] = propose != nil || s.class != "proven"
	}
	keyToSite := make(map[string][]*annSite)
	for _, s := range all {
		if !gated[s] {
			continue
		}
		for _, k := range s.Keys {
			keyToSite[k] = append(keyToSite[k], s)
		}
	}
	for {
		*rounds++
		if *rounds > 60 {
			return nil, nil, fmt.Errorf("no fixed point after 60 checks of the module")
		}
		round, err := m.check(active)
		if err != nil {
			return nil, nil, err
		}
		for _, s := range active {
			if gated[s] {
				s.redundant = 0
			}
		}
		t := mergeProbes(round.probes)
		left := make(map[string]int, len(base))
		for k, n := range base {
			left[k] = n
		}
		rejected := make(map[*annSite]string)
		var unattributed []*annDiag
		for _, d := range round.diags {
			if left[d.key] > 0 {
				left[d.key]--
				continue
			}
			if !d.d.IsError() {
				if d.d.Code == "GW001" {
					if k, ok := t.nilCheckAt[d.pos]; ok {
						for _, s := range keyToSite[k] {
							if active[s.SiteKey()] != s {
								continue
							}
							if s.Kind == "result" {
								s.redundant++
							} else if _, done := rejected[s]; !done {
								s.class = "contradicted"
								rejected[s] = "the code compares it with nil: " + m.diagText(d)
							}
						}
					}
				}
				continue
			}
			sites := m.attribute(d, t, keyToSite, active)
			if len(sites) == 0 {
				unattributed = append(unattributed, d)
				continue
			}
			for _, s := range sites {
				if _, done := rejected[s]; !done {
					rejected[s] = m.diagText(d)
				}
			}
		}
		if len(unattributed) > 0 {
			// A new error the probe cannot place: the sites of the last batch in its
			// package are dropped (all of the last batch when none is there).
			for _, d := range unattributed {
				dir := filepath.Dir(d.file.abs)
				hit := false
				for _, s := range latest {
					if filepath.Dir(s.File) == dir {
						if _, done := rejected[s]; !done {
							rejected[s] = "dropped with its batch for an error gon could not attribute: " + m.diagText(d)
						}
						hit = true
					}
				}
				if !hit {
					for _, s := range latest {
						if _, done := rejected[s]; !done {
							rejected[s] = "dropped with its batch for an error gon could not attribute: " + m.diagText(d)
						}
					}
				}
				if len(latest) == 0 {
					return nil, nil, fmt.Errorf("a new error that no annotation explains: %s", m.diagText(d))
				}
			}
		}
		if len(rejected) > 0 {
			for s, why := range rejected {
				delete(active, s.SiteKey())
				if s.class != "contradicted" {
					s.class = "rejected"
				}
				s.reason = why
				s.redundant = 0
			}
			log(fmt.Sprintf("check %d: %d rejected", *rounds, len(rejected)))
			latest = nil
			continue
		}
		if propose == nil {
			return round, t, nil
		}
		next := propose(t)
		if len(next) == 0 {
			return round, t, nil
		}
		for _, s := range next {
			active[s.SiteKey()] = s
		}
		latest = next
		log(fmt.Sprintf("check %d: %d proposed", *rounds, len(next)))
	}
}

// attribute gives a new error back to the active sites it comes from: the
// operand the probe saw at its position, or, for a construction that leaves a
// field nil (GN002), the field of that name.
func (m *annModule) attribute(d *annDiag, t *annTables, keyToSite map[string][]*annSite, active map[string]*annSite) []*annSite {
	var out []*annSite
	seen := make(map[*annSite]bool)
	for _, k := range t.blame[d.pos] {
		for _, s := range keyToSite[k] {
			if active[s.SiteKey()] == s && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	if len(out) > 0 || d.d.Code != "GN002" {
		return out
	}
	const marker = "non-nil field "
	i := strings.Index(d.d.Message, marker)
	if i < 0 {
		return nil
	}
	path := d.d.Message[i+len(marker):]
	if j := strings.LastIndex(path, "."); j >= 0 {
		path = path[j+1:]
	}
	tk := t.constructions[d.pos]
	var byName []*annSite
	for _, s := range active {
		if s.Kind != "field" {
			continue
		}
		for _, n := range s.Names {
			if n == path {
				if s.OwnerKey == tk {
					out = append(out, s)
				}
				byName = append(byName, s)
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	return byName
}

func annotateModule(m *annModule, opts annOptions, suggestions []annSuggestion) int {
	log := func(msg string) {
		if os.Getenv("GON_ANNOTATE_TRACE") != "" {
			fmt.Fprintln(os.Stderr, "gon annotate: "+msg)
		}
	}
	rounds := 0
	base, err := m.check(nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gon: annotate: %v; nothing was written\n", err)
		return 1
	}
	baseKeys := make(map[string]int)
	for _, d := range base.diags {
		baseKeys[d.key]++
	}
	t0 := mergeProbes(base.probes)
	var all []*annSite
	for _, p := range base.probes {
		for _, s := range p.Sites {
			f := m.byAbs[s.File]
			if f == nil || !f.scope {
				continue
			}
			as := &annSite{AnnotateSite: s, file: f, claim: s.Claim, class: "unproven"}
			if as.claim == "" {
				as.claim = m.driverClaim(as, t0)
			}
			all = append(all, as)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].File != all[j].File {
			return all[i].File < all[j].File
		}
		return all[i].Offset < all[j].Offset
	})

	unmatched := m.matchSuggestions(all, suggestions)

	// AN2 + AN4: the provable sites, to a fixed point.
	active := make(map[string]*annSite)
	propose := func(t *annTables) []*annSite {
		var next []*annSite
		for _, s := range all {
			if s.claim != "" || s.class == "rejected" || s.class == "contradicted" || active[s.SiteKey()] == s {
				continue
			}
			if ok, why := t.vouched(s); ok {
				next = append(next, s)
			} else {
				s.reason = why
			}
		}
		return next
	}
	last, lastT, err := m.gate(active, baseKeys, all, propose, nil, &rounds, log)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gon: annotate: %v; nothing was written\n", err)
		return 1
	}
	proven := make(map[string]*annSite, len(active))
	for k, s := range active {
		s.class = "proven"
		s.reason = ""
		proven[k] = s
	}
	m.fixes(base, last, lastT, proven)

	// Claims: what AN2's rules cannot prove but every operand in the module allows,
	// checked on top of the proven set, never written.
	var claims []*annSite
	for _, s := range all {
		if s.class != "unproven" || (s.claim == "" && !s.suggested) {
			continue
		}
		// A suggestion is gated whatever the probe says: the check decides (AN4).
		if ok, _ := lastT.vouched(s); ok || s.suggested {
			claims = append(claims, s)
		} else {
			s.reason = s.claim
		}
	}
	if len(claims) > 0 {
		provenKeys := make(map[string]int)
		for _, d := range last.diags {
			provenKeys[d.key]++
		}
		withClaims := make(map[string]*annSite, len(proven)+len(claims))
		for k, s := range proven {
			withClaims[k] = s
		}
		for _, s := range claims {
			withClaims[s.SiteKey()] = s
		}
		after, afterT, err := m.gate(withClaims, provenKeys, all, nil, claims, &rounds, log)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: annotate: %v; nothing was written\n", err)
			return 1
		}
		for _, s := range claims {
			if withClaims[s.SiteKey()] == s {
				s.class = "claim"
				s.reason = s.claim
				if s.reason == "" {
					// A suggestion the module allows but AN2's rules do not derive.
					s.reason = "suggested; AN2 does not derive it: " + s.reason2(lastT)
				}
			}
		}
		m.fixes(last, after, afterT, withClaims)
	}

	sites := make([]*annSite, 0, len(proven))
	for _, s := range all {
		if s.class == "proven" {
			sites = append(sites, s)
		}
	}
	newSrc := make(map[string][]byte)
	byFile := make(map[*annFile][]int)
	for _, s := range sites {
		byFile[s.file] = append(byFile[s.file], s.Offset)
	}
	var paths []string
	for f, offs := range byFile {
		newSrc[f.gonPath] = f.withBangs(offs)
		paths = append(paths, f.gonPath)
	}
	sort.Strings(paths)

	if opts.facts {
		if err := writeAnnotateFacts(m, all, t0, rounds); err != nil {
			fmt.Fprintf(os.Stderr, "gon: write json: %v\n", err)
			return 3
		}
		return 0
	}
	if opts.json {
		if err := writeAnnotateJSON(m, all, unmatched, rounds, opts.write); err != nil {
			fmt.Fprintf(os.Stderr, "gon: write json: %v\n", err)
			return 3
		}
	} else if !opts.write {
		for _, p := range paths {
			f := m.byAbs[strings.TrimSuffix(p, ".gon")+".go"]
			printAnnotateDiff(m.rel(f.path), m.rel(p), f.src, newSrc[p])
		}
	}
	if !opts.json {
		for _, u := range unmatched {
			at := u.File
			if u.Line > 0 {
				at = fmt.Sprintf("%s:%d", u.File, u.Line)
			}
			fmt.Fprintf(os.Stderr, "%s: gon annotate: rejected suggestion %q: %s\n", at, u.Position, u.Reason)
		}
		m.report(all, rounds)
	}
	if opts.write && len(paths) > 0 {
		if err := writeAll(paths, newSrc); err != nil {
			fmt.Fprintf(os.Stderr, "gon: write: %v\n", err)
			return 2
		}
		for _, p := range paths {
			fmt.Fprintf(os.Stderr, "gon: annotate: wrote %s\n", m.rel(p))
		}
	}
	return 0
}

// driverClaim is the claim rule of the sites that only the whole module shows:
// a function used as a value, a struct whose zero values escape the checks, a name
// that a test or a generated file uses.
func (m *annModule) driverClaim(s *annSite, t *annTables) string {
	switch s.Kind {
	case "param":
		if t.escapes[s.OwnerKey] {
			return "the function is used as a value (its callers are not all known)"
		}
		name := s.Owner
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		if m.unchecked[name] {
			return "a test or a generated file names the function (code gon does not check may call it)"
		}
	case "field":
		if t.exposed[s.OwnerKey] {
			return "zero values of the struct are made where gon does not see a construction (a slice, a map, a channel or a type argument of it)"
		}
		if m.unchecked[s.Owner] {
			return "a test or a generated file names the struct"
		}
		for _, n := range s.Names {
			if m.unchecked[n] {
				return "a test or a generated file names the field"
			}
		}
	}
	return ""
}

// fixes records, on the active sites, the diagnostics of before that disappear in
// after (a real fix for a proven site; what a claim silences).
func (m *annModule) fixes(before, after *annRound, t *annTables, active map[string]*annSite) {
	left := make(map[string]int)
	for _, d := range after.diags {
		left[d.key]++
	}
	keyToSite := make(map[string][]*annSite)
	for _, s := range active {
		for _, k := range s.Keys {
			keyToSite[k] = append(keyToSite[k], s)
		}
	}
	for _, d := range before.diags {
		if left[d.key] > 0 {
			left[d.key]--
			continue
		}
		for _, s := range m.attribute(d, t, keyToSite, active) {
			s.fixes = append(s.fixes, m.diagText(d))
		}
	}
}

func (m *annModule) report(all []*annSite, rounds int) {
	count := make(map[string]map[string]int)
	redundant := 0
	for _, s := range all {
		if count[s.class] == nil {
			count[s.class] = make(map[string]int)
		}
		count[s.class][s.Kind]++
		if s.class == "proven" {
			redundant += s.redundant
		}
	}
	line := func(class string) string {
		c := count[class]
		return fmt.Sprintf("%d (%d results, %d parameters, %d fields)", c["result"]+c["param"]+c["field"], c["result"], c["param"], c["field"])
	}
	for _, s := range all {
		switch s.class {
		case "claim":
			msg := fmt.Sprintf("%s: gon annotate: claim, not written: %s %s: %s", m.sitePos(s), m.siteName(s), "!"+s.Type, s.reason)
			if s.evidence != "" {
				msg += " (suggested: " + s.evidence + ")"
			}
			if len(s.fixes) > 0 {
				msg = fmt.Sprintf("%s: gon annotate: claim, not written, and it SILENCES %s: %s %s: %s", m.sitePos(s), strings.Join(s.fixes, "; "), m.siteName(s), "!"+s.Type, s.reason)
			}
			fmt.Fprintln(os.Stderr, msg)
		case "rejected", "contradicted":
			fmt.Fprintf(os.Stderr, "%s: gon annotate: %s: %s %s: %s\n", m.sitePos(s), s.class, m.siteName(s), "!"+s.Type, s.reason)
		}
	}
	fmt.Fprintf(os.Stderr, "gon annotate: proven %s; claims %s; rejected %s; contradicted %s; module checked %d times\n",
		line("proven"), line("claim"), line("rejected"), line("contradicted"), rounds)
	if redundant > 0 {
		fmt.Fprintf(os.Stderr, "gon annotate: the proven `!` make %d nil check(s) in callers always true or always false (GW001)\n", redundant)
	}
}

type annJSONSite struct {
	File      string   `json:"file"`
	Line      int      `json:"line"`
	Column    int      `json:"column"`
	Kind      string   `json:"kind"`
	Owner     string   `json:"owner"`
	Names     []string `json:"names,omitempty"`
	Index     int      `json:"index"`
	Type      string   `json:"type"`
	Class     string   `json:"class"`
	Reason    string   `json:"reason,omitempty"`
	Redundant int      `json:"redundantNilChecks,omitempty"`
	Fixes     []string `json:"removes,omitempty"`
	Position  string   `json:"position"`
	Suggested bool     `json:"suggested,omitempty"`
	Evidence  string   `json:"evidence,omitempty"`
}

type annJSON struct {
	Version   int             `json:"version"`
	Module    string          `json:"module"`
	Checks    int             `json:"checks"`
	Written   bool            `json:"written"`
	Sites     []annJSONSite   `json:"sites"`
	Unmatched []annSuggestion `json:"unmatchedSuggestions,omitempty"`
}

func writeAnnotateJSON(m *annModule, all []*annSite, unmatched []annSuggestion, rounds int, written bool) error {
	out := annJSON{Version: 1, Module: m.rel(m.root), Checks: rounds, Written: written, Sites: []annJSONSite{}, Unmatched: unmatched}
	for _, s := range all {
		line, col := s.file.origPos(s.Offset)
		out.Sites = append(out.Sites, annJSONSite{
			File: m.rel(s.file.path), Line: line, Column: col, Kind: s.Kind, Owner: s.Owner,
			Names: s.Names, Index: s.Index, Type: s.Type, Class: s.class, Reason: m.whyText(s.reason),
			Redundant: s.redundant, Fixes: s.fixes,
			Position: s.position(), Suggested: s.suggested, Evidence: s.evidence,
		})
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// printAnnotateDiff prints, for each line that gains a `!`, the old and the new
// text; the new file is named when it is a new .gon next to a .go.
func printAnnotateDiff(oldName, newName string, oldSrc, newSrc []byte) {
	o := strings.Split(string(oldSrc), "\n")
	n := strings.Split(string(newSrc), "\n")
	fmt.Printf("--- %s\n+++ %s\n", oldName, newName)
	for i := range o {
		if i < len(n) && o[i] != n[i] {
			fmt.Printf("@@ line %d @@\n-%s\n+%s\n", i+1, o[i], n[i])
		}
	}
}
