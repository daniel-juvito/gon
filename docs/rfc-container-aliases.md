# RFC: Container aliases (an element contract is kept when a container moves)

**Status: ACCEPTED as a design decision (2026-12-13), with the owner's answers to Q1–Q5 as recommended in §11 ("Ambil semua").** Acceptance approves the design only. It does not approve an implementation, the installation of the fixtures, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **CA1 to CA3 are IMPLEMENTED (PR #131); released in v1.30.0.** Two notes from the implementation: CA2 is checked only when the value's container type is known from a written type (a local of a multi-value call is not checked, §6); and EW-NEG-01's alias line `var plain []*T = s` became GN001, as §7 implies.
**Amends** `docs/rfc-element-contract-construction.md` (v1.7, M2b): E7 and I6 for conversions, as amended by `docs/rfc-element-writes.md` (§7 of this RFC).
**Closes** the two alias rows of the register's §2.2 (`docs/nilability-backdoors.md`): "a container with an element contract, through an alias" and "a container back into an element contract", and the P1 point "a write through an alias: through a parameter, a returned pointer, a method receiver, a closure". It is the container part of the register's §4 (Layer 2), not all of it (§8).
**Measured against:** gon `main` e09c78e (v1.28.0 plus function values) and again on `main` 460f8bd (v1.29.0) with the same result, `gon-examples@35d46a2`, `gon-vscode@ca0124b`. No prototype; the fixture wants are written from this RFC.

## 1. Summary

Element writes (v1.28.0) check a write into an element of a container whose own type carries the contract. They do not check a container that moves to a name whose type does not carry it. On `main` every line below is silent:

```go
func clearAll(u []*T) { for i := range u { u[i] = nil } }

func f(a []!*T, b []*T) {
	var u []*T = a     // the same backing array, under a name with no contract
	u[0] = nil         // a[0] is now nil, and nothing said so
	clearAll(a)        // the same, through a parameter
	var c []!*T = b    // the reverse: b may hold nil, c promises it does not
}
```

`[]!*T` and `[]*T` are one Go type. A slice, a map and a pointer to an array are references: two names share one set of elements, so a contract on one name is only as strong as the weakest name that can write. Element writes made the strong name safe; this RFC makes sure every name for the same elements carries the same contract.

| Part | Positions | Diagnostic |
|---|---|---|
| **CA1 (drop)** | a value whose container type carries an element contract moves to a place whose written type has the same Go type without it, at any level below the top | GN001 `cannot use a ([]!*T) as []*T: a write through []*T could put nil into its non-nil elements; declare the place []!*T, or write []*T(a) to drop the contract on purpose` |
| **CA2 (restore)** | a value whose container type has no element contract moves to a place whose written type has one | GN001 with the A2 message: `cannot use value of type []*T as []!*T; use ([]!*T)(x) to make an explicit claim` |
| **CA3 (explicit)** | a conversion to a container type, written at the site | accepted in both directions: `[]*T(a)` drops on purpose, `([]!*T)(b)` and `List(b)` claim (Q2) |

"Moves to a place" means every position where Go assigns a value: a `var` with a written type, an assignment to a variable or a field, an argument (a function or method declared in the package, a function literal called in place, a function value, a variadic spread `v(a...)`), a `return`, a composite literal (field, element, map value), a channel send, and the same positions inside every statement S1 covers. The rule is the one the register's §4 states, `!T1 <: T2` iff `T1 = T2` below the outermost level, applied to the levels of a container only. The checker stays flow-insensitive: the contract of a value is found the way element writes find it (§4 of `docs/rfc-element-writes.md`), and nothing is tracked between statements.

## 2. The defect

- **By design today.** Element contracts are construction-time obligations (E2, amended by element writes to cover writes into the contracted name). The element-writes RFC left the aliases out on purpose (its Q4, "out of scope: needs invariance") and lists both rows as still open (its §6).
- **In the checker.** A move is checked against the outermost `!` of the place only (A2, D3a, D3b, C11). No rule compares the element contract of the value with that of the place, so a contract can be dropped (`[]!*T` to `[]*T`) and restored (`[]*T` to `[]!*T`) silently. The pieces needed to find the contract of a value already exist in `internal/checker/element_writes.gon` (`valueTypeExpr`, `containerElemOf`); what is missing is the comparison at the place.
- **Measured on `main` e09c78e.** 52 one-file cases: 29 that drop a contract, 16 that restore one, 7 that copy or read and must stay silent. Every one is silent (exit 0), and still is on v1.29.0 (§9).

## 3. CA1: a contracted container into a place without the contract

### 3.1 The rule

Let `V` be the container type expression of the value (element writes §4: the written type of a parameter, result, variable or field; through a named type; inferred for a local from its initialiser, a reslice, an `append`, a conversion, a same-package call; the element of a container whose element is a container; a `range` value over one). Let `P` be the written type of the place. When `V` and `P` are the same Go type (or Go-assignable, as with a named type `L` whose underlying type is `[]*T`) and some level below the outermost one has `!` in `V` but not in `P`, the move is GN001.

| Move | Fixture |
|---|---|
| `var b []*T = a`, `c = a`, `var n map[string]*T = m`, `var d, e []*T = a, nil` | CA-DROP-01 |
| `g(a)` with `g(u []*T)`; a method; `func(u []*T){...}(a)`; `set(a)` with `set func([]*T)`; `v(a...)` with `v(xs ...*T)`; a map argument | CA-DROP-02 |
| `return a` from `func h(...) []*T`; `S{items: a}` and `s.items = a` with `items []*T`; `[][]*T{a}`; `ch <- a` with `ch chan []*T` | CA-DROP-03 |
| an inferred value: `a[1:]`, `append(a, nn())`, `s := []!*T{...}` then `g(s)`, `gg[0]` of `[][]!*T`, `mm["k"]` of `map[string][]!*T`, a `range` value | CA-DROP-04 |
| `var l L = a` with `type L []*T`, then `l.Reset()` writes nil | CA-DROP-06 |

The fix at a site is one of two: declare the place with the contract (`func g(u []!*T)`), which costs nothing for code that only reads, since an element read is an ordinary value either way (E7); or drop the contract on purpose with a conversion (§5).

### 3.2 Every level, and arrays (Q3)

Below the outermost level, a contract is invariant at every level that a write can reach through the alias:

| Value | Place | Result | Why |
|---|---|---|---|
| `[][]!*T` | `[][]*T` | GN001 | `h[0][0] = nil` writes into `gg`'s inner slices |
| `*[2]!*T`, `&arr` | `*[2]*T` | GN001 | a pointer to an array shares the elements |
| `[2][]!*T` | `[2][]*T` | GN001 | the array is copied, but the slices in it still share their elements |
| `[2]!*T` | `[2]*T` | accepted | the array is copied by value; a write to the copy cannot reach the original (CA-SAFE-01) |

So an array value may drop the contract of its own elements, and only that level (Q3). Everything else follows the reference kinds. CA-DROP-05 pins the first three rows.

### 3.3 What stays accepted

`copy(dst, a)` and `append([]*T(nil), a...)` into a slice with no contract copy elements, which is safe (`!T` flows into `T`). Reading an element (`var p *T = a[0]`, a `range` element) is safe. A place with the same contract is accepted. `len`, `cap`. CA-SAFE-01 pins these.

## 4. CA2: a container without the contract into a place with it

A container whose type has no element contract may hold nil anywhere, so putting it under a contracted name is the same as putting an ordinary value into a `!` place, and gets the same answer (A2, GN001):

| Move | Fixture |
|---|---|
| `var c []!*T = b`, `d = b`, a map, an argument, a `return`, a struct field (literal and assignment), a channel receive `<-ch` | CA-RES-01 |
| `var c [2]!*T = arr` (`arr [2]*T`): a copy, but its elements may be nil; `[][]*T` into `[][]!*T`; `make([]*T, 3)`; a local literal `[]*T{nil}`; `var l List = b` with `type List []!*T` | CA-RES-02 |

Sources that are accepted: `nil` (no elements), a value with the same contract, an explicit claim (§5). A literal or `make` of the contracted type itself is already checked by construction (E-rules, rules A and B of `rfc-cheap-backdoors.md`). `append([]!*T(nil), b...)` is already GN001 by W3.

## 5. Explicit conversions (Q2)

A conversion to a container type written at the site is the author's statement, in the same way `(!T)(x)` is (C1, C2):

- **Drop on purpose:** `[]*T(a)`, `L(a)` with `type L []*T`. Accepted. A write through the result is the author's responsibility, as a write after any claim is. This is how a contracted slice reaches a method of a contract-free named type (`L(a).Reset()`).
- **Claim:** `([]!*T)(b)`, `[]!*T(b)`, `List(b)` with `type List []!*T`. Accepted, a static claim with no run-time check (C2), and a recognised element source from then on.

CA-CLAIM-01 pins both directions; it is silent before and after. Without Q2 the only way to hand a contracted slice to existing code would be to copy it.

## 6. Out of scope, stated as limits (Q4)

- **Another package.** A parameter or result of a function from another package (`.gna`, module sources or the standard library) carries no element contract today (O5), so a call into it is not checked. The measurement had `slices.Insert(a, 0, nil)`: generic, so also the next point.
- **Generics.** A type parameter carries no `!` (G4), so `set[E any](s []E, e E)` called with `a` and `nil` stays silent (CA-NEG-01).
- **Interfaces.** A container stored in `any` loses its contract (C11), and a type assertion `x.([]*T)` gives it back without one. Unchanged (CA-NEG-01).
- **The address of an element**, `p := &a[0]; *p = nil`: a pointer alias, not a container one. Stays in the register.
- **A value with no known container type.** The container type of a value comes from element writes' section 4. A local declared from a multi-value call (`b, err := load()`) has none, so moving it is not checked: CA2 can miss it, and it never reports a false GN001.
- **Function types with a container parameter**, `func([]!*T)` against `func([]*T)`: function values (F3) compare the outermost `!` of parameters and results. Comparing their element contracts is a follow-up of this RFC and of function values Q5.
- **Inner pointer levels** (`*!*T`): the parser rejects them; the register's §4 tree beyond containers is not part of this RFC.
- **A reslice over the capacity** of `make([]!*T, 0, 3)` stays the known limit of rule B.

## 7. What this RFC changes in the element-contract RFC

- **E7, conversion row.** Today: a conversion carries no element contract. After: a conversion to a container type is an explicit drop or an explicit claim (§5); it never moves a contract implicitly.
- **I6.** Unchanged in substance: nothing propagates implicitly. What is new is that a move must not *change* the element contract implicitly in either direction.
- **The element-writes RFC, §6 "Not changed"** and its Q4: the first two bullets (a write through a name that drops the contract, and a container back into an element contract) are closed by CA1 and CA2. Its other bullets stay.
- **§7.6 of the element-contract RFC:** `var u []*T = s` becomes GN001 (CA1); the comment on `u[0] = nil` is replaced by a pointer to this RFC.

## 8. Where this sits in the register's §4

The register describes a nilability overlay with invariant inner contracts and leaves open whether it ships as v1.x minors or as v2. This RFC takes only the container levels (slice, map, pointer to array, and containers nested in each other), where the contract tree already exists in the syntax (`[]!*T`, `map[K]!*V`, `[][]!*T`). It adds no syntax, no `.gna` form and no change to the transpiled Go. Recommended (Q5): ship it as one v1.x minor, R1, like element writes, and leave the rest of §4 (inner pointer levels, generics, `.gna` nested contracts) to the owner's v1.x-or-v2 decision.

## 9. Measurement

**Behaviour on `main` e09c78e and on v1.29.0** (one `.gon` per case, `gon check`; the cases are kept outside the repository): all 52 cases silent. Groups: A01–A29 drop a contract (variable, assignment, conversion, argument, result, field, reslice, append, named type, closure, function value, variadic spread, pointer to array, address of array, nested, element of a nested container, map of slices, range value, several names, inferred local, channel send, literal element, interface, generic, another package, method through a variable, map argument); S01–S07 copy or read; B01–B16 restore one.

**Exposure in real code** (`testdata/` excluded): element contracts are written in `gon-examples/element-contracts/element-contracts.gon` and `gon-vscode/fixtures/elementcontracts.gon` only; in gon's own sources every `[]!` is in a comment or a string. None of those values moves to another name: they are discarded, ranged over or written through the contracted name. So the expected differential of an implementation is 0 new diagnostics on all three trees. This is read from the sources, not run on a prototype; the implementation PR must rerun it.

## 10. Compatibility, release and tests

R1 (tightening): code that passed `gon check` can now fail it; nothing that failed now passes. No change to the transpiled Go, `.gna`, the schema or the diagnostic protocol (GN001 only). One minor, alone.

Tests the implementation must have, written before the change and red without it:

- `testdata/conformance/container_aliases.txtar` with its manifest entries: 11 fixtures, 39 wanted GN001. 8 are `pending-PR1` and red on v1.29.0 (`main` 460f8bd) (CA-DROP-01 to 06, CA-RES-01, CA-RES-02); 3 are enabled and silent before and after (CA-CLAIM-01, CA-SAFE-01, CA-NEG-01). Checked locally: installed on `main` 460f8bd, `go test ./internal/conformance/` passes with the 8 pending; each source is valid Go once its `!` are stripped.
- Unit tests for the messages of CA1 and CA2, for a map, for every level of §3.2, and for a move inside a `switch` case (S1).
- Mutation checks, each of which must turn a fixture red: compare only the first element level (CA-DROP-05), treat every conversion as a move (CA-CLAIM-01), skip inferred sources (CA-DROP-04), skip arguments of calls through a function value (CA-DROP-02).
- The three-tree differential of §9, expecting 0.
- `gon convert`: check whether its gate needs a hint for CA2, as S2 and S3 needed one; no change is proposed here.

Docs after the implementation: the register (the two alias rows and the P1 point closed with the version), the backlog entry on mutable containers ("the aliases are still open" closed), the element-contract and element-writes RFCs as in §7, CHANGELOG.

## 11. Questions and the owner's decisions (2026-12-13)

The owner took all five recommendations as written ("Ambil semua", 2026-12-13).

| # | Question | Recommendation |
|---|---|---|
| Q1 | Is a drop (CA1) an error at the move, even when the receiving place is only read? | **Yes, GN001.** The write that breaks the contract is usually in another function, where a flow-insensitive checker cannot connect it to the move. A read-only place loses nothing by being declared `[]!*T`, and §5 gives an explicit way out. The alternative, a warning, would leave the hole open for anyone who does not read warnings. |
| Q2 | Is a conversion written at the site an explicit drop (`[]*T(a)`, `L(a)`) and an explicit claim (`([]!*T)(b)`, `List(b)`)? | **Yes, both.** Same standing as `(!T)(x)`: a static statement by the author, no run-time check. |
| Q3 | Arrays: may an array value drop the contract of its own elements (it is a copy), with every deeper level still invariant? And is `[N]*T` into `[N]!*T` CA2? | **Yes and yes** (§3.2). |
| Q4 | Places in another package, generics and interfaces | **Out of scope**, stated as limits (§6), next to O5 and element writes Q5. |
| Q5 | Ship as a v1.x minor (only the container levels of the register's §4), leaving inner pointer levels and the rest of §4 to the v1.x-or-v2 decision? | **Yes**, one minor, R1, like v1.28.0. |

## 12. Alternatives

- **Leave the aliases open** and document `[]!*T` as a guarantee only for writes through the contracted name. Keeps the two register rows and makes every contracted slice passed to existing code a silent risk.
- **Check the write, not the move:** follow a contracted container into the functions it is passed to and check their writes. Needs interprocedural, flow-sensitive analysis, a non-goal of v1, and still cannot see another package.
- **CA1 as a warning.** Less churn, but a contract that can be dropped with only a warning is not a contract (Q1).
- **The full overlay of the register's §4 at once.** Larger, touches generics, `.gna` and the parser; this RFC is the part that needs none of them.
