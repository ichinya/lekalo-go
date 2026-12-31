#!/usr/bin/env bash
# Run from the package root after the host contract has installed the service.
set -euo pipefail
cli=${1:?expected an absolute path to the Lekalo CLI}
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
unset LEKALO_SERVICES LEKALO_PROJECT LEKALO_RUNTIME_LOCK
export LEKALO_PACKAGE_HOME="$scratch/cache"

# The README also documents a component with local rules, separate from services.
for service in discovery/go expressions/go; do
  project="$scratch/${service%/*}"
  mkdir "$project"
  awk -v key="  $service:" '
    /^```yaml$/ { inside = 1; block = ""; found = 0; next }
    inside && /^```$/ { if (found) { printf "%s", block; count++ } inside = 0 }
    inside { block = block $0 "\n"; if ($0 == key) found = 1 }
    END { if (count != 1) exit 1 }
  ' README.md > "$project/lekalo.yaml"
  (cd "$project" && "$cli" --json runtime lock)
done
