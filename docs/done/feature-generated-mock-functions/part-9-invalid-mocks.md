---
type: feature
spec: full-plan
size: normal
final-size: normal
status: done
created: 2026-12-26
---

# Generated mocks part 9: invalid mocks, proven wrong by the type's own validator

## Size

`normal`: one PR. One small runtime helper replaces the 362 lines of the invalid walker, and a mock site asks the build for one
more function that already exists. No new function family.

Final size: `normal`, one PR. The source got smaller, most of the change is tests.

## Problem

`createMockDataFn<T>()({mock: {invalid: true}})` gives a valid mock with one value replaced by a wrong one. It was the last option
that needed the invalid walker, a runtime walk over the type, and it broke its promise. The guide says "Set `invalid: true` to get
a value that fails validation":

```ts
type Event = {k: 'a'; v: string} | {k: 'b'; v: number};
createMockDataFn<Event>()({mock: {seed, invalid: true}}); // for about 1 seed in 4: {k: 'b', v: 123}, a valid Event
```

## Decisions (owner, 2026-12-29)

A first plan had a second generated family (`mi`) that made the wrong value from the type. Both were prototyped and measured, and
the owner chose this one:

- **The type's own `validate` proves the value wrong.** An own `overrideValidate` is respected. No analysis of unions in Go.
- **TypeScript output on Node keeps invalid mocks.** With `mi` the typed output could not hold a wrong value.
- **A native program cannot hold a wrong value in either design**, so nothing is lost there.
- The seeded output of `invalid: true` changes for more mocks than with `mi` (28,094 against 9,514 of 194,956): approved, for the
  causes below only. No valid mock changes.
- A registered class is replaced whole. Before, a property inside the instance was broken.
- A validator that throws on the wrong value counts as refused.

## Design

**Runtime**, `packages/run-types/src/mocking/breakMock.ts`, on the finished valid mock:

1. List the places: the value itself, and what is inside lists and plain objects. Everything else is one place, replaced whole:
   `Date`, `Map`, `Set`, `URL`, Temporal, buffers, promises, functions, an instance of a registered class.
2. Pick a place by depth, with the same weights as before (`invalidLeafProbability`).
3. Put a wrong value there: one of another kind first (a string becomes `123`, a number `'not-a-number'`), then `'rt-invalid'`,
   `1234.5`, `true`, `{rtInvalid: true}`, `[]`, `null`. A card number gets a wrong last digit half of the time.
4. The first one the validator refuses is the answer. None: another place, until none is left. After 1,000 tries only the whole value
   is still tried. (A first limit of 64 gave up too early: a list of ten `any` used it up, and the whole value was replaced where a
   leaf could break.)
5. Nothing refused (`any`, `Json`): the valid mock comes back, as before.

No validator for the type (a symbol, a function, a `RegExp`, a promise): the whole value is replaced.

`createMockDataFn` makes the valid mock its usual way, generated or not, then calls this helper. So there is one path, and the invalid
walker is deleted here, not in part 10.

**Build**: a mock site also asks for the type's `validate`, loaded by the type's own entry like the mock function.

- That demand never shows a build message: a type that mocks fine must not get "can never be validated".
- With `target: scriptc` a mock site does not ask for it: the validators would raise the count of untyped functions, and the program
  throws anyway. There the whole value is replaced.

**Seeded changes, `invalid: true` only** (699 case types, 194,956 mocks, 28,095 changed):

| Mocks  | Cause                                                                                           |
| ------ | ----------------------------------------------------------------------------------------------- |
| 22,911 | same place, another wrong value: a literal gets `123` instead of `'not-the-literal'`            |
| 2,747  | the old mock was still valid                                                                    |
| 1,854  | the type has no validator                                                                       |
| 583    | another place: `URL` and Temporal values are one place now, a value under `any` is a place too  |

## Tests

- Unit, `breakMock`: depth odds, the ends 0 and 1, the input is never changed, each value that is not opened, an object that holds
  itself, a card number, a validator that accepts everything, one that refuses only a wrong whole value, one that throws, the cap.
- Public API, both call shapes: every case type's invalid mock fails its validator, except the listed ones that take anything; the same
  seed repeats it; own `overrideValidate`; a registered class.
- Go: a mock alone shows no `validate` message; `createValidateFn` of the same type keeps its messages, in the same file and in another,
  cold and warm cache; `target: scriptc` asks for no validator.
- Native: `mockInvalidNative` runs in a plain native build, where the mock function throws naming the wrong place. The strict limits go
  down by one each, to 150, 152 and 153.

## Fuzzing

The type lanes check on every random type that an invalid mock fails its validator and repeats per seed. Measured: 0.02 s for the 80
types of a pull request run, 0.16 s for 800, so no share is left out.

## Docs

Mocking guide, "Generating Invalid Data": what is replaced whole, the types without a validator, the types that accept anything.
Native guide, the "Mocks" row. The seeded change is in the PR for the release note. Before opening the PR, run the simplify-docs pass
over every touched page and example, committed on its own.

## Found by the review, fixed here

- A first limit of 64 tries, see Design step 4.
- A union that takes every kind of value (`string | number | boolean | null | string[] | Record<string, unknown>`) gave its valid mock back
  when the whole value was picked first. The places inside are tried too now.
- A helper with an options parameter that still declares `InjectRunTypeId<T>` loaded no validator. It does now.

Worst time for one invalid mock, on Node: 13 ms, for a list of 60 big objects with 14 `any` places each, or a type that takes any JSON.

## Out of scope

What `invalid: true` does for a type that accepts anything: `docs/todos/invalid-mock-wrong-value-for-every-union-member.md`.

## Limits

- A type that accepts every one of the wrong values gives a valid mock: `any`, `unknown`, and `Json` as the whole type.
- An app that mocks a type carries its validator too, unless it validates the type already.
- With `target: scriptc` no validator checks the result: `string | number` can get a valid value.
- A helper that takes only `InjectRunTypeId<T>`, with no options parameter, has no validator: the whole value is replaced unchecked.
- In a native program a mock with `invalid: true` throws nearly always: a typed value cannot hold a wrong one.

## Done when

- Every invalid mock of the case types and the random types fails its validator, except the types in Limits.
- `mockInvalid.ts` is gone and nothing in the source names it.
- No valid mock changed, no new build message, no strict limit raised.
- The guides say it, and both simplify passes are committed on their own.
