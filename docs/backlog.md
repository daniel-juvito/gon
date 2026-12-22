# Backlog notes (2026-11-22)

A note kept at the owner's request, not a decision or a schedule. The owner's words: "simpen dulu list2 nya buat v2 ... sekarang fokus v1 dulu". 

## v2 candidates (owner direction, later)

- **Runtime checking.** A `(!T)(x)` that checks at run time (panic on nil) instead of being only a claim. Today RFC 6.2 says no
  run-time check, README says Gon does not enforce at run time, and the generated Go is `(T)(x)` (RFC 6.9). It would change the generated
  Go and add a cost, so it needs its own RFC.
- **Static analysis** beyond structural forms (the owner's word: "static analysis, dll"): flow-sensitive nil analysis is a non-goal of v1
  (README); whether and how it comes is open.
- Part B items that the owner may decide to move here instead of v1 (see below).

- **Contracts on mutable containers and inner pointer levels** (discussed 2026-11-22, not decided). Today an element contract (`[]!*T`, `map[K]!*V`) is a
  construction-time obligation, and `!T` flows into `T` silently, so a write through an alias (`var u []*T = s; u[0] = nil`) breaks it unnoticed (checked on
  v1.22.0). Closing it needs the container types to be invariant in their contract, and a contract tree that follows the type tree (`!*!*int`, an inner
  `!` after `*`, which the parser rejects today). A larger change, R1. Not started. **Element writes** (a write into an element of a container whose own type carries the contract:
  `s[i] = v`, `m[k] = v`, `append`, `copy`, `clear`) are done: `docs/rfc-element-writes.md`, accepted 2026-12-12, implemented in #118, released in v1.28.0. **Container aliases** (a move to a name whose type drops or adds the contract) are done too: `docs/rfc-container-aliases.md`, accepted 2026-12-13, implemented in #131, released in v1.30.0. Inner pointer levels (`!*!*int`), generic containers and containers of another package are still open.
- **Nilability overlay, invariance, and the backdoor register** (discussed 2026-11-22/23, not decided): the goal "support nilability without introducing a backdoor", the register of
  paths found by testing on v1.22.0, the two-layer design (`!T1 <: T2` iff `T1 = T2`, an inner contract is invariant, only the outermost `!` can be dropped) and its surface are in
  `docs/nilability-backdoors.md`. Whether it ships as v1.x minors or as v2 is the owner's decision.

- **Four local backdoors (zero-valued arrays, `make`, named `!T` results)** (measured 2026-11-23/25; `docs/rfc-cheap-backdoors.md`, accepted 2026-11-25 with the owner's four answers: C2 strict, A+B+C1 first and C2 later, GN002, the reslice limit documented with B).
  **Status (2026-11-25): rules A, B and C1 are implemented (PR #94), documented and released in v1.23.0; rule C2 (a bare `return` with a named `!T` result) is implemented (PR #98), documented and released in v1.24.0. All four rules are released.**

## v1 open items (focus now)

- **Nilable to non-nil must be explicit: an error, in v1** (owner, 2026-11-22; corrects the earlier note that put this in v2).
  An ordinary value of a nilable kind flowing into a `!T` slot (`x = p`, `x = (*int)(nil)`) stops being the warning GW006 and
  becomes an error, so the only way through is `(!T)(p)`. Consistent with interfaces, where an ordinary value into `!I` is already
  GN001 (D3b). It reverses the severity decision of Part A (RFC OQ-1, section 6.6, "GW006 is a warning"), which shipped in v1.21.0,
  so it is an amendment of an accepted RFC, a breaking change (R1) and its own release; it also closes the `(*int)(nil)` gap below.
  Needed, and done: an RFC amendment, a measurement (0 sites in gon production, 14 GW006 in gon-examples, 2 in gon-vscode fixtures, on
  v1.21.0) and the migration plan for the examples (their pin follows the release). **Status (2026-11-22): accepted as amendment A2, code GN001, implemented (checker PR #85, documents after it) and released in v1.22.0; the pin and the examples of the other two repositories follow the release.**

- **Part B with `gon convert`** (owner's proposal, 2026-11-22): written as `docs/rfc-part-b-binding-and-convert.md`, **accepted as a design decision on 2026-11-27 with the owner's five answers (preview by default and `--write`, `&x` not bound, the hint in the message text, the tool first and the binding later and alone, no `!` proposed for parameters, results or fields); Release A (`gon convert`) implemented in #103 and released in v1.25.0 (2026-11-28); Release B (the binding) implemented in #107 and released in v1.26.0 (2026-11-28)**. It keeps §6.8 and adds a migration tool, an order of release without a flag day, and one tightening (`&x` is not bound).
- **Part B for reassigned locals** (2026-12-14): written as `docs/rfc-part-b-reassigned.md`, **accepted as a design decision on 2026-12-14 with the owner's five answers; implemented in #141, released in v1.31.0**. A field scan of
  33 private production repositories found 28 GN001, all on a local that Part B bound and that is later reassigned from an ordinary call, and
  `gon convert` refuses the most common form (a multi-value assignment). The RFC binds only the locals that `gon convert`'s plan keeps bound
  (R1), keeps a written `(!T)(e)` claim (R2) and names the reassignment in the GN001 that moves to the flow (R3). Fixtures `RB-*`.
- **Part B** of the explicit-conversion RFC: audits are in `docs/measurements/partb-initial/` (#81) and the follow-up in
  `docs/measurements/partb-followup/`. Open design points found there: `x = nil` on an inferred local becomes
  GN001 (release idiom), traversal loops `for p := &head; p != nil; p = p.next` get GW001 "always true" and GW006 (GN001 since A2), interaction of
  section 6.8 with the `&operand` amendment, package-level `var x = e`, `make`/`new` with a type-parameter core type.
- **The `(*int)(nil)` gap** (found 2026-11-22): `x = (*int)(nil)` into a `!*int` slot was only GW006 (**closed by A2: it is GN001**). Option B, no longer needed: GN001 when the operand of a
  conversion is the literal `nil`. Not breaking in intent (the code already violates the contract). Superseded by A2.
- **`--strict`**: **decided by the owner on 2026-12-13; implemented in #148 (with `gon scan`, SC4), released in v1.32.0.** A flag of `gon check` and `gon vet` (and of `gon scan`, by SC4 of `docs/rfc-gon-scan.md`), not of `lsp`,
  `transpile`, `build`, `run` or `convert`, that makes exit 1 when the output holds any warning (GW001 to GW005, and any later
  code). Only the exit code changes: `code` and `severity` stay as they are in text and in `--json`, and Protocol v1 §7 gains the
  exception to "Warnings alone never produce exit 1". Not breaking (a new flag). Measured on `main` e09c78e: the flag does not
  exist (exit 2), and gon's own `.gon` packages have no diagnostic, so the dogfood gate can use it once the pin has it.
- **GW007** (hint for `var x T = e`): **closed by the owner on 2026-12-13, not built.** The GN001 hint on a local bound by
  inference recommends `var x T = ...` to keep it nilable, so GW007 would warn on code written that way on purpose; Protocol v1
  has no hint severity, and under `--strict` it would fail a build on that code. A measurement probe found 0 sites in `gon`,
  `gon-examples` and `gon-vscode`. The code GW007 stays unused.
- **Statement coverage** (found 2026-12-12 by re-checking the register on v1.26.0): inside a `switch`, a type `switch`, a `select` or a labeled statement, and in comma-ok and `range =` assignments, the
  checker does not check assignments, declarations or `return` statements (`return nil` in a `switch` case of a `!T` function is silent). Written as `docs/rfc-statement-coverage.md`, **accepted as a design decision on 2026-12-12 with the owner's five answers (one R1 release with S1 to S3, `!I` places through D3a and D3b, the tuple-call hint out of scope, RA-02 accepted, the `if`/`for` init scope corrected in S1); implemented (S1 in #113, S2 and S3 in #114) and released in v1.27.0 (2026-12-12)**;
  measured 0 new diagnostics in `gon`, `gon-examples` and `gon-vscode`.
- **`gon scan`** (a field report, 2026-12-14): a read-only command that checks the `.go` files of existing Go code in place, so an audit no longer needs a scratch copy renamed to `.gon`. Written as `docs/rfc-gon-scan.md`, **accepted as a design decision on 2026-12-14 with the owner's six answers (a new command; `.gon` plus plain `.go`, a `.gon`'s output skipped; no `*_test.go`, generated files typed but not checked; `source` stays `gon-check`; `--strict` applies to `scan` too; operands as `check`, a file checked inside its package); implemented in #136; `--strict` for `scan` (SC4) in #148, released in v1.32.0.** Measured with a prototype: the same output as `gon check` on `gon`, `gon-examples` and `gon-vscode`, and the same diagnostics as the copy method on helm.
- **`gon annotate`** (the owner's question, 2026-12-20: an AI-assisted Go to Gon helper): a command that writes `!` that gon proves, with an AI layer outside gon (`--facts` out, `--suggestions` in) and a gate that labels every suggestion proven, claim, contradicted or rejected. Written as `docs/rfc-ai-annotate.md`, **accepted as a design decision on 2026-12-21 with the owner's nine answers (AI outside gon; the deterministic layer first and alone; claims never written; contradicted suggestions rejected; what `gon scan` reads, `.go` becomes `.gon` only with `--write`; call-bound reassigned locals and literals into named types each a separate RFC; exported parameters are claims; a new command, `gon convert` unchanged)**. The deterministic layer (AN0, AN1, AN2, AN4) is implemented, not released; the `--facts`/`--suggestions` protocol (AN3) is next, as its own change (Q2).
- **RFC text**: no known stale figure left (the "2 and 2" and "10 and 4" markers were added in #82).
