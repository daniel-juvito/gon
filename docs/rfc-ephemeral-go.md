# RFC: Apps without committed generated `.go`

**Status: ACCEPTED as a design decision (2026-12-14), with the owner's answers to Q1–Q7 as recommended in §10 ("Ambil semua").** Acceptance approves the design only. It does not approve an implementation, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **Implemented:** EG1 and §6 in #140, EG2 in #143, EG3 in #145; released in v1.31.0.
**Measured against:** gon `main` 8572ac0 (v1.30.0), Go 1.27.0, on a two-package module (`internal/store` and `cmd/app`, both `.gon`). No prototype of the change; the feasibility of the overlay was measured with `go/packages` and `go build/test/vet -overlay` directly (§2.3).

## 1. Summary

`gon transpile` writes `<stem>.go` next to each `.gon`, and every page so far assumes those files are committed. That is right for a library (`go get` and the module proxy serve what is in the repository) and for Gon itself (`docs/dogfood.md` D2). It is heavy for an application that is only ever built in CI: every change shows twice in review, and CI has to prove the two copies agree.

An application can already keep the `.go` out of git if it runs `gon transpile ./...` before anything else. Two things make that unsafe today: Gon itself reads the `.go` of an imported package from disk, so it fails on a tree without them, and checks and builds against stale ones when they are out of date.

| Part | What changes | Where |
|---|---|---|
| **EG1 (module overlay)** | Every load overlays the clean form of every main-module `.gon` as its `.go`, so an import never reads a generated `.go` from disk | `internal/checker/package.gon` (`CheckPackage`), `internal/checker/annotations.gon` (`typeCheckPackages`), `cmd/gon/main.gon` (`loadGoContext`) |
| **EG2 (build closure)** | `gon build <dir>` also checks and writes the main-module `.gon` packages that the target imports, in dependency order, before `go build` | `cmd/gon/transpile_dir.gon` (`runEmitDir`) |
| **EG3 (docs)** | A page for application repos: gitignore recipe, CI template, local development, caveats | `docs/apps-without-generated-go.md`, README |

Libraries and Gon's own repository keep committing their `.go` (Q1).

## 2. Today

### 2.1 What the docs say

- `docs/dogfood.md` D2: Gon's own packages commit both the `.gon` and the `.go`, because `go install …@vX` needs the `.go`; `scripts/check-gon-sources.sh` proves they agree.
- The README says that `transpile` writes `.go` next to the input and that `build` transpiles then runs `go build`. It says nothing about whether a user should commit the `.go`.
- There is no CI template for users; the workflows in `.github/` are Gon's own.
- The emitted `.go` has no `// Code generated` header (byte-identical to the clean source, by design), so no single pattern names exactly the generated files.

### 2.2 Measured: a module with no `.go` on disk

`internal/store/store.gon` declares `func New(name string) !*Store`; `cmd/app/main.gon` imports it and compares the result with nil (one GW001).

| Command | Result on `main` |
|---|---|
| `gon check ./...`, `gon check ./cmd/app` | exit 1: `could not import ex/internal/store (invalid package name: "")` |
| `gon check cmd/app/main.gon` (what gon-vscode runs on save) | exit 1, the same import error |
| `gon build ./cmd/app`, `gon transpile ./cmd/app` | exit 1, nothing written |
| `gon transpile ./...`, then `go build`, `go vet ./...`, `go test ./...` | all pass (`orderByDependencies` transpiles `store` first) |
| `store.gon` edited after a transpile, then `gon build ./cmd/app` | exit 0, and the binary runs the **old** `store.go` |
| `store.go` stale with an old signature, `gon check ./cmd/app` | exit 1: a Go type error against the stale file, although `store.gon` is correct |

The cause is one fact: `CheckPackage` overlays only the files of the package it checks, and file mode overlays only the one file. An imported main-module package is loaded by the go command from what is on disk. Its **contracts** already come from its `.gon` (v1.14, `internal/gna/source.gon`); its **types** come from its `.go`. The stale cases also happen in a repository that commits its `.go`, between an edit and the next transpile; there a CI sync gate catches them, a local `gon build` does not.

### 2.3 Measured: the overlay works

- `go/packages` with an `Overlay` that maps every `.gon` of the module to `<stem>.go`, none of which exist on disk: `cmd/app` loads with types and 0 errors.
- `go build -overlay=f.json ./cmd/app`, `go test -overlay=f.json ./...` and `go vet -overlay=f.json ./...` with the same files: all pass, nothing written.

## 3. EG1: overlay every main-module `.gon`

### 3.1 The rule

Whenever Gon loads Go packages in a module (package mode, file mode, the type check of `New`/`NewWithAnnotations`, and the directory form of `transpile` and `build`), the overlay holds, for every main-module `.gon` that §3.2 selects, its clean form at the path `<stem>.go` in its own directory. The files being checked keep the overlay they have today (their own clean form); EG1 adds the others.

So an import of the main module is always type-checked from its current `.gon`, whether its `.go` is missing, stale or in sync. A `.go` on disk that a `.gon` shadows is neither read nor touched by `check`. A plain `.go` with no `.gon` next to it is read as it is (a package can mix both, as today).

### 3.2 Which `.gon`

The same walk as `./...` from the module root: skip `testdata`, `vendor`, names that start with `_` or `.`, and directories below a nested `go.mod`. Skip `*_test.gon` (not part of any package, as today). Outside a module nothing changes: there is no module to overlay.

Build constraints are not decided by Gon: the go command reads them from the overlaid content, exactly as it does for the package being checked. A `.gon` that its constraint excludes stays out of its package (EG-CHECK-06).

### 3.3 What it does not do

- It reports nothing about an import. The overlay gives the importer types; the import's own contract diagnostics are reported only when the import is checked (EG-CHECK-07). An import whose `.gon` is not valid Go once its `!` are stripped is a Go type error of the importer, as a broken `.go` is today.
- It does not write any file.
- It does not change where contracts come from: `internal/gna/source.gon` keeps reading them from the `.gon` (but see §6).
- Positions are unchanged: a Go type error inside an import names that import's `.go` path, as the go command reports an overlaid file.

### 3.4 Cost

Each run preprocesses every main-module `.gon` once (no type check, no write). Gon's own repository has 36 non-test `.gon` files. The implementation PR measures `gon check ./...` on Gon and on `gon-examples` before and after.

## 4. EG2: `gon build <dir>` brings its imports up to date

### 4.1 The rule

Before it checks the target, the directory form of `gon build` adds to the run every main-module package that the target imports, directly or not, and that has `.gon` sources. The run then goes exactly as `gon build ./...` goes today: packages in dependency order (`orderByDependencies`), each checked as a whole and written only if it passes, diagnostics printed per package. `go build` runs only if every package passed.

The import closure is read from the same load (with the EG1 overlay), so it follows build constraints and `GOFLAGS` as the build will.

### 4.2 Consequences

- With no `.go` on disk, `gon build ./cmd/app` writes the `.go` of `cmd/app` and of every `.gon` package it imports, then builds (EG-BUILD-01).
- A stale `.go` of an import is rewritten before `go build` (EG-BUILD-02); the binary never runs code that differs from the `.gon`.
- A package the target does not import is not written (EG-BUILD-03).
- An import that does not pass is reported, not written, and nothing is built (exit 1, EG-BUILD-04). The target itself is still checked and written if it passes, as in a `./...` run today.
- In a repository that commits its `.go` and keeps them in sync, the files written are the committed ones, byte for byte (EG-COMMIT-02).

### 4.3 Not changed

- `gon transpile <dir>` writes only the packages it names (EG-TRANSPILE-01). `gon transpile ./...` already covers a whole module.
- The file form (`gon build file.gon`) builds that one file, as today.
- Flags after the target still go to `go build`. Gon does not pass `-overlay` to `go build`; a user's own `-overlay` is untouched (Q3).

## 5. EG3: the documentation

One new page, `docs/apps-without-generated-go.md`, and a README paragraph that links it. It is written after EG1 and EG2 land, and says:

- **When.** An application or service built by CI with `gon build`. Not a library: `go get`, `go install module@version` and the module proxy serve the repository's files, so a library keeps committing its `.go`, as Gon does (D2).
- **What to ignore.** Only the `.go` that sit next to a `.gon` of the same name. Not `*.go`: that also hides hand-written files, generated protobuf or mock code, and packages not converted yet. The page gives a command that prints the exact list for `.gitignore`, and a CI step that fails when such a `.go` is tracked.
- **CI.** Install a pinned `gon`; `gon check ./...`; `gon transpile ./...`; `go vet ./...`; `go test ./...`; `gon build ./cmd/<app>` (or `go build` after the transpile). No sync gate is needed.
- **Local development.** `gopls`, `go test` and `go vet` read `.go` from disk, so run `gon transpile ./...` after a clone, a pull or a branch switch, as one runs `go generate`. `gon check` and gon-vscode need nothing (EG1).
- **Caveat.** `go install <module>/cmd/app@version` cannot work for such a repository; build it from a clone.

No `gon test` or `gon go` wrapper (Q4), no change to gon-vscode (Q7).

## 6. Found while measuring: a contract read from an excluded `.gon`

`internal/gna/source.gon` (`gonSources`) lists every non-test `.gon` of an imported package without asking the go command which of them are in the build. A file excluded by `//go:build never` that redeclares `func New(name string) *Store` (no `!`) wins over the real `New`, so the importer loses the contract and its GW001 (EG-CHECK-08). This is on `main` in a repository that commits its `.go` too.

EG1 already has to select the `.gon` of an import by the go command's membership. The EG1 PR applies the same membership to `gonSources`, so contracts and types come from the same files. If the owner prefers, it can be its own PR instead; EG-CHECK-08 is independent of the other fixtures.

## 7. Fixtures

`testdata/ephemeral-go/*.txtar`, run by `cmd/gon/ephemeral_go_test.go`. Each is a module tree, one `gon` command run at its root, and the facts that must hold after it: the exit code, the exact set of diagnostics, and for named files whether they are `fresh` (equal to what Gon transpiles their `.gon` to), the `same` as before, `absent` or `present`. `pending.txt` lists the fixtures that wait for the implementation; the test requires every pending fixture to fail on the current code, so none can stay pending once it holds.

| ID | Part | Command | Want | On `main` |
|---|---|---|---|---|
| EG-CHECK-01 | EG1 | `check ./...`, no `.go` | exit 0, GW001, nothing written | exit 1, import error |
| EG-CHECK-02 | EG1 | `check ./cmd/app`, no `.go` | exit 0, GW001 | exit 1 |
| EG-CHECK-03 | EG1 | `check cmd/app/main.gon` (file mode) | exit 0, GW001 | exit 1 |
| EG-CHECK-04 | EG1 | `check ./cmd/app`, import's `.go` has an old signature | exit 0, GW001, stale file left alone | exit 1, type error against the stale file |
| EG-CHECK-05 | EG1 | `check ./cmd/app`, import has a `.gon` and a hand-written `.go` | exit 0, GW001 | exit 1 |
| EG-CHECK-06 | EG1 | `check ./cmd/app`, import has a constraint-excluded `.gon` that would redeclare `New` | exit 0, GW001 | exit 1 |
| EG-CHECK-07 | EG1 | `check ./cmd/app`, import has its own GN001 | exit 0, only the importer's GW001 | exit 1 |
| EG-CHECK-08 | §6 | `check ./cmd/app`, `.go` committed, import has an excluded `.gon` redeclaring `New` without `!` | exit 0, GW001 | exit 0, GW001 lost |
| EG-COMMIT-01 | unchanged | `check ./...`, `.go` committed and in sync | exit 0, GW001, files unchanged | holds (enabled) |
| EG-COMMIT-02 | unchanged | `build ./cmd/app`, `.go` committed and in sync | exit 0, both `.go` fresh, binary | holds (enabled) |
| EG-BUILD-01 | EG2 | `build ./cmd/app`, no `.go` | exit 0, both `.go` fresh, binary | exit 1 |
| EG-BUILD-02 | EG2 | `build ./cmd/app`, import's `.go` has an old body | exit 0, import's `.go` rewritten | exit 0, stale `.go` kept |
| EG-BUILD-03 | EG2 | `build ./cmd/app`, an unrelated `.gon` package | its `.go` not written | exit 1 |
| EG-BUILD-04 | EG2 | `build ./cmd/app`, import has a GN001 | exit 1, its GN001 reported, its `.go` not written, no binary | exit 1, import error, its GN001 never seen |
| EG-TRANSPILE-01 | §4.3 | `transpile ./cmd/app`, no `.go` | exit 0, only `cmd/app/main.go` written | exit 1 |

13 pending, 2 enabled.

## 8. Compatibility

- **Check results can change**, only where a committed `.go` disagrees with its `.gon`: Gon now checks against the `.gon`. A repository whose sync gate passes sees no change (EG-COMMIT-01).
- **`gon build <dir>` can write more files**: the `.go` of the target's imports. In a repository in sync they are byte-identical to what is committed; out of sync, `git status` shows exactly the drift that the build used to hide.
- No diagnostic code, message, JSON field or exit code changes.
- gon-vscode runs `gon check --json <file>`; with EG1 it works on a tree without `.go`. No extension change.

## 9. Not covered

- A `gon test` / `gon go` wrapper that passes `-overlay` to the go command (Q4).
- Writing nothing at all in `gon build` (an `-overlay` build) (Q3).
- A generated-file suffix such as `foo.gon.go` (Q5): it would break "a `.gon` replaces the `.go` of the same base name" and Gon's byte-identical dogfood.
- `.gon` of a dependency module (outside the main module): it still needs its `.go`, as `go get` does.
- `gopls` without `.go` on disk.

## 10. Questions and the owner's answers (2026-12-14: "Ambil semua")

| # | Question | Answer |
|---|---|---|
| Q1 | Support application repositories without committed `.go`? | Yes, for applications built in CI. Libraries and Gon's own repository keep committing (D2). |
| Q2 | Overlay every main-module `.gon` in every load? | Yes (EG1). |
| Q3 | What does `gon build <dir>` do with its imports? | Check and write the `.gon` packages it imports, in dependency order, before `go build` (EG2). Not an `-overlay` build. |
| Q4 | A wrapper for `go test` / `go vet`? | Not now. The docs say to run `gon transpile ./...` first. |
| Q5 | How to ignore only the generated `.go`? | A docs recipe that lists exactly the `.go` next to a `.gon`, plus a CI check. No new suffix. |
| Q6 | Docs and CI template? | One page and a README link (EG3). |
| Q7 | gon-vscode? | No change. |

## 11. Plan

1. This RFC and the fixtures (13 pending, 2 enabled).
2. EG1 and §6 in one PR; EG-CHECK-01 to EG-CHECK-08 and EG-TRANSPILE-01 turn green.
3. EG2; EG-BUILD-01 to EG-BUILD-04 turn green, `pending.txt` is empty.
4. EG3, the docs page, then a release.
