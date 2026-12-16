# RFC: `gon scan`, a read-only check of existing Go code

**Status: ACCEPTED as a design decision (2026-12-14), with the owner's answers to Q1–Q6 as recommended in §8 ("Ambil").** Acceptance approves the design only. It does not approve an implementation, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **Implemented in #136** (SC1 to SC3; released in v1.31.0) and **#148** (SC4, with `--strict` itself; released in v1.32.0). The CLI tests that pin the design are in `cmd/gon/scan_test.go`.
**Measured against:** gon `main` 8572ac0 (v1.30.0), `gon-examples@6a9efa3`, `gon-vscode@c2ca458`, and three public Go modules (`spf13/cobra@27be414`, `gin-gonic/gin@c46982b`, `helm/helm@3d66be1`), with a prototype on a local branch (§7). Nothing was pushed.

## 1. Summary

Today Gon only reads `.gon`. To see what Gon would say about an existing Go codebase (to audit it, or to preview what adopting Gon would cost) a user has to copy every non-test `.go` file to a `.gon` file in a scratch directory and run `gon check ./...` there. A field report on private Go codebases did exactly that and asked for a command that does it in place.

```text
$ gon check ./...
gon: no .gon files found under ./...          (exit 2)
$ gon check main.go
gon: input must be a .gon file, got main.go   (exit 2)
```

This RFC adds one command:

```text
gon scan [--json] <dir | dir/... | file.go>...
```

It checks the `.go` files of each package **as they are**, with the same checker, the same `.gna` resolver chain and the same output as `gon check`, and writes nothing. In a package that already has `.gon` files, a `.gon` is checked as `gon check` checks it and the `.go` next to it (its `gon transpile` output) is skipped, so `gon scan ./...` on a Gon project covers its `.gon` sources plus any hand-written `.go`.

| Part | What | Recommended answer |
|---|---|---|
| **SC1** | a new command `scan`; `check` and `vet` are unchanged | Q1 |
| **SC2** | what a package contributes: non-test `.gon`, plus non-test `.go` that is not a `.gon`'s output and not generated | Q2, Q3 |
| **SC3** | operands, discovery, exit codes and `--json` are those of `gon check` | Q4, Q6 |
| **SC4** | `--strict` (decided 2026-12-13, built in #148) applies to `scan` too | Q5 |

## 2. How `.go` is handled today

- **`gon check` / `vet`** (`cmd/gon/main.gon`, `runCheck`): a file operand must end in `.gon` (exit 2). A directory or `...` operand selects package mode (`cmd/gon/package.gon`): `gonFilesIn` lists the non-test `.gon` files, and a directory with none is an error (`no .gon files in`, `no .gon files found under`).
- **Package mode** (`internal/checker/package.gon`, `CheckPackage`) already loads plain `.go`: each `foo.gon` is overlaid at `foo.go`, the directory is loaded with `go/packages`, and every other `.go` of the package is loaded for its types but **not checked**. That is why a hand-written `.go` next to `.gon` files type-checks today but gets no Gon diagnostic.
- **Generated `.go`**: `gon transpile` writes `foo.go` next to `foo.gon` with no header; the only mark of the pair is the shared base name.
- **Contracts of imported packages** come from `.gna` and, since v1.14, from the `.gon` sources of module-local packages (`internal/gna/source.gon`). A plain `.go` package carries no `!`, so it contributes no contract.

So nothing new is needed to *check* Go code: a `.go` file is already clean Go with no `!`, and `CheckPackage` only needs to accept it as its own overlay (§7: a four-line change to `overlayPath`).

## 3. SC1: a command, not a flag of `check`

`gon scan` is a separate command. `gon check` keeps its contract: it checks Gon sources, refuses a `.go` operand with exit 2, and errors on a tree with no `.gon`. A CI job that runs `gon check ./...` on a Gon project does not start judging hand-written `.go` files because of a new release. `scan` is the tool for "what would Gon say about this Go code".

## 4. SC2: what a package contributes

In each directory `scan` checks, as one package:

1. every non-test `.gon` file, preprocessed exactly as `gon check` does;
2. every non-test `.go` file, **except**
   - a `.go` with a `.gon` of the same base name in the same directory (it is that `.gon`'s output; checking it would judge Gon's own output with the `!` stripped);
   - a generated file, recognised by Go's convention (`// Code generated ... DO NOT EDIT.` before the package clause, `go/ast.IsGenerated`): it stays in the package, so its types are known, but its own code is not checked (Q3);
   - a name the go tool ignores (`_x.go`, `.x.go`), as in package mode.

`*_test.go` is not checked (Q3), as `*_test.gon` is not in package mode: the package is loaded without tests. Discovery under `dir/...` follows `gon check ./...`: `testdata`, `vendor`, `_x` and `.x` directories are skipped, a nested module is skipped, and build constraints decide which files are in the package (a package none of whose files is in the build is skipped, with the same warning as `check`).

A `.go` file is checked by the same rules as a `.gon` file that holds the same text. With no `!` anywhere, the diagnostics that can arise on plain Go are the ones that do not need an annotation in the file: the binding of Part B (a local bound by its initialiser and later written with a nilable value: GN001; compared with `nil`: GW001), contracts from `.gna` files (the bundled `io`/`os` contracts and any `annotations/`), contracts from module-local `.gon` packages it imports, and `.gna` validation (GW004).

## 5. SC3: operands, output, exit codes

- **Operands** as `gon check`: a directory, `dir/...` or `...`. At least one is required (no implicit `./...`).
- **A file operand** (`gon scan a.go`, or a `.gon`) checks that one file **inside its package**: the rest of the directory is loaded for its types, and only that file's diagnostics are reported. Unlike `gon check file.gon`, it is not checked alone, because a `.go` file almost always uses names from its siblings. A file that scan would not check (a test file, a generated file, a `.gon`'s output) is exit 2 with a message that says why (Q6).
- **Output** as `gon check`: human lines on stderr (`path:line:col: severity CODE: message`), `ok` on stdout when there is nothing to say; `--json` writes one Diagnostic Protocol v1 document on stdout with `source: "gon-check"` (Q4).
- **Exit codes** as `gon check` (Protocol v1 §7): 0 with warnings alone, 1 on any error diagnostic or Go type error, 2 on a usage error or a package that cannot be loaded, 3 on an internal failure.
- **Read-only**: nothing is written, formatted or transpiled.

## 6. Interactions

- **Part B (another task changes its inference).** On plain Go, the Part B binding is in practice the only source of errors: all 28 GN001 of the field report, all 35 on helm and the 1 on gin (§7) are bound locals written later from an ordinary call. `scan` does not change any rule, so a change to Part B inference changes `scan`'s output directly, with no change here. The GN001 hint ("declare it with a written type ... or convert the initialiser") reads the same on a `.go`; `gon convert` rewrites only `.gon`, so a `scan`-side "convert" is out of scope here. *Update (#141, `docs/rfc-part-b-reassigned.md`): a local that is later reassigned is no longer bound, so these GN001 are gone and plain Go gets no GN001 from Part B; the scan tests use a GW001 instead.*
- **`--strict`** (decided 2026-12-13 for `check` and `vet` only): a CI job that audits with `scan` would want it too (Q5).
- **`gon lsp` / gon-vscode**: unchanged; neither calls `scan`.
- **Ephemeral `.go`** (the field report's other request, not committing `gon transpile` output): unrelated to `scan`. `scan` skips a `.go` twin when it exists and works the same when it does not.
- **A gon bug found while measuring** (not part of this RFC): the source-contract resolver (`internal/gna/source.gon`) reads every non-test `.gon` of an imported package and ignores build constraints. With the copy-to-`.gon` method on gin, the `codec/json` package's tag-excluded files (`sonic`, `go_json`, `jsoniter`) turned into contracts and produced **60 false GW004** ("annotates sonicApi.Unmarshal, which the package does not provide"). `scan` on the same `.go` files does not hit it (a `.go` gives no source contract), but a Gon project with build-tagged `.gon` files would.

## 7. Prototype and measurement

Prototype (a local branch, not part of this repository; the implementation starts from it): `cmd/gon/scan.gon` (293 lines, plus its transpiled `.go`), `scan` wired in `main.gon`, and `overlayPath` in `internal/checker/package.gon` taking a `.go` path as its own overlay. Five CLI tests (`cmd/gon/scan_test.go`, in this repository and skipped until the implementation): a `.go`-only module (GN001 from Part B; `check` still exit 2), a `.gon` used over its output with a plain `.go` using the `.gon`'s contract, tests/generated/vendor/`_x`/testdata/nested module skipped, file operands, and `--json` plus nothing written. The full suite passes (`go test ./...`), and the prototype's own `.gon` passes `gon transpile` with v1.30.0.

| Repository | `gon check ./...` | `gon scan ./...` | Extra `.go` checked by scan | Difference |
|---|---|---|---|---|
| gon `8572ac0` | exit 0, ok | exit 0, ok | 2 (`internal/extlib`, `internal/conformance`) | none |
| gon-examples `6a9efa3` | exit 1, 67 lines | exit 1, same 67 lines | 3 | none |
| gon-vscode `c2ca458` | exit 1, 42 lines | exit 1, same 42 lines | 2 | none |

On plain Go modules, `scan` in place against the copy-to-`.gon` method of the field report (non-test `.go` copied to `.gon`, `gon check --json ./...` on v1.30.0):

| Module | Non-test `.go` | `scan` | Copy method | Time (scan / copy) |
|---|---|---|---|---|
| cobra `27be414` | 19 | exit 0, 0 | not run | 2 s |
| gin `c46982b` | 58 | exit 1, 1 GN001 | exit 1, the same GN001 + 60 GW004 (the bug in §6) | 8 s / 7 s |
| helm `3d66be1` | 317 | exit 1, 35 GN001 | exit 1, the same 35 GN001 | 93 s / 89 s |

Every diagnostic of `scan` is the copy method's, at the same file and line. Time is the same as `check`, because each package is loaded with its own `go/packages` call; loading all packages in one call would speed up both, and is not part of this RFC.

## 8. Questions for the owner, with recommended answers

1. **Q1. A new command, or `check` taking `.go`?** Recommended: **a new command `gon scan`**; `check`/`vet` unchanged (§3). Alternative: `gon check --go` (one more flag on the command CI already runs) or letting `check` accept `.go` (changes an exit code users may rely on).
2. **Q2. In a package that has `.gon` files, what does scan check?** Recommended: **the `.gon` files as `check` does, plus every plain `.go`, skipping a `.go` that has a `.gon` twin** (§4). Alternative: only `.go` (would judge Gon's output with its `!` stripped, and miss contracts) or refuse mixed packages.
3. **Q3. Test files and generated files.** Recommended: **skip `*_test.go`** (like package mode; a `--tests` flag can come later if asked) and **skip checking generated files while keeping their types** (protobuf and similar output is not the author's code and cannot take a fix). Alternative: check both; generated code would then add diagnostics no one can act on.
4. **Q4. JSON `source`.** Recommended: **`"gon-check"`**, so Protocol v1 needs no change and existing consumers read `scan` output as is. Alternative: a new `"gon-scan"`, which needs a Protocol amendment (v1 restricts `source` to `gon-check` and `gon-vet`).
5. **Q5. `--strict`.** Recommended: **yes, `scan` takes `--strict` with the same meaning** when `--strict` is built (exit 1 on any warning), an amendment of the 2026-12-13 decision ("check and vet only"). Alternative: keep `--strict` off `scan`.
6. **Q6. Operands.** Recommended: **as `check`, an operand is required** (no implicit `./...`), and **a file operand is checked inside its package** (§5). Alternative: default to `./...`, or check a file alone as `check file.gon` does (fails on every sibling name in ordinary Go).

## 9. Release

Additive (R0): a new command, no change to `check`, `vet`, `transpile`, `build`, `convert`, `lsp` or any diagnostic. One minor release; README (Quickstart, the command table), `gon help` and the CHANGELOG get a line each, and `docs/diagnostic-protocol-v1.md` a sentence that `scan` writes the same document. The version and date are the owner's.
