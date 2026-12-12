# RFC: Checking every statement (`switch`, `select`, labeled statements, comma-ok and `range` assignments)

**Status: ACCEPTED as a design decision (2026-12-12), with the owner's five answers in §10.** Proposed and revised the same day. Acceptance approves the design only. It does not approve an implementation, the installation of the fixtures, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **S1 is IMPLEMENTED (PR #113); S2 and S3 are IMPLEMENTED (PR #114); RELEASED in v1.27.0 (2026-12-12).**
**Changes no rule.** It states the scope rules the checker must follow for statements with an init and for clauses (§3.1), and applies rules that already exist (GN001 for `nil` and for an ordinary flow into a `!` place (A2); GN002 for a bare `var x !T` and for a bare `return` under C2; C1; the binding of Part B) to statements that the checker does not visit today.
**Related:** `docs/nilability-backdoors.md` (the register, re-checked on v1.26.0 on 2026-12-12), `docs/backlog.md`.
**Measured against:** gon v1.26.0 (`main` 9b6e0bf), `gon-examples@6b376b0`, `gon-vscode@ac32a28`.

## 1. Summary

On v1.26.0 these are silent:

```go
func f(k int) !*T {
	switch k {
	case 1:
		return nil // silent; GN001 if the same return is in an `if`
	}
	return nn()
}
```

and, for a `var x !*T`, `x = nil` in any `switch`, type `switch` or `select` case or in a labeled loop, `switch x = nil; {}`, `x, ok = m[k]`, `x, ok = <-ch`, `x, ok = i.(*T)` and `for _, x = range a`. The same holds for a `!` field, a `!I` place and a local bound by Part B.

| Part | Positions | Diagnostic |
|---|---|---|
| **S1** | the init, the tag and every clause of a `switch`, a type `switch` and a `select`, and the statement of a labeled statement, are checked as the init and the body of an `if` and a `for` are checked today, under the scope rules of §3.1, which also apply to the init of an `if` and a `for` | the existing ones (GN001, GN002) |
| **S2** | a comma-ok assignment `v, ok = e` (`e` a map index, a receive or a type assertion): `v` receives an ordinary value | GN001 (A2) when `v` is a `!` place; for a `!I` place, D3a and D3b |
| **S3** | a `range` assignment `for k, v = range x`: `k` and `v` each receive an ordinary value | GN001 (A2) when the place is `!`; for a `!I` place, D3a and D3b |

None of the three is a new rule. Each makes a rule that already exists hold where Go code puts the statement inside a `switch`, a `select`, a comma-ok or a `range`. The scope rules of §3.1 are Go's own; the one place where they change what v1.26.0 reports today, the init of an `if` and a `for`, is question Q5.

## 2. The defect (from the source)

- **S1.** `internal/checker/checker.gon`, `checkStmt` (about line 482), has cases for `BlockStmt`, `DeclStmt`, `AssignStmt`, `ReturnStmt`, `ExprStmt`, `IfStmt`, `ForStmt` and `RangeStmt`. Every other statement goes to the `default` branch, which runs `checkExpr` on the expressions it finds and nothing else. Calls and composite literals are checked wherever they are (a `use(nil)` in a `select` case is GN001, an `S{}` missing a required field in a `switch` case is GN002). An assignment, a `var` declaration and a `return` in a `SwitchStmt`, `TypeSwitchStmt`, `SelectStmt` or `LabeledStmt` are not. No file under `testdata/` contains a `switch`.
- **S2.** `checkAssignStmt` checks `Lhs[i]` against `Rhs[i]`. In `v, ok = m[k]` that is `v` against `m[k]`, whose recorded type in a comma-ok assignment is the pair `(*T, bool)`. `flowOutcome` returns early for a tuple ("a multi-value call is positional"), so nothing is reported. A call (`x, err = f()`) takes the other path (`reportTupleFlows`) and is checked.
- **Scopes.** The `IfStmt` and `ForStmt` cases walk their init without opening a scope, so `if x := ord(); ... {}` defines an ordinary `x` in the enclosing scope, and it stays there after the `if`. On v1.26.0, with an outer `var x !*T`, a later `x = nil` is then silent and the GN001 lands on the next `use(x)` instead (ST-SCOPE-01, ST-SCOPE-02). A `switch` init has the same problem once it is walked: in a hand-made check, v1.26.0 reports a false GW001 on `case z != nil` because `z` is taken to be the outer `!z` (ST-SCOPE-03).
- **S3.** The `RangeStmt` branch calls `registerRangeIdent` on the key and the value whatever the token. In `for _, x = range a` it defines a new ordinary `x` in the loop's scope instead of checking an assignment to the `x` that exists. A selector (`for _, s.P = range a`) is not looked at at all.

`gon convert` already treats these as breaking. On v1.26.0, for `x := &T{}` followed by any of `x, ok = m[k]`, `for _, x = range a`, `x = nil` in a `switch` case, `case x = <-ch:` or `switch x = nil; {}`, `gon check` prints `ok` and `gon convert` still rewrites `x := (*T)(&T{})`. After this RFC, the checker and the tool agree.

## 3. S1: statement coverage

**Rule.** The checker walks, with `checkStmt`:

- a `switch`: its init, its tag (as an expression), the expressions of each `case`, and each clause body;
- a type `switch`: its init, the expression it switches on, and each clause body;
- a `select`: the communication of each clause (`case x = <-ch:`, `case v, ok := <-ch:`, `case ch <- e:`) as a statement, and each clause body;
- a labeled statement: the statement it labels.

### 3.1 Scopes and lifetimes

The checker follows the Go specification ("Declarations and scope", "Blocks"): each `if`, `for` and `switch` statement (a type `switch` included) is considered to be in its own implicit block, and each clause in a `switch` or `select` statement acts as an implicit block. A `select` statement has no implicit block of its own; it declares nothing outside its clauses. For the checker this means:

| Rule | Fixture |
|---|---|
| A name declared in the init of an `if` or a `for` is seen in the condition, the post statement and the bodies (both branches of an `if`), and not after the statement. | ST-SCOPE-01, ST-SCOPE-02 |
| A name declared in the init of a `switch` or a type `switch` is seen in the tag, every `case` list and every clause, and not after the statement. | ST-SCOPE-03 |
| A name declared in a clause, including in the communication of a `select` clause (`case v := <-ch:`), is seen in that clause only: not in another clause and not after the statement. | ST-SW-05, ST-SCOPE-04 |
| The variable of a type switch (`switch v := i.(type)`) is defined in each clause, ordinary, and is not seen after the statement. | ST-TS-01, ST-SCOPE-05 |
| A `:=` in any of these blocks shadows an outer `!` variable of the same name for the rest of that block only; the outer variable keeps its contract (and its Part B binding) after the block. | ST-SW-04, ST-SCOPE-01 to 05 |

Every fixture in the table is written so that a scope that leaks, or one shared by two clauses, gives a different diagnostic set: the outer `!` variable is written with `nil` after the statement or in another clause, and must get GN001 there.

**The variable of a type switch** is ordinary because its type differs by clause and its value comes out of an interface, which is never a recognised source. This is what v1.26.0 already does for a use of `v` in a call (`use(v)` is GN001); S1 adds `return v` into a `!` result (ST-TS-01).

**The communication of a `select`** is an assignment or a receive like any other, so `case x = <-ch:` into a `!` place is GN001 (A2), and `case x, ok = <-ch:` falls under S2.

**Part B.** A local declared with `:=` in a clause binds by the form of its initialiser, as it does anywhere. A bound local written in a clause gets the GN001 with the hint, as it does in an `if` (ST-BIND-01).

## 4. S2: comma-ok assignments

**Rule.** In `v, ok = e`, where `e` is a map index, a receive or a type assertion in its comma-ok form (one operand on the right, not a call), `v` receives an ordinary value of the first type of the pair. If `v` is a `!` variable, a `!` field or a local bound by Part B, and that type is a pointer, slice, map, channel or function, it is GN001 with the message of A2. When `v` is a bound local, the message carries the hint of Part B. `ok` is not a nilable place and is not affected.

**`!I` places.** When `v` is a `!I` place, the existing interface contract decides, with no new rule: an ordinary interface value (`x, ok = i.(R)`, `x, ok = m[k]` with `map[string]R`, `x, ok = <-ch` with `chan R`, and the same into a `!R` field) is GN001 with the message of D3b; a concrete value (`x, ok = i.(*Impl)`) is accepted by D3a (fixture CK-05). This answers question Q2 of the first draft.

**Not changed.** `v, ok := e` (defines `v` as an ordinary variable, as today); an ordinary place (`w, ok = m[k]` with `var w *T`); a non-nilable kind (`c, ok = n[k]` with `int`) (fixture CK-03); an element of a slice or map on the left (`a[i], ok = <-ch`), which stays a write into an element contract (§6).

**Why the hint is required, not only kind.** The gate of `gon convert` accepts a rewrite that removes only the diagnostics the binding gave to the locals it rewrote, recognised by the hint. Measured with the prototype: without the hint on the S2 message, `gon convert` refuses to rewrite `x := &T{}; x, ok = m["k"]` ("lost diagnostics that are not the ones of a rewritten local"). With the hint, it rewrites it and the gate passes.

## 5. S3: `range` assignments

**Rule.** In `for k, v = range x` (token `=`), each of `k` and `v` that is a `!` variable, a `!` field or a local bound by Part B receives an ordinary value: GN001 with the message of A2, and the hint when the place is a bound local. A `range` value is never a recognised source (element contracts E7), so the element type of `x` does not change the outcome. A `!I` place follows D3a and D3b as in §4: ranging over `[]R` into `!R` is GN001 (D3b), ranging over `[]*Impl` is accepted (D3a) (fixture RA-04).

**Not a rule for element writes.** S3 reads the key and value of a `range`; it does not decide what may be written into an element. A `range` target that is itself an element (`for _, a[i] = range xs`, `for _, m[k] = range xs` with `a []!*T`, `m map[string]!*T`) is a write into an element contract and stays where the register's §2.2 has it, silent and unchanged; so does the same element on the left of a comma-ok (§4). Measured with the prototype: these forms report nothing, as on v1.26.0.

**A consequence to accept or not (question Q4).** `for _, x = range a` with `a []!*T` and `x !*T` is GN001 (fixture RA-02), because E7 says that reading an element does not produce a non-nil source. The author writes `for _, e := range a { x = (!*T)(e) }`. This is E7 as locked, not a new strictness, but S3 is the first rule to meet it in a `range` assignment.

**Not changed.** `for k, v := range x`; an ordinary place; a non-nilable kind (RA-03). The CHANGELOG 1.26.0 limit "a `range` assignment into a bound local is not reported" is closed. The other limit of that entry (a tuple assignment from a call into a bound local is GN001 without the hint) is not touched here (question Q3, decided: out of scope).

## 6. What this RFC does not change

Everything in the register's §2.2 stays as it is: writes through an alias, writes into an element contract (`s[i] = nil`, `m[k] = nil`, `append`, `copy`, `clear`), the address of a contracted place (`&a[0]`, `&s.P`), function and interface signatures, and a struct with a required `!` field at its zero value outside a literal (a receive from a closed channel, a map miss, `make([]S, n)`). S2 and S3 add no rule for element writes (§5). The flow is still flow-insensitive: S1 changes where the checker looks, not how.

## 7. Measurement

A local prototype was used for this section only. It is not a proposal for the implementation: it edits the generated `checker.go`, not `checker.gon`, so the dogfood transpile test fails on it as it should. Its diff is kept outside the repository. The figures below are for the revised prototype, which also opens a scope for the init of an `if` and a `for` (§3.1) and applies D3a and D3b in S2 and S3.

- **The 105 cases of the re-check of the register on v1.26.0** (one `.gon` file each): with the prototype, 29 go from silent to the expected diagnostic, all of them in the S1, S2 and S3 rows. One more, B22 (`for _, x = range []!*T{...} { use(x) }` with `var x !*T`), keeps its one GN001 but moves it from `use(x)` to the `range` assignment, because `x` is no longer shadowed by an ordinary variable in the loop (§5, RA-02). No other case changes in any way.
- **The three repositories, file by file and directory by directory, v1.26.0 against the prototype:** `gon` (60 `.gon` files in 18 directories, holding 85 `switch` and `select` statements), `gon-examples` (27 files in 22 directories, none), `gon-vscode` (12 files in 5 directories, none): **0 new diagnostics, 0 lost.** No `.gon` file in the three repositories has a `range` assignment.
- **The scope rules of §3.1:** the `if` and `for` scope change alone moves nothing in the 105 cases and nothing in the three repositories. On the hand-made checks behind ST-SCOPE-01 to 03, v1.26.0 puts the GN001 on the `use(x)` after the statement instead of on the `x = nil` that breaks the contract, and gives a false GW001 for a `switch` init; the prototype gives the GN001 on the assignment and nothing else.
- **Existing tests:** `go test ./internal/checker/... ./cmd/gon/...` passes with the prototype.
- **`gon convert`:** with the hint on S2 and S3 messages, the gate accepts the rewrite in the five shapes of §2 (comma-ok, `range` assignment, `switch` body, `select` communication, `switch` init).

**Evidence and its limits.** Single files and package directories in the three repositories; no figure for Gon users outside them. Gon's own source is the only corpus with `switch` statements that carry `!`, and it gives 0. A corpus count of `switch` in plain Go would say nothing, because the rules fire only where `!` is written.

## 8. Compatibility and release

The change adds errors on code that passes today (a `return nil` in a `switch` of a `!T` function), so it is R1, ships alone, and gets a compatibility paragraph in the CHANGELOG, as 1.22.0 to 1.26.0 did. Measured: no such code in the three repositories. S1, S2 and S3 touch one function and its neighbour and share the hint for `gon convert`. One release fits them (question Q1). Shipping them together does not break the R1 rule that such a change ships alone: the three are one R1 change, the release carries nothing else, and its compatibility paragraph names all three.

## 9. Tests the implementation must have (written before the change, red without it)

- **Conformance fixtures**, written and kept outside the repository until this RFC is decided: `statements.txtar` (24 fixtures) with their manifest entries and allowlist lines. 21 are pending (S1 with the scope fixtures ST-SCOPE-01 to 05 as `pending-PR1`; S2 and S3 with CK-05 and RA-04 as `pending-PR2`), and 3 that must already hold (ST-SW-04, CK-03, RA-03) are `enabled`. **Checked:** installed in `testdata/conformance/` of v1.26.0, `go test ./internal/conformance/` passes (`TestPendingFixturesAreNotYetTrue` confirms each pending fixture fails today); with the entries set to `enabled` on the prototype, `TestEnabledFixtures` passes. They would land as pending entries before the implementation.
- **Unit tests:** the hint text on S2 and S3 messages for a bound local; `gon convert` on the five shapes of §7; the type-switch variable used as a source in a clause; an element on the left of a comma-ok or as a `range` target reports nothing from S2 or S3 (to be replaced when the register's element-write row is decided, not kept as a guarantee).
- **Mutation tests** that only count mutations that compile: share one scope across clauses (ST-SW-05, ST-SW-04 and ST-SCOPE-04 fail), drop the scope of an `if`, `for` or `switch` init (ST-SCOPE-01 to 03), let the type-switch variable outlive the statement (ST-SCOPE-05), skip the `select` communication (ST-SEL-01), treat `range =` as `range :=` (RA-01), drop the D3b check in S2 or S3 (CK-05, RA-04), drop the hint (the `gon convert` test).
- **A differential run** over the three repositories: 0 new diagnostics expected.

## 10. Questions and the owner's decisions (2026-12-12)

The owner decided each question as proposed.

1. **One release or two?** Decided: one release with S1, S2 and S3, shipped alone as one R1 change (§8).
2. **`!I` places in S2 and S3?** Decided: include them through D3a and D3b, with no new rule (§4, §5, CK-05, RA-04).
3. **The tuple-call hint** for `x, err = f()` into a bound local (a 1.26.0 limit). Decided: out of scope for this RFC; it stays a separate known limit.
4. **RA-02.** Decided: a `range` assignment from `[]!*T` into a `!*T` place is GN001, consistent with E7.
5. **The `if` and `for` init scope.** §3.1 applies to the init of an `if` and a `for`, which v1.26.0 leaks into the enclosing scope. Fixing it moves where an existing GN001 lands (to the assignment that breaks the contract) and removes a false GW001; measured, it changes nothing in the 105 cases or the three repositories. Decided: correct it as part of S1, not as a separate change.

**Done:** the 24 fixtures of §9 landed in `testdata/conformance/` (21 pending, 3 enabled) in #112, before any change to the checker.

## 11. Alternatives

- **Document it as a limit.** Rejected by this draft: a `return nil` in a `switch` of a `!T` function is the core contract, not an edge of it, and `switch` is ordinary Go.
- **Only S1.** It fixes the largest part. S2 and S3 would stay as silent paths in the register, and `gon convert` would keep rewriting locals for breakages the checker does not report.

## 12. As implemented (PRs #112 to #114)

- **Fixtures first (#112):** `testdata/conformance/statements.txtar`, 24 fixtures, 21 pending. #113 enabled the 14 of S1 and #114 the 7 of S2 and S3; the pending allowlist is empty again.
- **S1 (#113)** is in `checkStmt` of `internal/checker/checker.gon`: an `if` and a `for` push a scope for their init; a labeled statement checks the statement it labels; `switch`, type `switch` and `select` have their own functions, with a scope for the statement and one for each clause. The variable of a type `switch` is defined in each clause as an ordinary variable. The `select` communication is checked as a statement in the scope of its clause.
- **S2 and S3 (#114)** are in `internal/checker/statement_coverage.gon`: a comma-ok assignment (two on the left, one on the right, token `=`, not a call, a pair type) checks its first value; a `range` with token `=` checks its key and value against the types that `range` gives (slice, array, pointer to array, map, channel, string, integer, function). Both report as A2 does, with the hint of Part B for a bound local, and through D3a and D3b for a `!I` place. An element target is not a place for either.
- **Measured against v1.26.0:** 0 differences in `gon`, `gon-examples` and `gon-vscode`; the 105 cases of the register re-check give the output of the measuring prototype of §7.
- **Tests.** The fixtures above; `internal/checker/statement_coverage_test.go` (the type-switch variable, the hint in a clause and on S2 and S3, the init scope, element targets); the five shapes of §7 in `cmd/gon/convert_test.go`. Each mutation of §9 that compiles was run and caught.
