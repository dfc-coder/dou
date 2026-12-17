#!/usr/bin/env bash
set -euo pipefail

# Dou deliberately pins the native Microsoft TypeScript frontend. Upgrading this
# commit is a compatibility change and must be accompanied by the Dou test suite.
TYPESCRIPT_COMMIT="${DOU_TYPESCRIPT_COMMIT:-cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLS_DIR="${DOU_TOOLS_DIR:-$ROOT_DIR/.dou/tools}"
COMPILER="${DOU_TYPESCRIPT_COMPILER:-$TOOLS_DIR/tsc}"

mkdir -p "$(dirname "$COMPILER")"

if [[ -x "$COMPILER" ]]; then
  exit 0
fi

printf 'Bootstrapping Microsoft native TypeScript frontend at %s\n' "$TYPESCRIPT_COMMIT"
GOBIN="$(dirname "$COMPILER")" \
GOTOOLCHAIN=auto \
  go install "github.com/microsoft/TypeScript/tsc/cmd/tsc@${TYPESCRIPT_COMMIT}"

if [[ ! -x "$COMPILER" ]]; then
  echo "TypeScript compiler was not created at $COMPILER" >&2
  exit 1
fi

printf 'Microsoft TypeScript frontend: %s\n' "$COMPILER"
