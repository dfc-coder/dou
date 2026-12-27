# M11 — Language conformance (SDD)

## How would the creators of Go do it?

Go principles: use the existing representation and compiler boundaries; test
behavior rather than adding speculative abstraction; make failure explicit.
Dou inference: a small standalone diagnostic driver invokes the existing
native CLI with limits and no capabilities. Python and pinned PyYAML are
development tools only; the executable remains pure Go, and the official native
TypeScript compiler remains the only grammar frontend.

## Implementation

- The manifest pins an immutable upstream Test262 commit and 41 exact test
  paths across seven groups (values/control, objects, functions/classes,
  iterators/generators, BigInt/Symbol, Promises, ESM).
- The original upstream test text and `sta.js`/`assert.js` harness (plus
  declared includes and async `doneprintHandle.js`) are read without
  rewriting the test body. The prefix supplies a strict directive and print
  adapter; a synchronous completion marker is appended. Each test runs in a
  new process in its own temporary module root.
- Because Dou accepts a TypeScript module entry, these are **adapted
  diagnostic** runs: not a conforming Script/Realm implementation. Only the
  strict adaptation is attempted for default script tests; non-strict/raw,
  negative cases, unsupported host requirements, and the identified relative
  self-import are deferred explicitly. Standalone positive module cases can
  run through the same module entry. Features are not filtered out.
- Positive/intentional-failure harness smoke checks guard the results.
  Asynchronous tests require the upstream completion protocol. Limits and
  timeouts are not passes. The report contains compiler revision, Dou version
  and binary hash, test and harness hashes, manifest hash, category counts,
  stdout/stderr and completion status; no full-suite percentage is computed.
- The Go lowerer propagates declaration kind into nested and rest user
  bindings; synthetic temporaries and parameter bindings retain their existing
  treatment. The runtime performs numeric conversion before checking const
  writes and distinguishes unresolved names from TDZ.

## Reproduce

From the Dou checkout, after installing the pinned native compiler (see CI):

```sh
git clone https://github.com/tc39/test262.git .test262
git -C .test262 checkout 3bdf15a6e251c469fea90cc613486b84272785a7
python -m pip install -r tools/requirements-test262.txt
go build -o ./dou ./cmd/dou
python -m unittest discover -s tools -p test_test262_runner.py -v
python tools/test262_runner.py --dou ./dou --suite .test262 \
  --frontend-revision cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0 \
  --out conformance/test262-results.json
```

Set `DOU_TYPESCRIPT_COMPILER` to the pinned compiler executable before
running. Retrieve the JSON from the M11 GitHub Actions artifact. To enforce
regression protection against a reviewed prior report, supply
`--baseline path/to/prior-results.json`. Language failures remain visible
but do not themselves invalidate diagnostic collection; synchronous harness
failure, zero passes, or loss of a previously passing case exit nonzero.

## Next increments

1. Native Script and module test host: realm isolation, strict/sloppy,
   raw and multi-file fixtures; structured parse/early/resolution/runtime errors.
2. Value semantics, property descriptors and prototypes; enforce property
   attributes in native access paths; expand differential and Test262 categories.
3. Functions/classes and receiver semantics; call/apply/bind, computed members,
   private fields, static initialization, super.
4. Iterator protocol and generator suspension; Symbol identity/property keys,
   arbitrary-precision BigInt and numeric mixing rules.
5. Promise job ordering and thenable assimilation; ESM instantiation/evaluation,
   cycles/live bindings; expand corpus and automate regression comparison.

Ordinary native functions also receive lazy own-property storage and a mutable
constructor prototype, enabling Test262's official harness functions to carry
methods and create errors. This does not implement full Function.prototype or
property descriptor attributes; those remain separate conformance work.
