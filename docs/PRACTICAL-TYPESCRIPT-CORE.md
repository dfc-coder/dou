# Practical TypeScript Core

**Status:** Complete  
**Track:** P0  
**Depends on:** TS1-TS4 official frontend stabilization

## Purpose

P0 makes ordinary TypeScript control flow usable without changing Dou's language contract or deciding the final strategy for complete TypeScript compatibility.

> P0 does not define a TypeScript subset. It is an implementation increment toward Dou's existing complete TypeScript compatibility target.

The canonical execution path remains:

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
official TypeScript AST
      ↓
Dou lowering
      ↓
Dou executable representation
      ↓
Dou runtime
      ↓
Go / OS
```

No JavaScript output or JavaScript engine is introduced.

## Implemented behavior

P0 adds executable support for:

```text
truthiness
< <= > >=
%
if / else
while
classic for
break / continue
short-circuit && / ||
conditional expression ?:
prefix/postfix ++ and -- for identifier bindings
```

These features reuse generic Dou execution primitives rather than syntax-specific runtime instructions.

## Execution primitives

The runtime increment is intentionally small:

```text
conditional jump
conditional truthiness test
stack duplication
relational comparison
numeric remainder
```

The compiler lowers higher-level TypeScript constructs into those primitives. For example, `if`, `while`, `for`, `&&`, `||` and `?:` share conditional-jump behavior.

## Example

```ts
let total = 0

for (let i = 0; i < 6; i++) {
  if (i === 2) continue
  if (i === 5) break
  total = total + i
}

const label = total >= 8 ? "ok" : "bad"
console.log(total, label)
```

Expected output:

```text
8 ok
```

## Deliberate boundaries

P0 does not claim complete TypeScript compatibility. Explicit compatibility gaps remain measurable in `internal/compatibility/typescript_test.go`, including representative cases such as:

```text
default imports
namespace imports
destructuring
switch
optional chaining
nullish coalescing
spread / rest
instance-class semantics
constructors
runtime enums
export lists
dynamic import
```

Those remain implementation gaps, not permanent language exclusions.

P0 also does not introduce browser, Node.js, Deno or Bun host compatibility APIs.

## Verification

The compatibility baseline now includes executable fixtures for:

```text
if + truthiness
while
for
break / continue
short-circuit logical operators
conditional expressions
relational comparisons
remainder
loop increment
```

The full CI contract remains:

```bash
go test ./...
go test ./internal/compatibility -run TestTypeScriptCompatibilityBaseline -v
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

P0 is complete when those checks, the architectural guards and the existing module/async/TLA/filesystem/invocation-context smoke tests are green.
