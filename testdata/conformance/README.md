# Conformance fixtures: explicit non-nil conversion, Part A

These fixtures define the behaviour of Part A of
`docs/rfc-explicit-nonnil-conversion.md` before it is implemented, as the plan
`docs/plan-explicit-nonnil-conversion-part-a.md` requires (section 2 and 4).
They are read by `internal/conformance`.

- `manifest.json` lists every entry: its RFC clause, its kind (`preproc`, `fmt`,
  `check`, `tokenclass`), its status, the checker site and `diagnostics`, the set of codes that the fixture expects (a test
  compares it with the codes of the `want` part; it is empty for the other kinds).
- `syntax.txtar`, `fmt.txtar`, `flows.txtar` hold the fixtures as `ID/src` and
  `ID/want`. In a `preproc` want, `‹!›` stands immediately before a token that
  carries a non-nil `!`; it is written by hand and is the oracle for the offsets. In
  a `check` want, each line is `LINE CODE`; an empty want means no diagnostic. A
  `check` source must be valid Go once its `!` are stripped.
- `statements.txtar` holds the `check` fixtures of `docs/rfc-statement-coverage.md`
  (accepted 2026-12-12): `ST-*` for S1 and its scope rules, `CK-*` for comma-ok
  assignments (S2) and `RA-*` for `range` assignments (S3). All are enabled
  (S1 in #113, S2 and S3 in #114).
- `element_writes.txtar` holds the `check` fixtures of `docs/rfc-element-writes.md`
  (accepted 2026-12-12): `EW-*`. All 14 are enabled: ten turned green with the
  implementation, and `EW-SRC-01`, `EW-SWAP-01`, `EW-NEG-01` and `EW-NEG-02` stay silent
  on their writes (since container aliases, `EW-NEG-01` reports the alias itself, CA1).
- `function_values.txtar` holds the `check` fixtures of `docs/rfc-function-values.md`
  (accepted 2026-12-13): `FV-*`. All 11 are enabled: nine turned green with the
  implementation, and `FV-CLAIM-01` and `FV-NEG-01` stay silent.
- `container_aliases.txtar` holds the `check` fixtures of `docs/rfc-container-aliases.md`
  (accepted 2026-12-13): `CA-*`. All 11 are enabled: eight turned green with the
  implementation, and `CA-CLAIM-01`, `CA-SAFE-01` and `CA-NEG-01` stay silent.
- `part_b_reassigned.txtar` holds the `check` fixtures of `docs/rfc-part-b-reassigned.md`
  (accepted 2026-12-14): `RB-*`. Seven are pending-PR1 (red on v1.30.0); `RB-KEEP-01`,
  `RB-CLAIM-01` and `RB-DECL-01` are enabled and stay as they are.
- The token-class table is in `internal/conformance/tokenclass_test.go`.
- `pending-allowlist.txt` lists the entries whose status is `pending-PR…`. A test
  keeps it equal to the manifest, and a second test requires every pending entry
  to fail on the current code by a result that differs, so a fixture cannot rot as
  pending. A fixture that fails because its clean source is not valid Go (it uses
  syntax that the code does not know yet) is accepted only if it is valid Go once its
  `!` are stripped, without the preprocessor, so a typo in a pending fixture is caught
  now; any other runner error is a failure. A PR that
  implements a behaviour moves its entries to `enabled` in the manifest and removes
  them from the allowlist; the last PR leaves the allowlist empty.

The fixtures use the extension `.txtar`, not `.gon`, so that the production format
check of `.gon` files and the transpile gate of the pinned gon never read them.

Not covered by this suite yet, and why: the Go type error of a conversion that Go
rejects (it needs the CLI, because the checker treats a Go type error as non-fatal),
slots declared by `.gna` (they wait for the measurement of section 5 of the plan),
cross-package module-local slots, the JSON output and exit code of the ordinary-flow error (the
protocol conformance suite of `cmd/gon`), and the formatter cases with comments.
