---
type: fix
spec: guidelines
size: simple
final-size: simple
status: done
created: 2026-12-27
---

# Mocks leave out a property named `''` or `þ@…`

## Size

`simple`: one check removed from the mock emitter, with its tests.

## Intent

A mock is always a valid value of its type.

## Context

Run on `main`, 2026-12-27:

```ts
type T = {'': string; b: number};
const mock = createMockDataFn<T>()(); // {b: 2011}
createValidateFn<T>()(mock); // false
```

`{'þ@x': string; b: number}` fails the same way.

- The runtime mock code (the walker) reads an empty name as "no name", and `þ@` as the mark of a symbol key. `validate`
  reads both names right.
- The generated mocks know this: `mockIsMisread` in `typefunctions/mock.go` sends such objects to the walker, so that the
  two never differ.
- Owner, 2026-12-27: yes to this todo. The seeded values of these types change, of no others.

## Direction

Generate these objects like any other: remove `mockIsMisread`. The names must be quoted and escaped in the output.

**Build it with, or right before, part 10** of `feature-generated-mock-functions/`, which deletes the walker: until then
fixing it means changing both. The real symbol keys, which Go writes with another mark, stay as they are.

## Tests

Both names in `coverage.test.ts` of the generated mocks (alone, optional, nested, beside an index signature, with counted keys and
with `values`, both call shapes), and in the native suite `ObjectNative.test.ts`. The refusal rows of the Go tests became entries.

## Docs

None: the fix only makes mocks do what the page already says.

## Done when

- Mocks of both types are valid, through both call shapes, in JavaScript and in a scriptc build.
- No other type's seeded values change.
- The simplify-comments pass ran on every touched source file, committed on its own.
