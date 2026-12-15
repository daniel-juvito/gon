# RFC: Part B binds only the locals that stay non-nil

**Status: ACCEPTED as a design decision (2026-12-14, the owner), with the five recommended answers of §8.** The acceptance is a design
decision only: the implementation, the merge and the release each need their own go-ahead, and the release number and date are the owner's.
**Implemented in #141** (R1 to R3; `RB-*` enabled, `RB-CHAIN-02` added); released in v1.31.0.
**Amends:** `docs/rfc-part-b-binding-and-convert.md` §3 (the rule), §6 (the hint) and §9 (the alternative "bind everything and let
the author fix the errors", which §3 still is for a local that is reassigned). Related: `docs/backlog.md`, `testdata/conformance/part_b_reassigned.txtar`.
**Measured against:** gon v1.30.0 (`main` 8572ac0), `gon-examples@6a9efa3`, `gon-vscode@c2ca458`.

## 1. Summary

Today Part B binds a local `!` from the form of its initialiser (`x := make(...)`, `&T{}`, a literal) and then reports GN001 on every later
assignment of a value that is not a recognised source (`x = nil`, `x = f()`, `x, err = f()`). `gon convert` was meant to remove those errors before
adoption by writing `x := (T)(e)`. In practice, correct Go copied to `.gon` meets the errors first, and the most common form of them is one that
`gon convert` refuses to rewrite (§2.2).

This RFC moves the decision that `gon convert` already makes into the checker:

- **R1.** A local is bound by inference only when no use of it breaks the binding: no assignment of `nil` or of a value that is not a recognised
  source of its own type, no multi-value, comma-ok or `range` assignment into it, no `&x`. This is exactly the plan of `gon convert`
  (§4.1 of the Part B RFC, `PlanConvert`): flow-insensitive, per variable object, closures included, iterated to a fixpoint so that a local
  initialised from a demoted local is not bound either. A local that a use breaks is an ordinary nilable local, as if `gon convert` had rewritten it.
- **R2.** An initialiser that is a written claim, `x := (!T)(e)`, is never demoted: the author wrote the `!`, so `x = nil` and `x = f()` stay GN001
  and `x == nil` stays GW001.
- **R3.** When a value that is such a demoted local flows into a `!T` slot, the GN001 says why the local is nilable and names the use that kept it so.

`T` stays nilable and `!T` stays non-nil. No declared contract changes: `var x !T`, parameters, results, fields, return-value contracts and
P1 (`&x`) are as today. No new diagnostic code.

## 2. Why

### 2.1 The field report

The owner scanned **33 private production repositories** (2,476 non-test `.go` files, each copied to `.gon`, `gon check --json ./...`, gon v1.29.0).
18 were clean. Every one of the **28 GN001** in the other 12 came from Part B: a local initialised with `make(...)`, `&x` or `&T{}`, or a composite
literal, then reassigned on a later branch from an ordinary call. There was no GW001.

| Pattern | Count | Minimal form (written for this RFC) |
|---|---:|---|
| `[]byte` from `make`, then a multi-value assignment from a call | 9 | `pt := make([]byte, n); pt, err = unpad(pt)` |
| pointer from `&x.f` or `&T{}`, then reassigned from a call | 9 | `pkg := &o.Pkg; if c { pkg, err = get(id) }` |
| slice literal or `make`, then reassigned from a call | 8 | `o := []string{"a"}; if c { o = names() }` |
| map literal, then reassigned from a call | 2 | `m := map[string]string{}; if c { m = extract(s) }` |

None of these is a nil bug: the Go code never meant the local to be `!`. On a repository that is starting to adopt gon, each is work for the author,
not a finding.

### 2.2 `gon convert` cannot remove the most common form

Measured on v1.30.0 with the minimal forms of §2.1 (`RB-TUPLE-01`, `RB-TUPLE-02`, `RB-ORD-01`): `gon convert` rewrites the single-value forms, but for
a multi-value assignment (`pt, err = unpad(pt)`) it exits 1 with "lost diagnostics that are not the ones of a rewritten local" and writes nothing for
the whole file. The GN001 of a tuple assignment into a bound local has no hint (Part B RFC §12), so the gate does not recognise it as the binding's
own error. The adoption path that §5 of the Part B RFC promised does not work for the first row of the table.

### 2.3 Public Go, measured the same way

Five public repositories, non-test `.go` copied to `.gon` next to the `.go` (280 files): cobra 27be414, gin c46982b, zap 4892335, testify 87a7b9d,
client_golang ed651d3.

| | v1.30.0 | prototype (R1 to R3) |
|---|---|---|
| GN001 from Part B | 5 (gin 1, client_golang 4) | 0 |
| GW001 from Part B | 4 (client_golang) | 2 |
| other diagnostics (GW004) | 156 | 156 |

The client_golang sites are the Go idiom that sets a channel to `nil` to turn off a `select` case (`cmc := ch; ... cmc = nil; if cmc == nil`): today
four GN001 and two GW001 "always false", all wrong. The two GW001 left are true: a channel made with `make` and never reassigned, tested with
`!= nil` in a deferred drain. gin's site is `buf := make([]byte, 0, 6); buf = fmt.Appendf(buf[:0], ...)`.

The same holds for a list walk, `for p := new(N); p != nil; p = p.next`: today GN001 on `p = p.next` and a GW001 that calls `p != nil` always true,
both wrong (`RB-LOOP-01`).

## 3. The rule

### 3.1 R1: what is bound

The candidates are the ones of today (Part B RFC §3 and §12): a local defined by `:=` one to one or by an untyped `var`, of a pointer, slice, map,
channel or function kind, whose initialiser is a recognised source of a form that Part B binds. A candidate **stays bound** unless one of these uses
exists anywhere in the file (closures included; by `go/types` object, so shadowing is exact):

| Use of `x` | Breaks the binding |
|---|---|
| `x = nil` | yes |
| `x = e`, with `e` not a recognised source, or of a type not identical to `x`'s | yes |
| `x` as a target of `a, b = f()`, `x, ok = m[k]`, `x, ok = <-ch`, `x, ok = i.(T)`, `for x = range` | yes |
| `&x` | yes (P1, as today) |
| `x = make(...)`, `x = &T{}`, `x = append(x, ...)`, `x = x[a:b]`, `x = y` with `y` bound or declared `!` | no |

The test is a fixpoint: a candidate initialised from, or assigned, a local that stops being bound is decided again. A candidate that is not bound is
an ordinary local of type `T`: `x == nil` is silent, `x = nil` is silent, and a flow of `x` into a `!T` slot is the ordinary flow of A2 (GN001,
§3.3). Nothing about control flow is assumed: a reassignment in a branch that never runs still keeps `x` nilable.

### 3.2 R2: a written claim

A candidate whose initialiser, parentheses ignored, is a conversion to a `!` type, `x := (!T)(e)`, is never demoted. Today's errors on it stay
(`CV-BIND-01`, `RB-CLAIM-01`). `gon convert` no longer rewrites such an initialiser.

### 3.3 R3: the moved error

When the value of an ordinary flow into a `!T` slot is a local that R1 kept nilable, the GN001 ends with a sentence that names the use:

`cannot use value of type *T as !*T; use (!*T)(x) to make an explicit claim; p is nilable: it is not bound by its initialiser because of its use at 12:3`

As for the hint of §6 of the Part B RFC, the position is in the message text, not in `relatedInformation`, and consumers must not rely on the wording.

### 3.4 What does not change

A local declared `!T` (`var x !T = ...`), a local bound by a call whose result is declared `!T` (return-value contracts), parameters, results,
receivers, fields, elements, P1, the recognised sources, the GW001 on a local that stays bound, and every flow rule. The hint of §6 of the Part B RFC
is only reachable on a written claim (R2); the implementation may keep it there or drop it.

## 4. What it weakens, and what it does not

1. **The error leaves the reassignment.** An author who relied on inference to make a local `!` and then assigns it an ordinary value gets no error at
   that assignment. The error is reported where the local flows into a `!` slot, which is where gon's guarantee applies; a local that never flows
   into one has nothing to guarantee. An author who wants the reassignment itself rejected writes `var x !T = ...` or `x := (!T)(e)` (R2).
2. **Flow-insensitivity moves some errors earlier.** `p := &T{}; use(p); if c { p = ord() }` was GN001 at `p = ord()`; it becomes GN001 at `use(p)`,
   with the R3 hint, although `p` is non-nil at that point (`RB-MOVE-01`). The number of errors per local does not grow in the cases measured; the
   place does. A flow-sensitive rebinding would keep `use(p)` silent; it is the v2 item "flow-sensitive analysis" of `docs/backlog.md`, not this RFC.
3. **A GW001 disappears where it was wrong.** `x == nil` on a reassigned local was reported "always false"; it is silent now.
4. **Nothing new is rejected on plain Go.** A demoted local can only add an error where it flows into a `!` slot, and plain Go has none of its own.
   Measured: no new diagnostic on gon, gon-examples, gon-vscode or the five public repositories (§6).

## 5. `gon convert`

Its plan and the checker now agree by construction: the plan computes the same fixpoint and rewrites the locals that R1 already keeps nilable, so
its rewrite changes no diagnostic and its gate always passes for them (measured: on v1.30.0 it refuses `RB-TUPLE-01`; on the prototype it rewrites it).
The command stays valid and becomes optional: it writes in the source what the checker infers. §8 Q4 asks what to do with it.

## 6. Measurement (prototype)

The prototype computes the plan of `gon convert` once per file (`partBFixpoint`, extracted from `PlanConvert`), and `bindsByInference` refuses a
candidate that the plan demoted; R2 and R3 are a few lines each. 216 lines added and 80 removed over `binding`, `checker`, `convert` and `flow`, `.gon`
and `.go`.

| Corpus | v1.30.0 | prototype |
|---|---|---|
| gon, `gon check ./...` | ok | ok, identical |
| gon-examples, `scripts/check-examples.sh` and each `.gon` alone | as pinned | identical output |
| gon-vscode, `scripts/check-fixtures.sh` | ok | identical |
| five public repositories (§2.3) | 5 GN001, 4 GW001 from Part B | 0 GN001, 2 GW001 (true) |
| the four patterns of §2.1, minimal forms | 6 GN001 | 0 |
| the 33 private repositories | 28 GN001 | not re-run (not available here) |

`go test ./...` on the prototype: every failure is a test or fixture that asserts today's error on a reassigned bound local (listed in §7).

## 7. Tests

**New fixtures,** `testdata/conformance/part_b_reassigned.txtar`, `RB-*`:

| ID | Status | What |
|---|---|---|
| RB-TUPLE-01 | pending-PR1 | `[]byte` from `make`, then `pt, err = unpad(pt)`: silent |
| RB-TUPLE-02 | pending-PR1 | `&o.Pkg`, then a multi-value assignment in a branch: silent |
| RB-ORD-01 | pending-PR1 | pointer, slice literal, `make`, map literal, each reassigned from a call: silent |
| RB-NIL-01 | pending-PR1 | a channel set to `nil` in a `select` loop and its nil test: silent |
| RB-LOOP-01 | pending-PR1 | `for p := new(N); p != nil; p = p.next`: silent |
| RB-MOVE-01 | pending-PR1 | the GN001 moves to the flow into `!*T`, before the reassignment and after one in a closure |
| RB-CHAIN-01 | pending-PR1 | a local initialised from a demoted local is not bound either |
| RB-CHAIN-02 | enabled (added by the implementation) | `x = y` is recognised until `y = ord()` demotes `y`: `x` is demoted too (the fixpoint, not one pass) |
| RB-KEEP-01 | enabled | every assignment recognised (`&T{}`, `append(t, s...)`, `t[:1]`): still bound, GW001 |
| RB-CLAIM-01 | enabled | `a := (!*T)(q)`: GW001 and two GN001 stay (R2) |
| RB-DECL-01 | enabled | `var x !*T`: GN001 for an ordinary value and for nil, unchanged |

The seven pending fixtures are red on v1.30.0 and green on the prototype; the three enabled ones are the same on both.

**Existing tests that the implementation rewrites,** because they assert an error that R1 removes: fixtures `PB-01`, `PB-03`, `PB-04`,
`ST-SW-05`, `ST-BIND-01`, `CK-04`, `RA-01`; unit tests `TestBinding_WhatIsBound` and `TestBinding_AppendOfASpreadKeepsTheRecognitionOfItsBase`
(they detect a binding through `x = nil`; they would detect it through `x == nil` or a flow into `!`), `TestBinding_TheErrorSaysHowToKeepTheLocalNilable`,
`TestStatementCoverage_BoundLocalInAClauseKeepsTheHint`, `TestStatementCoverage_CommaOkAndRangeIntoABoundLocalKeepTheHint` (the hint moves to R2
and R3), `TestConvertRemovesTheErrorsOfTheBinding` and `TestConvertStatementCoverageShapes` (convert's rewrite no longer removes an error).
Also `TestScanChecksGoOnlyPackage`, `TestScanFileOperand` and `TestScanJSONAndReadOnly` (`gon scan`, merged after this RFC was
written): their plain `.go` source had a Part B GN001, which R1 removes; they use a GW001 instead. `CV-BIND-01` stays as it is (R2). Mutations to run: drop R1 (the pending fixtures go red), drop R2 (`RB-CLAIM-01`, `CV-BIND-01`), drop the fixpoint
(one pass: `RB-CHAIN-02`), treat a tuple target as not breaking (`RB-TUPLE-01`).

## 8. Questions for the owner, with recommended answers

**Decided 2026-12-14: the owner took all five recommended answers (Q1 yes, Q2 yes, Q3 yes, Q4 keep `gon convert` as an optional command, Q5 one implementation PR, a docs PR, then a release of its own).**

1. **Q1. R1: bind a local by inference only when no use breaks it (the plan of `gon convert`, in the checker)?** Recommended: **yes.** It removes
   the 28 errors of the field report and the false GN001 and GW001 on the channel and list-walk idioms, rejects nothing new on plain Go, and reuses
   code that is already tested.
2. **Q2. R2: a written claim `x := (!T)(e)` is never demoted?** Recommended: **yes.** The author wrote the `!`; keeping its errors is what
   `CV-BIND-01` asserts today.
3. **Q3. R3: the GN001 of a flow from a demoted local names the use that kept it nilable?** Recommended: **yes**, in the message text as for the
   hint of the Part B RFC §6. Without it, an error at `use(p)` gives no reason why `p := &T{}` is not `!`.
4. **Q4. `gon convert`?** Options: keep it as it is, documented as optional (it writes `(T)(e)` where the checker already keeps the local
   nilable); or deprecate it now. Recommended: **keep it, unchanged except for R2, and say in its help and the docs that it is optional.** Removing
   a command is a separate decision and nothing forces it.
5. **Q5. Release.** Recommended: **one implementation PR (checker, rewritten tests, `RB-*` enabled), then a docs PR (CHANGELOG `[Unreleased]` with a
   compatibility paragraph: fewer errors, one kind of GN001 moves to the flow site), then a minor release of its own;** the number and date are the
   owner's.

## 9. Alternatives

- **Keep the rule, fix `gon convert`.** Give the tuple GN001 the hint so that the gate accepts it, and document "run `gon convert` when you adopt".
  Smaller, and today's errors at the reassignment stay; but every repository pays a rewrite of correct code first, and the channel and list-walk
  idioms keep a `(T)(e)` that says nothing to a reader.
- **Flow-sensitive rebinding.** `x` is `!` until the first ordinary reassignment on each path. Removes the moved error of §4.2, but needs a
  control-flow analysis with joins and loops that the checker does not have: v2.
- **Bind only locals that are never assigned again.** Simpler to state, but loses `x = append(x, ...)` and `x = x[a:b]`, which today's rule and R1
  keep bound (80% to 88% of bindings against 96% to 97%, Part B RFC §9).
- **A flag** (`--partb=strict`). Two meanings of the same source; rejected for the same reason as before.

## 10. Limits

The 33 private repositories were not re-run with the prototype; the four patterns are reproduced with minimal forms written for this RFC, and the
counts are the owner's report. The public measurement is five repositories. R1 is flow-insensitive by design (§4.2). The prototype's message wording
is a draft.
