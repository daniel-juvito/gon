#!/usr/bin/env bash
# Reproduce the gon result on Helm. Usage: reproduce.sh <helm checkout> <pre|fix>
#   pre = 0604d8fb^ (bug present), fix = 0604d8fb (upstream fix, helm/helm#32400)
# Needs gon v1.30.0 on PATH and the helm checkout at the matching commit.
set -euo pipefail
cd "$1"
mode="$2"
cmd=pkg/cmd
cp pkg/downloader/manager.go pkg/downloader/manager.gon
sed -i 's/^\tRegistryClient   \*registry.Client$/\tRegistryClient   !*registry.Client/' pkg/downloader/manager.gon
for f in upgrade install dependency_update dependency_build package; do cp "$cmd/$f.go" "$cmd/$f.gon"; done
# Explicit claims at the sites that pass a registry client (each follows an err check).
sed -i -E 's/(RegistryClient: +)registryClient,/\1(!*registry.Client)(registryClient),/' \
  "$cmd"/{upgrade,dependency_update,dependency_build,package}.gon
sed -i -E 's/(RegistryClient: +)client\.GetRegistryClient\(\),/\1(!*registry.Client)(client.GetRegistryClient()),/' "$cmd/install.gon"
files="install dependency_update dependency_build package"
[ "$mode" = fix ] && files="$files upgrade"
for f in $files; do
  grep -q '"helm.sh/helm/v4/pkg/registry"' "$cmd/$f.gon" ||
    sed -i '0,/^import (/s//import (\n\t"helm.sh\/helm\/v4\/pkg\/registry"/' "$cmd/$f.gon"
done
gon check ./pkg/downloader
gon check ./pkg/cmd
