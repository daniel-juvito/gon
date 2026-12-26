#!/usr/bin/env bash
# Prints the newest version in CHANGELOG.md (for example 1.33.0): the first
# "## [X.Y.Z]" heading. "## [Unreleased]" is not a version and is skipped.
# Usage: scripts/release-version.sh
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(awk '
  /^## \[Unreleased\]/ { next }
  /^## \[/ { if (match($0, /^## \[[0-9]+\.[0-9]+\.[0-9]+\]/)) print substr($0, 5, RLENGTH - 5); exit }
' CHANGELOG.md)
if [ -z "$version" ]; then
  echo 'CHANGELOG.md: the first heading after "## [Unreleased]" must be "## [X.Y.Z]"' >&2
  exit 1
fi
echo "$version"
