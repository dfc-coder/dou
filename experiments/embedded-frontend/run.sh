#!/usr/bin/env bash
set -euo pipefail

# Do not edit the production go.mod or vendor the compiler in Dou.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
revision=cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0
module=github.com/microsoft/TypeScript/tsc
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

export CGO_ENABLED=0
export GOWORK=off

# The pinned module is already used by Dou's production CI.
cd "$work"
go mod download -json "$module@$revision" > "$work/module.json"
compiler_dir="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["Dir"])' "$work/module.json")"
compiler_version="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["Version"])' "$work/module.json")"

mkdir "$work/tsc" "$work/dou"
cp -R "$compiler_dir/." "$work/tsc/"
chmod -R u+w "$work/tsc"
mkdir "$work/tsc/doubridge"
cp "$repo_root/experiments/embedded-frontend/doubridge/bridge.go.txt" "$work/tsc/doubridge/bridge.go"
gofmt -w "$work/tsc/doubridge/bridge.go"

# Copy only the Go module sources needed by the proof.
cp "$repo_root/go.mod" "$work/dou/"
if [[ -f "$repo_root/go.sum" ]]; then
    cp "$repo_root/go.sum" "$work/dou/"
fi
cp -R "$repo_root/internal" "$work/dou/"
cd "$work/dou"
go mod edit -go=1.26.0 -require="$module@$compiler_version" -replace="$module=$work/tsc"
go test -mod=mod -tags=embedded_frontend_spike -c -o "$work/frontend.test" ./internal/frontend

# No compiler executable, environment configuration, or PATH lookups are needed.
env -i PATH=/nonexistent "$work/frontend.test" -test.run '^TestEmbeddedFrontendSpike$' -test.v
