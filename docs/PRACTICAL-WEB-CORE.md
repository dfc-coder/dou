# P1 — Practical Web Core

**Status:** DONE  
**Depends on:** P0, M6, M7, M8

## Goal

P1 makes the HTTP capabilities added in M7 and M8 practical for ordinary JSON APIs without introducing a web framework, browser runtime, Node.js compatibility layer, or JavaScript execution path.

P1 is an implementation increment toward Dou's complete TypeScript compatibility target. It is not a permanent language subset.

## Added runtime surface

### JSON

```ts
JSON.parse(text)
JSON.stringify(value)
```

The implementation uses Go's standard `encoding/json` package and converts between JSON data and Dou-owned runtime values.

`JSON.parse` supports JSON objects, arrays, strings, numbers, booleans and null. Invalid input throws `SyntaxError`.

`JSON.stringify` supports the practical JSON value graph required by normal API payloads and detects circular structures.

### UTF-8

```ts
const encoder = new TextEncoder()
const bytes = encoder.encode("hello")

const decoder = new TextDecoder()
const text = decoder.decode(bytes)
```

P1 implements UTF-8 encoding/decoding over the `Uint8Array` byte representation introduced by M6.

`TextDecoder("utf-8", { fatal: true })` rejects invalid UTF-8 instead of replacing malformed input.

### Practical string operations

P1 adds the string operations needed for common routing and request processing:

```ts
value.slice(start, end)
value.substring(start, end)
value.includes(search)
value.startsWith(search)
value.endsWith(search)
value.split(separator)
```

Index-oriented string behavior is implemented in terms of UTF-16 code units where required by the TypeScript/ECMAScript contract.

## CRUD acceptance test

P1 is accepted by an executable in-memory CRUD API using the real Dou HTTP client and server:

```text
POST   /users       create
GET    /users       list
GET    /users/:id   read
PUT    /users/:id   update
DELETE /users/:id   delete
```

The test exercises this complete path:

```text
JSON object
   ↓
JSON.stringify
   ↓
TextEncoder
   ↓
Uint8Array
   ↓
dou.http.request
   ↓
dou.http.serve
   ↓
TextDecoder
   ↓
JSON.parse
   ↓
TypeScript handler
```

The executable acceptance test lives in `internal/runtime/native_web_test.go`.

## Architecture

The execution model remains unchanged:

```text
TypeScript
   ↓
Microsoft native TypeScript frontend
   ↓
Dou lowering
   ↓
Dou runtime
   ↓
Go standard library / OS
```

P1 adds standard runtime behavior implemented directly in Go. It does not add JavaScript output, a JavaScript AST runtime model or a JavaScript engine.

## Deliberate P1 boundaries

P1 does not claim complete standard-library compatibility. Examples intentionally deferred to the broader compatibility backlog include:

```text
JSON.parse reviver
JSON.stringify replacer / spacing
exact observable object property ordering in every edge case
full String.prototype surface
RegExp-based split semantics
full ArrayBuffer / TypedArray family
TextDecoder streaming
non-UTF-8 TextDecoder encodings
```

These are implementation gaps, not declarations that the corresponding valid TypeScript/ECMAScript behavior is outside Dou's target.

## Verification

With the pinned Microsoft frontend configured:

```bash
go test ./...
go test ./internal/runtime -run 'TestNative(PracticalWebCore|TextDecoder)' -v
go test -race ./...
CGO_ENABLED=0 go build -o dou ./cmd/dou
```

The P1 runtime tests cover JSON, UTF-8, practical string operations, malformed JSON, fatal UTF-8 decoding and a full create/read/update/delete HTTP flow.
