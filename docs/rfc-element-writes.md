# RFC: Checking writes into an element contract (`s[i] = v`, `m[k] = v`, `append`, `copy`, `clear`)

**Status: ACCEPTED as a design decision (2026-12-12), with the owner's answers to Q1–Q5 as recommended in §10 ("Ambil semua").** Acceptance approves the design only. It does not approve an implementation, the installation of the fixtures, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **W1 to W3 are IMPLEMENTED (PR #118); released in v1.28.0.**
**Amends** `docs/rfc-element-contract-construction.md` (v1.7, M2b): E2, E7, I1 and I6 as written there, and the example in §7.6 (see §6 of this RFC).
**Closes** three rows of the register's §2.2 (`docs/nilability-backdoors.md`): "a write to a map element", "`append`" and "an ordinary value into an element". The two alias rows stay open (§6); `docs/rfc-container-aliases.md` (implemented in #131) closes them.
**Measured against:** gon v1.27.0 (`main` ecebffc), `gon-examples@6b376b0`, `gon-vscode@ac32a28`, with a local measuring prototype that is not pushed.

## 1. Summary

On v1.27.0 every line below is silent:

```go
func f(s []!*T, m map[string]!*T) {
	var p *T           // nilable, not nil yet
	s[0] = nil         // the literal
	s[0] = p           // a nilable variable
	s[0] = ord()       // an ordinary call result
	m["k"] = p
	s = append(s, p)
	copy(s, []*T{nil})
	clear(s)           // every element is now nil
}
```

The element type says `!*T`, so `s[0]` is a `!` place, and each line puts a value that may be nil into it. The existing rules already say what a `!` place accepts. This RFC makes them hold for an element.

| Part | Positions | Diagnostic |
|---|---|---|
| **W1** | an assignment whose target is an element of a container with an element contract: `s[i] = v`, `a[i] = v`, `m[k] = v`, `(*pa)[i] = v`, `x.f[i] = v`, a nested `g[i][j] = v`; the same target in a tuple, comma-ok and `range` assignment, and inside any statement S1 covers | GN001 for `nil` and for an ordinary value (A2, the same message as for a `!` variable); for a `!I` element, D3a and D3b |
| **W2** | each element passed to `append(s, v1, v2, ...)` when `s` has an element contract | as W1 |
| **W3** | `copy(dst, src)` and `append(dst, src...)` when `dst` has an element contract and `src` has none; `clear(s)` on a slice with an element contract | GN001 for copy and spread; GN002 for `clear` on a slice (it sets every element to its zero value); `clear(m)` on a map is accepted |

W1 and W2 are not new rules: they apply A2, D3a and D3b to one more kind of place. W3 is the same rule for a whole range of elements at once. The checker stays flow-insensitive: a write is checked against the contract of the place, as an assignment to `var x !*T` is today. Nothing is tracked after the write.

### 1.1 Nilable variables and call results, not only `nil`

The rule is about what the value's type allows, not about whether it is the literal `nil`. A variable of type `*T` that holds `&T{}` today is still a `*T` (Part B binding aside, §3.2), and any call whose result type is `*T` may return nil. So these are GN001 with the A2 message `cannot use value of type *T as !*T; use (!*T)(x) to make an explicit claim`:

| Write | Fixture |
|---|---|
| `var p *T; s[i] = p` | EW-IX-01 |
| `var p *T; m[k] = p` | EW-IX-02 |
| `var p *T; s = append(s, p)` | EW-AP-01 |
| `s[0] = ord()` (`ord` returns `*T`) | EW-IX-01 |
| `m["x"] = ord()` | EW-IX-02 |
| `append(s, nn(), ord())`: only the `ord()` argument | EW-AP-01 |

The fix at a call site is the same as for a `!` variable: write a non-nil source, or claim it with `(!*T)(p)` (§3.2).

## 2. The defect (from the source)

- **Assignments.** `internal/checker/checker.gon`, `checkAssignStmt`, checks a target that is an identifier (through `scopes`, which records only a top-level `!` of a local) or a selector (a field). An `*ast.IndexExpr` target goes to neither branch, so nothing is checked. `assignSlotType` in `flow.gon`, used for tuple assignments (`reportTupleFlows`) and for S2 and S3 (`reportUnrecognisedFlow`), has cases for `Ident` and `SelectorExpr` only, so an element target in `s[0], err = pair()`, `s[0], ok = m[k]` or `for _, s[1] = range a` is also silent.
- **Calls.** `checkCallExpr` checks the arguments of a call against the parameter types of a function declaration. `append`, `copy` and `clear` are built-ins with no declaration, so their arguments are not checked against the element type.
- **By design.** The element-contract RFC states it: E2 "It does **not** mean: ... later mutation cannot introduce a nil element" (LOCKED), E7 "`append(s, ...)`: element contract carried? No" (LOCKED), §7.6 `s[0] = nil // no diagnostic (lifetime not tracked)`, and I1 "later mutation is ignored". The test `TestEC_NonGoalsStaySilent` (`internal/checker/element_contracts_test.go`) and the gon-examples example `element-contracts/element-contracts.gon`, lines 54 to 57, pin this silence. So this RFC amends a locked decision (§6), which is the owner's call.

`gon convert` already treats a nilable value into `[]!*T` as breaking at construction (`[]!*T{p}` is GN001), so after this RFC a write and a literal agree.

## 3. W1 and W2: one value into one element

### 3.1 The place

An expression `x[i]` is an **element place** when `x` (after parentheses and one dereference of a pointer to an array) has a container type expression (§4) whose element is `!E`, written with a top-level `!`, and `E` is nilable (a pointer, a map, a slice, a channel, a function or an interface). For a map the element is the value; a map key never has a contract (O1 stays deferred). The element of `[][]!*T` is `[]!*T`, which has no top-level `!`, so `g[0] = nil` is silent, while `g[0][0]` is an element place (EW-NEG-02, EW-IX-03).

An element place gets exactly the checks a `!` variable of the element type gets today:

| Value | `!*T` element | `!I` element |
|---|---|---|
| `nil` | GN001 `cannot assign nil to non-nil element of s` (`map value of m` for a map) | the same |
| an ordinary value (`*T` variable, call returning `*T`, field of type `*T`) | GN001, the A2 message | a concrete non-interface value is accepted (D3a); an ordinary interface value is GN001 `cannot assign ordinary interface value to non-nil element of is` (D3b) |
| a non-nil source (§3.2) | accepted | accepted |

For `append`, the messages are `cannot append nil to s, whose elements are non-nil` and `cannot append ordinary interface value to is, whose elements are non-nil`; an ordinary `*T` gets the A2 message. Each argument after the first is checked on its own (EW-AP-01).

### 3.2 Sources

The sources are the ones Part B and A2 accept today, unchanged: a `!` variable, a call whose result is `!T`, `&T{...}`, `new(T)`, an explicit claim `(!*T)(x)`, and a local bound non-nil by its initialiser (Part B: `r := &T{}; s[0] = r` is accepted). EW-SRC-01 pins each of them. An element read is not a source (E7) except in the one case of question Q2.

### 3.3 Statements

W1 holds wherever an assignment can appear: in `switch`, `select` and labeled statements (S1, EW-ST-02), and as the target of a tuple call, a comma-ok assignment and a `range` assignment, where the value is ordinary (S2, S3, EW-ST-01). This replaces the test `TestStatementCoverage_ElementTargetsAreNotS2OrS3`, which pins today's silence and says element targets were left to a later RFC.

## 4. Which containers carry the contract (Q1)

A container type expression is found from the expression before the index, without flow analysis:

| Container expression | Contract taken from | Fixture |
|---|---|---|
| a parameter, a result, a `var` with a written type, a struct field | the written type | EW-IX-01 to 03 |
| a named type (`type List []!*T`), a pointer to an array, a nested element | the type declaration, through the chain | EW-IX-03 |
| a local declared with `:=` or `var x = e` | the type expression of `e`: a composite literal's type, `make(T, ...)`'s `T`, a conversion `T(x)`, the container of `x` for `t := s`, `s[i:j]` and `append(s, ...)`, the written result of a same-package function with one result, and a `range` value over a container whose element is a container | EW-CT-01 |
| `var u []*T = s` | the written type, which has no `!` | writes through `u` silent (EW-NEG-01, §6); since container aliases the declaration itself is GN001 (CA1) |

The inferred rows follow the type that was written where the value was made, the same way Part B follows an initialiser. A local's contract is fixed at its declaration; a later `t = other` does not change it (flow-insensitive). Recommended (Q1): accept inference. Without it, `s := []!*T{nn()}; s[0] = nil` stays silent, which is the first case DJ named.

## 5. W3 and the element read (Q2, Q3)

**Copy and spread (Q3).** `copy(dst, src)` and `append(dst, src...)` move elements without naming them. When `dst` has an element contract and `src` has none, it is GN001 `cannot copy the elements of t, which have no element contract, into s, whose elements are non-nil` (for a spread: `cannot append the elements of t ... to s`). A `src` with the same contract is accepted, and so is a string (for `[]byte`, which never has a contract) and `nil`. Copying out of a contracted slice into an ordinary one is accepted (`!T` flows into `T`). EW-CC-01.

**`clear` (Q3).** Go's built-in `clear` takes a slice or a map, never an array. `clear(s)` on a slice with an element contract sets every element to nil, so it is GN002 `clear sets the non-nil elements of s to their zero value, nil`, the code for a zero value. `clear(m)` on a map with an element contract removes the entries and leaves no nil value, so it is accepted (EW-CC-01). Arrays are out of scope for `clear`; an indexed write into an array with an element contract, `a[i] = v`, stays covered by W1.

**An element read into an element (Q2).** `s[i], s[j] = s[j], s[i]` (a swap, as in a sort) and `s[0] = s[1]` read from a contracted container and write into one. Under E7 as it stands, an element read is ordinary, so both would be GN001. Recommended: accept an element read from a container with an element contract **only** when the place it goes to is itself an element place (W1 or W2). Everywhere else E7 holds: `var x !*T = s[0]` stays GN001 (EW-SWAP-02), and so does RA-02 (`for _, x = range a` into `!x`). Reason: the written type of both containers promises a non-nil element, the read and the write are on the same kind of place, and the strict answer would put a claim on every swap. EW-SWAP-01 pins the recommendation; with the strict answer it would be two GN001 on line 6 and one on line 7.

## 6. What this RFC changes in the element-contract RFC, and what it does not

**Amended.**

- **E2.** Today: construction-time only; "later mutation cannot introduce a nil element" is not a guarantee. After: an element contract also binds a write into an element place of a container whose type carries it (W1 to W3). It is still not a guarantee for writes through a name whose type has no `!` (below).
- **E7.** `append(s, ...)` becomes a place where each element is checked (W2). `s[i]`, `s[i:j]` and `append` still produce no element source, except the element-to-element read of Q2.
- **I1.** Unchanged in substance: the check is local to the write, as the check of `x = nil` for `var x !*T` is. The sentence "later mutation is ignored" is replaced by "a later write is checked against the written contract of its place; nothing is tracked between statements".
- **I6.** The contract of a local follows its initialiser (§4). This is the inference Part B already does for a top-level `!`, applied to the element.
- **§7.6.** `s[0] = nil` and `s = append(s, nil)` become GN001; the alias lines stay as they are.

**Not changed (stays in the register's §2.2).**

- A write through a name whose written type drops the contract: `var u []*T = s; u[0] = nil`, and passing `s` to a `[]*T` parameter. Closing it needs the containers to be invariant in their contract (register §4, Layer 2), which is v2-sized. Q4. *Closed by `docs/rfc-container-aliases.md` (CA1, #131): the move into `u` or the parameter is GN001.*
- A container back into an element contract: `var c []!*T = b` with `b []*T`. *Closed by `docs/rfc-container-aliases.md` (CA2, #131).*
- The address of an element, `p := &s[0]; *p = nil`.
- A reslice over the capacity of `make([]!*T, 0, 3)`.
- Contracts from another package (Q5): the measuring prototype finds the container type from same-package declarations only. A parameter or field written in this package with an external type works; a container returned by a function of another package, or a field of a struct declared in another package, is not seen. Today `.gna` and module-source contracts carry top-level `!` and composite-literal element checks (O5), not the element type of a field or a result.
- Generics: a type parameter carries no `!`, so `func f[E any](s []E)` has no element place.

## 7. Measurement

**Prototype** (local, not in the repository): a new file `internal/checker/element_writes.gon`, one call in `checkAssignStmt` and two in `checkCallExpr`, an `IndexExpr` case in `assignSlotType` and in the interface branch of `reportUnrecognisedFlow`. About 400 lines with comments.

**Differential, v1.26.0 against the prototype** (v1.27.0 reports the same as v1.26.0 on these trees; `testdata/` excluded):

| Tree | Files | New diagnostics |
|---|---|---|
| gon (`main` ecebffc) | 61 | 0 |
| gon-vscode | 12 | 0 |
| gon-examples | 27 | 2: `element-contracts/element-contracts.gon:56:10` GN001 (`ok[0] = nil`) and `:57:18` GN001 (`ok = append(ok, nil)`) |

The two in gon-examples are the lines that document the old non-goal ("no diagnostic — later mutation is ordinary Go"). Element contracts are written in real code in that one file only; in gon's own sources every `[]!` is in a comment or a string. No swap and no cross-package element contract was found.

**Register re-check** (the 105 cases of 2026-12-12): exactly 8 change, all from silent to a diagnostic, and all 8 are rows the register lists as open: R07 and R08 (`m[k] = nil`, `m[k] = ord()`), R09 and R10 (`append(s, nil)`, `append(s, ord())`), R11 and R12 (`s[0] = ord()`, `s[0] = nil`), Q05 (`copy(a, []*T{nil})`, GN001) and Q06 (`clear(a)`, GN002), with `a` a `[]!*T` slice in both. No other case changes.

**Tests on the prototype.** Every conformance fixture passes. Two checker tests fail because they pin today's silence and are replaced by this RFC (`TestEC_NonGoalsStaySilent`, `TestStatementCoverage_ElementTargetsAreNotS2OrS3`). The differential test of `.gon` against `.go` fails only because the prototype edits the `.go` copies by hand.

## 8. Compatibility and release

R1 (tightening): code that passed `gon check` can now fail it, and nothing that failed now passes. No change to the transpiled Go, `.gna` or the schema. Ship alone, as one minor, like v1.23.0 and v1.27.0.

After the release, the gon-examples pin PR has to update `element-contracts/element-contracts.gon` lines 54 to 57 (the non-goal comment becomes the two GN001), its `expected.txt` line `GN001=6` to `GN001=8`, and the count in its README.

Docs: the element-contract RFC (E2, E7, I1, I6, §7.6, as in §6, with a pointer here), the register (the three rows of §2.2 move to closed with the version), the backlog entry on contracts on mutable containers (element writes done; aliases still open), CHANGELOG.

## 9. Tests the implementation must have (written before the change, red without it)

- The fixtures in `testdata/conformance/element_writes.txtar` with their manifest entries (this PR): 14 cases. 10 are `pending-PR1` and red on v1.27.0 (EW-IX-01 to 03, EW-AP-01, EW-IF-01, EW-ST-01, EW-ST-02, EW-CT-01, EW-SWAP-02, EW-CC-01); 4 are enabled and silent before and after (EW-SRC-01, EW-SWAP-01, EW-NEG-01, EW-NEG-02). EW-SWAP-02's line 6 is GN001 today already (E7); its line 7 is new. Checked locally: installed on `main` ecebffc, `go test ./internal/conformance/` passes with the 10 entries pending; installed on the prototype with all 14 enabled, `TestEnabledFixtures` passes for every EW entry.
- Unit tests that replace the two silence tests above, one per row of §3.1 and §5, including the exact messages.
- Mutation checks, each of which must turn a fixture red: drop the `IndexExpr` case of `assignSlotType` (EW-ST-01), drop the `append` check (EW-AP-01), treat every element read as a source (EW-SWAP-02, line 7), drop inference (EW-CT-01).
- The three-tree differential of §7 rerun on the implementation, expecting exactly the two lines in gon-examples.

## 10. Questions and the owner's decisions (2026-12-12)

The owner took all five recommendations as written ("Ambil semua", 2026-12-12).

| # | Question | Recommendation |
|---|---|---|
| Q1 | Do inferred containers carry the contract (`s := []!*T{...}`, `make`, `t := s`, a reslice, an `append` result, a same-package call result, a `range` value)? | **Yes**, as in §4. Without it the most common form, `s := []!*T{...}; s[0] = p`, stays silent. |
| Q2 | Is an element read from a contracted container accepted into a contracted element (swap, sort)? | **Yes, only into an element place**; E7 holds everywhere else (`var x !*T = s[0]` stays GN001). |
| Q3 | Include `copy`, `append(dst, src...)` and `clear` (W3)? | **Yes**: GN001 for copy and spread from a source with no contract, GN002 for `clear` on a slice, `clear` on a map accepted (arrays are not a `clear` operand in Go; `a[i] = v` stays W1). |
| Q4 | Writes through a name whose type drops the contract (`var u []*T = s`, a `[]*T` parameter) | **Out of scope**: needs invariance (register §4), a separate, larger RFC. |
| Q5 | Containers from another package, and generics | **Out of scope for this release**; state it as a limit (§6) and a follow-up next to O5. |

## 11. Alternatives

- **Keep E2 as it is** and document `(!*T)(x)` at construction only. Leaves the three register rows open and keeps a `[]!*T` that any write can break unnoticed.
- **Full invariance first** (register §4, Layer 2). Closes the alias rows too, but is v2-sized and touches every place a value moves. This RFC is a step toward it and does not get in its way: an element place stays a place with a written contract.
- **Strict E7 (Q2 no).** Simpler to state, costs a claim on every swap and sort of a contracted slice.
- **A runtime check** in the transpiled Go. Rejected by I5 (`!T` is compile-time only).

## 12. As implemented (PRs #117 and #118)

- **Fixtures first (#117):** `testdata/conformance/element_writes.txtar`, 14 fixtures, 10 pending. #118 enabled the 10; the pending allowlist is empty again.
- **W1 to W3 (#118)** are in `internal/checker/element_writes.gon`. An assignment with token `=` checks each element target against its right-hand side; a call to `append`, `copy` or `clear` is checked in `checkCallExpr`. `assignSlotType` in `flow.gon` gives an element place its type, so a tuple, comma-ok or `range =` assignment into an element reports through S2 and S3 of `docs/rfc-statement-coverage.md`. The container's written type is found through its declaration (variable, field, parameter, result, `range`, a named type, one pointer to an array, and for a local its initialiser: a literal, `make`, `append`, a slice, a conversion or a same-package call with one result). Generic types are excluded (Q5).
- **Measured against v1.27.0:** `gon` and `gon-vscode` unchanged; `gon-examples` gives the two GN001 of §8 (`element-contracts.gon` lines 56 and 57).
- **Tests.** The fixtures above; `internal/checker/element_writes_test.go` (12 tests: slices, maps, `!I` elements, a bound local as a source, `append`, `copy` and spread, `clear`, the element read of Q2, the containers of Q1, places that are not elements, the contract fixed at the declaration, a tuple target). `TestEC_NonGoalsStaySilent` became `TestEC_LaterWritesAreChecked`, and the element-target test of statement coverage became `TestStatementCoverage_ElementTargetsAreW1`. Four mutations (no element slot in `assignSlotType`, no `append` check, every element read a source, no inference of the container) were run and each turned a fixture red.

