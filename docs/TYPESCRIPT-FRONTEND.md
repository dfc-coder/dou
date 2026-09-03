# TypeScript Frontend Stabilization

**Status:** Active  
**Branch:** `feat/typescript-frontend`  
**Goal:** Make Microsoft's native TypeScript frontend the sole syntax/AST authority used by Dou lowering.

## Stable frontend target

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
official SourceFile / Program AST
      ↓
Dou lowering
      ↓
Dou executable representation
      ↓
Dou runtime
```

The transition is complete only when Dou no longer reparses TypeScript source with its bootstrap lexer/parser.

## Track

```text
TS1  Official AST bridge             DONE
TS2  Official AST lowering           NEXT
TS3  Delete bootstrap parser
TS4  TypeScript compatibility baseline
```

## TS1 — Official AST bridge

TS1 consumes Microsoft's `getSourceFile` API response directly.

The pinned compiler returns a base64-encoded binary SourceFile AST. Dou decodes the documented binary layout into a small read-only structural view containing:

```text
SyntaxKind
Pos / End
Parent / Next
node flags/data
NodeList boundaries
source text
source filename/path
identifier/literal text payloads
```

Dou preserves TypeScript UTF-16 source positions and converts them correctly when a Go byte slice is required.

TS1 deliberately does not recreate a second semantic AST. The Microsoft node identity and tree structure remain the source of truth.

A minimal lowering proof now consumes the official SourceFile directly and emits Dou instructions for:

```ts
type Result<T> = T extends string ? { value: T } : never
console.log("hello from official ast")
```

The type alias is ignored at runtime without Dou parsing its generic or conditional-type grammar. The `console.log` expression is lowered from Microsoft AST nodes into Dou instructions.

This proof does not replace the production bootstrap lowerer yet. That replacement is TS2/TS3 work.

## TS2 — Official AST lowering

Expand lowering coverage from the official AST for the runtime constructs already accepted by Dou:

```text
imports / exports
variables
functions / closures
classes
arrays / objects
property / index access
calls / construction
operators
throw / try / catch
Promise / async / await
top-level await
```

Type-only constructs remain Microsoft frontend concerns and normally generate no Dou runtime instructions.

## TS3 — Delete bootstrap parser

Exit condition:

```text
[ ] production Build path lowers from Microsoft AST
[ ] no TypeScript lexer in Dou production code
[ ] no TypeScript parser in Dou production code
[ ] no source-level contract validation reparses TypeScript
[ ] all existing runtime tests remain green
```

## TS4 — Compatibility baseline

Establish a broad fixture/conformance suite against the pinned TypeScript language version.

Rule:

> Valid TypeScript that cannot yet execute is a Dou compatibility gap, not an intentional language restriction.

## Design boundary

```text
Microsoft owns
  grammar
  AST
  binding/type information
  TypeScript diagnostics

Dou owns
  lowering
  executable representation
  module evaluation
  values
  Promise/async runtime
  host APIs
  execution
```

No JavaScript emit or JavaScript execution engine is part of this track.
