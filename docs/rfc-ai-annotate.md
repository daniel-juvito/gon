# RFC: `gon annotate`, suggested `!` that gon proves, flags or rejects

**Status: ACCEPTED as a design decision (2026-12-21, the owner), with the nine recommended answers of §8.** The acceptance is a design decision only: the
implementation, the merge, a version and a release each need their own go-ahead. **Implemented and released in v1.33.0:** AN0, AN1, AN2 and AN4, with no AI (Q2), then AN3 (`--facts`, `--suggestions`) as its own change; see §12. Written after the owner's question
(2026-12-20: should gon have a tool that converts Go to Gon with AI help, and is it needed?).
**Amends:** answer 5 of `docs/rfc-part-b-binding-and-convert.md` §8 ("no `!` is proposed for parameters, results or fields"), for a new command only; `gon convert` is unchanged.
**Measured against:** gon v1.32.0 (`main` 40c8adf) and three public modules used by earlier RFCs: `gin-gonic/gin@c46982b`, `helm/helm@3d66be1`, `prometheus/client_golang@ed651d3`,
with a measurement prototype that lives outside the repository and is not part of this change (§7).

## 1. Summary

Go is already readable by gon as it is (`gon scan`, v1.31). What it is not is *annotated*: plain Go has no `!`, so gon has almost nothing to say about it. The field
report of 2026-12-14 (33 private production repositories, 2,476 non-test files, gon v1.29.0) found 28 diagnostics, all from the Part B binding, and since v1.31 (R1 of
`docs/rfc-part-b-reassigned.md`) that pattern no longer produces one (measured on its minimal forms; the 33 repositories were not re-run). So "convert Go to Gon" means, in practice, **writing the `!`**, and that is the slow part of adopting gon: every `!`
on a parameter is an obligation for every caller, every `!` on a result is an obligation for every `return`, and the author has to find the ones that hold.

This RFC adds one command, `gon annotate`, that writes `!` into the source under one rule: **a suggestion may come from anywhere, including an AI model, but gon decides.**

| Part | What | Recommended answer |
|---|---|---|
| **AN0** | the only edit is a `!` inserted at a type position; removing the `!` gives the original bytes, so the generated `.go` is the input (up to `gofmt`) | Q3 |
| **AN1** | a command `gon annotate`, preview by default and `--write`, like `gon convert` | Q5, Q9 |
| **AN2** | a deterministic layer: `!` that the checker's own rules prove, found by a fixpoint over the module, with no AI | Q2 |
| **AN3** | an AI layer outside gon: gon exports the facts, an external model returns a list of positions with evidence, gon never runs a model | Q1 |
| **AN4** | the gate: every suggestion, deterministic or not, is applied and re-checked over the whole module, and comes out **proven**, **claim**, **contradicted** or **rejected** | Q3, Q4, Q8 |

`T` stays nilable and `!T` stays non-nil. No rule of the checker changes, no diagnostic code is added, and `gon check` judges an annotated file exactly as it
judges one written by hand.

## 2. Why

### 2.1 What gon says about plain Go today

On a module with no `!`, the checker has only three sources of diagnostics: the Part B binding (a local bound by its initialiser, now only when no use breaks it), the
bundled `.gna` contracts (`io`, `os`) and `.gna` validation. Measured with `gon scan ./...` on v1.32.0:

| Module | Non-test, non-generated `.go` of the root module | `gon scan ./...` |
|---|---:|---|
| gin | 53 | ok, nothing |
| helm | 313 | ok, nothing |
| client_golang | 75 | 2 GW001 (two true redundant nil checks, Part B) |

That is the correct answer for unannotated code, and it is why adoption stalls: gon's value starts with the first `!`, and the first hundred `!` are manual work.

### 2.2 How many places could take a `!`

Every declaration position of a pointer, slice, map, channel, function or interface type, counted by the prototype (§7), non-test and non-generated code, `error` counted apart:

| | gin | helm | client_golang |
|---|---:|---:|---:|
| results (of which `error`) | 274 (142) | 1,519 (850) | 406 (140) |
| parameters, variadic excluded | 210 | 809 | 335 |
| struct fields | 60 | 301 | 212 |

`error` results are almost always nilable by design and are left out of everything below. That leaves, in helm alone, about 670 result positions, 800 parameters and
300 fields to decide. A person decides them one by one; a tool can decide many of them with no judgment at all (§3, §7.2), and can rank the rest.

### 2.3 The risk the owner named

An AI model that marks something non-nil when it can be nil would hide a real bug. §5 shows why, in gon, a wrong `!` mostly cannot hide anything: the checker does not
trust a `!`, it moves the obligation to wherever the value comes from. The places where a wrong `!` *can* pass silently are exactly the places gon does not check, and
the gate classifies a suggestion that lands there as a **claim**, which is never written without the author (Q3).

## 3. What gon already infers without AI, and what is missing

### 3.1 Present on `main` (v1.32.0)

| Fact | Where | What it gives an annotation tool |
|---|---|---|
| Recognised non-nil sources: composite literal, function literal, any `&operand`, `new`, `make`, `append` with an element or a recognised base, a slice of a recognised value, `(!T)(x)`, a `!` identifier, a call whose first result is `!T`, a `!` field | `internal/checker/flow.gon` `isRecognisedSource`, `interface_contracts.gon` `isNonNilSource` | the proof rule for a `!` result: every `return` operand recognised |
| Part B binding of locals, with R1 demotion and its fixpoint | `binding.gon`, `convert.gon` `partBFixpoint` | locals that stay non-nil inside a function (flow-insensitive) |
| Return-value contracts: a call of a `!T` result binds its local | `annotations.gon` `resolveCallResults`, `binding.gon` | proofs chain across functions once a callee is annotated |
| Source contracts across packages (v1.14) | `internal/gna/source.gon` | a `!` written in one package is enforced in its importers |
| Field contracts: construction completeness (GN002), writes (GN001), `new(T)` and unkeyed literals | `fields.gon`, `construction.gon` | the proof obligations of a `!` field |
| GW001 on a `!` name compared with `nil`, GW003 on a redundant type assertion | `checker.gon` | evidence that an author expected nil there |
| `gon convert`: a plan, a preview by default, `--write`, and a gate that refuses a rewrite that changes the diagnostics | `cmd/gon/convert.gon` | the shape of the command and of the gate |
| `gon scan`: reads `.go` in place, skips tests and generated files | `cmd/gon/scan.gon` | the operand set and the baseline |

### 3.2 Missing

- **M1. No inference on declarations.** Nothing proposes `!` on a result, parameter, receiver or field. Part B answer 5 (2026-11-27) kept it out of `gon convert` on purpose.
- **M2. No fixpoint across functions.** A result is provable only once the results it calls are annotated; today that order is the author's.
- **M3. No evidence pass.** gon does not collect, per site, whether the code compares the value with `nil`, dereferences it without a check, or passes it through.
- **M4. No writer for `!`.** `gon convert` inserts `(T)(...)`; `gon fmt` preserves `!`; nothing inserts one.
- **M5. No before/after comparison for a declaration change.** `gon convert`'s gate compares diagnostics for its own edit kind only.
- **M6. No format for outside suggestions**, and no way to export the facts a model would need (§4.3).

## 4. Design

### 4.1 AN0: the edit is a `!` and nothing else

A suggestion names a position (a result, a parameter, a receiver, a field, a local declared with a written type) and nothing else. gon writes the `!` itself.
The check, for every file written: deleting the inserted `!` gives the original bytes, and `gon transpile` of the result is identical to the original `.go` up to `gofmt` (transpile formats its output).

So the program that runs is the program that was there: an annotation cannot change behaviour, and a model cannot slip code into a diff because it never writes a diff.
`(!T)(x)` changes the generated Go (`(T)(x)`) and is a claim by definition (RFC §6.2), so `gon annotate` never writes one (Q3).

### 4.2 AN2: the deterministic layer (no AI)

A least fixpoint over every function of the module, with the checker's own recognition (not a copy of it, see §7.2):

1. **Results.** Result *i* of `f` is proven when `f` has at least one `return`, no bare `return`, and operand *i* of every `return` (closures excluded) is a recognised
   source under the facts proven so far (a local counts when Part B, R1 included, keeps it bound, or when every write to it is recognised). Repeat until nothing new.
2. **Parameters and receivers.** A parameter is proven `!` when every call site in the checked set passes a recognised value **and** no code outside the checked set
   can call it: the function is unexported, or in an `internal/` or `main` package, and its value does not escape as a function value or through an interface.
   Otherwise it is at most a claim (§4.4, Q8).
3. **Fields.** A field is proven `!` when every construction of its struct sets it with a recognised value (keyed, unkeyed, no `new(T)`, no zero value), every write is
   recognised, and the struct is not decoded into (`json`, `yaml` and similar tags, or a pointer to it passed to a decoder). Otherwise at most a claim.

Steps 2 and 3 feed step 1 and the other way round; the fixpoint runs them together. Interface methods and function types are not annotated by AN2: a method set
checked against an interface is an open row of the backdoor register (`docs/nilability-backdoors.md` §2.2).

AN2 alone is useful with no model at all (Q2): §7.2 measures between 41% and 87% of its candidates surviving the gate even with a cruder copy of the rules.

### 4.3 AN3: the AI layer, outside gon

gon does not call a model, store a key or open a network connection. Two flags make the protocol:

- `gon annotate --facts ./...` writes one JSON document: for every candidate position, its kind, its type, what AN2 proved or could not prove and why (the
  `return` or call site that blocks it), and the evidence of M3 (nil comparisons, unguarded dereferences, pass-through, decode tags, exported or not), with
  file and line. This is what a model reads, together with the source.
- `gon annotate --suggestions s.json ./...` reads a list of `{file, line, position, evidence}` entries. `position` names a declaration slot (result *i* of `F`,
  parameter `p` of `F`, field `S.f`). `evidence` is free text that gon shows to the author and never interprets.

Any client can fill the role: Claude Code, another agent, an LSP code action, or a person. What a model is good at here is what AN2 cannot do: read a doc comment
("returns nil if not found"), a name (`MustX`, `NewX`), a constructor convention, and propose an *order* (which callers to annotate first so that a callee becomes
provable). What it is not trusted with is the verdict.

### 4.4 AN4: the gate

For a set of suggestions *S* (from AN2, from a model, or both) on a module:

1. **Apply** each suggestion under AN0. A position that does not exist, or a type that is not of a nilable kind, is **rejected** (no file is touched).
2. **Re-check** the whole module (every package, because a `!` in one package is enforced in its importers since v1.14) and compare with the baseline: *D*<sub>before</sub>
   and *D*<sub>after</sub>.
3. **Attribute** every diagnostic in *D*<sub>after</sub> \ *D*<sub>before</sub> and in *D*<sub>before</sub> \ *D*<sub>after</sub> to a suggestion: a diagnostic in the body of an annotated function goes
   to its result; at an argument, to the parameter; on a local bound by a call, to the callee's result (the binding records its initialiser); on a
   construction or a write, to the field. When two suggestions share a diagnostic, check them apart (bisect).
4. **Classify**, then drop what is not accepted and repeat from 1 until nothing changes (the prototype needed 2 to 4 rounds):

| Class | Rule | Default |
|---|---|---|
| **rejected** | a new error (GN001, GN002, GN003, a Go type error) attributed to it, or AN0 fails | not written; the report names the diagnostic |
| **contradicted** | it turns a `nil` comparison that is already in the code into GW001 ("always false" / "always true") on the annotated name, or a type assertion into GW003, inside the code that owns the value | not written; the report quotes the line: the Go author defended against nil there |
| **claim** | no new error, but AN2's rules do not derive it: a parameter reachable from code gon does not check, a decoded field, a method read through an interface, a position whose proof needs another claim | not written by default (Q3); listed with the model's evidence |
| **proven** | no new error, and AN2's rules derive it from the source and from other **proven** suggestions only | written with `--write` |

**"Hides a warning"** is a separate check on the same comparison: a diagnostic in *D*<sub>before</sub> that disappears and is attributed to a suggestion. For a proven
suggestion it is a real fix (the value that was ordinary is now proven non-nil). For a claim it means **the claim is what silences it**: the report says so in its first
line, with the diagnostic it removed, and a later proof that depends on that claim is a claim too (proofs record their premises, like `ContractTrace`).

A GW001 that a **proven** result causes in a *caller* (`if r := New(); r == nil`) is neither: the check is dead code. The report counts these ("makes 3 nil checks
redundant") and changes nothing.

### 4.5 AN1: the command

```text
gon annotate [--write] [--facts] [--suggestions file.json] [--json] <dir | dir/... | file>...
```

- Operands and discovery as `gon scan` (a `.gon` and its `.go` twin are one file; tests and generated files are not annotated).
- Default: AN2 only, a preview diff plus the report; nothing is written. `--write` writes the **proven** set and nothing else.
- With `--suggestions`, the outside list is gated together with AN2's own candidates.
- A plain `.go` file that receives a `!` becomes a `.gon` file of the same base name (Q5); `gon transpile` writes the `.go` back where the project commits it
  (`docs/apps-without-generated-go.md` says when a project does).
- Exit codes as `gon convert`: 0 done (a preview that shows changes is 0), 1 a file cannot be annotated safely, 2 usage or input.

## 5. Why a wrong `!` mostly cannot hide a bug, and where it can

gon is not flow-sensitive and does not trust a written `!`: since v1.22 an ordinary value into a `!T` slot is GN001, so every `!` is an obligation at the place the
value comes from.

- A wrong `!` on a **result** makes the `return nil` (or ordinary `return x`) in its body GN001.
- A wrong `!` on a **parameter** makes every caller that passes an ordinary value GN001, and its own `if p == nil` GW001.
- A wrong `!` on a **field** makes every construction without it GN002 and every write of an ordinary value GN001.

So inside the checked code a wrong `!` moves an error, it does not remove one. The silent paths are the ones gon cannot see, and each maps to a **claim** rule of §4.4:

| Silent path | Why | Gate rule |
|---|---|---|
| `(!T)(x)` and `.gna` contracts | written claims, by design | never written by annotate; a `.gna` entry for a dependency is proven only from the dependency's own source with AN2 |
| callers gon does not check: other modules, plain Go not scanned, tests, generated code | the obligation of a `!` parameter falls on code with no checker | exported, escaping or interface-reachable parameters are claims |
| decoding and reflection (`json.Unmarshal` into a `!` field) | register §2.4 | tagged or decoded structs: field claims |
| a method read through an interface whose signature says `T` | register §2.2, open row | methods are not proven through interfaces |
| goroutines, `unsafe`, cgo, `recover` | outside the checker | stated in the report, not tested |

§7.3 measures it: every wrong suggestion that the prototype planted (a `!` on a parameter the code checks for nil) produced at least one diagnostic.

## 6. Interactions

- **Part B and call-bound locals (found by the measurement).** A *true* `!` on a result can break a caller: `cnt := NewCounterVec(...)` binds `cnt` by the
  return-value contract, and a later `cnt = are.ExistingCollector.(*CounterVec)` is GN001. R1 of `docs/rfc-part-b-reassigned.md` demotes a local bound by a
  structural initialiser that is later reassigned, but not a local bound by a `!T` call. Measured: 3 such suggestions in client_golang (4 GN001) and 2 in helm (4 GN001). The gate rejects them
  today, with the caller line; Q6 asks whether R1 should cover call-bound locals.
- **Named types (found by the measurement).** A function literal returned as a named function type (`func Logger() HandlerFunc { return func(c *Context){...} }`),
  `make(map...)` returned as a named map type, and `[]*Info` returned as a named slice type are not recognised into `!HandlerFunc`, `!files`, `!ResourceList`
  (C11 of the explicit-conversion RFC: a contract is never carried to a different type). So is a `!` interface value returned as another interface type
  (`return prometheus.NewGaugeFunc(...)` from a function that returns `prometheus.Collector`). This is the largest single class of rejected candidates (§7.2). Q7.
- **`gon convert`** is unchanged: it keeps locals nilable, `gon annotate` adds contracts. Running convert first and annotate second is the adoption order the docs
  would describe.
- **`--strict`** does not apply to annotate (it writes, it does not judge).
- **`gon lsp` / gon-vscode**: a later code action can offer the proven `!` of one function. Not part of this RFC.

## 7. Measurement (prototype)

### 7.1 The prototype

The prototype (about 650 lines of Go on `go/packages`, outside the repository) loads a module, runs a simplified copy of the recognition rule as a least fixpoint
over results, collects M3's evidence for parameters and fields, and writes a scratch copy where every non-test, non-generated `.go` is copied to `.gon` with `!`
inserted at the chosen positions (AN0: insertion only). A driver script runs `gon check --json ./...` (v1.32.0) on the copy, subtracts the baseline, attributes
each new diagnostic to a suggestion (function body or call argument), drops the suggestions with an error and repeats. Attribution in the prototype is cruder than
§4.4 step 3: a diagnostic on a local bound by a call is left "unattributed", and the numbers below say where.

The copy of the rule is deliberately not the checker's. It recognises a function literal, a composite literal or `make` into any type with that underlying
type, which gon does not (C11). That difference is what the first rounds of the gate catch.

### 7.2 The deterministic layer, re-checked by gon

Results only (the prototype's "proven" class), every `!` applied at once, then the gate:

| | gin | helm | client_golang |
|---|---:|---:|---:|
| candidates (prototype) | 29 | 246 | 108 |
| rejected: the value has another type than the result (C11): a literal or `make` into a named type, or one interface into another | 9 | 99 | 11 |
| rejected: depended on a rejected one, rounds 2 to 3 | 8 | 2 | 0 |
| rejected: a caller rebinds the local (§6) | 0 | 2 (4 GN001) | 3 (4 GN001) |
| **accepted by gon** | **12** (41%) | **143** (58%) | **94** (87%) |
| caller nil checks made redundant (GW001/GW003, info) | 0 | 1 | 1 |
| rounds to a fixed point | 4 | 3 | 2 |

With the checker's own recognition (AN2 as specified), the 129 candidates of the first two rows would not have been proposed at all, so the deterministic layer
would come out at the "accepted" row with no rejection other than the caller rebinding. That is the reason AN2 must reuse `isRecognisedSource` and not re-implement it.

Parameters (prototype class "dereferenced, never compared with nil, every in-module caller passes a recognised value"): gin 1, client_golang 3, helm 29.
Applied *without* the result layer, gin's one had no diagnostic, client_golang's three had one GN001 at a caller, and helm's 29 had 41 GN001 at callers, because the callers' values were recognised only through results
that were not annotated in that run. A parameter's proof has premises; the gate must check a suggestion together with the proven facts it uses (§4.4, "proofs record
their premises").

### 7.3 Planted wrong suggestions

To test the risk of §2.3, the prototype planted a `!` on every unexported parameter that the function compares with `nil` (the code says it can be nil):

| | gin | helm | client_golang |
|---|---:|---:|---:|
| planted | 3 | 23 | 8 |
| with a GW001 on the function's own nil check (contradicted) | 3 | 23 | 8 |
| GN001 at callers passing `nil` or an ordinary value, all planted suggestions together | 6 | 30 | 35 |
| **with no diagnostic at all** | **0** | **0** | **0** |

The GW001 row is certain by the way the experiment was built (each planted `!` sits on a parameter the function compares with `nil`); it shows that the gate reads
the signal, not that it is rare. The GN001 row is the stronger result: the wrong contract was reported where the `nil` actually comes from.

Example (client_golang): a `!` on `err` of `processCollector.reportError` makes 6 callers GN001 "cannot pass nil as non-nil argument 2" and the function's own
`if err == nil` GW001.

### 7.4 What is left for a model

After AN2, the positions that are neither proven nor `error`:

| | gin | helm | client_golang |
|---|---:|---:|---:|
| results not proven | 103 | 423 | 158 |
| parameters compared with `nil` (likely nilable) | 5 | 29 | 12 |
| parameters dereferenced unchecked, exported or with ordinary callers | 16 | 180 | 55 |
| parameters only passed through | 188 | 571 | 265 |
| fields compared with `nil` / decoded (tags) / neither | 15 / 0 / 45 | 46 / 90 / 165 | 35 / 24 / 153 |

Most of these become provable only by annotating something else first (the pass-through parameters are the chain between a constructor and a use). That is where
a model helps: proposing the chain and the order. The gate then proves what it can and labels the rest as claims. A model's verdict on its own adds nothing that
gon trusts.

## 8. Questions for the owner, with recommended answers

1. **Q1. Where does the AI run?** Recommended: **outside gon**: `--facts` exports, `--suggestions` imports, any client (Claude Code, an agent, the LSP, a person) fills
   the middle (§4.3). gon stays offline, deterministic and free of keys. Alternative: a built-in client for one API (one vendor, a network dependency in a checker,
   and output that changes between runs).
2. **Q2. Release order.** Recommended: **AN2 first, alone** (deterministic, no AI, useful by itself: §7.2), then the `--facts`/`--suggestions` protocol as its own
   release. Alternative: both at once.
3. **Q3. Claims.** Recommended: **never written by `gon annotate`**: listed in the report with the model's evidence, for the author to write by hand if they agree.
   A `(!T)(x)` is never written. Alternative: `--accept-claims` writes them (faster adoption, and a claim then looks like a proven `!` in the source).
4. **Q4. Contradicted suggestions** (a `!` that turns an existing nil check into GW001). Recommended: **rejected, always**, with the line of the check. Alternative:
   treat them as claims (the check may be dead defensive code, but gon cannot tell, and this is the class §7.3 shows a wrong model would produce).
5. **Q5. Which files.** Recommended: **what `gon scan` reads**; a plain `.go` that receives a `!` becomes a `.gon` of the same base name, and only with `--write`.
   Alternative: `.gon` only (the author renames first; simpler, but the tool then cannot help with the first step of adoption).
6. **Q6. A true `!` result that breaks a caller's reassigned local** (§6). Recommended: **a separate RFC** extending R1 of the reassigned-locals RFC to locals bound by a
   `!T` call; until then the gate rejects such a suggestion and names the caller line. Alternative: annotate also rewrites the caller with `var x T = ...` (a second
   edit kind, against AN0).
7. **Q7. Literals into named types** (C11, §6). Recommended: **a separate small RFC and measurement** on whether a function literal, a composite literal or `make`
   whose type is a named type with that underlying type is a recognised source of `!Named` (it is the same value, not a conversion). It is the largest class in §7.2.
   Alternative: leave C11 as it is; annotate then skips those results.
8. **Q8. Parameters of exported functions.** Recommended: **claims**, even when every caller in the module passes a recognised value, because callers outside the
   module are not checked. Alternative: proven when the module is an application (`main` packages only), claims in a library.
9. **Q9. A new command or a flag of `gon convert`.** Recommended: **a new command, `gon annotate`**; convert keeps answer 5 (it never proposes `!`). Alternative:
   `gon convert --annotate` (one command for adoption, but two opposite edit kinds behind one name).

## 9. Alternatives

- **The model writes a diff and gon checks it.** Rejected: a diff can change code as well as types; AN0 makes that impossible by construction.
- **No AI at all, AN2 only.** Viable and the first release under Q2. It leaves the pass-through chains (§7.4) to the author.
- **Default non-nil with a nilable marker** (v2 candidate, `docs/backlog.md`). Removes most `!` but changes the meaning of `T`; out of scope.
- **Flow-sensitive inference** (a v1 non-goal). Would prove more results (`if x == nil { x = new(T) }; return x`); out of scope.

## 10. Limits

- AN2 is flow-insensitive like the checker: `if p == nil { return &T{} }; return p` is not proven.
- The gate proves what gon checks and nothing more; the silent paths of §5 stay silent for code written by hand too.
- The prototype's numbers are for its own copy of the rule (§7.1); the implementation will differ, mostly by proposing less.
- The 33 private repositories of the field report were not re-run (not available here); §2.1 uses only their published aggregate.

## 11. Release

Accepting this RFC approves the design only. The implementation would be at least two pull requests (AN0+AN2+AN4 with `gon annotate`, then AN3's protocol),
each with its own go-ahead; the version and the date of a release are the owner's.

## 12. Implementation notes (AN0, AN1, AN2, AN4)

- **The probe.** `internal/checker/annotate_probe.gon` records, during the walk, the operands of every `return`, call argument, composite literal and field write against the
  positions that carry no `!` yet, with `probeAccepts`: the predicates of `checkReturnStmt`, `checkCallExpr` and the field checks (nil, D3b/D3d for interfaces,
  `flowOutcome` for the other kinds). An AST pass counts the operands it expects; a position whose operands the walk did not all see is not vouched for.
- **The fixpoint and the gate are one loop.** A round checks the module with the current set; if a new error appears, the positions it is attributed to are rejected
  for good and the round is repeated; otherwise the positions the probe now vouches for are added. A rejected position's dependents then fail their own probe or
  their own check in the next round. An error the probe cannot place drops the last batch of its package (none was needed on the measured modules).
- **In memory.** An annotated file is never written during the gate: the checked package gets the `!` offsets, and every other package reads the annotated source
  through `gna.SourceResolver.Virtual`. The clean Go does not change, so the module overlay and the types do not either.
- **Fields need more than the checker.** `make([]S, n)`, a map lookup and a channel receive give a zero `S` with no construction that the checker sees (GN002 does not
  cover them), so a struct held by value in a slice, a map, a channel or a type argument anywhere in the module only has claims. This is a gap of the checker for
  hand-written `!` fields too, recorded here for the backdoor register.
- **Receivers** are not proposed: the checker does not check the receiver of a call against a `!` receiver, so it could only be a claim.
- **Attribution** uses positions, not messages: the probe records where each operand of each position is (`Blame`), the constructions (`GN002`), the nil comparisons
  (`GW001`), and the caller locals bound by a call, also in a multi-value assignment (§6). GW003 in a caller is not counted yet.
- **AN3.** `position` names are `result N of F`, `parameter NAME of F` (or `parameter N of F`) and `field S.NAME`; `--facts` gives the name to copy for every
  position. A suggestion is gated with AN2's positions in the claims pass: proven if AN2 proves it, otherwise applied on top of the proven set like a claim. A suggestion
  that names no position is reported and touches nothing. `line` in a suggestion is advisory.
- **Measured** in `CHANGELOG.md` ([1.33.0]).
