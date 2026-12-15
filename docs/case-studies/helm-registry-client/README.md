# One annotation, one Helm panic: what Gon would have said

*Case study. Every command and output below was run on 2026-12-15 with gon v1.30.0 against Helm's own history. [`reproduce.sh`](reproduce.sh) reruns it.*

## The bug

From Helm v4.0.0 to v4.2.3, `helm upgrade --dependency-update` could crash with a nil pointer dereference. When a chart declared an OCI dependency whose version was a range (say `^1.0.0`) and the dependency was not yet under `charts/`, Helm tried to list the registry's tags and panicked:

```text
panic: runtime error: invalid memory address or nil pointer dereference
helm.sh/helm/v4/pkg/registry.(*Client).Tags(0x0, ...)
    pkg/registry/client.go:792
helm.sh/helm/v4/internal/resolver.(*Resolver).Resolve(...)
    internal/resolver/resolver.go:151
helm.sh/helm/v4/pkg/downloader.(*Manager).resolve(...)
    pkg/downloader/manager.go:240
helm.sh/helm/v4/pkg/downloader.(*Manager).Update()
    pkg/downloader/manager.go:199
helm.sh/helm/v4/pkg/cmd.newUpgradeCmd.func2(...)
    pkg/cmd/upgrade.go:230
```

The cause is one missing line. Helm builds a `downloader.Manager` in five places in `pkg/cmd`: `install`, `upgrade`, `package`, `dependency update` and `dependency build`. Four of them pass `RegistryClient`. The one in `upgrade` did not:

```go
man := &downloader.Manager{
    Out:              out,
    ChartPath:        chartPath,
    Keyring:          client.Keyring,
    SkipUpdate:       false,
    Getters:          p,
    RepositoryConfig: settings.RepositoryConfig,
    RepositoryCache:  settings.RepositoryCache,
    ContentCache:     settings.ContentCache,
    Debug:            settings.Debug,
    SourceDateEpoch:  sourceDateEpoch,
    // RegistryClient missing
}
```

Helm fixed it in [helm/helm#32400](https://github.com/helm/helm/pull/32400) (commit `0604d8fb`, shipped in v4.2.4 and v4.3.0) by adding `RegistryClient: registryClient,` and a regression test. That test, run against the parent commit, produces the panic above; against the fix, it passes.

Go accepts the buggy literal without a word: a struct literal may leave any field at its zero value, and the zero value of a pointer is nil. Nothing in the type `*registry.Client` says "this one must be set".

## The annotation

Gon lets you say it. One character on the field declaration in `pkg/downloader/manager.go` (copied to `manager.gon`):

```diff
-	RegistryClient   *registry.Client
+	RegistryClient   !*registry.Client
```

`!*registry.Client` means "a Manager is never built with this field nil". Gon checks that at every place a `Manager` is constructed, in this package and in every package of the module that imports it.

## What Gon says

With the five `pkg/cmd` files that build a Manager copied to `.gon`, on the commit just before the fix:

```text
$ gon check ./pkg/cmd
pkg/cmd/upgrade.gon:218:14: error GN002: missing required non-nil field Manager.RegistryClient
```

That is the exact literal that crashed, and nothing else. On the fix commit:

```text
$ gon check ./pkg/cmd
ok
```

## What it cost

The run above is not the first run. The first run on the pre-fix commit printed five diagnostics, not one:

```text
pkg/cmd/dependency_build.gon:74:23: error GN001: cannot use value of type *registry.Client as !*registry.Client; use (!*registry.Client)(x) to make an explicit claim
pkg/cmd/dependency_update.gon:77:23: error GN001: ...
pkg/cmd/install.gon:322:23: error GN001: ...
pkg/cmd/package.gon:105:25: error GN001: ...
pkg/cmd/upgrade.gon:218:14: error GN002: missing required non-nil field Manager.RegistryClient
```

The four GN001 are at the sites that were *correct*. Each passes a `*registry.Client` that comes from `newRegistryClient(...)`, which returns `nil, err` on failure. The callers check `err` first, so the value is non-nil when it reaches the literal, but Gon v1.x is not flow-sensitive and does not follow that reasoning. It asks you to write the claim down:

```go
RegistryClient: (!*registry.Client)(registryClient),
```

That is the price: one claim per correct site (four here, plus an import of `pkg/registry` in three files), each resting on an `err` check a few lines above it. In exchange, the one site that forgot the field cannot pass `gon check`, and neither can the next one somebody adds.

The two kinds of diagnostic are different on purpose. GN001 says "show me this value is non-nil". GN002 says "you did not provide it at all". The bug was a GN002.

## What Gon did not do

Gon did not discover this bug. Helm's contributors found and fixed it. What this shows is narrower: the bug belongs to a class Gon is built for (a required pointer field left at zero at one construction site out of five), and a single annotation on the field turns it from a runtime panic behind a rarely used flag combination into a check-time error at the exact line.

Gon also finds nothing on its own in code nobody has annotated, by design. On current Helm main (`3d66be15`), copying `pkg/cmd`, `pkg/downloader`, `pkg/action` and `pkg/registry` to `.gon` without adding any `!` gives 11 GN001 with v1.30.0. None is a bug. All come from Part B binding: a local initialised with a non-nil value (`x := []string{}`, `m := map[string]string{}`) is treated as `!`, so a later `x = possiblyNil` is rejected. On `main` (`d91372b`, not released yet) a local that is later reassigned is no longer bound, and `gon scan` checks the `.go` files in place: the same four packages come back `ok`. The root packages of `spf13/cobra` (`27be414`) and `gin-gonic/gin` (`be25bc2`) are `ok` with both.

So the workflow is the one Gon was designed for: you write down the contracts you already rely on, one at a time, and Gon holds every construction site and call to them.

## Reproduce it

```bash
git clone https://github.com/helm/helm && cd helm
git checkout 0604d8fb^          # the commit before the fix
go install github.com/daniel-juvito/gon/cmd/gon@v1.30.0
bash /path/to/reproduce.sh . pre
# ok
# pkg/cmd/upgrade.gon:218:14: error GN002: missing required non-nil field Manager.RegistryClient
```

With `git checkout 0604d8fb` and `bash /path/to/reproduce.sh . fix`, both checks print `ok`. The script copies six files to `.gon`, adds the `!` on the field and the four claims, and runs `gon check`; it changes nothing that `git status` would not show.
