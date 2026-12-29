---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-29
---

# Generated mock functions part 10a: every shape has code

## Size

`complex`: one PR in the Go mock family, the build checks and the mock tests. Split from the deletion (`part-10b-delete-the-walker.md`):
here the walker is still in the package, so each new piece of code is compared with it, and every value change stands alone in this PR.

## Problem

A mock whose type has no generated function still runs the old interpreter, the walker. Part 10b deletes it. Until then every type and
every option needs generated code, or a clear error.

## What still reaches the walker

Logged on 2026-12-29 over the whole test suite (271 files, 6,030 tests), with JavaScript and with TypeScript output. Nothing outside
this list was found.

### Read in another way than the walker

| Why the call lands on the walker | Answer, and the step below |
| -------------------------------- | -------------------------- |
| a hand-written `TypeFormat` with a value of the wrong type: `{mockSamples: 'a@b.io'}` for an email draws one letter, `b` | a build error (C), step 5 |
| `FormatBrand<'myBrand', {}>` on a function member, or on an object, list or Map that holds a string with a rewrite: the walker rewrites that string twice | a rewrite runs once (C), step 4 |
| a sample or character set with half of a surrogate pair, `'\uD800'`, which the walker draws as broken text | the value as written, and the sample hash tells two halves apart (C), step 4 |
| a time in a limit written another way than its layout, `TF.StringTime<{format: 'HH:mm'; min: '1:05'}>`, with a small `t`, or read another way by the check, `TF.StringDateTime<{min: '2020-01-01T45:30'}>` | the check's reading (C), step 4 |
| a `PlainYearMonth` limit that names a calendar, `min: '2020-01-01[u-ca=hebrew]'`: the walker counts that calendar's months | a build error, as for every part of a Temporal limit its type does not use, step 5 |
| a wrong date, time or Temporal format, built with `@mion-downgrade-error`: a limit nobody can read, an unknown layout, a broken `now`, two Temporal limits on one side | the shared throw (B), step 6 |
| in TypeScript output, key rules next to a member a native program drops: `TF.FormattedObject<{a?: number; run(): void}, {maxProperties: 1}>`, a symbol key, a name like `''` | the working mock on Node, a throw on the scriptc target (A), step 2 |
| counts no value meets, built with `@mion-downgrade-error` (else a build error): `TF.FormattedArray<string[], {minItems: 3; maxItems: 2}>`, `TF.FormattedObject<{a?: string}, {minProperties: 2; maxProperties: 1}>`. The walker throws `Cannot mock a structural format: 32 candidates all failed the formattedArray constraints. ...` | the shared throw (B), step 6 |
| a param of the wrong type, built with `@mion-downgrade-error`: `{minItems: '2'}`, `{closed: 'a'}`. The walker draws a normal value | a build error or the shared throw, waits for the owner, step 5 |

The letters are the owner's answers in `feature.md`, "Owner decisions".

### Shapes with no code

Part 6 has no generated code for the shapes below, so each would throw
once the walker is gone. Measured 2026-12-27 with scriptc 0.5.1. "Every TypeScript output" holds `emitMode: 'ts'` run on
Node, since the resolver cannot tell whether that output is built natively later.

| Shape                                                                                       | Generated, in a native program                                          | Stays on the walker in  |
| ------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- | ----------------------- |
| a union with an arm its `T_<id>` lacks, `{a: symbol} \| string`                             | throws `expected string at $, got object` at the pick                   | every TypeScript output |
| a Map or Set on a loop, `interface T {kids: Map<string, T>}`                                | throws `expected map<…> at $.kids, got Map`, as its JSON decoder does   | every TypeScript output |
| a Map or Set of a class with a private or protected member | throws `expected map<…> at $, got Map` | every TypeScript output |
| a Set item or Map key of `undefined`, `void` or RegExp, `Set<RegExp>`                       | does not build (SC1090)                                                 | every TypeScript output |
| a RegExp or function as a root, an item or a Promise's value, `RegExp[]` | throws on the cast of `undefined` | every TypeScript output |
| a buffer as a root, an item or a Promise's value, and any object with a buffer member, `{b: Uint8Array}` | throws, or does not build inside a Set | the scriptc target |
| a registered class with its own `serialize`                                                 | its handler reads the wire, which a mock does not have                  | the scriptc target      |
| a type with its own `overrideFormatTransform`, and each type holding it | nothing yet: the override is reached at run time only | every output |
| a rule on a collection whose value or match must become another type, with a `Set` or `Map` inside: `TF.FormattedArray<Set<string>[], {contains: Set<'a'>}>`. Also a `Set` item, a `Map` key or an `unknown` half of a `Map` pair, when it must become another object type: `TF.FormattedSet<Set<{a?: string}>, {contains: {a?: number}}>`. Also a `Set` item or a half of a `Map` pair that only partly fits: `TF.FormattedMap<Map<string, number>, {contains: [string, number?]}>`. In three pools of 70 random types with rules, 11, 8 and 20 stay (`RulesNode.ts`, `TestMock_RuleValueOfAnotherType`) | does not build (SC2002, SC1090, SC2020) or throws | every TypeScript output |
| `minContains` above `maxContains` | a build error already, so nothing to generate | every output |
| a count, `closed`, `patternProperties` or `propertyNames` on an object with a method or a member of no data type: `TF.FormattedObject<{a?: number; run(): void}, {patternProperties: {'^a': number}}>` (`mock-count-of-a-dropped-key`) | a native program drops such a key | every TypeScript output |

Settled by answers A and D: Node gets the working mock, `target: 'scriptc'` gets a clear throw.

## Design, in build order

The pieces marked "first" depend on neither part 8a nor 8b.

1. **First.** This todo split, and the owner's answers in the umbrella.
2. **TypeScript output on Node.** Six entries of `scriptc_workarounds.json` go from scope `typed` to `scriptc`:
   `collection-behind-two-types`, `undefined-or-regexp-collection-key`, `mock-arm-its-type-lacks`, `mock-count-of-a-dropped-key`,
   `value-of-another-collection-type`, `undefined-cast-to-a-member-type`.
   - On `target: 'scriptc'`, "no code" becomes a throw that names the place and the way out (`values`). A union or an optional field
     that can avoid the shape still avoids it.
   - The emitted text needs casts for `RegExp[]`, `Set<RegExp>`, `{a: symbol} | string` and buffers. They must not add `any` or
     `unknown`. If one needs it, that shape throws on the scriptc target and gets the smallest typed form elsewhere.
   - On `target: 'scriptc'`, `invalid: true` throws one clear text: run it on Node.
3. **An own `overrideFormatTransform`**: draw, then the run-time `rewrite(value, 'id')` call part 7d prints. Proven on Node and in a
   native program before anything else once 8b is in. Fails natively: stop and tell.
4. **Correct readings**, each a change of seeded values: a property named `''` or `þ@…` is mocked; a rewrite under a brand runs once; a
   time limit is read as `validate` reads it; half of a surrogate pair is drawn as written, and the sample hash tells two halves apart.
5. **First.** A `mockSamples` of the wrong type is a build error. A build error for every rule of the wrong type
   (`{minItems: '2'}`) waits for the owner. Without an answer those get the throw of point 6.
   A Temporal limit with a part its type does not use is a build error: every bracket but the time zone of a `ZonedDateTime`, and a
   time on a `PlainDate`. In a commit of its own, as the owner has not seen it: a day or time on a `PlainYearMonth`, a date on a
   `PlainTime`, an offset on both `PlainTime` and `PlainDateTime`. After 8b, the calendar case of `mockLimit` in `datetime/mock.go` goes with its test row.
6. **One shared throw** for what is left of a silenced build error (minimum above maximum, broken `now`, unknown layout). Least code, no
   special texts.
7. **`enumIndex`**: "a whole number, 0 or more" checked with the options (**first**), "past the last member" in the generated enum code.
   One text for both, on both sides.
8. **Frozen values.** The table's file and the light runner are **first**; the full comparison comes last.

## Tests

- **Frozen table**: one row per case, made by the walker, never by the generated code. Rows that change on purpose are listed in the PR with
  the old and the new value. Two digests: one shared by Node and native programs, one for Node only (key order, `-0`, settled promises, number of
  draws). Plus the first value as readable text, cut at 60 characters. Written by Vitest's file snapshot (`-u`).
- **Light runner**: both call shapes, every option bag, 10 seeds x 2 calls. No case dropped.
- **Once, before anything is deleted**: the full comparison, walker against generated, 50 seeds x 5 calls, all cases, both call shapes, and at
  least 2,000 random types with every format in the pool (a formatted bigint and a credit card are missing today). Numbers in the PR.
- Each shape of the table above in a native program, inside a parent, with and without `values`.
- `mockRecursion`, the loop through a Map or Set: the value on Node, the throw in a native program.

## Docs

- Native guide: a first line in the limits section that native builds need `target: 'scriptc'`, and one row for each shape that throws there.
- An entry for the loop through a Map or Set in the scriptc upstream reports, with an example without mion code.

## Fuzzing

No new lane. The random type pool gets the two missing format leaves.

## Out of scope

- Removing anything: part 10b.
- Rows 2 and 4 of `date-bounds-leftovers-1-mock-reads-bounds-differently.md`: they stay in that todo.

## Limits

- A native program built without `target: 'scriptc'` gets Node's code, since the build cannot tell the two apart. A Map or Set on a loop
  gives a value there today and throws `expected map<…>, got Map` after this part. `Set<undefined>` stops the native build (SC1090).

## Done when

- No type and no option reaches the walker, proven by a throw in its place over the whole suite; only calls whose type is known only at
  run time are left (part 10b).
- The full comparison passes, with its numbers in the PR.
- The frozen table is on `main`, made by the walker.
- Strict native limits only went down.
