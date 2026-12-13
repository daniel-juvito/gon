# RFC: Contracts on function values (`func(!*T)`, `func() !*T`)

**Status: ACCEPTED as a design decision (2026-12-13), with the owner's answers to Q1–Q5 as recommended in §11 ("Take all five").** Acceptance approves the design only. It does not approve an implementation, a merge, a version or a release; each needs its own go-ahead, and the release number and date are the owner's. **F1 to F3 are IMPLEMENTED (PR #124); released in v1.29.0.** One correction found while implementing: §4 says `g() == nil` is GW001 "as for a direct call", but a direct call is not GW001 on v1.28.0. The implementation adds GW001 for a call through a function value only and leaves direct calls unchanged.
**Amends** `docs/rfc-method-contracts.md`, S6 and its rule 4 ("no carrying") (§7, Q1).
**Closes** the register row "a function value" of §2.2 (`docs/nilability-backdoors.md`) and answers the P0 test points on function values that are marked *not tested* there.
**Measured against:** gon v1.28.0 (`main` b5dcb86), `gon-examples@35d46a2`, `gon-vscode@ca0124b`. No prototype yet; the fixture wants are written from this RFC.

## 1. Summary

A `!` written inside a function type is kept by the preprocessor today, but no rule reads it. On v1.28.0 every line below is silent:

```go
func sink(p !*T) { _ = *p }       // trusts p

func f(g func(!*T), old func() *T) {
	g(nil)                        // a nil into a ! parameter, through a value
	var h func(*T) = sink         // sink can now be called with nil through h
	h(nil)                        // ... and is
	var m func() !*T = old        // the type promises a non-nil result
}
```

And the reverse: a `!` result written on a function type is never trusted, so this is GN001 today:

```go
func apply(g func() !*T) !*T { return g() } // GN001: value of type *T as !*T
```

The first block lets nil reach a `!` parameter that its function relies on. That is a hole. The second block rejects code that is correct. That is noise. Both come from the same gap, and the fix for one needs the other: a `!` result can be trusted only if nothing puts a function without it into that place.

| Part | Positions | Diagnostic |
|---|---|---|
| **F1** | a call through a function value whose type has a `!` parameter: a parameter, a local, a field, an element, a call result; also under `defer` and `go` | as for a direct call: GN001 for `nil` and for an ordinary value (A2); D3a and D3b for a `!I` parameter |
| **F2** | the result of a call through a function value whose type has a `!` result | a non-nil source, as a direct call to a function with a `!` result: it binds a local (Part B), it is accepted into a `!` place, and `== nil` on it is GW001 |
| **F3** | a function value moved into a place whose type is a function type: assignment, declaration, argument, `return`, field, element, send | GN001 when the value could break the place's contract: a `!` result in the place that the value does not have (results are covariant), or a `!` parameter in the value that the place does not have (parameters are contravariant) |

F1 and F2 are not new rules: they are the rules for a direct call (`docs/rfc-method-contracts.md` S2 and S3), applied when the callee is a value. F3 is new. It is what makes F2 sound and closes the hole in the first block. The checker stays flow-insensitive: the contract of a function value comes from a type expression (§6), never from what was assigned to it last.

## 2. The defect (from the source)

Measured on v1.28.0, one file per case:

| Case | v1.28.0 | Kind |
|---|---|---|
| `var g func(*T) = sink` (`sink(p !*T)`), then `g(nil)` | silent | hole: nil reaches `p` |
| `apply(func(p !*T) { _ = *p })` where `apply(g func(*T))` calls `g(nil)` | silent | hole |
| `var g func(*T) = o.M` (`M(p !*T)`), `return sink` from `func() func(*T)` | silent | hole |
| `g(nil)` where `g` is a parameter of type `func(!*T)`; `s.OnDone(nil)` with a field `func(!*T)` | silent | hole: the literal assigned there trusts its parameter |
| `var f func() !*T = ord` (`ord() *T`), `S{F: ord}`, `apply(ord)` | silent | harmless today (F2 is off), a hole once F2 is on |
| `var x !*T = f()` with `f func() !*T`; `x, _ = pair()` with `pair func() (!*T, error)` | GN001 | noise |
| `type Maker func() !*T; var m Maker; use(m())` | GN001 | noise |
| `push := q.Push; push(nil)` (gon-examples `method-contracts`) | silent | documented gap (method contracts S6) |

The register (§2.2) lists the first form of the fifth row as "accepted". The first four rows are the more serious ones: the function that is called relies on its `!` parameter, and the caller that passes nil is never told.

## 3. F1: calls through a value, parameters

A call `e(a1, ..., an)` where `e` is not the name of a declared function or a method selector, and the type expression of `e` (§6) is a function type, checks each `ai` against the parameter at its position exactly as a direct call does. `e` may be an identifier, a selector of a field, an index expression, a call result (`mk()(nil)`), or a parenthesised one; the call may stand under `defer` or `go`.

| Call | Fixture |
|---|---|
| `g(nil)`, `g(p)`, `g(ord())` with `g func(!*T)`; `s.OnDone(nil)`; a local `var h func(x !*T)` | FV-CALL-01 |
| `defer g(nil)`, `go g(nil)`, `mk()(nil)`, `fs[0](nil)` | FV-CALL-02 |

## 4. F2: calls through a value, results

The same call is a non-nil source in each result position that has a `!` in the function type. Everything that already holds for a direct call to a function with a `!` result holds here: Part B binds `y := s.Make()`, `return g()` meets a `!` result, a tuple assignment `z, _ = pair()` fills a `!` slot, and `g() == nil` is GW001.

| Use | Fixture |
|---|---|
| `var x !*T = g()`, `y := s.Make(); use(y)`, `z, _ = pair()`, `return g()` | FV-RES-01 (silent but for the GN002 of `var z !*T` without an initialiser) |
| `if g() == nil` | FV-RES-02 |

## 5. F3: a function value into a function place

When a value of function type moves into a place whose type expression is a function type, both have a contract signature: the `!` flags of each parameter and each result. The place's signature is taken from its written type (§6); the value's from §6 too. The move is GN001 when, at any position:

- **result:** the place has `!` and the value does not. A caller of the place trusts the result.
- **parameter:** the value has `!` and the place does not. A caller of the place may pass nil.

The other two directions are safe and silent: a place may drop a result's `!` (`var a func() *T = nn`), and a value may accept more than the place asks (`var b func(!*T) = func(p *T) {}`). A place with no `!` at all is still checked for the parameter direction: `var g func(*T) = sink` is GN001.

Message, one per position that fails, for example:

- `cannot use ord (func() *T) as func() !*T: result 1 may be nil; use (func() !*T)(ord) to make an explicit claim`
- `cannot use sink (func(!*T)) as func(*T): parameter 1 is non-nil, and a call through func(*T) may pass nil`

| Move | Fixture |
|---|---|
| `var g func() !*T = ord`, `g = old`, `S{F: ord}`, `apply(ord)`, a literal `func() *T` as argument, `[]func() !*T{ord}`, `return ord` from `func() func() !*T` | FV-ASG-01 |
| `var g func(*T) = sink`, `g = o.M`, `apply(sink)`, `apply(func(p !*T) {})`, `return sink` from `func() func(*T)` | FV-ASG-02 |
| the safe directions, a nil function value, a matching literal | FV-NEG-01 (silent) |

**Nested function types (Q5).** A parameter or result that is itself a function type is compared by the same rule, with the direction flipped inside a parameter: `var g func() func() !*T = func() func() *T {...}` is GN001, `var h func(func(*T)) = func(k func(!*T)) {}` is safe, and `var u func(func(!*T)) = func(k func(*T)) { k(nil) }` is GN001 (FV-NEST-01). Containers are not compared (`func() []!*T` against `func() []*T`): that needs invariance (register §4).

**The explicit claim (Q4).** A conversion to a function type that carries a contract, `(func() !*T)(ord)`, is a claim by the author, as `(!*T)(x)` is: the value takes the contract of the written type and F3 does not report it (FV-CLAIM-01). Go accepts the conversion because the stripped types are identical.

**A nil function value** is not a contract violation: `var z func() !*T = nil` is silent. Calling it panics in Go, as any nil function does; a non-nil function value (`!func()`) is a different question and is not changed here.

## 6. Which function values carry a contract (Q1)

The contract signature of a function value is found from a type expression, without flow analysis, through the same lookup that element writes use (`valueTypeExpr`):

| Value | Signature taken from | Fixture |
|---|---|---|
| a declared function or method used as a value (`sink`, `o.M`, `(*Q).Push`) | its declaration, resolved as method contracts S1 does | FV-ASG-02 |
| a function literal | its written type | FV-ASG-01, FV-NEG-01 |
| a parameter, a result, a `var` with a written type, a struct field, an element | the written type | FV-CALL-01, FV-CALL-02 |
| a named function type (`type Maker func() !*T`) | the type declaration | FV-NAMED-01 |
| a call result (`mk()`) | the written result type of the function called | FV-CALL-02 |
| a local without a written type (`push := q.Push`, `g := nn`, `h := func(p !*T) {}`) | the value it was declared with | FV-INF-01 |
| a function from another package | its `.gna` signature where there is one; otherwise none | (no fixture) |
| a generic function value, a type parameter, a method value from an interface | none (out of scope, as for element writes Q5) | (no fixture) |

A value with no signature found counts as having no `!` anywhere. As a value moved into a place (F3), that is GN001 only where the place has a `!` result, which is the same answer a plain `func() *T` would get.

Recommended (Q1): accept the inferred row. Without it `push := q.Push; push(nil)` stays silent, and `g := nn; use(g())` stays GN001. It is the same choice the owner made for element writes Q1, and it is why §7 amends method contracts S6.

## 7. What this RFC changes in other RFCs, and what it does not

- **Method contracts S6 and rule 4.** "A method value carries nothing" becomes: a method value carries the method's contract signature like any function value (F1 to F3). The example in `rfc-method-contracts.md` §6 (`set(nil) // no diagnostic — S6`) becomes GN001.
- **The register.** The row "a function value" of §2.2 closes. The row "an interface whose method result is `!T`" stays open: matching a method set against an interface is not a function value move, and gets its own RFC.
- **Not changed:** direct calls (S2, S3), function literals checking their own body (v1.13), Part B binding rules.

## 8. Measurement

Searched `.gon` sources of gon (`b5dcb86`), gon-examples and gon-vscode, outside `testdata`:

| What | gon | gon-examples | gon-vscode |
|---|---|---|---|
| a function type with a `!` written outside a declaration (a parameter, field, variable or result of function type) | 0 | 0 | 0 |
| a declared function or method with a `!` parameter | 2 | 11 | 7 |
| such a function used as a value rather than called | 0 | 1 (`push := q.Push` in `method-contracts/methods.gon`) | 0 |

So F1, F2 and the result half of F3 change no existing line in these repositories. With Q1 accepted, `method-contracts/methods.gon:35` (`push(nil)`, today documented as "not tracked") becomes GN001, and that example and its README are updated after the release, as `element-contracts` was for v1.28.0. The count is from a text search; the implementation PR repeats it with the checker, as element writes did.

## 9. Compatibility and release

New diagnostics only where a contract written on a function type, or on a function used as a value, is broken; GN001 and GW001 only, no new code. Lines that are GN001 today (FV-RES-01, FV-NAMED-01) become silent. The `.gna` schema does not change: a `.gna` signature already holds `!` flags for parameters and results. A minor release (v1.29.0 or as the owner decides), after the implementation and a docs pass, as for element writes.

## 10. Tests the implementation must have (written before the change, red without it)

`testdata/conformance/function_values.txtar`, eleven fixtures. Nine are `pending-PR1` and red on v1.28.0 (the conformance test checks that each fails today): FV-CALL-01, FV-CALL-02, FV-RES-01, FV-RES-02, FV-ASG-01, FV-ASG-02, FV-INF-01, FV-NAMED-01, FV-NEST-01. FV-CLAIM-01 and FV-NEG-01 are enabled and stay silent before and after. The fixtures follow the owner's answers to Q1, Q4 and Q5 as recommended.

## 11. Questions and the owner's decisions (2026-12-13)

The owner took all five recommendations as written ("Take all five", 2026-12-13).

| # | Question | Recommendation |
|---|---|---|
| Q1 | Does a local without a written type carry the contract of the value it was declared with (`push := q.Push; push(nil)`, `g := nn`)? | **Yes**, as for element writes Q1. It amends method contracts S6 (§7). |
| Q2 | Trust a `!` result of a call through a function value (F2)? | **Yes**, together with F3, which keeps it sound. Without F2, F3 alone only adds errors. |
| Q3 | Report a function with a `!` parameter moved into a function place that has none (`var g func(*T) = sink`, a callback to `apply(g func(*T))`)? | **Yes, GN001.** It is the hole in §2; measured uses in the three repositories: none outside the method value of Q1. A warning instead would leave the hole open. |
| Q4 | Accept `(func() !*T)(f)` as an explicit claim? | **Yes**, the same escape as `(!*T)(x)`; otherwise there is no way to state a contract that the checker cannot see. |
| Q5 | Compare nested function types (a function in a parameter or result), with the direction flipped in a parameter? | **Yes**, function types only. Containers inside a signature stay out (invariance, register §4). |

## 12. Alternatives

- **F1 only** (check calls through a value, trust nothing, compare nothing). Small, but leaves `var g func(*T) = sink` open, and that is the worse half of the hole.
- **Warning for a function with a `!` parameter taken as a value** (method contracts Q3's other answer). Says something, fixes nothing.
- **Full invariance first** (register §4, Layer 2). Would also cover containers inside signatures and interfaces, but is v2-sized. This RFC uses the same variance rules that layer would use, so it does not get in its way.
- **A runtime check** in the transpiled Go. Rejected by I5 (`!T` is compile-time only).

## 13. Out of scope

Interface method sets (the separate register row), containers and generics inside a signature, a variadic `...!T` parameter (the preprocessor does not accept it today), and a non-nil function value `!func()`.
