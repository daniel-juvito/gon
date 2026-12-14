# RFC: Binding by inference (Part B) with `gon convert`

**Status: ACCEPTED as a design decision (2026-11-27, the owner). Release A (`gon convert`) is IMPLEMENTED (PR #103) and RELEASED in v1.25.0 (2026-11-28); Release B (the binding) is IMPLEMENTED (PR #107) and RELEASED in v1.26.0 (2026-11-28).** The proposal of the owner (Part B in full, plus a migration tool), with the owner's five answers of §8 recorded there. The acceptance is a design decision only: it is not approval to implement, to merge or to release; the implementation of `gon convert` (Release A, since merged) and, later and alone, of the binding (Release B) each need their own go-ahead, and the release numbers and dates are the owner's.
**Amended by** `docs/rfc-part-b-reassigned.md` (accepted 2026-12-14, implemented in #141): a local is bound only when no use breaks it, a written `(!T)(e)` is never demoted, and `gon convert` is optional.
**Amends / continues:** `docs/rfc-explicit-nonnil-conversion.md` (Part B: C12 to C15, §6.6, §6.8, §9 I2, OQ 9 and 10) and its amendment A2
(an ordinary flow into a `!T` slot is GN001, released in v1.22.0). Related: `docs/backlog.md`,
`docs/measurements/partb-initial/`, `docs/measurements/partb-followup/`.
**Measured against:** gon v1.22.0 (`main` ca5bd18), `gon-examples@6f838d4`, `gon-vscode@9ab196a`.

## 1. Summary

Part B binds a local variable `!` (by `:=` or by `var x = e` with no written type) from the structural form of its initialiser (`x := make(...)`, `&T{}`, `new`, a literal, a function literal,
`append` with elements): the initialiser is certainly non-nil, so the variable is a non-nil source and flows from it into `!T` slots need no
conversion. Part B was left open because, after A2, the binding **breaks correct Go** whenever the variable is later reassigned to something nilable
(`buf = nil`, `p = p.next`, `x = f()`): the follow-up audit counted 1% to 3% of such bindings in ordinary Go.

This RFC keeps Part B as written in §6.8 and adds what makes it safe to adopt:

1. **`gon convert`**, a migration tool that rewrites `x := e` to `x := (T)(e)` exactly where the binding would break the code, so that the
   variable stays nilable. It is a flow-insensitive, one-pass rewrite per function, and the checker validates its output.
2. **An order of release that needs no flag day**: the tool ships first and is useful on today's Gon, because `x := (T)(e)` is valid Go and
   changes nothing today; the binding ships later, alone (R1), when users have had the tool.
3. **One tightening of §6.8**: a local whose address is taken (`&x`) is not bound, because an alias can write `nil`.
4. **A hint in the diagnostic**: the GN001 that Part B adds on a bound local says how to keep it nilable.

`T` stays nilable and `!T` stays non-nil; the meaning of no existing type changes, and no runtime check is added.

## 2. Why now

A2 made the rule one-sided: a value that is not a recognised source cannot enter a `!T` slot without `(!T)(x)`. A recognised source needs no
conversion. The more locals are recognised, the fewer conversions an author writes, which is the direction of the owner ("the more non-nil the
better"). The measured cost of Part B was never the flows it silences (11 flows in `gon-examples`, 0 in `gon`) but the correct code it rejects.
`gon convert` moves that cost from the author's keyboard to a one-time, reviewable, machine-checked rewrite.

## 3. The rule (unchanged from §6.8, with one addition)

This RFC concerns **local variables**, declared in a function body. A package-level `var x = e` is outside it: it is not bound by Part B and the tool does not touch it.

`x := e` and `var x = e` (no written type), with `e` a recognised non-nil source of a nilable kind, bind `x` `!`, per variable and per position
(§6.8, "New identifiers only" and "Multi-value forms"). On a bound local, `x == nil` is GW001, `x = nil` is GN001, and `x = e'` is a flow into a `!T`
slot: silent for a recognised `e'`, GN001 otherwise (A2).

**Addition P1 (new): a local whose address is taken (`&x` anywhere in its function, closures included) is not bound.** Reason: `p := &x; *p = nil`
makes `x == nil` possible and the GW001 "always false" wrong; for a declared `!` local the hole exists today and is not widened by this RFC.
The test is flow-insensitive and syntactic.

Two ways to keep a local nilable stay as written in §6.8, and both are used by the tool:

- a written type: `var x T = e` (C14);
- a conversion without `!`: `x := (T)(e)`. A conversion without `!` is not a recognised source (§6.6), so `x` is not bound. Unlike `var`, it
  can be written in the init of `for`, `if` and `switch`, and it keeps the scope and the per-iteration semantics of a loop variable (Go 1.22), which
  moving the declaration out of the loop would not.

Checked on gon v1.22.0 (Part B not implemented, so only the Go validity and the conversion's silence): `for p := (*N)(&head); p != nil; p = p.next { ... }`
and `buf := ([]byte)(make([]byte, 8)); buf = nil` produce no diagnostic.

## 4. `gon convert`

### 4.1 What it does

For every function body of the input, find each variable `v` declared by `:=` (or untyped `var`) whose initialiser is a recognised structural form of a nilable
kind (§6.8), and decide, **by syntax and `go/types` objects, in one pass, without following control flow**, whether the binding would break the code:

`v` is **kept nilable** (its initialiser is rewritten to `(T)(e)`) if, anywhere in the function, closures included:

| Use of `v` | Why the binding would break |
|---|---|
| `v = nil` | GN001 |
| `v = e'` where `e'` is not a recognised non-nil source (an ordinary call, a selector, an index, an identifier, a conversion without `!`) | GN001 (A2) |
| `v` on the left of a multi-value assignment `v, ok = ...`, `v, err = f()`, `v = <-ch`, `for v = range` | the value is not a recognised source |
| `&v` | an alias can write nil (P1) |

`v` is **left as it is** (it becomes bound when Part B ships) if every assignment to it is a recognised source (`v = make(...)`, `v = &T{}`), or
`v = append(v, ...)`, or `v = v[a:b]` (C13, C15), and `&v` is never taken. A variable that is never assigned again is the common case (80% to 88% of the
bindings measured).

`T` is the type of `v` printed from `go/types` with the qualifiers of the file's imports. The tool changes the **initialiser only** and keeps the form of the declaration:
`v := e` becomes `v := (T)(e)`, and `var v = e` becomes `var v = (T)(e)` (also inside a `var ( ... )` group). For `a, b := e1, e2` each variable is rewritten on its
own (`a, b := (T)(e1), e2`). The tool never turns a `:=` into a `var` or the reverse.

**Only the identifiers that the declaration declares.** As in §6.8 ("New identifiers only"), a short declaration that also assigns to variables which already exist in the
same scope (`x, err := f()` with `x` declared earlier) declares only the new ones. The tool decides from `go/types` (`Defs` against `Uses`), not from the spelling: an existing
identifier, ordinary `T` or `!T`, is never rewritten and its contract is never changed; an identifier of an inner scope with the same name as an outer variable is a new
identifier and is treated like any other; a blank `_` is never bound. In a declaration that mixes existing and new identifiers, only the new ones are candidates.

### 4.2 What it does not do, and says so

- It does not guess. A case it cannot rewrite is **reported** with its position and left unchanged: a `:=` from a multi-value call whose result position is a
  declared `!T` (`x, err := f()`, which would be bound), a type that cannot be written in the file (an unexported or anonymous type of another package), and any
  use it cannot classify. The exit code is non-zero if a report remains.
- It does not add `!` anywhere. It does not infer `!` for parameters, results or fields, does not touch `!T` declarations, and does not change a `.go` file's
  meaning: `(T)(e)` of an expression already of type `T` is an identity conversion.
- It is flow-insensitive on purpose: it never reasons that "this assignment is not reached", so it may keep a variable nilable that a path analysis would let
  bind. That is the safe side.

### 4.3 Input, output, command (decided, §8)

`gon convert <file|dir|./...>` reads `.gon` sources (the users of v1.22 and later who already wrote `!`) and rewrites them as §4.1 says. **Without a flag it prints the diff and writes nothing**, as `gofmt`
prints without `-w`; `--write` applies the rewrite to the files. The input is `.gon` in place first; reading a `.go` file and renaming it to `.gon` with the rewrite applied is a later mode. Because `gon fmt` and
`gon transpile` write by default, the help text of `gon convert` says so.

### 4.4 Validation

The tool runs the checker on its own output (a built-in `gon check`) and fails if the output has any diagnostic that the input did not have. Positions move when the source is
rewritten, so the comparison does not use raw line and column: the tool keeps the map from each edit (an initialiser wrapped in `(T)( ... )`) to the original range, translates
every diagnostic position of the output back through that map, and compares the code, the severity and the original position. It is idempotent: a second run changes nothing. Both are properties that tests fix (§7).

## 5. Release order (no flag day)

1. **Release A: `gon convert`.** On today's Gon the rewrite is a no-op semantically: `x := (T)(e)` is valid Go and, with no binding, `x` is nilable either way.
   Users run it, review the diff, commit.
2. **Release B: the binding (§3), alone, R1**, with a compatibility paragraph in the CHANGELOG that names the tool and the hint of §6. Code that was converted
   does not change behaviour; code that was not gets the GN001 with the hint.

This is the part of the design that answers "are we going to change other people's code": the tool changes it, on request, visibly, before the rule exists.

## 6. The diagnostic on a bound local

The GN001 that Part B adds on a bound local is worded so that the fix is in the message, as for the `(!T)(x)` hint of A2:

`cannot use value of type S as !U; x was bound non-nil by its initialiser at <position>: declare it with a written type (var x T = ...) or convert the initialiser ((T)(e)) to keep it nilable`

The initialiser's position would be an entry of `relatedInformation`, the optional field that Protocol v1 defines (`docs/diagnostic-protocol-v1.md`, "Related Locations"). Protocol v1 does not require
the checker to produce it, and today's checker does not (the field is a schema with no producer); using it here is a separate decision, and until it is taken the message text carries the
position. Consumers must still not rely on the wording.

## 7. Evidence and test plan

**Measured (scratch, syntax only, by name; upper bounds), `docs/measurements/partb-followup/` and the re-audit after A2:**

| Corpus | Bindings of a recognised form | Kept nilable by §4.1 (error without it) |
|---|---|---|
| `gon` production | 91 | 1 (`x = c.pkg.files`, `method_contracts.go:54`); `goArgs = append([]string{"build"}, args[2:]...)` has a recognised base and stays bound |
| Go 1.24.7 standard library | 5826 | at most 184 (3.2%), of which `x = nil` 12 |
| consul 1.19.2 | 2812 | at most 40 (1.4%) and 38 with `&x` |
| cobra, testify, gin, zap, client_golang | 43, 10, 19, 24, 100 | 1, 0, 0, 0, 1 |

The "at most" figures count `append(spread)` with a recognised non-variable base as an error, which §4.1 does not; the true counts are lower. They are not Gon
sources; they show how Go is written.

**Tests the implementation must have (written before the change, red without it):** the conformance harness gets entries for each row of §4.1 (a rewrite, and a
variable left alone), for the `for`, `if` and `switch` init forms, closures, shadowing (an object of another scope with the same name), generics, multi-value
forms, `&v`, and the reports of §4.2; idempotence and "no new diagnostic" as properties over the whole `testdata/`; mutation tests that only count mutations that
compile (drop the `&v` rule, treat `nil` as a recognised source, ignore closures); the three repositories as a differential run (`gon convert` then `gon check`: 0 new
diagnostics, 0 rewrites in `gon` production but the one genuine site).

## 8. Decisions of the owner (2026-11-27)

1. **The command and its modes:** `gon convert`, `.gon` input in place first and `.go` input later; the default is a **preview** (the diff, nothing written) and `--write` applies it.
2. **P1 (`&x` is not bound): accepted** as an addition to §6.8, as a syntactic check only (no alias analysis), closures of the same function included.
3. **The hint:** the GN001 on a bound local says in its message text how to keep the local nilable (§6). The initialiser position is sent as `relatedInformation` only if the separate decision about a
   producer for that field is taken; until then the message text carries it.
4. **Release order:** the tool first (Release A: `gon convert` alone, no change of the checker), the binding later and alone (Release B, R1).
5. **No `!` is proposed for parameters, results or fields:** the tool only keeps a local nilable where the binding would break correct code. That is outside Part B.

## 9. Alternatives

- **Do not accept Part B.** Authors write `(!T)(x)` or declare the local `!T`. Simplest; the 11 flows of `gon-examples` need a conversion each.
- **Bind only locals that are never assigned again** (80% to 88% of the bindings; no new error on correct code by construction). No tool needed. It binds
  less than this RFC, which binds a variable whose every assignment is a recognised source (about 96% to 97%).
- **Bind everything and let the author fix the errors** (§6.8 as it stands). 1% to 3% of bindings become errors on correct Go with no tool; rejected in the
  re-audit.
- **Default non-nil with a nilable marker** (v2, `docs/backlog.md`). Changes the meaning of `T`; out of scope.

## 10. Limits

Written as a proposal; both releases are implemented since (§11, §12). The measured figures of §7 are syntax-only upper bounds on Go, not Gon, code. The variables that §4.2 cannot rewrite have not been
counted. Users outside the three repositories are not measured.

## 11. Release A as implemented (PR #103)

What the code does, where it is more than §4 said:

- **Operands.** Files, directories and `./...`. A file of a package with several files fails with Go type errors as `gon check file` does; a directory is converted as one package.
- **Gate.** After the rewrite the package is loaded again; the diagnostics are compared by code, severity, line and message (the column moves with an insertion), and a second pass must have no edit. Any difference writes nothing (exit 1).
- **Write.** All files or none: staging files created with `O_EXCL`, a copy of every old content, renames only when everything is staged, restore by renaming the copies back, `INCOMPLETE` plus the name of the copy if a restore fails. A symbolic link is refused. A target whose content or mode changed after it was read is not overwritten.
- **Not covered, stated:** a process that dies mid-write; a change between the last comparison and the rename (no lock); owner, extended attributes, hard links; on Windows only the read-only bit of the mode.
- **Measured on `main` after the merge (c0f83f3):** gon, one rewrite (`internal/checker/method_contracts.gon:52`); `gon-examples@455eb05` none; `gon-vscode@83f9ebf` `.gon` fixtures none. This is an application of the tool, not the §7 corpus measurement of Part B.
- **Tests.** Unit tests of the plan (`internal/checker/convert_test.go`), CLI tests including the failure paths (`cmd/gon/convert_test.go`); mutations of each rule were run and each was caught except two equivalent ones.

## 12. Release B as implemented (PR #107)

- **The rule** is §3 as written, in `internal/checker/binding.gon`: the binding happens where the local is defined (`:=` one to one, untyped `var`), by the structural form of the initialiser, for a pointer, slice, map, channel or function
  kind; an interface is not bound (D3 governs it), nor is anything without type information. P1 is syntactic: any `&x` of the variable in the file, closures included.
- **The recognised set** grew with the binding, for every flow: `append` (C13: an explicit element makes it a source; a spread or a single argument keeps the recognition of its base) and a slice expression of a recognised base (C15).
- **The hint** of §6 is in the message of the GN001 for `x = nil` and for an ordinary value assigned to a bound local. A tuple assignment into a bound local is GN001 without the hint, and a `range` assignment into one is not reported.
- **`gon convert`'s gate** changed (§4.1 said "the checker validates its output"): the rewritten package must add no diagnostic and lose none except those that the binding gave to the locals the plan rewrote (the plan lists them and where it
  inserts text, so that a position in a hint can be moved by the insertions and compared exactly). A GW001 is matched by name only; that is a stated limit.
- **Measured on `main` against v1.25.0:** `gon`, one new GN001 (`method_contracts.gon:54`), converted by the tool; `gon-examples`, 11 GN001 fewer in four examples and one true GW001 more (`type-coverage`); `gon-vscode` fixtures, `genericgna` 5 GN001
  to 3. No new error on any of the three repositories.
- **Tests.** `internal/checker/binding_test.go`; the conformance entries PB-01 to PB-04 (GW-B-01 and CV-BIND-01 now describe Part B); the gate in `cmd/gon/convert_test.go`; mutations of the binding and of the gate were run, and each was caught except
  equivalent ones (the guards on the arity of a single call).

