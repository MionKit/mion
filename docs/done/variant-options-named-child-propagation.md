---
type: fix
spec: guidelines
size: complex
final-size: medium
status: done
created: 2026-12-10
---

# Propagate `ValidateOptions` (`numberMode`) into named child entries

## Problem

A type compiled with a `ValidateOptions` variant (such as `numberMode: 'typeof'` or `'notNaN'`) contained a
named child type (or an unnamed object literal whose structural ID was previously interned with a `TypeName` from
another file in the same `mion compile` session), `DefaultIsRTInlined` (`ts-go-runtypes/pkg/cachegen/typefunctions/inlining.go`)
kept the named child external and dispatched to the PLAIN child factory (`isFinite`) instead of honoring the parent's
`numberMode`.

## Size

`complex`: little code, but it crosses the Go generator and the JS tests, and a type with its own override answers
differently under `numberMode`.

Final `medium`: one rule replaced three in the generator, less code than before. The rest is tests, in Go and JS.

## Facts checked (2026-12-30)

- One file is enough. Right is `true`, it answered `false`:

  ```ts
  interface Item {n: number}
  createValidateFn<{i: Item}>(undefined, {numberMode: 'typeof'})({i: {n: NaN}});
  ```

- Also wrong then: `Item[]`, types that hold themselves, a union member named in another file, `'notNaN'` with `Infinity`,
  `createGetValidationErrorsFn`, `createParseFn`.
- The project-wide tsconfig setting had the same bug: `{i: Item}` was wrong, `Item` alone or an inline child was right.
- Rule (owner): the type and its options decide, and every function follows them exactly, at any depth.

## Reproduction

Compile two files in the same `mion compile` session:
- File A defines `interface Item { n: number }` (interning `{n: number}` with `TypeName: "Item"`).
- File B defines `type NumberUnion = {n: number} | {s: string}` and calls
  `createValidateFn<NumberUnion>(undefined, {numberMode: 'typeof'})`.

Because `{n: number}` carried `TypeName: "Item"`, `WOvb_<NumberUnion>` dispatched to `Eq2V_<Item>` (plain `isFinite`)
instead of inlining `typeof v.n === 'number'`, so `validate({n: NaN})` returned `false` instead of `true`.

## Direction

An option variant's named and circular children get option variants of their own. The other idea, writing those children
inline, was not taken.

## Done when

- `createValidateFn` and `createGetValidationErrorsFn` with `numberMode: 'typeof'` / `'notNaN'` honor `numberMode`
  through named children, named union members, and circular types regardless of which other files are in the same
  `mion compile` session.
- Paired static + reflection Go and JS tests pass.

## Plan: one key rule for every child (approved 2026-12-31)

Cause: a child with its own function was called by the key without options. Only `typedInput` and large repeated types
kept the options.

- A child's key always carries the options of the function calling it. The special case for large repeated types and the
  fallback to the plain key go: one rule, less code. No new type, layer, flag or kind walk.
- A type with a user override (validate, errors or parse) runs the override under `numberMode`, at the root and
  nested. Both share one function per type and options, so they cannot differ:

  ```ts
  overrideValidate<User>(mine);
  createValidateFn<User>(undefined, {numberMode: 'typeof'});      // ignored mine, runs it now
  createValidateFn<{u: User}>(undefined, {numberMode: 'typeof'}); // ran mine, still does
  ```

- A program without the option keeps its exact output (`output-compare`).
- Known cost: a type used with and without the option gets one function for each, even when it holds no number.
- Known cost: option functions never use the disk cache, now their children neither. A project-wide `numberMode` renders
  them on every build. 400 interfaces took no longer, cache empty or full (about 1.4 to 1.9 s, against 1.9 to 2 s
  before), since it writes fewer files.
- Tests: Go through the real scan (named child, array item, self-holding type, union member of another file, project-wide
  default, override, disk cache), both call shapes. JS by value: the three parse strategies, `checkUnknowns`,
  `rejectCircularRefs`, a function rebuilt from its data, and validate, errors and parse agreeing on every value.
- Docs: the `numberMode` row of the validation guide, one sentence in "Overriding Generated Functions".
- Fuzzing: no new fuzzer, the behaviour check already calls `numberMode`.
