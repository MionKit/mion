---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# `invalid: true` on a type that accepts everything must throw

## Size

`complex`: one throw in the mocking runtime and a new build error at mock sites. Small code, but breaking.
Final: complex. As planned, with one short list of values tried last, and the throw for date and time limits that leave no value.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`createMockDataFn<T>()({mock: {invalid: true}})` gives a value the type's validator refuses. It breaks one place of a valid mock, asks
the validator, and tries other values and places until one is refused. A type that accepts every value it tries still gives back a
**valid** mock, so a test built on it checks nothing:

```ts
createMockDataFn<any>()({mock: {invalid: true}}); // 'hello'
type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
createMockDataFn<Json>()({mock: {invalid: true}}); // a valid Json
```

Other unions were on this list and are solved: `{a: string; j: Json}`, `{v: string} | {v: number}` and
`string | number | boolean | object` now always give a refused value.

## What was left

- `any`, `unknown`, and unions with them.
- `Json`, and any union that takes a string, a number, a boolean, an object, a list and `null`. Only values JSON
  cannot carry are refused there: `1n`, `NaN`, a symbol, a function. `Json` gave a valid value 200 of 200 times
  (2026-12-30).

## Decided (owner, 2026-12-29 and 2026-12-31)

- What goes wrong while mocking throws, the same in Node and in native programs. So such a call throws: "this type accepts every value,
  so it has no invalid mock". Breaking: today a valid value comes back.
- Where `invalid: true` is written as a literal and the build can tell, it is a build error too. `any` / `unknown` as the whole type is
  the easy case, others may be too hard to find. The same type mocked without `invalid` stays fine.
- 2026-12-31: `Json` throws too, like `any` and `unknown`. The last value tried is never one JSON cannot carry (`1n`).
- 2026-12-31: a time limit past midnight throws. Breaking, so it is in this release too.

## Direction

- The runtime place is the last step of `breakMock`, where nothing was refused.
- The build reads the literal from the options of the factory call. A call that passes `invalid` later, or as a variable, only throws.

## Tests

`any`, `unknown`, `Json` and a list of `any` with no items, both call shapes: the throw, and the build error for a literal option. The
fuzz lanes: every invalid mock is refused or throws.

## Docs

The mocking guide (`container/website/content/02.runtypes/02.guide/07.mocking.md`), "Generating Invalid Data". Before opening the PR,
run the simplify-docs pass (the `docs-simplifier` subagent) over every touched page and example, committed as its own commit.

## Done when

- No call with `invalid: true` returns a value its validator accepts.
- The guide says which types throw.
- The simplify-docs and simplify-comments passes are each committed on their own.

## Plan: throw where nothing is refused (approved 2027-01-02)

1. `breakMock` throws at the end. Before that it tries one short fixed list, wrong kinds inside a list and an object, so
   `string | number | boolean | null | string[] | Record<string, unknown>` always gives a refused value.
2. The reader of the literal `mock.seed` also reads `invalid`. A literal `true` on `any` or `unknown` as the whole type is
   the build error `mock-invalid-accepts-all`, only in the static form: a value typed `any` can be a schema at run time.
3. The fuzz rule skips no type: a mock is refused or throws, and a throw is right only if the validator accepts every value
   tried as the whole one.
4. In the same PR: a text date or time, or a Temporal value, whose limits leave nothing right now throws. Cache version 85.

## As built

- The text: "Cannot make an invalid mock: every value tried is valid for this type, as with `any`, `unknown` or a type for
  any JSON." Node and a native program give the same one. With `target: 'scriptc'` every `invalid: true` still asks for Node.
- No build error when `invalid` is a variable or comes at the call, or for `Json`: these only throw. None either for a type
  that failed to import, or for an own `overrideValidate`, which may refuse a value.
- The road that gave a wrong kind with no validator to prove it is gone: no validator is an error.
- Every mock valid before keeps its seeded value, and every invalid mock that was refused keeps its own.
- Fixed limits that nothing fits are a build error. Turned down to a warning, their text and Temporal mocks throw too.
- A `TF.Date` throws when its lower limit is past its own maximum. One later than now is still given back.
- A date-time text with no year can still give a wrong value: its open end is not in the year it is read back in.
