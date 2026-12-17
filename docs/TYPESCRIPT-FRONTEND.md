# TypeScript Frontend Stabilization

**Status:** Complete  
**Branch:** `feat/typescript-frontend`  
**Goal:** Make Microsoft's native TypeScript frontend the sole syntax/AST authority used by Dou lowering.

## Stable frontend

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

Dou no longer lexes or parses TypeScript source itself.

## Track

```text
TS1  Official AST bridge                 DONE
TS2  Official AST lowering               DONE
TS3  Delete bootstrap parser             DONE
TS4  TypeScript compatibility baseline   DONE
```

## TS1 — Official AST bridge

TS1 consumes Microsoft's `getSourceFile` API response directly.

The pinned compiler returns a base64-encoded binary SourceFile AST. Dou decodes that representation into a small read-only structural view containing SyntaxKind, positions, parent/next links, node flags/data, NodeList boundaries, source text and identifier/literal payloads.

Dou preserves Microsoft node identity and TypeScript source positions rather than building a second syntax tree.

## TS2 — Official AST lowering

The production `module.Build` path now lowers executable constructs from Microsoft's official AST. The current runtime lowering covers the behavior already implemented by Dou, including:

```text
named imports / aliases / side-effect imports
variables
functions / closures
static class methods
arrays / objects
property / index access
calls / construction
existing unary and binary operators
throw / try / catch
Promise / async / await
top-level await
```

Type-only constructs are TypeScript frontend concerns and normally generate no Dou runtime instructions.

## TS3 — Bootstrap parser removal

The hand-written TypeScript lexer/parser has been removed from `internal/frontend`.

The old `native.go` parser file and parser-specific async helper are gone. The remaining `ir.go` file contains only Dou's semantic representation plus a temporary internal compatibility adapter that delegates parsing to Microsoft TypeScript. It does not contain TypeScript grammar logic.

Production uses:

```text
module.Build
  ↓
ValidateTypeScriptProgram
  ↓
BuildTypeScript
  ↓
LoadTypeScriptSourceFile
  ↓
LowerTypeScriptSourceFile
```

Source-level runtime contract checks such as the current mutable-export restriction are evaluated from Microsoft's AST, not by reparsing source text.

CI prevents reintroduction of a hand-written lexer/parser under `internal/frontend`.

## TS4 — Compatibility baseline

TS4 establishes an executable compatibility inventory against the pinned Microsoft TypeScript revision.

The baseline deliberately distinguishes:

```text
SUPPORTED
  valid TypeScript that builds and executes on Dou

GAP
  valid TypeScript accepted by Microsoft TypeScript but not yet lowered/executed by Dou
```

The rule is:

> Valid TypeScript that cannot yet execute is a Dou compatibility gap, not an intentional language restriction.

The baseline currently includes supported fixtures for advanced type-only syntax, named import aliases, top-level await, closures/arrays/objects/templates and try/catch behavior.

It also records explicit compatibility gaps for representative runtime constructs including:

```text
default imports
namespace imports
destructuring
if / while / for / switch
optional chaining
nullish coalescing
spread
rest parameters
instance class methods
constructors
runtime enums
export lists
dynamic import
```

These are a measurable backlog, not permanent exclusions from the language contract.

The executable baseline lives in:

```text
internal/compatibility/typescript_test.go
```

CI runs it explicitly in addition to the normal repository test suite.

## Stable ownership boundary

```text
Microsoft owns
  TypeScript grammar
  official AST / Program information
  binding and type information
  TypeScript diagnostics

Dou owns
  lowering
  executable representation
  module evaluation
  values
  Promise / async runtime
  host APIs
  execution
```

No JavaScript emit or JavaScript execution engine is part of this architecture.

## Exit criteria

```text
[x] production Build path lowers from Microsoft AST
[x] no TypeScript lexer in Dou production code
[x] no TypeScript parser in Dou production code
[x] source-level runtime contract validation uses Microsoft AST
[x] compatibility baseline exists and runs in CI
[x] known compatibility gaps are explicit rather than language restrictions
```

The frontend stabilization track is complete. Compatibility coverage continues as a permanent test/backlog while capability work resumes at M6.
