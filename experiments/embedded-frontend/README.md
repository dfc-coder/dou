# Embedded Microsoft TypeScript frontend spike

This research branch does not change the runtime, the normal frontend, or the production Go toolchain. It tests linking the existing Microsoft compiler parser and AST encoder into the same Go process as Dou, rather than launching tsc.

## Reproduce

Requirements: Go 1.26, Bash, Python 3, and access to the pinned Go module.

```sh
bash experiments/embedded-frontend/run.sh
```

The script downloads the exact compiler revision already pinned by Dou, adds the proposed public bridge to a temporary copy, and compiles a tagged test against the existing Dou AST decoder with CGO disabled. Production dependencies remain unchanged. The test binary runs with an empty environment and an unusable PATH.

The bridge template is proposed fork code, not a new parser. It lives beside Microsoft's internal packages so Go's internal-package visibility is respected. The proof expects a valid SourceFile and function declaration, rejects malformed TypeScript and relative names, and depends on the existing AST decoder's protocol version check.

## Upstream and ownership

- Upstream: https://github.com/microsoft/TypeScript
- Baseline revision: cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0
- Proposed fork: dfc-coder/TypeScript
- Keep the upstream module path github.com/microsoft/TypeScript/tsc to avoid rewriting internal imports; Dou will pin a specific fork revision with a Go module replacement.
- Keep an unmodified mirror of upstream main and a separate integration branch carrying only the public bridge. Update via candidate pull requests and pin only reviewed, validated revisions.
- Preserve upstream licensing and notices. When publishing modified upstream files, mark changes as required by the upstream license. This experiment does not redistribute a Microsoft source snapshot.

## Before production integration

1. Create the fork and move the bridge there. Replace temporary module overlays with a pinned fork dependency.
2. Expose the official program API (program creation, module resolution, syntactic diagnostics and AST retrieval). The parser-only bridge is a feasibility test, not a replacement for Program-level semantics.
3. Design a module-root confined filesystem; preserve existing permission guarantees and prevent external code execution. Do not reuse unrestricted process filesystem access or leak process environment into guest programs.
4. Run the existing compatibility baseline, differential and race tests with both frontends; add confinement and malformed-source regression checks.
5. Measure startup latency, peak RSS, binary size, and pure-Go builds across supported platforms, then decide whether to replace the subprocess path.
6. Add an upstream sync workflow opening candidate update PRs; AST protocol changes must fail checks until the adapter is reviewed. Never float to upstream HEAD at runtime.
