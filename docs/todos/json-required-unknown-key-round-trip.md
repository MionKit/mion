---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# JSON: a required `unknown` or `any` key holding `undefined` fails its own round trip

## Why

A required `unknown` or `any` member only needs its key (the written any/unknown rule). So `{p0: undefined}` is a
valid `{p0: unknown}`. JSON drops a key whose value is `undefined`, so the encoder writes `{}`, and the parser then
refuses its own output:

```ts
type U = {p0: unknown};
createValidateFn<U>()({p0: undefined}); // true
createJsonEncoderFn<U>()({p0: undefined}); // '{}'
createJsonParseFn<U>()('{}'); // throws rt-parse-validation-error: expected unknown at $.p0, got undefined
```

The same holds on `main` before the parse error carried a path. The typed emit fuzz found it: a random valid sample
of `Set<{p0: unknown}>` encoded and failed to parse. The fuzz now skips a clean wire refused with `got undefined`, so
it no longer flags this case.

Compact keeps the key's slot but writes `null`, so its round trip returns `null` where `undefined` went in:

```ts
type K = {p0: unknown};
const encode = createJsonEncoderFn<K>(undefined, {strategy: 'compact'});
encode({p0: undefined}); // '[null]'
createJsonDecoderFn<K>(undefined, {strategy: 'compact'})('[null]'); // {p0: null}
```

The wire type `W_<id>` already marks such a key optional (JSON drops it), so the typed side needs no change here.

## Direction

- Decide which side moves. Either the parsers (`parse.go` and `typed_wire.go`, the required key `in` test) accept a
  missing `unknown` / `any` key and write it as `undefined`, or the encoders refuse to drop it. The first keeps the
  wire as is and matches what JSON can carry.
- Validate after parse must still pass, so a parser that accepts a missing key also writes the key.
- Pin it with a JS round trip test and the Go render tests for both parsers. Drop the fuzz skip in
  `test/fuzz/type/typedEmitFuzz.ts` once it is fixed.
