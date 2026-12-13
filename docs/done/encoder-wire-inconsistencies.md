---
type: fix
spec: guidelines
status: done
created: 2026-12-13
---

# Encoders and decoders that disagree on the wire

## Why

Building one wire model for every encoder showed spots where two encoders (or an encoder and its decoder) disagree on
what the wire holds. Each one changes what plain JS writes or reads, so the wire-model work left them alone: the types
follow what the encoders write today. Each row below was run on `main` behaviour and shows the bug.

## The bugs

1. The mutate encoder keeps a `RegExp` property and writes it as `{}`. Clone and compact leave it out, as `DataOnly`
   does. Its list of values `JSON.stringify` leaks does not have `RegExp`.

   ```ts
   type R = {a: number; r?: RegExp};
   createJsonEncoderFn<R>()({a: 1, r: /x/}); // '{"a":1}'
   createJsonEncoderFn<R>(undefined, {strategy: 'mutate'})({a: 1, r: /x/}); // '{"a":1,"r":{}}'
   ```

   The typed fuzz lane (`test/fuzz/type/typedEmitFuzz.ts`) skips the mutate wire of a type naming `RegExp` because of
   this: drop that skip with the fix.

2. An invalid `Date`: mutate writes `null`, clone and compact throw `Invalid time value`.

   ```ts
   type D = {d: Date};
   createJsonEncoderFn<D>(undefined, {strategy: 'mutate'})({d: new Date(NaN)}); // '{"d":null}'
   createJsonEncoderFn<D>()({d: new Date(NaN)}); // throws RangeError: Invalid time value
   ```

3. A `@nonEnumerable` member of an object inside a union: clone writes it, mutate leaves it out (as for a lone object).

   TypeScript reads the tag only on its own line, never after `;` on the member's line.

   ```ts
   type U =
     | {
         kind: 'a';
         /** @nonEnumerable */
         hidden?: string;
       }
     | {kind: 'b'; n: number};
   const u = {kind: 'a'};
   Object.defineProperty(u, 'hidden', {value: 'h', enumerable: false});
   createJsonEncoderFn<U>()(u); // '{"kind":"a","hidden":"h"}'
   createJsonEncoderFn<U>(undefined, {strategy: 'mutate'})(u); // '{"kind":"a"}'
   ```

4. A tuple with a rest in the middle: the clone and compact decoders map the items after the rest with the rest's
   function, so the round trip returns a longer tuple. Mutate is right.

   ```ts
   type M = [boolean, ...string[], Date];
   const d = new Date('2026-01-01T00:00:00Z');
   createJsonDecoderFn<M>()(createJsonEncoderFn<M>()([true, 'a', d])!);
   // [true, 'a', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z']
   ```

5. An optional property named like an `Object.prototype` member (`toString`, `valueOf`): the presence test reads the
   inherited function. Compact writes `null` for the absent key and decodes it as `toString: null`; the JSON parser
   refuses valid wire.

   ```ts
   type S = {toString?: string; a: number};
   const encode = createJsonEncoderFn<S>(undefined, {strategy: 'compact'});
   encode({a: 1}); // '[null,1]'
   createJsonDecoderFn<S>(undefined, {strategy: 'compact'})(encode({a: 1})!); // {a: 1, toString: null}
   createJsonParseFn<S>()('{"a":1}'); // throws: expected string at $.toString, got function
   ```

   A required `any` / `unknown` key named so reads the inherited member too: `createJsonParseFn<{toString: unknown}>()('{}')`
   returns `Object.prototype.toString`, not `undefined`. Only `constructor` reads through the own-key guard today.

6. Compact, an optional property with no free absent marker (`unknown` holds every JSON value): a present `null` and
   an absent key both write `null`, and both decode as absent.

   ```ts
   type K = {a?: unknown; b: number};
   const encode = createJsonEncoderFn<K>(undefined, {strategy: 'compact'});
   encode({a: null, b: 1}); // '[null,1]'
   encode({b: 1}); // '[null,1]'
   ```

## Not reproduced

- A required property named `constructor` under compact round-trips (`{constructor: 'c', x: 1}` → `["c",1]` → same).
- Under scriptc's typed union arms, a value carrying a sibling arm's key may be written in merged mode: scriptc refuses
  such a value at build time (SC2003), so it never reaches the encoder. Node writes both keys, pinned by a test.

## Owner decisions (2026-12-13)

- Row 2 (invalid `Date`): not a serialization concern, so no fix. Leave the invalid date as each strategy handles it
  today. Add no check before writing or creating a `Date`: validation is where an invalid date is caught, and an
  extra runtime check would slow every encode. Remove row 2 from the fix list, and add one line to the docs saying
  validation, not the encoder, rejects an invalid `Date`.
- Row 6 (compact, optional slot with no free absent marker): take the safer option. An object with such a slot is
  encoded in the keyed form under compact, as a merged union slot already is, so a present `null` survives.
  Decide it statically at compile time: no runtime checks added, and the compact form of every other object stays
  byte-identical.
- Rows 1, 3, 4 and 5 have one right answer each: the strategies agree with `DataOnly<T>`, the lone-object rule and
  the mutate decoder.

## Direction

- One fix per row, each with a failing test first, each its own commit naming the byte change.
- The fix makes every strategy agree with `DataOnly<T>` and with the wire type `W_<id>`: the wire-shape check
  (`test/fuzz/type/wireShapeCorpus.integration.test.ts`) gets a row per fixed case.

## What shipped

- Row 1: already fixed on `main` (mutate writes `{"a":1}`; the typed fuzz skip is gone). Pinned by a feature test and
  a wire-shape corpus row, no code change.
- Row 2: no fix. One docs line on the JSON round-trip page: validation, not the encoder, rejects an invalid `Date`.
- Row 3: a merged union prop carries the lone object's own-enumerable guard (`EnumGuard`), in clone and compact.
  Decoders keep the name-based presence test.
- Row 4: wider than the repro. Every family read an item after a middle rest at its declared index, so validate,
  parse, every encoder and every decoder broke once the rest held other than one item. Each such item now reads
  `v[(v.length - k)]`, the rest stops before them, and validate / parse refuse a value shorter than its head and tail.
  Decoders leave such a short value as it is, for validate to refuse.
  `fixedTuples` already refuses a middle rest (`marker-tuple-rest-not-last`).
- Found on the way: the typed unique-items key read a tuple's declared slots only, so two tuples differing after
  them shared a key. A rest tuple keeps the pure check.
- Row 5: every `Object.prototype` member name takes the own-key test `constructor` already takes.
- Row 6: the compact wire model calls an object keyed when an optional or `@nonEnumerable` prop has no free absent
  marker; a compact union goes keyed when an optional merged slot has none. Both JSON docs pages name the optional
  case. A slot that can never be `null` (an object, an intersection, `{}`, a user class) keeps `null` as its marker,
  so it stays positional. A required `any` / `unknown` prop named like an `Object.prototype` member now has no free
  marker either (row 5 guards it), so its object goes keyed.
- Disk cache format v30. Wire changes are breaking: `fix(...)!:` + BREAKING CHANGE footer, PR body release notes.
