---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# Small finds while building the generated mocks

## Size

`medium`: one check per row, then a todo or a fix for the rows that are real.

## Intent

Things seen on the way and not built. Kept in one list, so that none is lost.

## Context

Noted by the sessions that built the mocks and the format limits, 2026-12-26 and 27. **Not run again for this list**: run each
example first, and strike the rows that are not a bug.

| #   | what                                                                                                                            |
| --- | ------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `TF.Number<{min: -1e308; max: 1e308}>` mocks `Infinity`                                                                         |
| 2   | `TF.Number<{gt: 1e17; multipleOf: 1}>` gives invalid mocks, and so do close limits on very large numbers                        |
| 3   | `maxRandomItemsLength: undefined` gives lists of up to 10000 items                                                              |
| 4   | `optionalProbability: undefined` makes every optional member present                                                            |
| 5   | a `generator: 'nope'` builds, and throws only in the mock                                                                       |
| 6   | a call that only makes a serializer never reports a wrong format param                                                          |
| 7   | the name of the module or namespace counts in the type id of an enum                                                            |
| 8   | an enum declared in two files can order members at the same position differently                                                |
| 9   | the JSON schema of an enum with `Infinity` holds `null`, and `1e999` in JSON becomes `null`                                     |
| 10  | a text member named `þ@x` is taken for a symbol                                                                                 |
| 11  | a mock of `Error[]` can throw with `nonDataTypes` off                                                                           |
| 12  | scriptc: `[number, string?, ...boolean[]]` in one validation test stops the build with `SC2009`                                 |
| 13  | scriptc: `[number, never]` is read as another type, "expected number at $[1]"                                                   |
| 14  | scriptc: `getRunType<Record<...>>` next to a record mock held as `unknown` crashes the native program                           |
| 15  | `mock_containers_test.go` and `mock_objects_test.go` search the generated code as text, which `AGENTS.md` forbids               |
| 16  | the JavaScript of a mock for a list grew: 737 to 3430 bytes for `string[]`, of which 1.8 kB is shared by all mocks              |
| 17  | `lint:directives` calls a `@mion-downgrade-error` comment on a wrong Temporal limit unused, though the build reports that error |
| 18  | an object joined with a primitive loses the object in silence, see below                                                        |
| 19  | fuzz runs with close seeds repeat each other: `mixSeed(1..3, 'type', 0..3)` gives the same four seeds in another order          |
| 20  | `ReadonlyMap<string, number>` counts as non-serializable: its mock throws, or is a `Uint8Array` with `nonDataTypes` on |
| 21  | a `BigInt64Array` prints as `BigInt64Array<never>` in the emitted `T_` types, so no real one is assignable to it |
| 22  | `createMockDataFn<object>()({mock: {objectList: undefined}})` throws `Cannot read properties of undefined (reading 'length')` |
| 23  | `{n: number; toString?: string}` mocks as `{n: 2011, toString: undefined}`, which `validate` refuses: 90 of 200 seeds. The same with `class E extends Error {}`, `stack: undefined`: 106 of 200 |
| 24  | a rewrite can break its own format's bounds, with no build error: `TF.String<{minLength: 3; mockSamples: ['  x  ']; transform: {trim: true}}>` mocks `'x'` |
| 25  | an empty own pool hides the pattern's: `TF.String<{mockSamples: []; pattern: {source: '^a+$'; mockSamples: ['aaa']}}>` throws at the first mock, and the build says nothing |
| 27  | the random types of the fuzz lanes hold no formatted bigint and no credit card: `{a: TF.BigInt<{min: 1n}>}` is covered by the fixed cases only |
| 28  | the source converter loses a format with no params: `TF.String` becomes `TF.string()`, whose type is a plain `string`, so the converted mock draws other values. Same for `TF.Number` and `TF.BigInt` |
| 29  | a `now` limit that passes midnight mocks a time no clock shows: `TF.StringTime<{format: 'HH:mm'; min: 'now+PT2H'}>` gives `24:13` with any seed |
| 30  | `TF.StringDateTime<{splitChar: ''}>` mocks text with nothing between its halves, but its check wants a `T`: every mock is invalid |
| 31  | a `Date` whose `min` is after now always mocks that `min`, and the check refuses it when the clock moves on: `TF.Date<{min: 'now+P1D'}>`, 14 of 20,000 without a seed |
| 40  | a pure function that names `StringParams` in its body breaks TypeScript output: `registerPureFnFactory(() => { const ok = (p: StringParams): boolean => p.maxLength === 3; return (p: {maxLength?: number}): boolean => ok(p); })` builds with no error, but the emitted file fails with `TS2304: Cannot find name 'formatPatternBrand'` |
| 60  | an optional member named like one of `Object.prototype` breaks a mock with a minimum of keys: `TF.FormattedObject<{toString?: string}, {minProperties: 1}>` mocks `{toString: undefined}`, which `validate` refuses: 113 of 200 seeds. Same cause as row 23 |
| 61  | `DataOnly<T>` leaves everything under a counted list or record as it is: `DataOnly<TF.FormattedArray<{s: symbol; n: number}[], {maxItems: 3}>>` still has `s`, which the encoders drop |
| 62  | a native test loses a default list spread under a partial bag: `{...defaultMockOptions, ...options}` with `options = {}` typed `Partial<MockOptions>` has no `objectList`. `generatedMockNativeAsserts.ts` fills it in; the bug has no entry among the scriptc workarounds |
| 63  | a value registered for a part with the wrong type counts as different in a `uniqueItems` Set or Map: `registerMockingFunction(RunTypeKind.string, () => ({a: 1}))` under `TF.FormattedSet<Set<TF.Lowercase<{}>>, {uniqueItems: true}>` keeps equal objects, the walker kept one |
| 70  | a list, `Set` or `Map` that needs items throws when every item its type draws matches `contains`, since a match is never a filler: `TF.FormattedArray<{a?: number}[], {contains: {a?: number}; minContains: 0; minItems: 1; maxItems: 4}>`, and `string[]` with `contains: string; minContains: 0; minItems: 1`. Tried in part 7e: put refused fillers back in the last of the 32 tries. All 6 random types that threw gave values again and no valid mock changed. Cost: 34 lines in the walker, about 25 to 40 in Go |
| 71  | a name every object inherits is never drawn for a key: `Record<string, number>` with `propertyNames: 'toString' \| 'valueOf'` is always `{}`. The test is `name in object`. An own-key test would fix it |
| 72  | a native build stops with SC0001 when a pattern's value type has a rewrite and the object lists its keys: `createFormatTransformFn<TF.FormattedObject<{a: string}, {patternProperties: {'^a': TF.Uppercase}}>>()`. The printed transform writes `v[key]` on a type with no index. On `main` too, found in part 7e; a `Record<string, string>` builds |
| 73  | a seeded mock gives another result in a native program when a rule compares collections: `TF.FormattedArray<Map<string, {a?: number; b: boolean}>[], {contains: Map<string, {a?: number; b: boolean}> \| null; maxItems: 3}>`, and `Set<{a: Point; b: string}>[]` with `patternProperties: {'^0$': Set<{a: Point; b: 'a'}>}`. On `main` too, and both run the walker. Found in part 7e, cause not looked at |
| 74  | `mion convert` refuses types when two files declare the same recursive shape: `interface Tree {v: string; next?: Tree}` in one, `interface Node {v: string; next?: Node}` in the other. It says `cycle through an unnamed type has no conversion spelling`, though both have a name. Found in part 7e, not a mock bug |
| 75  | a native build stops with SC0001 on a mock of symbol keys under a key maximum: `createMockDataFn<TF.FormattedObject<{a: string; [k: symbol]: number}, {maxProperties: 4}>>()`. The loop that drops keys over the maximum reads `Record<symbol, number>` by a text key. On `main` too, found in part 7e; it works in Node |

Rows 12 to 14 are for `scriptc-upstream-bug-reports.md` once they have an example with no mion code.

### Row 18: an object joined with a primitive

Run on `main`, 2026-12-27. The validator checks the primitive only, and `a` is never looked at:

```ts
type Mixed = {a: TF.Number<{min: 5}>} & TF.Number<{min: 8}>; // accepts 9, refuses {a: 9}
type Plain = {a: string} & number; // accepts 9
```

Owner, 2026-12-27: this "should be never or fail compilation from mion, we can't mix and object with an atomic format".

What to settle first: a brand has the same shape, `string & {readonly __brand: 'Id'}`, and must keep building. The build needs a
rule that tells the two apart, for example: a brand holds only names that start with `__`, or only literal members.

## Direction

After the generated mocks are all in, since part 10 deletes code some rows are about. One pass over the table, then ask the
owner which ones to fix. The implementer plans the details.

## Done when

- Every row is struck, has its own todo, or is fixed.
