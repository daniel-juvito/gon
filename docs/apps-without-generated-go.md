# Applications without generated `.go`

An application repository can commit only its `.gon` sources and let CI write
the `.go` with `gon transpile` or `gon build`. This page says when that works,
what to ignore, and what CI and local development need. It needs a Gon release
newer than v1.30.0 (`docs/rfc-ephemeral-go.md`, EG1 and EG2): with v1.30.0 and
older, a package whose imports have no `.go` on disk does not type-check.

## When to use it

- **An application or a service** that CI builds from a clone, with
  `gon build` (or `gon transpile` and then `go build`).
- **Not a library.** `go get`, `go install module@version` and the module proxy
  serve the files that are in the repository, and they have no `.gon` step. A
  module that others import keeps committing its `.go`, as Gon itself does
  ([dogfood](dogfood.md), D2, with a CI gate that proves the two agree).

## What to ignore

Ignore only the `.go` that sits next to a `.gon` of the same base name: that is
the file `gon transpile` writes. Do **not** ignore `*.go`: that also hides
hand-written Go, generated protobuf or mock code, tests (`*_test.go` stay Go;
`gon transpile` does not write them), and packages that are not converted yet.

Run this at the module root. It prints the exact list in `.gitignore` form,
using the same walk as `./...`: it skips `testdata`, `vendor`, names that start
with `_` or `.`, nested modules and `*_test.gon`.

```bash
find . \( -type d \( -name testdata -o -name vendor -o -name '[._]?*' \) -prune \) \
  -o \( -type d ! -path . -exec test -e '{}/go.mod' ';' -prune \) \
  -o \( -type f -name '*.gon' ! -name '*_test.gon' -print \) |
  sed -e 's|^\./|/|' -e 's|\.gon$|.go|' | LC_ALL=C sort
```

Add its output to `.gitignore`, and run it again when you add a `.gon`. To stop
tracking files that are already committed:

```bash
git rm --cached cmd/app/main.go internal/shop/shop.go   # the paths it printed, without the leading /
```

A `.go` you forget to ignore is caught by this CI step, which fails when a
`.go` next to a `.gon` is tracked:

```bash
tracked=$(git ls-files -- '*.gon' ':!:*_test.gon' |
  grep -Ev '(^|/)(testdata|vendor)/' |
  while read -r f; do
    g="${f%.gon}.go"
    if git ls-files --error-unmatch -- "$g" >/dev/null 2>&1; then echo "$g"; fi
  done)
if [ -n "$tracked" ]; then
  echo "generated .go is committed; remove it with git rm --cached:" >&2
  echo "$tracked" >&2
  exit 1
fi
```

## CI

Install a pinned Gon, then check, transpile, vet, test and build. No gate that
compares `.gon` and `.go` is needed, because the `.go` is always written fresh.

```yaml
- uses: actions/setup-go@v5
  with:
    go-version-file: go.mod
- name: Install gon
  run: go install github.com/daniel-juvito/gon/cmd/gon@<version>   # a pinned release newer than v1.30.0
- name: No generated .go committed
  run: ./scripts/check-no-generated-go.sh   # the step above, saved as a script
- run: gon check ./...
- run: gon transpile ./...
- run: go vet ./...
- run: go test ./...
- run: gon build ./cmd/app -o bin/app
```

- `gon transpile ./...` writes every package in dependency order, and only
  packages that pass the check.
- `gon build ./cmd/app` alone also works on a fresh clone: it checks and writes
  `cmd/app` and every main-module package with `.gon` sources that it imports,
  then runs `go build`. The transpile step is there for `go vet` and `go test`,
  which read `.go` from disk.
- Building Gon needs Go 1.27.0 or newer; with `GOTOOLCHAIN=auto`, `go install`
  downloads it (see the README's *Go versions*). Your own module keeps its `go`
  directive.
- Build tags for `gon build` go in `GOFLAGS` (`GOFLAGS=-tags=prod gon build ./cmd/app`).
  A `-tags` written after the target goes to `go build` but is not used to find
  the packages the target imports.

## Local development

- **`gon check` and gon-vscode** need nothing: they read the `.gon` of every
  package in the module, whether its `.go` is there or not.
- **`gopls`, `go test`, `go vet` and `go build`** read the `.go` on disk. Run
  `gon transpile ./...` after a clone, a pull or a branch switch, as you would
  run `go generate`. Until then, the editor shows errors such as an undefined
  name in a package whose `.go` is missing or stale.
- **`gon build ./cmd/app`** rewrites the stale `.go` of the target and its
  imports before it builds, so the binary never runs code that differs from its
  `.gon`.

## What does not work

- **`go install <module>/cmd/app@version`** cannot build such a repository,
  because the module it downloads has no `.go` for the `.gon` packages. Build
  it from a clone with `gon build`.
- **There is no `gon test` or `gon go` wrapper.** Run `gon transpile ./...`,
  then the go command.
