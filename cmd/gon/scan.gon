package main

import (
	"errors"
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

// `gon scan` checks existing Go code (docs/rfc-gon-scan.md, SC1 to SC3).
//
// A directory (or dir/...) is checked as one package, as `gon check` does, but
// its .go files are checked too, each as its own source. A .go next to a .gon
// of the same base name is that .gon's output (gon transpile) and is replaced
// by the .gon, as in `gon check`. *_test.go, generated files
// ("// Code generated ... DO NOT EDIT.") and vendor/testdata/_x/.x directories
// are not checked; generated files still give their types to the package.
// Nothing is written. Exit codes, --json and --strict are those of `gon check`.

// scanFile is one source scan checks: a .gon (preprocessed) or a plain .go.
type scanFile struct {
	path string
	gon  bool
}

func runScan(args []string) int {
	flags, ops, err := parseCheckArgs(args)
	jsonOut := flags.json
	if err != nil {
		fmt.Fprintf(os.Stderr, "gon: %v\n", err)
		return 2
	}
	if len(ops) == 0 {
		fmt.Fprintln(os.Stderr, "gon: scan requires a directory, a pattern (dir/...) or a .go file")
		return 2
	}

	type scanTarget struct {
		dir     string
		only    string // a file operand: only this file is checked
		pattern string
	}
	var targets []scanTarget
	for _, op := range ops {
		if root, ok := patternRoot(op); ok {
			dirs, err := scanDirsUnder(root)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gon: %v\n", err)
				return 2
			}
			if len(dirs) == 0 {
				fmt.Fprintf(os.Stderr, "gon: no Go files found under %s\n", op)
				return 2
			}
			for _, d := range dirs {
				targets = append(targets, scanTarget{dir: d, pattern: op})
			}
			continue
		}
		fi, err := os.Stat(op)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: %v\n", err)
			return 2
		}
		if fi.IsDir() {
			targets = append(targets, scanTarget{dir: op})
			continue
		}
		if !strings.HasSuffix(op, ".go") && !strings.HasSuffix(op, ".gon") {
			fmt.Fprintf(os.Stderr, "gon: scan input must be a .go or .gon file, got %s\n", op)
			return 2
		}
		targets = append(targets, scanTarget{dir: filepath.Dir(op), only: filepath.Clean(op)})
	}

	var allProtocol []protocolDiagnostic
	hasErrors, hasWarnings, anyDiag, typeErr := false, false, false, false
	matched := make(map[string]bool)
	for _, t := range targets {
		files, err := scanFilesIn(t.dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: read %s: %v\n", t.dir, err)
			return 2
		}
		if t.only != "" {
			var keep []scanFile
			for _, f := range files {
				if filepath.Clean(f.path) == t.only {
					keep = append(keep, f)
				}
			}
			if len(keep) == 0 {
				fmt.Fprintf(os.Stderr, "gon: %s is not checked by scan (a test file, a generated file, or the output of a .gon)\n", t.only)
				return 2
			}
			files = keep
		}
		if len(files) == 0 {
			if t.pattern == "" {
				fmt.Fprintf(os.Stderr, "gon: no Go files to scan in %s\n", t.dir)
				return 2
			}
			continue
		}
		out, skipped, code := scanPackage(t.dir, files, t.pattern != "", jsonOut)
		if code != 0 {
			return code
		}
		if skipped {
			continue
		}
		if t.pattern != "" {
			matched[t.pattern] = true
		}
		hasErrors = hasErrors || out.hasErrors
		hasWarnings = hasWarnings || out.hasWarnings
		anyDiag = anyDiag || out.anyDiag
		allProtocol = append(allProtocol, out.protocol...)
		if reportInvalidFiles(out.invalid) {
			typeErr = true
		}
		for _, te := range out.typeErrors {
			fmt.Fprintf(os.Stderr, "gon: Go type error: %s\n", te)
			typeErr = true
		}
	}
	for _, t := range targets {
		if t.pattern != "" && !matched[t.pattern] {
			matched[t.pattern] = true // warn once
			fmt.Fprintf(os.Stderr, "gon: warning: %q matched no packages with Go files in the build\n", t.pattern)
		}
	}

	if jsonOut {
		if allProtocol == nil {
			allProtocol = []protocolDiagnostic{}
		}
		if err := writeProtocolJSON(allProtocol); err != nil {
			fmt.Fprintf(os.Stderr, "gon: write json: %v\n", err)
			return 3
		}
	} else if !anyDiag && !hasErrors && !typeErr {
		fmt.Println("ok")
	}
	return checkExitCode(hasErrors, typeErr, hasWarnings, flags.strict)
}

// scanPackage checks files (all in dir) as one package and reports their
// diagnostics, as checkPackageDir does for .gon files.
func scanPackage(dir string, files []scanFile, byPattern, jsonOut bool) (out packageOutcome, skipped bool, code int) {
	srcByPath := make(map[string][]byte, len(files))
	var pfs []checker.PackageFile
	for _, f := range files {
		src, err := os.ReadFile(f.path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: read %s: %v\n", f.path, err)
			return out, false, 2
		}
		srcByPath[f.path] = src
		if f.gon {
			r := preproc.Process(f.path, src)
			pfs = append(pfs, checker.PackageFile{Path: f.path, Clean: r.Clean, NonNilOffsets: r.NonNilOffsets})
			continue
		}
		// A .go file is already clean Go: it carries no `!`.
		pfs = append(pfs, checker.PackageFile{Path: f.path, Clean: src})
	}
	dirAbs, err := filepath.Abs(dir)
	if err != nil {
		dirAbs = dir
	}
	wd, err := os.Getwd()
	if err != nil {
		wd = dirAbs
	}
	res, err := checker.CheckPackage(dir, pfs, gna.DefaultChain(wd, dirAbs))
	if err != nil {
		var excluded *checker.ExcludedError
		if errors.As(err, &excluded) && byPattern {
			return out, true, 0
		}
		fmt.Fprintf(os.Stderr, "gon: %v\n", err)
		return out, false, 2
	}
	for _, f := range res.Files {
		fileAbs, err := protocolFilePath(f.Path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gon: path %s: %v\n", f.Path, err)
			return out, false, 2
		}
		for _, d := range f.Diagnostics {
			out.anyDiag = true
			if d.IsError() {
				out.hasErrors = true
			} else {
				out.hasWarnings = true
			}
			if jsonOut {
				out.protocol = append(out.protocol, toProtocolDiagnostic(d, fileAbs, protocolSourceFor("scan"), srcByPath[f.Path]))
			} else {
				line := d.String()
				fmt.Fprintln(os.Stderr, filepath.ToSlash(f.Path)+strings.TrimPrefix(line, d.File))
			}
		}
	}
	out.typeErrors = res.TypeErrors
	out.invalid = res.InvalidFiles
	return out, false, 0
}

// scanFilesIn lists what scan checks in dir: its non-test .gon files, and its
// non-test .go files that are neither the output of a .gon nor generated.
func scanFilesIn(dir string) ([]scanFile, error) {
	gons, err := gonFilesIn(dir)
	if err != nil {
		return nil, err
	}
	twin := make(map[string]bool, len(gons))
	var out []scanFile
	for _, n := range gons {
		twin[strings.TrimSuffix(n, ".gon")+".go"] = true
		out = append(out, scanFile{path: filepath.Join(dir, n), gon: true})
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || twin[n] {
			continue
		}
		if strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".") {
			continue
		}
		path := filepath.Join(dir, n)
		if isGeneratedGo(path) {
			continue
		}
		out = append(out, scanFile{path: path})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}

// isGeneratedGo reports whether the file carries Go's generated-code comment.
func isGeneratedGo(path string) bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return false
	}
	return ast.IsGenerated(f)
}

// scanDirsUnder is packageDirsUnder for scan: a directory with a .go or .gon
// file to check.
func scanDirsUnder(root string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if path != root {
			if fi, err := os.Stat(filepath.Join(path, "go.mod")); err == nil && !fi.IsDir() {
				return filepath.SkipDir
			}
			name := d.Name()
			if name == "testdata" || name == "vendor" || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
		}
		files, err := scanFilesIn(path)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			dirs = append(dirs, path)
		}
		return nil
	})
	return dirs, err
}
