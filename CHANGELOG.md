# Changelog

## [1.33.0] — 2026-12-23

**Additive.** `docs/rfc-ai-annotate.md` (accepted 2026-12-21, with the owner's nine answers), AN0 to AN4: `gon annotate`, its deterministic layer and the protocol for an AI layer that stays outside gon. Nothing else changes: `gon check`, `gon vet`, `gon scan`, `gon convert`, `gon transpile`, `gon build` and `gon lsp` give the same output as before.

- **The command.** `gon annotate ./...`, `gon annotate dir`, `gon annotate dir/...` and `gon annotate file.go` (or `.gon`) read what `gon scan` reads. By default they print a diff and a report and write nothing; `--write` writes the proven `!`; `--json` prints the report as JSON (version 1: every position with its class and reason). A `.gon` is written in place; a plain `.go` that gets a `!` gets a `.gon` of the same name next to it, and the `.go` is left as it is (it is already that `.gon`'s output). Exit 0 when done (a preview with changes is 0), 1 when the module cannot be annotated safely (a Go type error), 2 for usage or input. The operands must be in a module.
- **AN0: a `!` and nothing else.** The only edit is a `!` at the start of a result, parameter or field type. Before any check, every annotated source is shown to give back the original clean Go with the `!` removed, so the program that runs does not change. `(!T)(x)` is never written.
- **AN2: what the checker's own rules prove.** While a package is walked, a probe asks the checks of a `!` result, parameter and field about the positions that have none yet: every `return` operand, every argument of every call, every construction and every write. The answers use the same predicates as the checks (recognised sources, D3 for interfaces, the identity rule), so a position the probe vouches for is one the checker accepts once it is written `!`. A least fixpoint over the whole module proposes them in rounds: a result becomes provable once the results it returns are proven, a parameter once its callers' values are.
- **Claims.** A parameter or a field that code gon does not check could reach is at most a claim, never written (Q3, Q8): an exported function or an exported method outside an `internal` or `main` package, a function used as a value, a method an interface of the package declares, a name used by a test or a generated file, a struct with tags, a field of an exported struct, a struct whose zero values a slice, a map, a channel or a type argument can hold (the checker sees no construction for those). Claims are checked on top of the proven set and listed with their reason; a claim that removes a diagnostic says so first.
- **AN4: the gate.** Every proposal is applied in memory (a `.gon` that the resolver reads instead of the disk, so the importers see it) and the whole module is checked again. A new error is given back to the position it comes from: the probe records where each operand is, including the caller's local bound by a call (RFC §6). That position is rejected with the error's line, and the module is checked again until nothing changes. A new GW001 on a parameter's or a field's own nil check makes it contradicted (Q4). A GW001 that a proven result causes in a caller (a dead nil check) is counted in the report.
- **One load per module.** The module is checked with a single load of the go command for all its packages (a new `checker.CheckPackages`), so a round on helm takes seconds where checking package by package takes minutes. Each package is checked exactly as `CheckPackage` checks it.
- **AN3: the protocol for a model, an agent or a person (Q1).** gon never runs a model. `gon annotate --facts` prints one JSON document (version 1): every position annotate considered, with its `position` name (`result 1 of F`, `parameter p of T.M`, `field S.f`), its type, whether it is exported, its class after AN2 and the gate, why not, and the evidence of the code as it is: how many values flow into it, how many a `!` would reject and the first one, the nil comparisons of it (for a result, of the locals its callers bind), and its dereferences. `gon annotate --suggestions file.json` reads a list of `{file, position, evidence}` (a JSON array, or `{"suggestions": [...]}`) and gates every entry with AN2's own positions: one that AN2 proves is proven (written with `--write`), one that the module allows but AN2 does not derive is a claim (listed with its evidence, never written, Q3), one that adds an error is rejected with the line, one that turns a nil check of the code into GW001 is contradicted (Q4), and one that names no position annotate can take is rejected and touches no file. The evidence is shown, never interpreted.
- **Not annotated.** Receivers (the checker does not check a call's receiver against a `!` receiver, so it could only be a claim), interface methods, function types, locals, `error` results, generic functions and methods of generic types.
- **Measured** (gon v1.32.0 semantics, root modules, non-test non-generated code, `--write` then `gon scan ./...` and `gon transpile ./...`):

  | | gin | client_golang | helm | gon itself |
  |---|---:|---:|---:|---:|
  | proven results / parameters / fields | 51 / 2 / 0 | 117 / 22 / 11 | 208 / 51 / 1 | 25 / 33 / 20 |
  | claims (listed, not written) | 5 | 66 | 114 | 21 |
  | rejected (a caller rebinds the local, RFC §6) | 0 | 3 | 2 | 0 |
  | contradicted (the code checks for nil) | 1 | 0 | 5 | 2 |
  | checks of the module / time | 7 / 24 s | 8 / 35 s | 8 / 76 s | 7 / 34 s |

  Planted wrong suggestions (RFC §7.3: a `!` on every unexported parameter the code compares with `nil`, taken from `--facts`): gin 5, client_golang 11, helm 28; every one is rejected (3, 9, 12) or contradicted (2, 2, 16), none is proven or a claim.

  After `--write`, every module gives no new diagnostic with `gon scan ./...` (gon: `gon check --strict ./...` prints `ok`), `go build ./...` passes, and the `.go` that `gon transpile` writes is byte for byte the original. The RFC's prototype (§7.2) accepted 12, 94 and 143 results; the checker's own recognition proves more, mostly results of an interface type that a concrete value satisfies (D3a) and chains through parameters and fields, and rejects only the caller rebinding the RFC measured (3 and 2).

## [1.32.0] — 2026-12-16

**Additive.** `--strict` for `gon check`, `gon vet` and `gon scan` (#148), as decided by the owner on 2026-12-13 (`docs/backlog.md`) and, for `scan`, by SC4 of `docs/rfc-gon-scan.md`. Without the flag nothing changes.

- **Any warning makes exit 1.** With `--strict`, a run whose output holds a warning diagnostic (GW001 to GW005, and any later code) exits 1, as it would on an error. A run with no diagnostic, or with only the go command's "matched no packages" message, still exits 0.
- **Only the exit code changes.** `code` and `severity` stay as they are in the human lines and in `--json`, so the editor and other consumers read the same diagnostics. Diagnostic Protocol v1 §7 gains the exception to "Warnings alone never produce exit 1"; `schemaVersion` stays `1`.
- **Where.** `gon check`, its alias `gon vet`, and `gon scan`; the flag may come before or after the operands. `lsp`, `transpile`, `build` and `convert` do not take it.
- **Measured.** gon's own `.gon` packages give no diagnostic, so `gon check --strict ./...` passes on this repository; the dogfood gate can use it once its pinned release has the flag.

## [1.31.0] — 2026-12-15

**Fewer errors; one kind of GN001 moves.** `docs/rfc-part-b-reassigned.md` (accepted 2026-12-14, with the owner's answers to Q1 to Q5), R1 to R3 as one change (#141). It amends Part B (`docs/rfc-part-b-binding-and-convert.md` §3 and §6): a local is bound `!` by its initialiser only when no use breaks it. No new diagnostic code.

- **R1: a reassigned local is not bound.** A local initialised by `make`, `&T{}`, a literal or another certainly non-nil form stays nilable when a later use would break the binding: an assignment of `nil` or of an ordinary value, a multi-value assignment (`pt, err = unpad(pt)`), a `range` target, `&x`, also inside a closure. The rule is the fixpoint of `gon convert`'s plan, so a local initialised from such a local is not bound either. Those writes are no longer GN001, and the nil test of such a local is no longer GW001 (`for p := new(N); p != nil; p = p.next`, a channel set to `nil` in a `select` loop). A local that is never broken is bound as before.
- **R2: a written claim stays.** `x := (!T)(e)` is never demoted: a later `nil` or ordinary value is still GN001 with the hint.
- **R3: the error moves to the flow.** A flow of a demoted local into a `!` place is GN001 wherever it is, before the reassignment too, and the message names the use that kept the local nilable: `...; p is nilable: it is not bound by its initialiser because of its use at 12:3`. This is the one place where an error can appear that was not there before, and only in code that passes such a local to `!`.
- **`gon convert` is optional.** Its plan and the checker compute the same fixpoint, so its rewrite changes no diagnostic and it no longer refuses the multi-value form. It still writes `x := (T)(e)` where the checker keeps a local nilable; its help says so.
- **Measured.** A field scan of 33 private production repositories with v1.29.0 found 28 GN001, all from this pattern. On five public modules (280 files) the Part B diagnostics go from 5 GN001 and 4 GW001 (all false) to 0 GN001 and 2 GW001 (both true). `gon`, `gon-examples` and `gon-vscode` give the same diagnostics as v1.30.0.

**Additive.** `docs/rfc-gon-scan.md` (accepted 2026-12-14, with the owner's answers to Q1 to Q6), SC1 to SC3. A new command, `gon scan`, checks existing Go code without copying it to `.gon` first. Nothing else changes: `gon check`, `gon vet`, `gon transpile`, `gon build` and `gon lsp` give the same output as before.

- **SC1: the command.** `gon scan ./...`, `gon scan dir`, `gon scan dir/...` and `gon scan file.go` check `.go` files as `gon check` would check the same files renamed to `.gon`: with the same package loading, contracts of imported packages from `.gna`, and Part B binding. It never writes a file.
- **SC2: which files.** A `.go` file next to a `.gon` of the same base name is that `.gon`'s output, so the `.gon` is checked in its place. `*_test.go`, generated files (`// Code generated ... DO NOT EDIT.`), `testdata`, `vendor`, names starting with `_` or `.` and nested modules are skipped. A file operand checks that one file inside its directory's package; a file that scan would skip is a usage error (exit 2).
- **SC3: output.** The same human lines, `ok`, `--json` document and exit codes as `gon check` (0, or 1 on any error; 2 for usage or a directory with no Go files). The JSON `source` is `gon-check` (Q4), so Diagnostic Protocol v1 is unchanged.
- **Measured.** On `gon`, `gon-examples` and `gon-vscode`, `gon scan ./...` gives the same diagnostics as `gon check ./...`. With Part B for reassigned locals (above), a plain Go module gets no GN001 from Part B any more: a local that is later reassigned is not bound. What scan reports on plain Go is a GW001 on a local that is bound and compared with `nil`, and the contracts of `.gna` files and of imported `.gon` packages.
- **Not in this change.** `--strict` for scan (SC4) waits for `--strict` itself.

**Additive.** `docs/rfc-ephemeral-go.md` (accepted 2026-12-14, with the owner's answers to Q1 to Q7), EG1 to EG3 and §6. Gon no longer needs a generated `.go` on disk to check code that imports a package of the same module.

- **EG1: the module overlay.** Every load inside a module (`gon check`, `gon vet`, `gon scan`, `gon convert`, `gon lsp`, the directory forms of `gon transpile` and `gon build`, and the file form that gon-vscode runs on save) now overlays the clean form of every main-module `.gon` as its `<stem>.go`. An import of the main module is type-checked from its current `.gon` whether its `.go` is missing, stale or in sync, and a stale `.go` is neither read nor touched. The `.gon` covered are the ones `./...` reaches from the module root: `testdata`, `vendor`, names starting with `_` or `.`, nested modules and `*_test.gon` are skipped. Build constraints are left to the go command. Nothing is written, and an import's own diagnostics are still reported only when that import is checked.
- **Measured.** `gon check ./...` before and after on a module with no `.go` on disk: exit 1 with `could not import ... (invalid package name: "")` before, the importer's diagnostics after. `gon transpile ./cmd/app` with no `.go` for its imports now succeeds and writes only `cmd/app`'s files. On `gon` (8 directories, 38 files), `gon-vscode` (5, 12) and `gon-examples` (22, 26), every directory and every file gives the same diagnostics as v1.30.0 except two `gon-examples` packages whose import's `.go` is not committed (`source-contracts/app`, `transpile-dir/cmd/app`): they used to fail with the import error until the import was transpiled, and now give the diagnostics that their READMEs list. With the import transpiled first, they are the same as v1.30.0. `gon check ./...` on `gon` takes the same time.
- **EG2: `gon build <dir>` brings its imports up to date.** Before it checks the target, `gon build` adds every main-module package with `.gon` sources that the target imports, directly or not, found from one load of the target with the module overlay (so it follows build constraints and `GOFLAGS`). They are checked and written in dependency order with the target, as in a `./...` run, and `go build` runs only if every one passes. With no `.go` on disk, `gon build ./cmd/app` writes the `.go` of `cmd/app` and of its imports, then builds. A stale `.go` of an import is rewritten first, so the binary never runs code that differs from its `.gon`. A package the target does not import is not written, and an import that does not pass is reported and not written, and nothing is built (exit 1). `gon transpile <dir>` and the file form of `gon build` are unchanged, and no `-overlay` is passed to `go build`. In a repository whose `.go` are committed and in sync, the files written are the committed ones, byte for byte.
- **EG3: the page for application repositories.** `docs/apps-without-generated-go.md`, linked from the README: when an application can leave the generated `.go` out of git (not a library), a command that lists the `.go` to put in `.gitignore`, a CI step that fails when such a `.go` is tracked, the CI and local steps, and what does not work (`go install <module>/cmd/app@version`).

### Fixed

- **Contracts from another package's `.gon` follow build constraints.** The contracts of an imported main-module package were read from every non-test `.gon` in its directory, including files that the build excludes (`//go:build never`, a `_windows` suffix on Linux, a tag not set). An excluded file that redeclared a function without `!` replaced the real contract, so its importer lost GN001 and GW001. Contracts are now read only from the `.gon` files that the go command puts in the package for the current build, so they come from the same files as the types. When the go command's view of a package is not available, every `.gon` is read as before.

## [1.30.0] — 2026-12-14

**Possibly breaking, by design (R1).** `docs/rfc-container-aliases.md` (accepted 2026-12-13, with the owner's answers to Q1 to Q5), CA1 to CA3 as one change. An element contract (`[]!*T`, `map[K]!*V`, `[N]!*T`) is kept when a container moves: a slice, a map, a pointer to an array and a channel share their elements with every name they move to, so every such name must carry the same contract. It amends the element-contract RFC (v1.7, E7 and §7.6) and closes the two alias rows of the register's §2.2. No new diagnostic code: GN001.

- **CA1: dropping a contract.** A container whose element type has `!`, moved into a place whose written type has the same level without it, is GN001: `cannot use a ([]!*T) as []*T: a write through []*T could put nil into its non-nil elements; declare the place []!*T, or write []*T(a) to drop the contract on purpose`. So `var u []*T = s; u[0] = nil` and `clearAll(s)` with `clearAll(u []*T)` no longer change `s` unnoticed.
- **CA2: restoring a contract.** A container without the contract moved into a place with it is GN001 with the A2 message: `cannot use value of type []*T as []!*T; use ([]!*T)(x) to make an explicit claim`. `make([]*T, 3)` and a local literal such as `[]*T{nil}` count as containers without the contract.
- **Every level.** Slices, arrays, map values, channels, pointers to arrays and containers nested in each other are compared level by level (`[][]!*T` into `[][]*T`, `*[2]!*T` into `*[2]*T`, `chan []!*T` into `chan []*T`), through named types of the checked files (`type L []*T`).
- **Arrays by value (Q3).** An array is copied when it moves, so `[2]!*T` into `[2]*T` is accepted; only its own level may drop, and a level that is still shared (`[2][]!*T` into `[2][]*T`) is GN001. `[2]*T` into `[2]!*T` is CA2.
- **Moves.** A `var` with a written type, `=`, `return`, an argument (a function, a method, a closure called in place, a function value, a variadic spread), a struct field or element of a composite literal, and a send. The container type of the value is found as element writes find it (a written type, a named type, or the initialiser of a local), plus `<-ch` and `&x`.
- **CA3: conversions (Q2).** A conversion written at the site is not a move: `[]*T(a)` drops the contract on purpose and `([]!*T)(b)` claims it. `nil`, `copy`, `append([]*T(nil), a...)` and element reads are unchanged.
- **What a build sees.** Code that moves a container with an element contract into a place without it, or back, now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. Write the `!` in the place's type, or convert at the site to drop or claim on purpose.
- **Measured against v1.29.0** (every package directory with `.gon` files): `gon` (8 directories), `gon-examples` (22) and `gon-vscode` (5) give the same diagnostics. Users outside the three repositories are not measured.
- **Limits (Q4).** Places of another package, generic places and interfaces are not checked (`set[E any](s []E, e E)`, `var x any = a`). A value whose container type is not known from a written type (a local of a multi-value call, `b, err := load()`) is not checked, so CA2 can miss it; it never reports a false GN001. The address of an element (`p := &a[0]; *p = nil`) and function types with a container parameter (`func([]!*T)` against `func([]*T)`) stay open.

### Fixed

- **A field's `!` contract belongs to its struct, not its name.** A selector was taken as non-nil when any struct of the package had a `!` field with the same name, so `type M struct{ RC !*C }` made `d.RC` on an unrelated `type D struct{ RC *C }` look non-nil: `d.RC = nil` was a false GN001 and `d.RC == nil` a false GW001. With type information (every CLI check), the field is now resolved through go/types to the struct that declares it, also through embedding, a defined type (`type M2 M` keeps `M`'s contracts, which v1.29.0 missed) and a generic instance. A field of an anonymous struct or of a type declared inside a function carries no contract, and a package-qualified name (`os.Stdout`) is not a field. Without type information the old rule stays. Construction (GN002) was not affected. Measured against v1.29.0: `gon`, `gon-examples` and `gon-vscode` give the same diagnostics.

## [1.29.0] — 2026-12-13

**Possibly breaking, by design (R1), shipped solo.** `docs/rfc-function-values.md` (accepted 2026-12-13, with the owner's answers to Q1 to Q5), F1 to F3 as one change. A `!` written in a function type (`func(!*T)`, `func() !*T`) is now a contract of every value of that type, not only of a function declared with it. It amends the method-contracts RFC (v1.11): a method value carries the method's contract (S6). No new diagnostic code: GN001 and GW001.

- **F1: calls through a value, parameters.** A call through a function value (a parameter, a local, a field, an element, a call result such as `mk()(nil)`, also under `defer` and `go`) checks its arguments against the `!` parameters of the value's type, as a direct call does: `g(nil)` with `g func(!*T)` is GN001 (`cannot pass nil as non-nil argument 1 to g`), and so is an ordinary value (A2).
- **F2: calls through a value, results.** A `!` result of such a call is a non-nil source: `var x !*T = g()`, `y := s.Make()` (Part B), `z, _ = pair()` and `return g()` are accepted, and `g() == nil` is GW001. Lines that were GN001 before (a `!` result read through a value, a named type such as `type Maker func() !*T`) become silent.
- **F3: a function value into a function place.** A function value moved into a place of function type (a `var` with a written type, an assignment, an argument, a `return`, a field, an element, a send) is GN001 when the place has a `!` result that the value lacks (`var g func() !*T = ord`, results are covariant), or the value has a `!` parameter that the place lacks (`var g func(*T) = sink` with `sink(p !*T)`, parameters are contravariant), also when the place has no `!` at all. Function types nested in a parameter or a result are compared the same way, with the direction flipped inside a parameter. A nil function value is silent. A conversion `(func() !*T)(ord)` is an explicit claim, as `(!*T)(x)` is.
- **Which values carry a contract (Q1).** A declared function or method used as a value (`sink`, `o.M`, `(*Q).Push`), a function literal, a written type (a parameter, a `var`, a field, an element, a call result), a named function type, a function of another package through its `.gna` signature, and a local without a written type through the value it was declared with: `push := q.Push; push(nil)` is GN001. A value with no contract found has no `!` anywhere.
- **What a build sees.** Code that passes nil through a function value whose type has a `!` parameter, or moves a function into a place it could break, now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. Write the `!` in the place's type, drop it from the value's, or convert to make an explicit claim.
- **Measured against v1.28.0** (every package directory with `.gon` files): `gon` and `gon-vscode` give the same diagnostics. `gon-examples` gives one new GN001, `method-contracts/methods.gon:35` (`push(nil)` through `push := q.Push`), the line that the example kept as "not tracked". Users outside the three repositories are not measured.
- **Limits.** Interface method sets, generic function values, method values from an interface, variadic `...!T` and `!func()` are out of scope. Containers inside a function type are not compared (`func() []!*T` against `func() []*T`; it needs invariance, register §4). `== nil` on a direct call to a function with a `!` result is still not GW001; only a call through a function value is.

## [1.28.0] — 2026-12-13

**Possibly breaking, by design (R1), shipped solo.** `docs/rfc-element-writes.md` (accepted 2026-12-12, with the owner's answers to Q1 to Q5), W1 to W3 as one change. It amends the element-contract RFC (v1.7): an element contract is no longer only a construction-time obligation, a later write into an element of a container whose type carries the contract is checked too. No new code: the rules that already exist (GN001 for `nil` and for an ordinary flow into a `!` place (A2), GN002, the binding of Part B, D3a and D3b) now reach element places.

- **W1: indexed and map writes.** `s[i] = v`, `a[i] = v` and `m[k] = v` into a container with an element contract (`[]!*T`, `[N]!*T`, `map[K]!*V`, `[]!I`) check `v` as a `!` place does: `nil` is GN001 (`cannot assign nil to non-nil element of s`, `... map value of m`), and so is an ordinary value. The same holds for an element on the left of a tuple, comma-ok or `range =` assignment, which v1.27.0 left as row 2.2 of the register.
- **W2: `append`.** Each explicit argument of `append(s, ...)` on a container with an element contract is checked like a write into an element: `append(s, nil)` and `append(s, ord())` are GN001.
- **W3: `copy`, spread and `clear`.** `copy(dst, src)` and `append(dst, src...)` from a source with no element contract into one with it are GN001. `clear(s)` on a slice with an element contract is GN002 (it sets every element to nil). `clear(m)` on a map is accepted (it removes entries, it does not write nil). Arrays are not an operand of `clear` in Go; `a[i] = v` stays W1.
- **Sources** are the ones A2 and Part B accept: a `!` variable, a call whose result is `!T`, `&T{...}`, `new(T)`, `(!*T)(x)`, and a local bound non-nil by its initialiser (`r := &T{}; s[0] = r` is accepted).
- **An element read into an element (Q2).** `s[i], s[j] = s[j], s[i]` and `s[0] = s[1]` between containers with an element contract are accepted, so a swap or a sort needs no claim. Everywhere else an element read stays ordinary (E7): `var x !*T = s[0]` is GN001.
- **Which containers (Q1).** The written type of the container decides: a variable, a field, a parameter, a result, a named type, a pointer to an array, and a local whose type follows its initialiser (`s := []!*T{...}`, `s := make([]!*T, 0, n)`, `s := f()` with a `[]!*T` result). The contract is fixed at the declaration.
- **What a build sees.** Code that writes nil or an ordinary value into an element of such a container now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. Write `(!*T)(x)` where the value is known to be non-nil, or drop the element `!`.
- **Measured against v1.27.0** (every package directory with `.gon` files): `gon` and `gon-vscode` give the same diagnostics. `gon-examples` gives two new GN001, both in `element-contracts/element-contracts.gon` (lines 56 and 57, `s[0] = nil` and `append(s, nil)`), the lines that the example kept as non-goals. Users outside the three repositories are not measured.
- **Limits.** A write through a name whose written type drops the contract is not checked: `var u []*T = s; u[0] = nil`, and passing `s` to a `[]*T` parameter (Q4; it needs invariance, register §4). Containers from another package and generic containers are out of scope (Q5). Nothing is tracked between statements.

## [1.27.0] — 2026-12-12

**Possibly breaking, by design (R1), shipped solo.** `docs/rfc-statement-coverage.md` (accepted 2026-12-12), S1, S2 and S3 as one change (the owner's Q1). No new rule: the rules that already exist (GN001 for `nil` and for an ordinary flow into a `!` place, GN002, C1, C2, the binding of Part B) now reach statements that the checker did not visit.

- **S1: every statement is checked.** Assignments, declarations and `return` statements inside a `switch`, a type `switch`, a `select` clause (its communication included) and a labeled statement are checked as they are anywhere else: `return nil` in a `switch` case of a `!T` function is GN001, as it is in an `if`.
- **Scopes follow Go.** The init of an `if`, a `for` and a `switch` belongs to that statement, and each clause of a `switch` or `select` is a scope of its own. The variable of a type `switch` is an ordinary variable in each clause, not a non-nil source. The init of an `if` or a `for` no longer leaks into the enclosing scope (the owner's Q5): a GN001 that used to land on a later use of a local of the same name now lands on the assignment that breaks the contract, and a false GW001 goes away.
- **S2: comma-ok.** In `v, ok = m[k]`, `v, ok = <-ch` and `v, ok = i.(T)` (not a call), `v` receives an ordinary value: into a `!` variable, a `!` field or a local bound by Part B it is GN001.
- **S3: `range` assignments.** In `for k, v = range x` (token `=`), `k` and `v` receive ordinary values (E7): into a `!` place it is GN001. A `range` from `[]!*T` into a `!*T` place is GN001 too (the owner's Q4).
- **`!I` places** follow D3a and D3b in S2 and S3: a concrete value is accepted, an ordinary interface value is GN001 (the owner's Q2).
- **The hint of Part B.** A GN001 from S2 or S3 on a bound local carries the hint (`x was bound non-nil by its initialiser at L:C: ...`), so `gon convert` rewrites the local and its gate accepts the rewrite.
- **What a build sees.** Code that wrote nil or an ordinary value into a `!` place inside one of these statements, or through a comma-ok or `range =` assignment, now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. For a bound local, **run `gon convert ./...`**; otherwise write `(!T)(x)` where the value is known to be non-nil, or drop the `!`.
- **Measured against v1.26.0** (every `.gon` file and package directory): `gon` (61 files), `gon-examples` (27) and `gon-vscode` (12) give the same diagnostics. Users outside the three repositories are not measured.
- **Limits.** A tuple assignment from a call (`x, err = f()`) into a bound local is still GN001 without the hint (the owner's Q3). An element on the left of a comma-ok or as a `range` target (`a[i], ok = <-ch`, `for _, m[k] = range xs`) is not a place for S2 or S3; it stays as row 2.2 of `docs/nilability-backdoors.md` has it.

## [1.26.0] — 2026-11-28

**Possibly breaking, by design (R1), shipped solo.** Release B of `docs/rfc-part-b-binding-and-convert.md` (accepted 2026-11-27): the binding of Part B, the rule whose migration tool, `gon convert`, shipped in 1.25.0.

- **A local is bound `!` by the form of its initialiser.** `x := e` and an untyped `var x = e` make `x` a `!` variable when `e` is certainly non-nil and `x` is a pointer, slice, map, channel or function: a composite literal,
  a function literal, `&operand`, `new`, `make`, `append` with an explicit element, `append` of a recognised base (also with a spread), a slice of a recognised value, `(!T)(x)`, or an identifier or field that is `!`. On such a local,
  `x = nil` and `x = e` with an ordinary `e` are GN001, `x == nil` is GW001, and `x` is a non-nil source where it is used. It is per variable and per position (`a, b := &T{}, f()` binds `a`), and a call whose result is
  declared `!T` binds as it did. Not bound: an ordinary call, a written type (`var x T = e`), a conversion without `!` (`x := (T)(e)`), a local whose address is taken anywhere in the file (`&x`, closures included: an alias can
  write nil), a parameter, a range variable, a package variable, an interface, and any local when there is no type information.
- **The GN001 on a bound local says how to keep it nilable:** `x was bound non-nil by its initialiser at L:C: declare it with a written type (var x T = ...) or convert the initialiser ((T)(e)) to keep it nilable`. The position is in the
  message text; `relatedInformation` is not produced. Consumers must not rely on the wording.
- **`append` and a slice of a recognised value are recognised sources for every flow** (C13, C15), not only for a bound local: `use(append(s, 1))` and `use(base[1:])` into a `!T` slot need no conversion. That is a loosening, not a
  new rejection. A spread `append(a, s...)` is recognised only if `a` is; a conversion still propagates nothing.
- **What a build sees.** Code that reassigns such a local to nil or to an ordinary value (the release idiom `buf = nil`, a traversal loop `for p := new(T); p != nil; p = p.next`, `x = f()`) now fails `gon check`, `gon vet`,
  `gon transpile` and `gon build`; a comparison with nil on one gets GW001. **Run `gon convert ./...`** (1.25.0; preview by default, `--write` applies it): it rewrites `x := e` to `x := (T)(e)` exactly where the binding would break
  the code, and its output is checked. Code that was converted before this release does not change behaviour, because `(T)(e)` binds nothing.
- **`gon convert` and the binding.** Its gate used to require the same diagnostics before and after; with the binding the original has the errors that the rewrite removes. It now accepts a rewrite that removes only the diagnostics that the
  binding gave to the locals it rewrote (a GN001 whose hint names the local and the position of its initialiser, a GW001 about it by name) and adds or loses nothing else, whatever its code. The positions in the hints are moved by the
  insertions of the rewrite, so two locals of one name on one line keep two identities.
- **Measured against v1.25.0 (`main` of each repository):** `gon`: one new GN001, the site that the RFC predicted (`internal/checker/method_contracts.gon:54`); `gon convert` rewrote it and `gon check ./...` prints `ok`. `gon-examples`
  (20 examples): four give fewer GN001 and none more, 11 flows less in all (field-contracts 3 to 1, ecosystem-contracts 9 to 3, type-coverage 4 to 3, generic-gna 5 to 3), and type-coverage gets one GW001 that is true
  (`grown := append(hs, f)` then `grown == nil`) and contradicts the comment of that example. `gon-vscode` fixtures (11): `genericgna` GN001 5 to 3, the rest unchanged. Every other `.gon` of this repository, `testdata` included, gives the
  same diagnostics. Users outside the three repositories are not measured; the syntax-only counts on Go code (the standard library, consul, five modules) put the rewrite at 1% to 3% of the bindings.
- **Limits.** A tuple assignment (`x, err = f()`) into a bound local is GN001 without the hint and a `range` assignment into one is not reported. The binding is flow-insensitive. In the gate of `gon convert` a GW001 is matched to a rewritten
  local by name only, so a GW001 of another local of the same name in another scope is not told apart.

## [1.25.0] — 2026-11-28

**Additive; the checker does not change.** Release A of `docs/rfc-part-b-binding-and-convert.md` (accepted 2026-11-27): a tool, not a rule. No diagnostic of `gon check`, `gon vet`, `gon transpile` or `gon build` changes.

- **`gon convert`** keeps a local nilable where the binding of Part B (RFC §6.8, not implemented) would break it. It rewrites `x := e` to `x := (T)(e)` for a local whose initialiser is a form that Part B would
  bind `!` (a composite or function literal, `&operand`, `new`, `make`, `append`, a slice of such a value, `(!T)(x)`, a `!` identifier or field) and whose later uses would be an error or a false claim: `x = nil`,
  an ordinary value or a value of another type, a multi-value or `range` assignment, or `&x`. On today's Gon the rewrite changes nothing: `(T)(e)` is valid Go and `x` is nilable either way.
  - **Preview by default.** `gon convert path` prints, per file, the lines it would change; `--write` applies them. (Unlike `gon fmt` and `gon transpile`, the default does not write.) Operands are files,
    directories and `./...`; a directory is converted as one package.
  - **Safe by construction.** The rewritten package must still load, must give the same diagnostics as before (code, severity, line, message) and a second pass over it must find nothing to do; otherwise nothing is written
    (exit 1). A write replaces every file or none: each file is staged next to its target and renamed only when all are staged, and a failed commit puts the files already replaced back; if that restore itself fails the
    error says `INCOMPLETE` and names the copy of the old content that was left. A symbolic link is refused, and a file that changed (content or mode) after it was read is not overwritten.
  - **Exit codes:** 0 done (or nothing to do), 1 the rewrite is unsafe, the package has a Go type error, or a site cannot be rewritten (reported), 2 usage, input, or a write that failed.
  - **Measured on `main`:** `gon convert ./...` on gon gives one rewrite (`internal/checker/method_contracts.gon:52`); on `gon-examples` and on the `.gon` fixtures of `gon-vscode`, none.
  - **Limits.** It looks at one package at a time and does not follow a local across a call; it reads `.gon` files, not `.go`. A type that the file cannot name (a package that the file does not import) is reported, not
    rewritten. Owner, extended attributes and hard links of a rewritten file are not preserved, there is no lock between the last comparison and the rename, and a process that dies in the middle of a write is not covered. On
    Windows a file's mode is only its read-only bit, so the mode check is weaker there.
- `annotations/os.gna`: `File.Chmod` and `Lstat` are listed as ordinary (the tool uses them), so a call to them is not a GW002.

## [1.24.0] — 2026-11-25

**Possibly breaking, by design (R1), shipped solo.** Rule C2 of `docs/rfc-cheap-backdoors.md` (accepted 2026-11-25, strict): the last of the four rules; A, B and C1 shipped in 1.23.0.

- **A bare `return` in a function with a named `!T` result is GN002.** In a function, method or function literal that has at least one named result declared `!T`, a `return` with no
  operands is GN002: `func f() (x !*T) { x = nn(); return }` is rejected, `return x` is accepted. A named result holds its zero value, nil, until it is first assigned, and a bare `return` hands it
  back as it is. The checker does not follow the order of statements, so it cannot tell whether the result was assigned on every path to the `return`; it asks for the explicit form, even when
  the result was assigned before. A `return` with operands, a named result that is not `!`, a function with no results, an unnamed `!T` result, and a bare `return` inside a function literal that
  has no named `!T` result of its own are unchanged.
- **What a build sees.** Code that returned a named `!T` result with a bare `return` now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. Write `return x` (or `return nn()`), or drop the
  `!` from the result. None of the three repositories (`gon`, `gon-examples`, `gon-vscode`) has such a function: the differential run against v1.23.0 gives no new diagnostic. Users outside them are not measured.
- **Still open, from C1 and not closed by C2:** a named result is taken for non-nil from the start of the body, so a use of it before its first assignment (a comparison, `consume(x)`) is not reported
  as a use of a nil value.

## [1.23.0] — 2026-11-25

**Possibly breaking, by design (R1), shipped solo.** Rules A, B and C1 of `docs/rfc-cheap-backdoors.md` (accepted 2026-11-25) close three paths by which a nil
entered a non-nil position with no diagnostic. Rule C2 (a bare `return`) is a later release.

- **A. A zero-valued array of `!` elements is GN002.** A fixed array of a constant length above 0 whose element is `!` of a pointer, slice, map, channel, function or interface kind is
  GN002 where it is created at its zero value: `var a [3]!*T` (local or package level), `new([3]!*T)`, a named array type (`type Slots [4]!*T; var s Slots`, through any chain of defined types
  and aliases), and a struct field of such a type reached by `var s S`, `S{}` or `new(S)`. `[0]!*T`, `[...]!*T{...}` and a literal that covers every index are unchanged (the literal was GN002
  already when an index was left out, v1.7).
- **B. `make` of a slice of `!` elements is GN002 unless its length is the constant 0.** `make([]!*T, 3)`, `make([]!*T, n)` and `make([]!*T, 2, 8)` create nil elements. `make([]!*T, 0)` and
  `make([]!*T, 0, n)` (preallocate, then `append`) are accepted, as is a length written as a constant (`const zero = 0`). Maps, channels, slices with no element `!`, and a function of your
  own called `make` are unchanged. **Known limit:** the rule looks at the length, so `s := make([]!*T, 0, 3); s = s[:3]` still exposes three nil elements; it is accepted.
- **C1. A named `!T` result is a `!` variable in the body.** A function literal always treated it so; a declaration did not. In `func f() (x !*T)`, `x = nil` and `x = ordinary` are now GN001,
  `x == nil` is GW001, and `x` is a non-nil source where it is used. **Known limit:** a named result holds its zero value (nil) until it is first assigned, but the checker treats it as non-nil from the start of the body. So any
  use before the first assignment is taken for a non-nil value: a comparison can get a GW001 that is false, and the value can be passed on (`consume(x)`) or returned as a non-nil source while it is still nil. The checker does
  not follow the order of statements. A bare `return` (rule C2) is not checked yet.
- **How types are resolved.** A named type is resolved through `go/types`, so a type declared inside a function, a local type that shadows a package type, a chain of defined types and aliases of any
  length, and a type of another file of the package are each the declaration that Go itself picks. Without type information a named type is not resolved, and rule B is silent.
- **What a build sees.** Code that declared one of these shapes now fails `gon check`, `gon vet`, `gon transpile` and `gon build`. Make the array's elements nilable (drop the `!`), fill it with a
  literal that covers every index, build the slice with length 0 and `append`, or assign the result before use. None of the three repositories (`gon`, `gon-examples`, `gon-vscode`) has such a
  shape: the differential run against v1.22.0 gives no new diagnostic. Users outside them are not measured.

## [1.22.0] — 2026-11-22

**Possibly breaking, by design (R1), shipped solo.** Amendment A2 of
`docs/rfc-explicit-nonnil-conversion.md` (accepted 2026-11-22): an ordinary value of a
nilable kind that flows into a `!T` slot is an **error**, not a warning.

- **A flow that was the warning GW006 in v1.21.0 is now GN001, an error (exit 1).** The
  rule is the same: a value of a pointer, slice, map, channel or function kind that is not a
  recognised non-nil source of the identical type, flowing into a `!T` slot (a variable
  initialiser, an assignment, an argument, a result, a field, an element, and the results
  of a multi-value call by position). The message is
  `cannot use value of type S as !U; use (!U)(x) to make an explicit claim`. GW006 is no
  longer emitted. The recognised sources, the identity rule, the interface rows (D3a, D3b,
  D3d) and the type-parameter rows are unchanged.
- **What a build sees.** Code that compiled with a GW006 warning now fails `gon check`,
  `gon vet`, `gon transpile` and `gon build`. Where the value is known to be non-nil,
  write `(!T)(x)`; better, declare the function that returns it `!T` (its `return` is then
  checked and its callers are silent), or use a form that is already recognised
  (`&operand`, a literal, `new`, `make`). `x = (*int)(nil)` into a `!*int` slot, which was
  only a warning, is now an error too.
- **Measured on v1.21.0** (every GW006 of that release is one error here): `gon`'s own
  sources 0 (after the nine conversions of v1.21), `gon-examples` 14 GW006 in 7 examples (of
  which only `flow-ok` changed its exit code), `gon-vscode` 2. Users outside those three
  repositories are not measured.

## [1.21.0] — 2026-11-22

The explicit non-nil conversion `(!T)(x)` and the new warning **GW006**
(`docs/rfc-explicit-nonnil-conversion.md`, Part A). Part B of that RFC (binding of
locals by inference, `append`, slice expressions) is **not** part of this release and
stays open. Diagnostic Protocol v1 is unchanged: same `schemaVersion`, envelope and
exit-code meanings; there is one new warning code, GW006, and warnings alone still
never fail the run.

**Possibly breaking, by design (R1), shipped solo.** Two things can change what an
existing script or CI sees:

- **GW006 is a new warning on flows that were silent.** `gon check` now warns when a
  value that Gon cannot see to be non-nil flows into a `!T` slot of a pointer, slice,
  map, channel or function kind. The exit code is unchanged, but a CI that fails on any
  warning output, or compares the number of diagnostics, changes behaviour. Where you
  know the value is non-nil, write `(!T)(x)`, declare the function that returns it `!T`
  (its `return` is then checked and its callers are silent), or use a form that is
  already recognised (`&operand`, `&T{}`, `new`, `make`, a literal). An ordinary
  interface value into `!I` is still an error (GN001).
- **A `!` followed by white space or a comment before the type (`var x ! *T`) is now
  enforced**, where it was silently ignored: code that relied on that can now get
  GN001 or GN002 (errors, exit 1). None exists in `gon`, `gon-examples` or `gon-vscode`.

### Added

- **The explicit non-nil conversion `(!T)(x)`.** The preprocessor recognises it when
  its first `(` is a grouping parenthesis (decided on the Go scanner token stream),
  strips the `!` and records its offset; `adder(!flag)(3)` and the other look-alikes
  keep their meaning. It is valid exactly when `(T)(x)` is valid Go and performs no
  run-time check.
- **`!!T` is `!T` in a type position** (also as a conversion target); `gon fmt` writes
  one `!`. `!!x` in an expression is untouched.
- **`gon fmt`** keeps a `!` through the redundant parentheses that `go/format` removes
  around a conversion target (`((!*T))(x)` is written `(!*T)(x)`).
- **Checks of a conversion:** a `nil` operand is **GN001**, a target that is not a
  nilable kind is **GN003** (existing wording and type-parameter rule), and the
  conversion is a recognised non-nil source, so `(!I)(x)` satisfies D3d when its static
  type is identical to the slot. It binds no local variable.
- **GW006** (new warning, exit status unchanged): a value that flows into a `!T` slot of
  a pointer, slice, map, channel or function kind without being a recognised non-nil
  source of the identical type: a variable initialiser, an assignment, an argument
  (also to a `.gna` parameter), a result, a field of a composite literal (also a `.gna`
  field), an element or map value, and the results of a multi-value call that flow into
  several slots (`a, b = f()`, `var a, b !T = f()`, `return f()`, `g(f())`), by position. Recognised sources: an identifier declared `!T`
  or bound as before, a call whose first result is `!T`, a selector of a `!` field, a
  composite literal, any `&operand` (the address of a variable, field or element is
  never nil), `new`, `make`, a function literal and `(!T)(x)`. An
  ordinary interface value into `!I` stays GN001 (D3b), a type-parameter slot is
  unchanged. **Possibly noisy for existing code**: a value that was accepted silently
  (for example a call result, a map lookup or a local built from a literal) now
  warns until it is written `(!T)(x)`.

### Fixed

- **`gon fmt` could drop a `!` without a word** when another `!` in the same file
  matched (for example `var y ! *int` next to `var z !*int`): it exited 0 and wrote
  `var y *int`. It now stops with an error and leaves the file unchanged.
- **A `!` followed by white space or a comment before the type (`var y ! *int`) was not
  enforced.** The preprocessor recorded the offset of the space, which no consumer
  matched, so `gon check` accepted `var y ! *int` and `func g(p ! *int)` with no
  GN002 or GN001, where the same code without the space is rejected. The offset is
  now the start of the type, so the contract is enforced and `gon fmt` writes `!*int`.
- **`gon check <dir>` on a directory with no `.gon` file at all** said
  `no .gon files in <dir> (*_test.gon files are not checked in package mode)`,
  blaming test files that were not there. The parenthesis now appears only when
  the directory does hold `*_test.gon` files.

### Changed

- `gon version` reports `1.21.0`.

## [1.20.0] — 2026-11-21

Malformed build constraints in file mode (proposal fm1) and the module context
of `gon build <dir>` (proposal a2). Diagnostic Protocol v1 is unchanged: same
`schemaVersion`, envelope, codes and exit-code meanings; all-or-nothing emission
is unchanged.

Both changes make an exit code a consumer can see more accurate, so a script
that relied on the old one may change behaviour: a file-mode `check` of a file
with a malformed `//go:build` line is **exit 1** (it was exit 0 when the file
had nothing else wrong), and `gon build <dir>` where `go build` has no module
for the operand is **exit 2** (it was exit 1, after the `.go` files had been
written), with nothing written. Each entry below lists the cases.

### Changed

- **A `.gon` file operand with a malformed `//go:build` line is a source
  error, as in package mode.** `gon check` / `vet` exited **0** for it with an
  empty envelope (the loader's `file=` query drops the error of an overlay-only
  file), and `gon transpile` / `gon build` wrote a `.go` that `go build` then
  refused (or that `go/format` had rewritten into a different constraint:
  `//go:build linux windows` became `//go:build linux`), while `go vet` and
  `go build` reject the same file. Now the operand is **not checked**, the
  other operands are, and the run is **exit 1** with one envelope that has no
  entry for it; stderr names the file and go/build's reason:
  `gon: invalid build constraint in p/a.gon: parsing //go:build line: missing
  close paren`. `transpile` / `build` write nothing (a `.go` already beside the
  file is left as it is) and do not call `go build`.
  - The verdict is go/build's error on the operand's contents, asked under a
    neutral file name: a name the go tool ignores (`_a.gon`), or a `GOOS` /
    `GOARCH` suffix that does not match (`a_windows.gon`), no longer decides
    whether the line is read (go/build skips such a name without parsing it,
    while `go vet a_windows.go` still rejects the line).
  - Order: the module context first (a module that cannot be loaded is still
    exit 2, no envelope), then this check, then the pre-check parse. With
    several operands a parse failure still stops the run with exit 1 and no
    envelope; malformed operands before it are named on stderr.
  - It is not a Diagnostic (no `code`, no `range`), like a Go type error; see
    Protocol v1 §7.
  - A valid constraint that does not match the platform, `// +build` lines, a
    `//go:build` after the `package` clause and `gon fmt` are unchanged.
- **`gon build <dir>` refuses before transpiling when go build cannot find a
  module that contains the operand.** `build` transpiled every package and then
  ran `go build`, which failed for want of a module with the `.go` files already
  written: no `go.mod` in the working directory or its parents, or an operand
  outside the main module `go build` uses (in no module, or in a nested or a
  sibling one). Now it is **exit 2**, nothing on stdout, nothing written, with
  one of two messages, before the packages are checked (so before any contract
  diagnostic):
  - `gon: cannot build ./x: go build requires a module, but no go.mod was found
    in the current directory or its parents`
  - `gon: cannot build ../b/cmd: the package is outside the main module used by
    go build`
  - It refuses only when it can prove the condition, from `go env GOMOD GOWORK`
    read as one pair in the directory go build runs in and a search for the
    operand's `go.mod` that proves absence only when every lookup up to the root
    fails with "does not exist". Anything it cannot prove is left to `go build`,
    as before: a filesystem error, a missing or unreadable operand, a symlink
    that cannot be resolved, a failing `go env`, a `-C` flag, an active
    workspace (`go.work` is never read, so an operand outside a workspace still
    fails in `go build` after the transpile), an empty `GOMOD` (GOPATH mode).
  - A `go build` that runs and fails is still exit 1 (`gon: go build failed`).
    `transpile`, the file form of `build` and `check` are unchanged. RFC M9 T4
    records the exception.

## [1.19.0] — 2026-11-19

Malformed build constraints and ignored names in package mode (package
discovery audit, proposal a1). Diagnostic Protocol v1 is unchanged: same
`schemaVersion`, envelope, codes and exit-code meanings; all-or-nothing
emission is unchanged.

### Changed

- **A `.gon` with a malformed `//go:build` line is a source error of its
  package, not a load failure.** Unbalanced parentheses, an incomplete
  expression and two `//go:build` lines made the whole package **exit 2** with
  `not part of the loaded package` (a plain `.go` with the same line was
  already exit 1). The go command treats such a file as invalid (`go list`
  `InvalidGoFiles`, `go vet` and `go build` fail), and Gon now does too: the
  file is **not checked**, the package's other files **are**, and the run is
  **exit 1** with the envelope of those files, so a contract error in a
  sibling is no longer lost. stderr names the file and the reason:
  `gon: invalid build constraint in p/a.gon: parsing //go:build line: missing
  close paren`.
  - It is not a Diagnostic: it has no entry in `diagnostics` (no `code`, and
    no `range`, since go/build reports no position); it is reported on stderr
    like a Go type error and forces exit 1. See Protocol v1 §7.
  - Under `./...` it is that package's error and the other packages are still
    checked (one envelope, exit 1; before, the first one stopped the whole
    run with exit 2). A package whose only source is malformed is that error,
    not "no source in the build", and does not warn that nothing matched.
  - `gon transpile` / `gon build` write nothing for that package; a `.go`
    already there, including one a `.gon` shadows, is left as it is.
  - Outside a module the same text is used. v1.18.0 printed `gon: Go type
    error: m/a.gon: invalid build constraint: a.go: parsing …` there, naming
    the internal overlay file; a plain `.go` keeps its existing text.
- **Names the go tool ignores are not part of the package inside a module.**
  `_x.gon` and `.x.gon` made the package exit 2 (`not part of the loaded
  package`); the go command ignores such names without a word. They are now
  left out like any excluded file: no error, not checked, not written by
  `transpile` (named on stderr as excluded). With nothing else in the build
  the package is "no source in the build" (exit 2 when named, skipped under
  `...`), as outside a module. The wording `excluded by build constraints`
  now covers every file the go tool leaves out: a `//go:build` line, a name
  suffix, and a name starting with `_` or `.`.
- A `.gon` the loader drops for a reason go/build cannot explain (it accepts
  the file) is still the generic load failure, exit 2.

Not changed: file mode (a single file whose `//go:build` line is malformed is
still not reported there; found while measuring this, to be proposed on its
own), import resolution, and genuine loader failures (exit 2).

## [1.18.0] — 2026-11-19

Package mode outside a module (package-discovery audit, proposal 3).
Diagnostic Protocol v1 is unchanged: same `schemaVersion`, envelope, codes and
exit-code meanings; all-or-nothing emission is unchanged.

### Fixed

- **A directory with several `.gon` files outside any module is checked as one
  package.** It was exit 2 (`not part of the loaded package: …`), because only
  the first file was loaded. Every member file is now loaded, so a contract
  declared in one file applies in the others, and the directory's plain `.go`
  files are part of the package too (a `.go` file shadowed by a `.gon`, a
  `_test.go` file and names starting with `_` or `.` are not). `gon transpile`
  / `gon build` on such a directory write every member file (nothing when the
  package does not pass).

### Changed

- **Build constraints apply outside a module as they do inside one.** Outside
  a module, go/build decides which files belong to the package, with the
  default build context of the toolchain that built Gon (GOOS, GOARCH,
  release tags); **tags in `GOFLAGS` are not applied there** (inside a module
  the go command decides, `GOFLAGS` included). An excluded `.gon` is not
  checked. A directory none of whose sources is in the build is exit 2 when
  named (`build constraints exclude all Go files in …`) and skipped under
  `...`; until v1.17 such a directory's `.gon` was checked as if the
  constraint were not there (exit 0 or 1). A directory whose `.gon` files are
  all excluded but which has plain `.go` files in the build is checked from
  those (exit 0).
- Import resolution outside a module is unchanged: only the standard library
  resolves; a bare (`lib`), relative (`./sub`) or `$GOPATH/src` import is
  still a Go type error.
- Outside a module, a file whose `//go:build` line is malformed (unbalanced
  parentheses, an incomplete expression, two `//go:build` lines) is not
  loaded and is reported as a Go error of the package, as the go command
  reports such a file: exit 1 with the envelope of the other files, and
  `gon: Go type error: p/a.gon: invalid build constraint: …` on stderr. It is
  never "no source in the build". Until v1.17 a malformed `.gon` made the
  package exit 2 and a malformed plain `.go` file was silently ignored.

## [1.17.0] — 2026-11-18

File mode and the module a file is in (package-discovery audit, proposal 2).
Diagnostic Protocol v1 is unchanged: same `schemaVersion`, envelope, codes and
exit-code meanings; all-or-nothing emission is unchanged.

### Changed

- **File mode no longer falls back silently when a `go.mod` is found but its
  module cannot be loaded.** For a file operand of `gon check` / `gon vet` /
  `gon transpile` / `gon build`, the module that holds the file is loaded once,
  before the file is checked, and the file is type-checked in it. When that
  load fails the run is now **exit 2** with no envelope; nothing is checked
  (a contract error in the same file does not change that) and nothing is
  written. Until v1.16 Gon fell back to the GOROOT/GOPATH importer instead,
  so an invalid `go.mod` gave exit 0, or a misleading `cannot find package
  "pk/lib" in any of … (from $GOROOT)`, and `transpile` wrote the file.
  - `gon: invalid go.mod: <reason>` when golang.org/x/mod shows the `go.mod`
    is invalid: it does not parse, has no `module` directive, or its module
    path is not a valid import path.
  - `gon: cannot load the module of a.gon: <the go command's error>` for any
    other cause, as the go command reports it (a `go.mod` that needs a newer
    Go than the toolchain, a broken `go.work`, inconsistent vendoring, no `go`
    command, invalid `GOFLAGS`).
  - A `go.mod` the go command accepts is never rejected; a missing requirement
    or `replace` target the go command loads lazily is not an error, as before.
  - With **no** `go.mod` above the file, file mode is unchanged: the
    GOROOT/GOPATH importer, also without a `go` command.
  Package mode already exited 2 for the same inputs (since v1.15).
- `golang.org/x/mod` is now a direct requirement (it was already in the module
  graph).

## [1.16.0] — 2026-11-18

Package discovery follows the go command (package-discovery audit, proposal
1). Diagnostic Protocol v1 is unchanged: same `schemaVersion`, envelope,
codes and exit-code meanings; all-or-nothing emission is unchanged.

### Changed

- **The go command decides which `.gon` files belong to a package.** Inside a
  module a package is now loaded by its directory (as `go list ./dir`), not
  through the first `.gon` by name. A `.gon` excluded by build constraints (a
  `//go:build` line, a file name suffix such as `_windows`, a tag in
  `GOFLAGS`) is **not part of the package and is not checked**; the result no
  longer depends on how many `.gon` files a directory has or on their names.
  - A package with excluded and included `.gon` files: only the included ones
    are checked. **This was exit 2 in v1.15**; it is now the outcome of the
    included files (0, or 1 on an error).
  - A package whose `.gon` files are all excluded but which has other Go files
    in the build: it is checked from those (exit 0, or 1 on a Go error). This
    was exit 2.
  - No source of the package in the build: named explicitly, it is **exit 2**
    with `build constraints exclude all Go files in ./p (.gon files: ...)`,
    every `.gon` named, sorted. **A directory whose only `.gon` was excluded
    used to be checked as if the constraint were not there** (its diagnostics
    were reported); it is now this exit 2.
  - Found by `./...`, such a package is skipped; when every package a pattern
    finds is skipped, `gon: warning: "./..." matched no packages with .gon
    files in the build` is printed and the run is exit 0 with an empty
    envelope.
- **`./...` stops at a nested module**, a directory with its own `go.mod`, as
  `go list ./...` does; its packages were checked (and transpiled) before. A
  directory of the nested module named explicitly, or a pattern rooted in it,
  is still checked, in its own module.
- **`gon transpile` / `gon build` on a directory** write the `.go` of the files
  in the build only, and name each excluded `.gon` on stderr (`gon:
  p/x_windows.gon not transpiled: excluded by build constraints`); the `.go`
  of an excluded file is neither written nor removed.

### Corrections to 1.15.0

- 1.15.0 said that a `.gon` excluded by build constraints is exit 2 and that
  the message names every such file. Neither always held: a directory whose
  only `.gon` was excluded was checked (exit 0 or 1), and when several were
  excluded only those the loader had left out were named. 1.16.0 replaces the
  rule (above).
- The 1.15 audit of exit codes described that single-excluded-file directory
  as "exit 0, nothing checked". It was checked; the measured fixture was an
  empty file, so it had no diagnostic.

Outside a module, package mode is unchanged (its multi-file case is a
separate change).

## [1.15.0] — 2026-11-17

Exit codes of package loading, aligned with Diagnostic Protocol v1 §7 (audit of
every exit-1 path of `gon check --json`). Protocol v1 is unchanged:
`schemaVersion` stays 1, the envelope has the same shape, there is no new
diagnostic code or severity, and exit 0/1/2/3 keep their meaning.

### Changed

- **A package that cannot be loaded is now exit 2, not exit 1.** In package
  mode (a directory or `...` operand), these used to end in exit 1 with no
  envelope, the code §7 reserves for a check that completed; they are now
  exit 2 (input / configuration error), still with no envelope:
  - the `go` command is missing or fails;
  - the module configuration is invalid (for example an unparsable `go.mod`);
  - a `.gon` file in the directory is excluded by build constraints;
  - with `./...` or several operands, any of the above in one package: the
    whole invocation is exit 2 (it used to be exit 1).
  Scripts that read the exit code of `gon check` / `gon vet` on a directory
  should treat 2 as "could not check". The **directory form of `gon transpile`
  and `gon build`** shares the loading step and is exit 2 for the same
  packages (it was 1); nothing is written, as before.
- **One message for a file excluded by build constraints**, whatever the file
  order: `excluded by build constraints: <files> (package mode checks every
  .gon file in the directory)`, every such file listed, sorted. It used to be
  "no type information" when the excluded file sorted first and "is not part of
  the package (excluded by a build constraint?)" otherwise. The message is only
  used when Go's build rules (`go/build`) reject the file; when the go command
  left a file out for another reason (for example a tag in `GOFLAGS`), the
  failure is reported generically, still exit 2.

### Fixed

- **An invalid `package` clause in package mode is a parse error**, reported
  like any other package-mode syntax error: the envelope is written (with the
  diagnostics of the package's other files, which are still checked), exit 1,
  and the Go loader's message (`expected 'package', found …`) on stderr. It
  used to be exit 1 with no envelope and the misleading "is not part of the
  package (excluded by a build constraint?)". In `gon transpile` /
  `gon build` on a directory it is exit 1 and nothing is written.

### Documentation

- Protocol v1 §7 separates three cases: the file-mode pre-check parse failure
  (exit 1, no envelope; the only exit 1 without one), package-mode loader
  errors (exit 1, envelope, message on stderr, labelled `gon: Go type error:`
  and positioned in the overlaid `.go` path), and package-loading failures
  (exit 2, no envelope). It states the **all-or-nothing** rule: one envelope
  with every operand's diagnostics, or none when an operand fails before
  emission; diagnostics of earlier operands are then not sent.

## [1.14.0] — 2026-11-17

### Added

- **Cross-package contracts from module-local `.gon` sources** — M10
  (`docs/rfc-source-contracts.md`). A `!` on an exported declaration of a
  `.gon` package now reaches the packages that **import** it: for an import
  inside the **main module** whose directory holds `.gon` sources, the
  contracts are derived from those sources, so no `.gna` has to be written for
  your own packages. Until now an importer read an imported package's
  contracts from `.gna` only, so `c := gna.DefaultChain(…); c == nil` was not a
  GW001 in Gon's own `cmd/gon` although `DefaultChain` returns `!*Chain`.
  - What is derived is every member an importer can reach: exported functions,
    and exported methods, interface methods and struct fields **whatever the
    name of the type that holds them** (an exported method or field of an
    unexported type returned by an exported constructor is reachable). Keys are
    those of a hand-written `.gna` (`Type.Method` without type arguments, also
    for Go 1.27 generic methods), and the existing `.gna` machinery applies
    them: GN001 / GN002 / GW001 in the importer, GN003 / GW004 validation.
  - The package being checked never reads itself; its own contracts come from
    its source as before.
  - **GW005** (new warning): a `.gna` for such a package is ignored, because the
    `.gon` sources are authoritative; reported once per import declaration.
  - A `.gon` source of an imported package that cannot be parsed is **GN003**
    once at the import, and no contract of that package applies (no fallback to
    a `.gna`).
  - GW002 never applies to a package whose contracts come from its `.gon`
    sources (a symbol declared in a plain `.go` file of such a package is
    ordinary, not "unannotated").
  - A **defined type** whose underlying type is a struct of the same package
    (`type Derived Base`, two hops, `type GI G[int]`) carries that struct's
    field contracts under its own name (no methods: Go gives it none of the
    base's). A base declared in another package is not followed.
  - Unchanged: the standard library, dependencies in the module cache (even if
    they ship `.gon`) and main-module packages without `.gon` keep using
    `.gna`.
- File mode and package mode alike. `gon version` reports `1.14.0`.

### Fixed

- **An alias of an annotated external type had no field contract.** With a
  `.gna` stating `Base.Field` is `!*T`, `type Alias = Base` let `var a
  lib.Alias`, `a.Field = nil` and `lib.Alias{}` through (v1.13.0 reported
  none). Gon is built with Go 1.27, where `go/types` gives an alias its own
  type, and the external field lookup did not see through it. Now an alias
  finds the contracts of the type it denotes, on both the `.gna` and the `.gon`
  path. Found in the audit of the v1.14 work.

### Compatibility

- **Possibly breaking (R1).** An importer that contradicts an exported `!`
  contract of a main-module `.gon` package is reported now; a `.gna` you kept
  for such a package is ignored (GW005) and, if it stated other contracts, they
  no longer apply. Invariant I4 is amended accordingly (RFC §10). Code that
  uses an alias of a type with `!` fields is now checked like the type itself.
- A differential of v1.13.0 against this release over the three repositories'
  86 `.gon` files and the 526-file standard-library corpus, and `gon check
  ./...` on this repository, is reported in the RFC's §11.

## [1.13.0] — 2026-11-17

### Fixed

- **The operands of a `return` were not checked.** `_ = Box{P: nil}` was GN001,
  but `return Box{P: nil}` was silently accepted, and so were the other checks
  that every other statement form already had. Measured: of 17 syntactic
  positions (conditions, `switch` tags and cases, `defer`, `go`, channel sends,
  `range`, op-assignments, `var` declarations, …) only `return` was skipped; the
  only thing checked there was the v1.7 element contracts. This was an oversight
  of coverage, not a design exception: it was never documented, and the code
  comment that excused it described the v1.7 change, not a rule.
  Now every operand of a `return` is checked like any other expression:
  - **GN001** — `return Put(nil)` (a nil to a `!` parameter, plain functions,
    `.gna` functions and, since v1.11, methods), `return Box{P: nil}` (a nil in a
    `!` field), `return v.(!*T)`;
  - **GN002** — `return Box{}` and `return new(Box)` when `Box` has a required
    `!` field;
  - **GW001** — `return p == nil` / `p != nil` for a non-nil `p`;
  - the body of a function literal in the operand, and a `return` inside one.
  Element contracts (v1.7) are still reported exactly once.
- **A function literal is checked as a function, not scanned.** Found in the audit
  of the change above, and not limited to `return`: since v1.0 a closure's body
  was only scanned for calls and composite literals, in the scope and with the
  result contract of the **enclosing** function. Measured on v1.12.0:
  - a closure parameter that shadows an outer `!` parameter was taken for it (a
    **false GW001**): `func f(p !*T) { g := func(p *T) bool { return p == nil } }`;
  - a `return nil` in a closure with a `!` result was never reported
    (`g := func() !*T { return nil }`);
  - a closure's own `!` parameter was not a non-nil name (no GW001 on
    `q == nil`).
  Now a function literal gets a scope of its own with its parameters (so a
  parameter shadows as in Go), its `return` statements answer to **its own** result
  contract, the enclosing function's contract is restored afterwards, and its body
  is walked as statements (so a local `var p !*T = nil` inside a closure is
  GN001 too). This applies wherever a closure appears, not only in a `return`.
- `gon version` reports `1.13.0`.

### Compatibility

- **Possibly breaking, in the same sense as v1.8 / v1.9 / v1.11 (R1).** Code that
  violates a `!` contract inside a `return` operand, or inside the body of a
  function literal, was not reported and is now. One false positive goes away
  (the shadowed closure parameter above).
  The fix is the same as anywhere else: pass a non-nil value, or remove the `!`.
- Code with no `!` produces byte-identical output: a differential run of v1.12.0
  against this release over 582 files (the 56 `.gon` files of the three
  repositories and 526 standard-library files), text and `--json`, found **0
  differences**. That means none of the repositories' own `.gon` code violates a
  contract in a `return`; it does not measure what other annotated code would
  report.

## [1.12.0] — 2026-11-16

### Added

- **Directory form for `gon transpile` and `gon build`** — M9
  (`docs/rfc-transpile-dir.md`). `gon transpile <dir>` and `gon transpile
  ./...` check the directory's `.gon` files as **one package** (the v1.10
  machinery: contract diagnostics plus the Go type check of the whole package)
  and write `<stem>.go` next to each `.gon` **only if the package passes**.
  A package with an error diagnostic or a Go type error writes **nothing**, and
  an existing same-named `.go` is left as it was. Warnings are printed and do
  not block.
  - A `.gon` replaces the `.go` of the same base name; other `.go` files are
    untouched and no stale `.go` is deleted. `*_test.gon` is not transpiled in
    directory mode (tests stay `.go`).
  - With `./...`, packages are transpiled **after the packages of the same
    module that they import**, so a fresh tree with no `.go` at all works; a
    failing package does not stop the others, and only the passing ones are
    written (exit 1 if any failed).
  - `gon build <dir> [go build flags]` = the above, then `go build [flags]
    <dir>`; nothing is forced (no `-o`).
  - A directory with no non-test `.gon` file is exit 2. Mixing a file operand
    with directories is exit 2.
- No new syntax, no new diagnostic code, no `.gna` or protocol change.

### Changed

- **Formatting is done in process with `go/format`** instead of running the
  `gofmt` found on `PATH`. Before, a missing `gofmt`, or one too old to parse the
  source, made `transpile` silently write the **unformatted** source, so the same
  `.gon` could emit different bytes on different machines. The output is the same
  as `gofmt`'s (identical on all 23 non-test sources of this repository), and
  source that does not parse is now an error instead of being passed through.
- `gon version` reports `1.12.0`.

### Compatibility

- **Additive.** A directory operand was an error for `transpile` and `build`;
  the file form is unchanged (exit code, output and emitted `.go` identical on
  56 `.gon` files, v1.11.0 against this release). The only observable change to
  the file form is the formatter case above.

## [1.11.0] — 2026-11-16

### Added

- **Call-site contracts for source-declared methods** — M7
  (`docs/rfc-method-contracts.md`). A `!` written on a **method's** parameter or
  result is now enforced at its callers, like a plain function's. Until now
  only the method's own body was checked (`return nil` into a `!*T` result,
  `p` as a non-nil local); none of the ways to call it was.
  - **GN001** for a literal `nil` (or an ordinary interface value to a `!I`)
    passed to a `!` parameter; a `!` **result** is a non-nil source at the
    immediate use site (`g := b.Get(); g == nil` → **GW001**).
  - Matched through `go/types` **object identity**, never by name: a direct
    call, a value-receiver call, a method expression (`(*T).M(x, nil)`, with the
    receiver offset), a call **promoted through embedding**, a call **through an
    interface** (the interface's own `!` applies; an implementing method need
    not repeat it), and a generic receiver or a method with its own type
    parameters (through `Origin()`).
  - Scope is the files checked together: the file in file mode, **every file of
    the package** in package mode (v1.10).
- No new syntax, no new diagnostic code, `.gna` schema stays **1**.

### Compatibility

- **Possibly breaking, in the same sense as v1.8 / v1.9.** Code that writes `!`
  on a method parameter or result and then contradicts it at a call site was
  not reported before and is now (GN001 / GW001). The fix is the same as for a
  plain function: pass a non-nil value, or remove the `!`.
- Code with **no `!` on any method** produces byte-identical output: a
  differential run of v1.10.0 against this release over 582 files (the 56
  `.gon` files of the three repositories and 526 standard-library files), text
  and `--json`, found 0 differences. None of those files annotates a method, so
  the run shows no regression, not what the new diagnostics find in real
  annotated code (`docs/rfc-method-contracts.md` §14).
- **A method value carries no contract** (`f := b.Set; f(nil)` is not
  checked), and **receiver contracts** (`!` on the receiver) are not part of
  this release (`.gna` `receivers:` stays reserved). Both are documented
  limits, not diagnostics.
- A source declaration **without any `!`** is treated as absent, so a `.gna`
  `methods:` entry for a local type keeps working exactly as before; when the
  declaration does carry a `!`, it wins.

### Changed

- `gon version` reports `1.11.0`.

## [1.10.0] — 2026-11-15

### Added

- **Package-aware checking** — M8 (`docs/rfc-package-check.md`). `gon check`
  and `gon vet` accept a **directory** (`gon check ./internal/foo`) or a
  `./...` pattern and check it as one package: the directory's `.gon` files are
  type-checked together in their real location (via `go/packages`, with each
  file's clean source overlaid at its real path), declaration contracts
  (function parameters and results, struct fields) are shared across the files,
  and each diagnostic is reported against its own file. `--json` is still one
  Diagnostic Protocol v1 document; the schema is unchanged.
  - A `.gon` file **replaces the `.go` file of the same base name** (the one
    `gon transpile` emits next to it); other `.go` files of the directory are
    loaded as they are; `*_test.go` and `*_test.gon` files are excluded (a
    directory holding only `*_test.gon` files is exit 2); build constraints apply.
  - A Go type error in one file does not stop the other files from being
    checked: contract diagnostics are printed first, then the type errors, then
    the process exits 1. With `--json` the document still holds only Protocol v1
    diagnostics, the type errors go to stderr, and the exit code is 1 when the
    package does not type-check. (Single-file `--json` behaves the same; see Fixed below.)
  - `./...` skips `testdata`, `vendor` and names starting with `_` or `.`, as
    the `go` tool does. A directory without `.gon` files is exit 2.
- No new syntax, no new diagnostic codes, `.gna` schema stays **1**.

### Compatibility

- **Additive.** A **file** operand behaves as before (one exception, below: `--json` on a Go type error now exits 1); a directory
  operand used to be rejected (`input must be a .gon file`). Verified with a
  differential run of `main` against this release over every `.gon` file in the
  three repositories (file operand, text and `--json`) and a 540-file standard
  library corpus: identical output.
- A folder of independent programs (several files each declaring `main`) is
  *not* a package unless it is named as one; name its files individually.
- Contracts of **imported** packages are still read from `.gna`, for module-local
  packages too. Reading a module-local package's contracts straight from its
  `.gon` sources is a later RFC.

### Changed

- `gon version` reports `1.10.0`; the usage text mentions directory operands.

### Fixed

- **`gon check --json <file.gon>` exited 0 on a Go type error.** A file whose
  only problem was a Go type error produced `{"schemaVersion":1,"diagnostics":[]}`
  and exit 0, so a caller that checked only the exit status saw a file that does
  not compile as a success. It now exits 1, with `gon: Go type error: …` on
  stderr and an unchanged Protocol v1 document on stdout (a Go type error is not
  a Diagnostic). This matches Diagnostic Protocol v1 §7 as clarified in the same
  release: exit status and the `diagnostics` array are related but not
  equivalent. Human output is unchanged.

## [1.9.2] — 2026-11-14

### Fixed

- **A method could overwrite the contract of a same-named function or of a
  method on another type.** The tables behind call resolution (`funcParams`,
  `funcReturns`) were keyed by the bare declaration name, for plain functions
  and methods alike, and the `return` check inside each body read the same
  table. The declaration seen last won, which produced false positives on the
  plain function:

  ```go
  func Make() *T { return nil }          // GN001 "cannot return nil …" — wrong
  func (b *Box) Make() !*T { … }
  Put(nil)                               // GN001 on a plain func — wrong
  m := Make(); if m == nil {}            // GW001 on a plain func — wrong
  ```

  and silently lost a contract in the other order. Methods no longer enter the
  name-keyed tables (a bare identifier can only name a plain function), and a
  body's `return` contract is read from its own declaration. Present since the
  tables were introduced.

### Changed

- `gon version` reports `1.9.2`.

### Compatibility

- **Removes false positives** on a plain function whose name is shared with a
  method that carries a `!`.
- **Can newly report GN001 in a method body.** A method with a `!` result whose
  `return nil` was previously masked by a later same-named declaration is now
  checked. This is the documented contract being applied as written.
- Call-site contracts for source-declared methods are still **not** tracked
  (a separate, open design question); this release only stops methods from
  corrupting the function tables.

## [1.9.1] — 2026-11-14

### Fixed

- **Official release binaries could not check a file outside a module.** On a
  file whose folder has no `go.mod` above it, `gon check` failed with
  `gon: Go type error: could not import fmt … ($GOROOT not set)`. Release
  binaries are built with `-trimpath`, which leaves `go/build`'s GOROOT empty;
  the standalone importer used for such files then had no standard library.
  Gon now fills GOROOT at start-up, from the `GOROOT` environment variable if
  set, otherwise from `go env GOROOT`. Present in every release binary
  (verified on v1.7.0, v1.8.1 and v1.9.0). Files inside a module, and binaries
  built without `-trimpath`, were not affected. A regression test builds a real
  `-trimpath` binary and runs it on such a file with `GOROOT` unset.

### Changed

- `gon version` reports `1.9.1`.

### Compatibility

- No change to diagnostics. Only a path that previously failed outright now
  works. It still needs the `go` command on `PATH` when `GOROOT` is not set,
  as module files already did.

## [1.9.0] — 2026-11-14

### Added

- **Generic `.gna` and external generic contract application** — M5b
  (`docs/rfc-generic-gna.md`). No new `.gna` syntax; schema stays **1**.
  - **Explicit instantiation resolves like inference.** `pkg.F[T](…)`,
    `pkg.Box[T]{…}`, `new(pkg.Box[T])` and a method on an instantiated
    receiver now apply the same `.gna` entry as the inferred form. Before,
    `slices.Clone(nil)` was reported and `slices.Clone[[]int](nil)` was not.
  - **Every `!` flag is validated against the symbol's origin signature**
    (`go/types`, before instantiation): valid only on a nilable kind
    (pointer, slice, map, channel, function, interface, `unsafe.Pointer`) or
    a type parameter whose constraint restricts it to nilable kinds. An
    invalid flag is **GN003** and **only that flag is dropped** — the
    position becomes ordinary and the entry's other positions keep their
    contract. Applies to `params`, `results` and `types:` fields, to generic
    and non-generic symbols alike, and to type parameters a method declares
    itself (Go 1.27). Arity mismatch still drops the whole entry.
  - **`!` inside a `.gna` type-argument list** (`"Box[!*T]"`,
    `"Box[[]!*T]"`) is a load error — the `.gna` mirror of the v1.8 source
    rule.
- No new diagnostic codes.

### Fixed

- **`import "io"` produced three false GW004 warnings** (`Reader.Read`,
  `Writer.Write`, `WriterTo.WriteTo` "which the package does not provide").
  Annotated interface methods were looked up in the method set of a pointer
  to the interface, which is empty. Present since v1.5; found by the
  bundled-annotation audit added in this release.

### Changed

- `gon version` reports `1.9.0`.
- The bundled `extlib` reference annotation claimed `"!string"` for
  `Take(s string)`; `Take` now takes `*string` and the claim is `"!*string"`.
  About ten test fixtures that used `"!string"` as a placeholder were
  rewritten the same way.

### Compatibility

- **Possibly breaking, by design (RFC X9), shipped solo per R1:**
  - A `.gna` `!` over a non-nilable kind (`"!string"` on a `string`
    parameter) or a non-nilable type parameter used to be accepted silently
    and is now GN003 with that flag dropped. This is the rule
    `gna-spec-v1.md` has stated since v1.6. **Migration:** correct the type,
    or delete the `!`.
  - A call or literal through an *explicit* instantiation of an external
    generic that violates a `.gna` contract is newly reported (the inferred
    form already was).
  - `"Box[!*T]"` and `"Box[[]!*T]"` in a `.gna` string are now load errors.
- **Unchanged:** `.gna` schema, source-level behaviour, diagnostics for code
  that imports no annotated generic symbol. Differential run of v1.8.1 vs
  v1.9.0 over 46 existing `.gon` files: identical output.

## [1.8.1] — 2026-11-14

### Changed

- **Build minimum raised to Go 1.27.0** (`go.mod`, CI, release workflow).
  Gon parses `.gon` with the `go/parser` of the toolchain that builds it;
  Go 1.27 accepts methods with their own type parameters
  (`func (b Box[X]) Map[Y any](…)`), earlier toolchains reject them at parse
  time. With one build minimum every Gon binary now behaves the same.
- `gon version` reports `1.8.1`.

### Compatibility

- **No change to diagnostics or to accepted/rejected programs**, apart from
  source that uses generic methods, which was previously a parse error.
- **Building from source needs Go 1.27.0+.** `go install …@v1.8.1` works from
  any Go that can auto-download toolchains (Go 1.21+, `GOTOOLCHAIN` not set to
  `local`); release binaries need no Go at all.
- The Go installed on a *user's* machine is not constrained: with the user's
  `go` forced to 1.21.13, 1.22.12, 1.23.12, 1.24.7, 1.25.0, 1.26.0 and 1.27.0
  the same file produced identical diagnostics. (Observed, not a support
  guarantee; CI does not yet run this matrix.)
- Generic-method contracts: body-level checks work (G2 on method type
  parameters, GN001 on returns); call-site contracts for methods remain
  untracked for all receivers — see the roadmap note.

## [1.8.0] — 2026-11-14

### Added

- **Generic Semantics** — M3 (`docs/rfc-generic-semantics.md`). Contracts are
  attached to a *declaration position*, never to a type argument:
  instantiation substitutes types and neither adds, removes, nor carries a
  `!`.
  - **`!X` on a type parameter** is valid only when `X` is a *nilable type
    parameter* — some element of its constraint is a non-empty union whose
    every term has a nilable underlying kind (`~*T`, `~[]E`, `*A | *B`,
    `interface{ ~int | ~*T; ~*T }`). `X any`, `comparable`, method-only and
    non-nilable constraints are **GN003**. `var v !P` with no initializer
    (nilable `P`) is **GN002**.
  - **Field contracts survive instantiation**: `Box[T]{}`, `Box[T]{v: nil}`,
    `var a Box[T]`, `Box[Box[T]]{}` are checked against `Box`'s declaration
    (GN002 / GN001 / GW001).
  - **Call contracts resolve through explicit instantiation**:
    `NN[T](…)` now applies `NN`'s parameter and result contracts, like the
    already-working inferred form `Must(x)`.
  - **`!` inside a type argument** (`Box[!*T]`, `F[!*T]()`) and **inside a
    constraint** (`~!*T`, `interface{ ~[]!*T }`) are **GN003** (reserved).
- No new diagnostic codes; `.gna` schema stays **1**.

### Fixed

- **Diagnostic order was nondeterministic.** Missing-required-field GN002s
  were emitted by iterating a Go map, so the order varied run to run
  (observed since v1.7.1: 7 distinct outputs in 12 runs of one file). Local
  struct fields are now reported in declaration order; `.gna` `types:` fields
  in alphabetical order. Diagnostic *content* is unchanged.
- `!` on an element type written in a composite-literal *expression*
  (`_ = []!int{}`) was accepted; it is now GN003 like the declaration form.

### Changed

- `gon version` reports `1.8.0`.
- The preprocessor strips `!` after `~`, after `[` before a type-only token
  following an identifier, and after `,` inside `[…]`, so the reserved
  positions above surface as GN003 rather than a Go parse error. `m[!ok]`
  indexing is unchanged.

### Compatibility

- **Possibly breaking, by design (RFC G11).** Rejected where v1.7 accepted:
  `!X` for a non-nilable type parameter `X`; `!` in a type argument or
  constraint. Newly reported on code that already violated a documented
  contract: zero/nil construction of an instantiated generic struct, a nil
  argument to an explicitly instantiated `!`-parameter.
- Unchanged: instantiations of **external** generics (`pkg.F[T]`) — generic
  `.gna` application remains M5b (v1.9). Source-declared **method** contracts
  remain untracked for generic and non-generic receivers alike; generic
  interfaces follow the non-generic rules (v1.4 D5). See RFC §13.1.

## [1.7.1] — 2026-11-13

### Fixed

- **Untyped local `var x = <expr>` initializers were never checked.** In the
  no-explicit-type branch of a local `var` declaration the initializer
  expressions were not walked, so composite-literal contracts (element `!`
  GN001 / GN002, and struct field contracts) were silently skipped for
  `var arr = [3]!*T{2: p}` while `arr := [3]!*T{2: p}` and package-level
  `var` were reported. Initializers are now checked like every other
  declaration form.

### Changed

- `gon version` reports `1.7.1`.

### Compatibility

- Strictly a bug fix: it can surface GN001 / GN002 on code that violated an
  already-documented contract but was previously missed.

## [1.7.0] — 2026-09-07

### Added

- **Element-Contract Construction** — M2b
  (`docs/rfc-element-contract-construction.md`). `!` in **element / value
  position** is now activated: `[]!*T`, `[N]!*T`, `map[K]!*V`, `[]!I` — "a
  slice/array/map whose elements (or map values) are non-nil". It is a
  **construction-time** obligation, not a lifetime invariant of the
  container: after the value exists, `s[i] = nil`, `append`, and map
  assignment are ordinary Go and are not tracked.
  - **Explicit `nil` written as an element / map value under an element `!`
    is GN001** — `[]!*T{nil}`, `map[string]!*T{"k": nil}`. Ordinary
    expressions (including calls that may return nil) are accepted,
    conservatively, exactly as for outer `!` (Type Coverage C4).
  - **A fixed-array literal that leaves a `!` nilable element index at its
    zero value is GN002** — one diagnostic per literal. Coverage is by
    index: `[3]!*T{x}`, `[3]!*T{2: x}`, and `[3]!*T{0: x, 2: x}` are each
    GN002; `[...]!*T{x}` (inferred length) never is.
  - **Malformed element `!` is GN003** — on a channel element (`chan !*T`),
    on a map **key** (`map[!*K]V`, deferred), or on a non-nilable element
    kind (`[]!int`).
  - The outermost-binding rule is unchanged and compositional: `![]!*T`
    constrains both the slice and its elements; a leading `!` still binds
    only the outermost constructor.
- **`.gna` type strings** accept element `!` (`"[]!*T"`,
  `"map[string]!*Service"`, `"[8]!*Slot"`). The recorded flag still
  reflects only the outermost `!`. An `!` on a channel element remains a
  load error.

### Changed

- `gon version` reports `1.7.0`.
- `gon fmt` preserves element `!` in place across the format round-trip
  (no change needed — re-insertion is offset-driven).

### Compatibility

- **Non-breaking.** Every new diagnostic fires only on syntax that v1.6
  rejected outright (element `!` was GN003 / a parse error / a `.gna` load
  error). Programs valid under v1.6 remain valid.
- `.gna` semantic schema remains **1** (I7) — only the acceptance of a
  previously-reserved string form changes.
- Older `.gna` tooling built against v1.6 may still reject the newly legal
  element forms; consumers that re-validate `.gna` should update.

## [1.6.0] — 2026-09-06

### Added

- **Type Coverage** — M1b (`docs/rfc-type-coverage.md`). `!` now has a
  single, specified meaning across every nilable Go kind: it constrains the
  **reference value** (slice header, map, channel, function value, pointer)
  to be non-nil, and says nothing about length, contents, emptiness, or
  channel state — the same boundary `!I` draws for interfaces (v1.4).
  - **`var x !S` with no initializer is now GN002** for a nilable reference
    kind (`![]T`, `!map[K]V`, `!chan T`, `!func(…)`, `!*T`, and named types
    / aliases whose underlying kind is one of those). This closes a
    pre-existing gap in which `var p !*T` was silently accepted. Interface
    types are excluded (owned by M1a). An explicit non-nil initializer
    (`make(...)`, a composite literal, a function literal/name) is accepted;
    `= nil` is GN001.
  - **`!` on a non-nilable type is now GN003.** Writing `!` on a struct,
    array, or basic type — directly or through a named type / alias
    (`type Point struct{…}` → `!Point`) — is a malformed contract.
  - **`x.(!T)` for any assertion target is now GN001.** v1.4 locked this for
    interface targets and deferred concrete ones; v1.6 adopts the amendment
    so `x.(!*T)` / `x.(![]T)` are rejected too. Assertions never establish a
    non-nil guarantee.
  - Specified and regression-tested (previously accidental) behaviour: a
    literal `nil` into any `!` reference position is GN001; a `![]T` /
    `!map` / `!chan` / `!func` **field** left at zero is GN002, `f = nil` is
    GN001, and the selector is a non-nil source; `append`, reslice,
    conversion, and assertion results are ordinary and never carry `!`; the
    zero-value containment walk still stops at every slice/map/chan/func
    boundary.

### Changed

- `gon version` reports `1.6.0`.
- **`.gna` type strings:** a leading `!` binds only the outermost type
  constructor. An `!` in element position (`"[]!*T"`, `"map[string]!V"`) is
  now rejected at load time (reserved for M2b) instead of being silently
  ignored.

### Compatibility

- `.gna` schema remains **1**. `"![]T"`, `"!map[K]V"`, `"!func(…)"` were
  always legal strings; their semantics are now defined.
- New rejections vs v1.5: bare `var x !S` (nilable kind, no initializer) →
  GN002; `!` on a non-nilable type → GN003; `x.(!T)` concrete target →
  GN001; element-position `!` in a `.gna` string → load error. Code that
  does not annotate a reference-value type with `!` is unchanged.
- Solo release per roadmap R1; M2b (element-contract construction) remains
  v1.7.

## [1.5.1] — 2026-09-06

### Fixed

- **`gon check` / `gon vet` — spurious "Go type error: could not import" for
  module-local imports.** The post-check Go re-validation used the
  GOPATH/GOROOT importer, which cannot resolve a package that only exists in
  the enclosing module. A `.gon` file that imported a sibling package in its
  own module (the normal shape for v1.5 external `.gna` contracts) always
  failed with `could not import <pkg>` and exit 1, even when the code was
  well-typed. Re-validation is now module-aware: when the file lives in a
  module it is type-checked against the real module graph (matching the
  checker's own resolution); standalone single-file inputs keep using the
  GOPATH/GOROOT importer.

### Changed

- `gon version` reports `1.5.1`.

### Compatibility

- No semantic change. Checker behaviour, diagnostic codes, severities, and
  Diagnostic Protocol v1 are unchanged from v1.5.0. `.gna` schema remains **1**.

## [1.5.0] — 2026-09-06

### Added

- **Ecosystem Contract Expansion** — M4a + M4b + M5a
  (`docs/rfc-ecosystem-contract-expansion.md`). External `.gna` `types:`
  field contracts are now applied across the package boundary at the same
  three sites as local field contracts.
  - **M4a — non-interface application.**
    - A keyed `pkg.T{…}` literal that writes an explicit `nil` for a `!`
      field is **GN001** (previously silent; GN002 for a *missing* `!` field
      was already emitted).
    - `new(pkg.T)`, `&pkg.T{}`, and `pkg.T{}` are zero-value construction
      sites: a `!` field left at zero is **GN002**, including a `!` field
      **promoted from an embedded external type** (one hop).
    - A selector `x.F` where `x` has external type `pkg.T` and `.gna` marks
      `T.F` as `!` is a **non-nil source**: `x.F == nil` → **GW001**; `x.F`
      into a `!U` target is accepted. The non-nil-source recogniser now also
      accepts `!`-field selectors for local types (previously a gap).
    - `x.F = nil` into an external `!` field is **GN001**.
    - Unkeyed `pkg.T{a, b}` stays behind the firewall — no diagnostic in
      either direction (Gon does not reconstruct external field order).
    - External `types:` resolution is **exact** (import path + type + field);
      the local name-only field heuristic is never used across the boundary.
  - **M4b — interface-typed application.** An external contract position
    (param, result, or `types:` field) whose Go type is an interface carries
    `docs/rfc-interface-semantics.md` semantics: `!I` = interface value
    non-nil; an ordinary interface-typed value into that position is
    **GN001** (D3b); a concrete/typed-nil operand is accepted (D3a).
  - **M5a — `.gna` validation against the real package.**
    - **GN003** — the `.gna` `params`/`results` count for a resolved
      function or method must equal the Go signature's (a variadic final
      parameter counts as one). On mismatch the entry is **dropped** (its
      `!` flags no longer apply) so a stale annotation cannot shift a claim
      onto the wrong argument.
    - **GW004 (new code, warning)** — a `.gna` key under `functions:`,
      `methods:`, or `types:` that names a symbol the package does not
      provide. `methods:` validation uses the full `go/types` method set, so
      methods promoted from an embedded field are accepted.
    - Validation is best-effort (only for packages `go/types` resolved) and
      reports each condition **once per annotated symbol per run**.

### Changed

- `gon version` reports `1.5.0`.

### Compatibility

- `.gna` schema remains **1** — no file-format change.
- One new diagnostic code: **GW004** (warning; contributes exit 0).
- **Possibly breaking** in three narrow ways, each surfacing a
  previously-silent defect: a `.gna` with the wrong arity now emits GN003
  (was: silently shifted contract); a `.gna` naming a missing symbol now
  emits GW004; code that writes explicit `nil` into — or relies on flow
  reasoning about — an external `!` field now emits GN001/GW001.
- Code importing only unannotated packages, or correct `.gna` files used
  correctly, is unaffected.
- Still no type coverage, no generics, no flow-sensitive nilability, no
  dynamic-value tracking. `receivers:` remains parsed and reserved (no
  call-site effect). `--strict` is deferred to a follow-on.

## [1.4.1] — 2026-09-06

### Fixed

- **`gon fmt` mis-placed `!` on re-insertion.** The formatter stripped `!`,
  ran `go/format`, then re-inserted `!` before the *Nth textual occurrence*
  of each type name. When one type appeared as both `!T` and `T` in the same
  file (common with v1.4 interface contracts — an ordinary `I` value flowing
  into `!I`), every `!` landed on the wrong occurrence: a silent semantic
  corruption of the source.
- Re-insertion now walks the clean and formatted **token streams** in
  lockstep (comments and semicolons dropped; a `go/format` trailing-comma
  change is resynced), so the Nth marked type token maps to its exact
  counterpart regardless of textual repetition. If the streams cannot be
  aligned, `gon fmt` returns an error and leaves the file untouched instead
  of writing a corrupted result.

### Changed

- `gon version` reports `1.4.1`.

### Compatibility

- No semantic change. Diagnostic codes, severities, checker behaviour, and
  Diagnostic Protocol v1 are all unchanged from v1.4.0.
- `.gna` schema remains **1**.
- A file that `go/format` leaves byte-identical now round-trips through
  `gon fmt` unchanged.

## [1.4.0] — 2026-09-05

### Added

- **M1a — Interface non-nil contracts** (`docs/rfc-interface-semantics.md`).
  `!I` means the *interface value* is non-nil; it never constrains the
  interface's dynamic value.
  - **D3a** — a concrete/typed value assignable to `I` satisfies `!I`, even
    when it is itself typed-nil.
  - **D3b (new rejection)** — an ordinary interface-typed value cannot
    satisfy `!I` (GN001), unconditionally. An explicit `!= nil` check does
    not narrow it. Enforced at `var` init, plain assignment, `return`, and
    `!I` call arguments.
  - **D3c** — `nil` literal → `!I` is GN001 (unchanged path).
  - **D3d / D4** — an existing `!I` binding, or a result declared `!I`,
    satisfies `!I` and is a non-nil source at the call site — but only for
    the **same** interface type (`types.Identical`). `!ReadCloser` is not a
    `!Reader` source and vice versa: `!` does not propagate across an
    embedded/embedding interface (§3.7). Enforced with the resolved target
    type at all four sites: `var` init, plain assignment, `return`, and
    `!I` call arguments.
  - **D6a** — `x.(!I)` (interface assertion target) is rejected with GN001
    instead of a parse error; the preprocessor now recognises the `!` in a
    type-assertion target. `x.(!*T)` (concrete) is left for a later RFC.
  - **D6c** — an explicit conversion `I(x)` has interface static type and
    cannot satisfy `!I`; the checker does not look through the conversion to
    the concrete operand.

### Changed

- `gon version` reports `1.4.0`.

### Compatibility

- No `.gna` schema bump (schema remains **1**). `!` on interface types was
  already valid syntax; this release only defines its semantics.
- Existing GN001/GN002/GW001/GW002/GW003 codes and severities preserved.
- The only new rejection is ordinary `I` → `!I` (and `nil`/`x.(!I)` in the
  same position). Code that does not put a `!` on an interface type is
  unchanged.
- Still no type coverage, no generics, no flow-sensitive nilability, no
  dynamic-value tracking.

## [1.3.0] — 2026-08-19

### Added

- **M2a construction completeness**
  - `new(T)` is a zero-value construction site when `T` is a local struct (GN002).
  - Unkeyed composite literals use declaration order from the *local* struct AST only.
  - External (`SelectorExpr`) types remain keyed-only + `.gna` (M4 firewall).
  - Unified construction entry points in `internal/checker/construction.go`.
- **ContractTrace** — first-class diagnostic data on GN001/GN002 (wire `String()` unchanged).
- **GW003** — redundant type-assertion warning on declared `!T` identifiers only.
- **`gon fmt`** — format Gon source in place.
- **`gon lsp`** — minimal stdio LSP.

### Changed

- `gon check` remains canonical; `vet` stays a compatibility alias.
- `gon version` reports `1.3.0`.

### Compatibility

- No `.gna` schema bump (schema remains **1**).
- Existing GN001/GN002/GW001 codes and severities preserved.
- Scope firewall: no interface `!I`, no type coverage, no generics, no flow-sensitive nilability.

## [1.2.1] — 2026-08-18

### Fixed

- **Preprocessor: `!` in multi-result function signatures.** Local forms such
  as `func Open() (!*string, error)`, `func Open() (*string, !error)`, and
  `func F(a !*T) (!*U, error)` are recognized as type modifiers. Parameter
  and parenthesized result lists (including interface methods) are tracked so
  unary `!` in expressions (`f(a, !b)`, `(!flag)`) is not stripped.

### Compatibility

- No checker semantics change relative to v1.2.0.
- Field contracts and return-value contracts unchanged.
- `.gna` schema remains **1**.

> Gon v1.2.1 is a preprocessor bugfix so valid local multi-return `!`
> syntax works as intended since v1.1.

### Changed

- `gon version` reports `1.2.1`.

## [1.2.0] — 2026-08-17

### Added

- **Field contracts.** A `!T` field is an invariant of its declared storage
  location. Enforced at three local sites only:
  - **Construction (GN002):** zero-value containment walk over struct,
    embedded, fixed array, and anonymous types; stops at every indirection
    boundary (`*T`, `[]T`, `map`, `chan`, `interface`, `func`).
  - **Mutation (GN001):** explicit `nil` assigned into a `!T` field
    (`s.Client = nil`). Ordinary values remain accepted (conservative).
  - **Selector (non-nil source):** selecting a `!T` field yields a non-nil
    source for immediate use (GW001 on nil comparison).
- **`.gna` `types:` section.** External packages may declare field contracts:
  ```yaml
  types:
    Config:
      fields:
        Client: "!*http.Client"
  ```
- Spec: [docs/rfc-field-contracts.md](docs/rfc-field-contracts.md).

### Compatibility

- `.gna` schema remains **1** (no format change; `types:` was already
  syntactically open under schema 1).
- Programs accepted by v1.1 remain accepted unless they construct or mutate
  a value that violates a newly annotated `!` field.
- No flow analysis, no path sensitivity, no reconstruction of object state.
- Ordinary value into `!T` field remains accepted.

> Gon v1.2 makes `!T` fields storage invariants checked at construction,
> mutation, and selector use — still local and non-flow-sensitive.

### Changed

- `gon version` reports `1.2.0`.
- Scope document updated for v1.2 semantics.

## [1.1.0] — 2026-08-17

### Added

- **Return-value contracts.** An explicitly annotated `!T` result position
  (in `.gna` or a local Gon signature) becomes a non-nil source at its
  immediate use site (`:=` or `var` without an explicit type). Observable via
  GW001 on nil comparison.
- Spec: [docs/rfc-return-value-contracts.md](docs/rfc-return-value-contracts.md).

### Compatibility

- `.gna` schema remains **1** (no format change).
- Ordinary (unannotated) values assigned to `!T` remain accepted.
- No flow analysis, no conditional contracts, no propagation through
  conversion / type assertion / assignment from names.
- Explicit type on a binding always wins over a return contract.

> Gon v1.1 adds explicit return-value contracts without introducing flow
> analysis. Annotated `!T` return positions become non-nil sources at their
> immediate use sites; existing ordinary-value acceptance remains unchanged.

### Changed

- `gon version` reports `1.1.0`.
- Scope document updated for v1.1 semantics.

## [1.0.0] — 2026-08-16

Initial public release.

- Local non-flow-sensitive nilability checks (`!T`).
- External packages via `.gna` + module-aware `go/packages`.
- Conservative reference annotations for `io` and `os`.
