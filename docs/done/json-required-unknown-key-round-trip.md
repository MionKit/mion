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

- Decided (owner rule, 2026-12-13: what the encoders write today is the intended wire): the parsers move. `parse.go`
  and `typed_wire.go` (the required key `in` test) accept a missing `unknown` / `any` key and write it as
  `undefined`. The encoders stay as they are.
- Validate after parse must still pass, so a parser that accepts a missing key also writes the key.
- Pin it with a JS round trip test and the Go render tests for both parsers. Drop the fuzz skip in
  `test/fuzz/type/typedEmitFuzz.ts` once it is fixed.

## Plan (approved 2026-12-13)

- `parse.go` + `typed_wire.go`: a required `any` / `unknown` key loses its `in` test. Clone writes `{p0: v.p0}`,
  mutate writes `if (!('p0' in v)) v.p0 = undefined;`. An inherited name (`constructor`) reads through the
  own-enumerable guard, so a missing one is `undefined`, never `Object.prototype.constructor`.
- Strict parse (`checkUnknowns`, and `checkUnionUnknowns` member checks) on the raw JSON: a type with a required
  key JSON may drop (`any`, `unknown`, `undefined`, `void`) uses the key scan alone; the key count would come up
  short. Validators keep the count.
- Compact stays as is: the slot is written `null` and parses back `null`, documented on the JSON round trip page.
- Tests: Go render pins for both parsers and the strict check, a JS round trip in `JsonParse.test.ts`, the
  typed emit fuzz skip dropped.

## What shipped

As planned, plus two findings from the build:

- Strict parse refused the wire for a required `undefined` / `void` key too (`{a: undefined; b: number}` encodes
  `{"b":1}`): the same key scan rule covers it.
- `test/suites/parse/Object.test.ts` pinned the old refusal; it now pins the key written back as `undefined`.
- Only `constructor` reads through the own-key guard. A required `toString: unknown` still reads the inherited
  member when missing, as before: row 5 of `docs/todos/encoder-wire-inconsistencies.md` now names this case.
