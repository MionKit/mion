---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# Rare mocks that break the rules of their type

## Size

`medium`: seventeen small causes, all in the mock generator and its helpers.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

A mock is valid, or it throws (owner, 2026-12-31).

## Context

Each example was run on `main`, 2026-12-30.

| type                                                                                                    | today                               | right                    |
| ------------------------------------------------------------------------------------------------------- | ----------------------------------- | ------------------------ |
| 1. `TF.Number<{min: -1e308; max: 1e308}>`                                                               | `Infinity`                          | a number between them    |
| 2. `TF.Number<{gt: 1e17; multipleOf: 1}>`                                                               | invalid, 200 of 200                 | the next number there is |
| 4. `TF.Date<{min: 'now+P1D'}>`                                                                          | the limit itself, 9 of 20,000 fail  | a later moment           |
| 5. `TF.FormattedObject<{toString?: string}, {minProperties: 1}>`                                        | `{toString: undefined}`, 103 of 200 | `toString` holds a text  |
| 6. `propertyNames: 'toString' \| 'valueOf'` on a `Record<string, number>`                               | always `{}`, or throws              | these keys               |
| 7. `TF.FormattedArray<string[], {contains: string; minContains: 0; minItems: 1}>`                       | throws, 200 of 200                  | a list of texts          |
| 8. `TF.FormattedObject<{b: string; [key: number]: string}, {propertyNames: TF.String<{maxLength: 3}>}>` | text keys, 195 of 200 invalid       | number keys              |

Found with the options, run on 2026-12-31, 200 seeds:

| mock and options                                                             | today                             | right            |
| ---------------------------------------------------------------------------- | --------------------------------- | ---------------- |
| 9. `createMockDataFn<number>()`, `{minNumber: 0, maxNumber: 1.5}`            | `2`, above the maximum: 40 of 200 | 1.5 at most      |
| 10. `createMockDataFn<number>()`, `{minNumber: -1e308, maxNumber: 1e308}`    | `Infinity`, 200 of 200            | a number between |
| 12. `createMockDataFn<boolean>()`, `{unionIndex: -1}` or `{unionIndex: 0.5}` | a mock, the option is ignored     | throws           |

Found while planning the sample checks, run on 2026-12-31:

| type                                                                                                              | today                                      | right              |
| ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------ | ------------------ |
| 13. `TF.String<{pattern: {source: '^[A-Z]+$'}; transform: {lowercase: true}}>`                                    | invalid, 100 of 100                        | throws             |
| 14. `TF.String<{allowedChars: {val: 'ABC'}; transform: {lowercase: true}}>`                                       | invalid                                    | throws             |
| 15. `TF.String<{disallowedChars: {val: 'ab'; mockSamples: 'AB'}; transform: {lowercase: true}}>`                  | `'abba'`                                   | throws             |
| 16. `TypeFormat<string, 'domain', {names: {allowedValues: {val: ['foo']}}; tld: {allowedValues: {val: ['io']}}}>` | `'example.com'`, 100 of 100 invalid        | `'foo.io'`         |
| 17. `TF.StringDateTime<{…; splitChar: '5'}>`                                                                      | invalid when the date holds a 5, 54 of 100 | a date without a 5 |

Found while making limits that nothing fits throw, run on 2027-01-02, without a seed:

| type                                   | today                                              | right          |
| -------------------------------------- | -------------------------------------------------- | -------------- |
| 18. `TFT.PlainTime<{min: 'now+PT2H'}>` | within 18 µs of its limit, about 1 of 4 is refused | a later moment |

Found while planning the dev server facts, run on 2027-01-02:

| types in one project                                                                                         | today           | right                    |
| ------------------------------------------------------------------------------------------------------------ | --------------- | ------------------------ |
| 19. `FormatString<{pattern: {source: '^[a-z]+$'; flags: ''; mockSamples: ['a']}}>` and the same with `['b']` | both mock `'a'` | `format-sample-conflict` |

- 8: same for a template key beside `patternProperties` and `propertyNames: TF.String<{maxLength: 7}>`: the names fit
  neither key rule (found 2027-01-01, from the code).
- 1: `max - min` is too large for a number. 2: the code adds 1, which changes nothing at that size.
- 5: owner, 2026-12-31: a member written as `undefined` counts like any other key, the cheap way.
- 6: the code asks `name in object`, which is true for every inherited name. Ask for an own key.
- 7: the same with `minContains: 1; minItems: 5`. Tried before: put refused items back in the last of the 32 tries, 25
  to 40 lines in Go. No valid mock changed.
- 9: the draw goes in whole steps from the minimum. With settings in `values` the result is already cut at the maximum.
- 10: the same cause as row 1. For a `bigint` the same options throw a raw `RangeError` that names no option.
- 19: `mockSamples` beside the pattern reports the conflict already. Generated samples are stored in the same place as
  the written ones, so the check must tell the two apart.
- 12: owner rule: an option that is passed is checked, used or not. `enumIndex: -1` throws already. An index past the
  last member can only be checked where a union is mocked.
- 13 to 15: no value can pass, but nobody wrote a sample, so the build does not see it. Generated samples differ per
  build, so a build error could come and go.

Dropped by the owner, 2027-01-02: `{tupleOptions: [{}]}` on a tuple of lists. TypeScript refuses it without a cast.

These types have no valid value too, yet they build and their mock throws an unclear error (found 2027-01-02):
`TF.FormattedArray<never[], {contains: string}>` (also a Set or Map of `never`), `TF.FormattedArray<[], {contains: string}>`,
and `TF.FormattedMap<Map<string, number>, {contains: [number, string] | [string, string]}>`. `takeFewer` in
`mock_impossible.go` decides both the build error and the mock.

## Direction

- 4 and 18: an open end gets a range, and a `now` limit is kept a few seconds away.

Seeded values may change only for the types above and for `now` limits. The implementer plans the details.

## Docs

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each row gives its right result for 2000 seeds, in JavaScript and in a scriptc build.
- Seeded values of every other type are the same as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
