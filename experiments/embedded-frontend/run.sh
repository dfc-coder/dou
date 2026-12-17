#!/usr/bin/env bash
set -euo pipefail

# Keep the production toolchain and dependency graph unchanged during research.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
revision=a10a51ce9ed5bfcedc5b5cf1bcfa1e9ed762a5db
module=github.com/microsoft/TypeScript/tsc
fork=github.com/dfc-coder/TypeScript/tsc
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

export CGO_ENABLED=0
export GOWORK=off

# Resolve the immutable fork commit to a Go pseudo-version. No local compiler
# copy, overlay, or mutation of the upstream module is needed.
cd "$work"
go mod download -json "$fork@$revision" > "$work/module.json"
compiler_version="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["Version"])' "$work/module.json")"
printf 'Fork: %s@%s (%s)\n' "$fork" "$compiler_version" "$revision"

# Copy only the Go module sources needed by the proof.
mkdir "$work/dou"
cp "$repo_root/go.mod" "$work/dou/"
if [[ -f "$repo_root/go.sum" ]]; then
    cp "$repo_root/go.sum" "$work/dou/"
fi
cp -R "$repo_root/internal" "$work/dou/"
cd "$work/dou"
go mod edit -go=1.26.0 -require="$module@$compiler_version" -replace="$module=$fork@$compiler_version"
go test -mod=mod -tags=embedded_frontend_spike -c -o "$work/frontend.test" ./internal/frontend
go version -m "$work/frontend.test"

# No compiler executable, environment configuration, or PATH lookups are needed.
env -i PATH=/nonexistent "$work/frontend.test" -test.run '^TestEmbeddedFrontendSpike$' -test.v
