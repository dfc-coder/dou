#!/usr/bin/env bash
set -euo pipefail

# Keep the production toolchain and dependency graph unchanged during research.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
revision=141c86e9c45882a6a34fffd606e40758301844c1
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
cp -R "$repo_root/internal" "$repo_root/cmd" "$work/dou/"
cd "$work/dou"
go mod edit -go=1.26.0 -require="$module@$compiler_version" -replace="$module=$fork@$compiler_version"
tags=embedded_frontend_spike,embedded_typescript
go test -mod=mod -tags="$tags" -c -o "$work/frontend.test" ./internal/frontend
go test -mod=mod -tags="$tags" -c -o "$work/compatibility.test" ./internal/compatibility
go build -mod=mod -tags="$tags" -o "$work/dou-bin" ./cmd/dou
go version -m "$work/dou-bin"

# No compiler executable, environment configuration, or PATH lookups are needed.
# The sentinel enables legacy test guards and cannot resolve to any executable.
env -i PATH=/nonexistent DOU_TYPESCRIPT_COMPILER=/nonexistent "$work/frontend.test" -test.v
env -i PATH=/nonexistent DOU_TYPESCRIPT_COMPILER=/nonexistent "$work/compatibility.test" -test.run '^TestTypeScriptCompatibilityBaseline$' -test.v

# Execute the actual Dou CLI with two TypeScript files and no frontend executable.
mkdir "$work/smoke"
printf 'export const value: number = 42;\n' > "$work/smoke/value.ts"
printf 'import { value } from "./value.ts"; console.log(value);\n' > "$work/smoke/main.ts"
output="$(env -i PATH=/nonexistent "$work/dou-bin" run "$work/smoke/main.ts")"
test "$output" = 42
printf 'Embedded CLI output: %s\n' "$output"
printf 'Embedded CLI bytes: %s\n' "$(wc -c < "$work/dou-bin")"

# The invalid compiler path is intentional: the embedded backend must handle all frontend calls.
DOU_TYPESCRIPT_COMPILER=/nonexistent go test -mod=mod -tags="$tags" ./internal/... ./cmd/...
go vet -mod=mod -tags="$tags" ./internal/... ./cmd/...
CGO_ENABLED=1 DOU_TYPESCRIPT_COMPILER=/nonexistent go test -mod=mod -race -tags="$tags" ./internal/... ./cmd/...
