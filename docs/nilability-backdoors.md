# Nilability: the goal, the backdoor register and the test points

**Status: notes and measurements, 2026-11-22/23. Not a decision, not a schedule.** Written at the owner's request ("catet semua tadi"). Every result below was
obtained with gon **v1.22.0** (`go install ...@v1.22.0`), one small `.gon` file per case, unless the row says *not tested*. A row that says *not tested* is not a negative
result.

## 1. The goal (the owner's words, 2026-11-23)

> Support nilability without introducing a backdoor.

Read as a statement that can be checked: **every path from a nilable value to a non-nil slot is either explicit (`(!T)(x)`, which can be found with grep) or checked
by the checker.** A path that is neither is a backdoor. `(!T)(x)` is a door, not a backdoor: it is explicit and the author answers for it (RFC §6.2, no run-time check).

## 2. Register

### 2.1 Closed (checked), v1.22.0

| Path | Result |
|---|---|
| an ordinary value of a pointer, slice, map, channel or function kind into a `!T` slot | GN001 (A2) |
| the `nil` literal, and `(!T)(nil)` | GN001 |
| a bare `var x !*T`, a required `!` field left at zero | GN002 |
| a write of `nil` to a `!` field, also through a pointer to the struct (`pp.P = nil`) | GN001 |
| a `range` variable, or a value received from a channel, into a `!T` slot | GN001 (they are ordinary values) |
| the interface rows (D3a, D3b, D3d) | unchanged |

### 2.2 Open: silent paths found by testing (no diagnostic)

| Path | Example | Result |
|---|---|---|
| a container with an element contract, through an alias | `var b []*int = a` (`a` is `[]!*int`), then `b[0] = nil` | **GN001 since container aliases (CA1, unreleased)** on `var b []*int = a`; was accepted. Also `map[K]!*V`, an argument, a result, a field, a send and nested levels |
| a container back into an element contract | `var c []!*int = b` | **GN001 since container aliases (CA2, unreleased)**; was accepted |
| elements created by `make` | `make([]!*T, 3)` | **GN002 since v1.23.0 (rule B)**; was accepted. A reslice over the capacity (`make([]!*T, 0, 3)` then `s[:3]`) stays accepted: a known limit |
| a fixed array at its zero value | `var arr [3]!*T` | **GN002 since v1.23.0 (rule A)**; was accepted. Also `new([N]!E)`, a named array type through any chain, a struct field of one |
| a write to a map element | `m["a"] = nil` (`map[string]!*T`) | **GN001 since v1.28.0 (element writes, W1)**; was accepted. Also `m[k] = ord()` |
| `append` | `append(s, nil)` on `[]!*T` | **GN001 since v1.28.0 (element writes, W2)**; was accepted. Also `append(s, ord())`, and a spread or `copy` from a source with no contract (W3) |
| an ordinary value into an element | `s[0] = ord()` | **GN001 since v1.28.0 (element writes, W1)**; was accepted. Also `s[0] = nil`, and `clear(s)` is GN002 (W3) |
| a function value | `var f func() !*T = ord` (`ord` returns `*T`) | **GN001 since v1.29.0 (function values, F3)**; was accepted. Also `var g func(*T) = sink` with `sink(p !*T)`, an argument, a `return`, a field, an element and a send |
| an interface whose method result is `!T` | `Impl.M() *T` assigned to `I` with `M() !*T` | accepted |
| a named result of a declaration | `func f() (x !*T) { x = nil; return nn() }` | **GN001 since v1.23.0 (rule C1)**; was accepted. A named `!T` result is a `!` variable in the body |
| a named result with a bare `return` | `func f() (x !*T) { return }` | **GN002 since v1.24.0 (rule C2)**; was accepted, `x` is nil |

### 2.3 By design (rejected, GN003), not a blind spot

| Path | Result | Why (RFC) |
|---|---|---|
| `!` on a channel element (`chan !*T`) | GN003 | element contracts are construction-time and a channel has no construction site (element contracts E1, locked) |
| `!` in a type argument (`Box[!*int]`) | GN003 | a type argument's identity is `go/types'`, so `!` cannot ride along (generics G4). A contract can still be declared in the generic declaration (`struct{ v !*X }`) |
| `!` on an inner level of a pointer (`*!*int`, `!*!*int`) | parse error | `!` is accepted only on the outermost type and on element positions; no syntax for inner pointer levels |

### 2.4 Outside the checker (cannot be closed from inside Gon), *not tested*

Data races and goroutines, `reflect`, `unsafe`, cgo, `json.Unmarshal` into a `!` field, a write through an address that escaped to another function (`json.Unmarshal(data, &x)`),
panic and `recover`, a callback that modifies a pointer or a container, shared global state. These are limits of the host language, to be stated, not tested with `gon check`.

**Proposed fix for part of 2.2** (zero-valued arrays, `make`, named results): `docs/rfc-cheap-backdoors.md` (PROPOSED). Two results of the measurement that this register did not yet have: a named
`!T` result is **not tracked as a `!` variable in the body at all** (`x = nil` and `x = ord()` are silent, not only a bare `return`), and `new([N]!*T`, a named array type and a struct field of an
array of `!` are silent at their zero value.

**Re-checked on v1.26.0 (2026-12-12), one file per case.** Every row of 2.2 that is still marked open is still silent. Points of §5 that were *not tested* and are silent too: a write through an alias passed as a
parameter, a method receiver or a closure parameter; `copy` and `clear` on `[]!*T`; a write through `&a[0]` or `&s.P`; `append(s, ord())`; a function value from a variable or a field, and a parameter contract
of a function value; an interface `M(*T)` implemented by `M(!*T)`, interface to interface, a pointer receiver, an embedded interface; a struct with a required `!` field at its zero value made by a receive
from a closed channel, a map miss or `make([]S, n)`. A different kind of gap, not a path of 2.2: the checker does not look at assignments, declarations or `return` statements inside a `switch`, a type
`switch`, a `select` or a labeled statement, nor at comma-ok and `range =` assignments, so `return nil` in a `switch` case of a `!T` function is silent. Fix: `docs/rfc-statement-coverage.md` (ACCEPTED on 2026-12-12; implemented in #113 and #114, released in v1.27.0).

**Element writes** (`docs/rfc-element-writes.md`, ACCEPTED on 2026-12-12; implemented in #118, released in v1.28.0) close three rows of 2.2 (a write to a map element, `append`, an ordinary value into an element) and, from the points above, `copy` and `clear` on `[]!*T` and `append(s, ord())`. The two alias rows and a write through an alias passed as a parameter stay open (it needs invariance, §4).

**Function values** (`docs/rfc-function-values.md`, ACCEPTED on 2026-12-13; implemented in #124, released in v1.29.0) close the row "a function value" of 2.2 and, from the points above, a function value from a variable or a field and a parameter contract of a function value. The row "an interface whose method result is `!T`" stays open: matching a method set against an interface is not a function value move.

**Container aliases** (`docs/rfc-container-aliases.md`, ACCEPTED on 2026-12-13; implemented in #131, not released) close the two alias rows of 2.2 and the P1 point "a write through an alias". It is the container part of §4 (Layer 2): the element levels of slices, arrays, maps, channels and pointers to arrays are invariant when a container moves, and only an array copied by value may drop its own level. Inner pointer levels, generics and `.gna` nested contracts stay open.

## 3. The principle behind 2.2

A non-nil contract is safe for a value that is only read: `!T` may flow into `T` (a subtype). It is not safe for a **place that can be written through an alias** (a slice, a map, the
contents of a pointer, a variable whose address is taken): two names for one place can carry two contracts. Gon today does not model the contract of such a place after construction, so
`[]!*T` and `[]*T` are one Go type and one contract-free type for the checker (a write through the weaker name is silent). The `&x` rule of the Part B RFC (P1) is the same principle applied to a variable.

## 4. Design direction (not decided; v1.x in stages or v2, the owner decides)

Two layers. Layer 1 is the Go type system, unchanged (assignability, embedding, interface satisfaction, conversions, generics). Layer 2 is a nilability overlay, a tree of `!` marks on the Go
type, with its own relation: **`!T1 <: T2` iff `T1 = T2`**, where equality includes the inner `!` marks. Only the outermost `!` can be dropped; an inner contract is invariant. So
`!*!*T` is a subtype of `*!*T`, and neither `!*!*T` nor `*!*T` flows into `**T` or `!**T` without an explicit conversion. Where two Go types are different but assignable (a named type, a value into an
interface), the existing rule stays: the contract is not carried without `(!U)(x)` (C11).

What it would touch: the tree itself (`types.Identical` does not see `!`), every place a value moves (assignment, argument, result, field, element), generics (a contract on a type argument, `P ~*T`,
inference), function values (parameters contravariant, results covariant), interface method signatures, channels, named types and aliases, derived expressions (index, selector, dereference,
`range`, composite literals, type assertions), `.gna` (a string syntax for nested contracts), the preprocessor and `gon fmt` (an inner `!`). It is an R1 change and large; a possible order: the tree and its
comparison at one level, then containers, then generics and functions, then `.gna`. Before building it, measure how often element contracts and nested pointers are used.

Not decided: whether it ships as v1.x minors, each alone, or as v2 (which would also move the module path to `.../v2`).

## 5. Test points

Each point is a question with one answer: is there a diagnostic, yes or no. *Tested* means a case in section 2; every other point is *not tested*.

**P0, the blind spots most likely to mislead**

| Point | State |
|---|---|
| function value: assignment `func() !*T` from `func() *T` | GN001 since v1.29.0 (function values); was silent |
| function value: parameter contract that differs; result that differs; a value from a variable or a selector | covered by function values (v1.29.0): fixtures `FV-*` |
| interface method `!T` result implemented by `T`; also the reverse (`T` in the interface, `!T` in the implementation) | first direction tested: silent; the reverse not tested |
| interface: a different parameter contract; interface to interface; pointer against value receiver; embedded interface | not tested |
| named result with a bare `return`; with `nil`, an ordinary value or a recognised source assigned first; several return paths | bare return tested: silent; the rest not tested |
| zero values: `var arr [N]!*T`, `make([]!*T, n)` | tested: silent. `var x !*T` is GN002 (2.1) |
| `make([]!*T, n, cap)`, `make(map[K]!*T)`, a struct with a nested contracted array or container | not tested |
| contract lost and restored: `[]!*T` to `[]*T` to `[]!*T` | **GN001 in both directions since container aliases (unreleased)**; was silent |

**P1, propagation**

| Point | State |
|---|---|
| a write through an alias: slice, map | **closed by container aliases (unreleased)**: the move into the alias is GN001 (CA1), also into a parameter, a result, a method receiver through a variable, a closure called in place and a function value. A container of another package, a generic container and the address of an element stay open |
| `append(s, ord())`, `append(s, nil)`, `s[i] = ord()` | `append(s, nil)` and `s[i] = ord()` tested: silent; `append(s, ord())` not tested |
| `range` over a slice into `!T`; over a map; over a channel; a channel receive | slice and receive tested: GN001; map and channel not tested |
| index, selector, dereference, nested dereference, type assertion, type switch, tuple assignment, a short declaration with several variables, parentheses | not tested (except what the Part A conformance harness already covers) |
| generics: inference with and without `!`, explicit against inferred type arguments, a generic method, a generic receiver, a generic `.gna`, `P ~*T` | not tested here (the repository has tests of its own for G3 to G5) |
| `.gna` contract propagation | not tested here |

**P2, the boundary** (section 2.4): *not tested*, and not testable with `gon check`.

## 6. Limits of this note

One toolchain (gon v1.22.0), one file per case, no figure for how often any of these appears in real code. The two registers of "tested" and "not tested" are kept apart on purpose: do not read a
*not tested* row as safe or as unsafe.
