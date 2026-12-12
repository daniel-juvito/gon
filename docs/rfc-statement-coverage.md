# RFC: Checking every statement (`switch`, `select`, labeled statements, comma-ok and `range` assignments)

**Status: PROPOSED (2026-12-12). Not accepted.** Acceptance would be a design decision only. It would not approve an implementation, a merge or a release; each needs its own go-ahead, and the release number and date are the owner's.
**Changes no rule.** It applies rules that already exist (GN001 for `nil` and for an ordinary flow into a `!` place (A2); GN002 for a bare `var x !T` and for a bare `return` under C2; C1; the binding of Part B) to statements that the checker does not visit today.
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

and, for a `var x !*T`, `x = nil` in any `switch`, type `switch` or `select` case or in a labeled loop, `switch x = nil; {}`, `x, ok = m[k]`, `x, ok = <-ch`, `x, ok = i.(*T)` and `for _, x = range a`. The same holds for a `!` field and for a local bound by Part B.

| Part | Positions | Diagnostic |
|---|---|---|
| **S1** | the init, the tag and every clause of a `switch`, a type `switch` and a `select`, and the statement of a labeled statement, are checked as the init and the body of an `if` and a `for` are checked today | the existing ones (GN001, GN002) |
| **S2** | a comma-ok assignment `v, ok = e` (`e` a map index, a receive or a type assertion): `v` receives an ordinary value | GN001 (A2) when `v` is a `!` place |
| **S3** | a `range` assignment `for k, v = range x`: `k` and `v` each receive an ordinary value | GN001 (A2) when the place is `!` |

None of the three is a new rule. Each makes a rule that already exists hold where Go code puts the statement inside a `switch`, a `select`, a comma-ok or a `range`.

## 2. The defect (from the source)

- **S1.** `internal/checker/checker.gon`, `checkStmt` (about line 482), has cases for `BlockStmt`, `DeclStmt`, `AssignStmt`, `ReturnStmt`, `ExprStmt`, `IfStmt`, `ForStmt` and `RangeStmt`. Every other statement goes to the `default` branch, which runs `checkExpr` on the expressions it finds and nothing else. Calls and composite literals are checked wherever they are (a `use(nil)` in a `select` case is GN001, an `S{}` missing a required field in a `switch` case is GN002). An assignment, a `var` declaration and a `return` in a `SwitchStmt`, `TypeSwitchStmt`, `SelectStmt` or `LabeledStmt` are not. No file under `testdata/` contains a `switch`.
- **S2.** `checkAssignStmt` checks `Lhs[i]` against `Rhs[i]`. In `v, ok = m[k]` that is `v` against `m[k]`, whose recorded type in a comma-ok assignment is the pair `(*T, bool)`. `flowOutcome` returns early for a tuple ("a multi-value call is positional"), so nothing is reported. A call (`x, err = f()`) takes the other path (`reportTupleFlows`) and is checked.
- **S3.** The `RangeStmt` branch calls `registerRangeIdent` on the key and the value whatever the token. In `for _, x = range a` it defines a new ordinary `x` in the loop's scope instead of checking an assignment to the `x` that exists. A selector (`for _, s.P = range a`) is not looked at at all.

`gon convert` already treats these as breaking. On v1.26.0, for `x := &T{}` followed by any of `x, ok = m[k]`, `for _, x = range a`, `x = nil` in a `switch` case, `case x = <-ch:` or `switch x = nil; {}`, `gon check` prints `ok` and `gon convert` still rewrites `x := (*T)(&T{})`. After this RFC, the checker and the tool agree.

## 3. S1: statement coverage

**Rule.** The checker walks, with `checkStmt`:

- a `switch`: its init, its tag (as an expression), the expressions of each `case`, and each clause body;
- a type `switch`: its init, the expression it switches on, and each clause body;
- a `select`: the communication of each clause (`case x = <-ch:`, `case v, ok := <-ch:`, `case ch <- e:`) as a statement, and each clause body;
- a labeled statement: the statement it labels.

**Scopes follow Go.** The statement opens a scope (for the init), and each clause is a scope of its own, so a local declared in one clause is not seen in another (fixture ST-SW-05), and a `:=` in a clause shadows an outer `!` variable of the same name (ST-SW-04).

**The variable of a type switch** (`switch v := i.(type)`) is defined in each clause as an ordinary variable. Its type differs by clause, and its value comes out of an interface, which is never a recognised source. This is what v1.26.0 already does for a use of `v` in a call (`use(v)` is GN001); S1 adds `return v` into a `!` result (ST-TS-01).

**The communication of a `select`** is an assignment or a receive like any other, so `case x = <-ch:` into a `!` place is GN001 (A2), and `case x, ok = <-ch:` falls under S2.

**Part B.** A local declared with `:=` in a clause binds by the form of its initialiser, as it does anywhere. A bound local written in a clause gets the GN001 with the hint, as it does in an `if` (ST-BIND-01).

## 4. S2: comma-ok assignments

**Rule.** In `v, ok = e`, where `e` is a map index, a receive or a type assertion in its comma-ok form (one operand on the right, not a call), `v` receives an ordinary value of the first type of the pair. If `v` is a `!` variable, a `!` field or a local bound by Part B, and that type is a pointer, slice, map, channel or function, it is GN001 with the message of A2. When `v` is a bound local, the message carries the hint of Part B. `ok` is not a nilable place and is not affected.

**Not changed.** `v, ok := e` (defines `v` as an ordinary variable, as today); an ordinary place (`w, ok = m[k]` with `var w *T`); a non-nilable kind (`c, ok = n[k]` with `int`) (fixture CK-03).

**Why the hint is required, not only kind.** The gate of `gon convert` accepts a rewrite that removes only the diagnostics the binding gave to the locals it rewrote, recognised by the hint. Measured with the prototype: without the hint on the S2 message, `gon convert` refuses to rewrite `x := &T{}; x, ok = m["k"]` ("lost diagnostics that are not the ones of a rewritten local"). With the hint, it rewrites it and the gate passes.

## 5. S3: `range` assignments

**Rule.** In `for k, v = range x` (token `=`), each of `k` and `v` that is a `!` variable, a `!` field or a local bound by Part B receives an ordinary value: GN001 with the message of A2, and the hint when the place is a bound local. A `range` value is never a recognised source (element contracts E7), so the element type of `x` does not change the outcome.

**A consequence to accept or not (question Q4).** `for _, x = range a` with `a []!*T` and `x !*T` is GN001 (fixture RA-02), because E7 says that reading an element does not produce a non-nil source. The author writes `for _, e := range a { x = (!*T)(e) }`. This is E7 as locked, not a new strictness, but S3 is the first rule to meet it in a `range` assignment.

**Not changed.** `for k, v := range x`; an ordinary place; a non-nilable kind (RA-03). The CHANGELOG 1.26.0 limit "a `range` assignment into a bound local is not reported" is closed. The other limit of that entry (a tuple assignment from a call into a bound local is GN001 without the hint) is not touched here (question Q3).

## 6. What this RFC does not change

Everything in the register's §2.2 stays as it is: writes through an alias, writes into an element contract (`s[i] = nil`, `m[k] = nil`, `append`, `copy`, `clear`), the address of a contracted place (`&a[0]`, `&s.P`), function and interface signatures, and a struct with a required `!` field at its zero value outside a literal (a receive from a closed channel, a map miss, `make([]S, n)`). An interface place (`!I`) in S2 and S3 is left for question Q2. The flow is still flow-insensitive: S1 changes where the checker looks, not how.

## 7. Measurement

A local prototype was used for this section only. It is not a proposal for the implementation: it edits the generated `checker.go`, not `checker.gon`, so the dogfood transpile test fails on it as it should. Its diff is kept outside the repository.

- **The 105 cases of the re-check of the register on v1.26.0** (one `.gon` file each): with the prototype, 29 go from silent to the expected diagnostic, all of them in the S1, S2 and S3 rows. One more, B22 (`for _, x = range []!*T{...} { use(x) }` with `var x !*T`), keeps its one GN001 but moves it from `use(x)` to the `range` assignment, because `x` is no longer shadowed by an ordinary variable in the loop (§5, RA-02). No other case changes in any way.
- **The three repositories, file by file and directory by directory, v1.26.0 against the prototype:** `gon` (60 `.gon` files in 18 directories, holding 85 `switch` and `select` statements), `gon-examples` (27 files in 22 directories, none), `gon-vscode` (12 files in 5 directories, none): **0 new diagnostics, 0 lost.** No `.gon` file in the three repositories has a `range` assignment.
- **Existing tests:** `go test ./internal/checker/... ./cmd/gon/...` passes with the prototype.
- **`gon convert`:** with the hint on S2 and S3 messages, the gate accepts the rewrite in the five shapes of §2 (comma-ok, `range` assignment, `switch` body, `select` communication, `switch` init).

**Evidence and its limits.** Single files and package directories in the three repositories; no figure for Gon users outside them. Gon's own source is the only corpus with `switch` statements that carry `!`, and it gives 0. A corpus count of `switch` in plain Go would say nothing, because the rules fire only where `!` is written.

## 8. Compatibility and release

The change adds errors on code that passes today (a `return nil` in a `switch` of a `!T` function), so it is R1, ships alone, and gets a compatibility paragraph in the CHANGELOG, as 1.22.0 to 1.26.0 did. Measured: no such code in the three repositories. S1, S2 and S3 touch one function and its neighbour and share the hint for `gon convert`. One release fits them (question Q1).

## 9. Tests the implementation must have (written before the change, red without it)

- **Conformance fixtures**, written and kept outside the repository until this RFC is decided: `statements.txtar` (17 fixtures) with their manifest entries and allowlist lines. 14 are pending (S1, or S2 and S3), and 3 that must already hold (ST-SW-04, CK-03, RA-03) are `enabled`. **Checked:** installed in `testdata/conformance/` of v1.26.0, `go test ./internal/conformance/` passes (`TestPendingFixturesAreNotYetTrue` confirms each pending fixture fails today); with the entries set to `enabled` on the prototype, `TestEnabledFixtures` passes. They would land as pending entries before the implementation.
- **Unit tests:** the hint text on S2 and S3 messages for a bound local; `gon convert` on the five shapes of §7; the type-switch variable used as a source in a clause.
- **Mutation tests** that only count mutations that compile: share one scope across clauses (ST-SW-05 and ST-SW-04 fail), skip the `select` communication (ST-SEL-01), treat `range =` as `range :=` (RA-01), drop the hint (the `gon convert` test).
- **A differential run** over the three repositories: 0 new diagnostics expected.

## 10. Questions for the owner

1. **One release or two?** S1, S2 and S3 together, or S1 first and S2 with S3 after.
2. **`!I` places in S2 and S3?** `x, ok = v.(I)` and `for _, x = range is` into a `!I` place would be GN001 under D3b. The prototype does not cover them. Include them now, or leave them for later and record the limit.
3. **The tuple-call hint.** Add the Part B hint to `x, err = f()` into a bound local (a 1.26.0 limit) in the same release, or leave it.
4. **RA-02.** Accept that a `range` assignment from `[]!*T` into a `!` place is GN001 (E7), or ask for a different rule for it.

## 11. Alternatives

- **Document it as a limit.** Rejected by this draft: a `return nil` in a `switch` of a `!T` function is the core contract, not an edge of it, and `switch` is ordinary Go.
- **Only S1.** It fixes the largest part. S2 and S3 would stay as silent paths in the register, and `gon convert` would keep rewriting locals for breakages the checker does not report.
