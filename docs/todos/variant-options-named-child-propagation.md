---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-10
---

# Propagate `ValidateOptions` (`numberMode`) into named child entries

## Problem

When a type compiled with a `ValidateOptions` variant (such as `numberMode: 'typeof'` or `'notNaN'`) contains a
named child type (or an unnamed object literal whose structural ID was previously interned with a `TypeName` from
another file in the same `mion compile` session), `DefaultIsRTInlined` (`ts-go-runtypes/pkg/cachegen/typefunctions/inlining.go`)
keeps the named child external and dispatches to the PLAIN child factory (`isFinite`) instead of honoring the parent's
`numberMode`.

## Size

`complex`: little code, but it crosses the Go generator and the JS tests, and a type with its own override answers
differently under `numberMode`.

## Facts checked (2026-12-30)

- One file is enough. Right is `true`, today it answers `false`:

  ```ts
  interface Item {n: number}
  createValidateFn<{i: Item}>(undefined, {numberMode: 'typeof'})({i: {n: NaN}});
  ```

- Also wrong: `Item[]`, types that hold themselves, a union member named in another file, `'notNaN'` with `Infinity`,
  `createGetValidationErrorsFn`, `createParseFn`.
- The project-wide tsconfig setting has the same bug: `{i: Item}` is wrong, `Item` alone or an inline child is right.
- Rule (owner): the type and its options decide, and every function follows them exactly, at any depth.

## Reproduction

Compile two files in the same `mion compile` session:
- File A defines `interface Item { n: number }` (interning `{n: number}` with `TypeName: "Item"`).
- File B defines `type NumberUnion = {n: number} | {s: string}` and calls
  `createValidateFn<NumberUnion>(undefined, {numberMode: 'typeof'})`.

Because `{n: number}` carries `TypeName: "Item"`, `WOvb_<NumberUnion>` dispatches to `Eq2V_<Item>` (plain `isFinite`)
instead of inlining `typeof v.n === 'number'`, so `validate({n: NaN})` returns `false` instead of `true`.

## Direction

- Propagate `ValidateOptions` (`numberMode`) to child entries when a variant walker compiles external (named or
  circular) children, or inline non-circular named children under `VariantOptions` and emit variant child entries for
  circular children.
- Add paired static + reflection Go and JS tests covering `numberMode: 'typeof'` and `'notNaN'` over named child
  objects, named union members, and circular named types.

## Done when

- `createValidateFn` and `createGetValidationErrorsFn` with `numberMode: 'typeof'` / `'notNaN'` honor `numberMode`
  through named children, named union members, and circular types regardless of which other files are in the same
  `mion compile` session.
- Paired static + reflection Go and JS tests pass.

## Plan: one key rule for every child (approved 2026-12-31)

Cause: a child with its own function is called by the key without options. Only `typedInput` and large repeated types
kept the options.

- A child's key always carries the options of the function calling it. The special case for large repeated types and the
  fallback to the plain key go: one rule, less code. No new type, layer, flag or kind walk.
- A type with a user override keeps running the override under `numberMode`, at the root and nested. Root and nested share
  one function per type and options, so they cannot differ:

  ```ts
  overrideValidate<User>(mine);
  createValidateFn<User>(undefined, {numberMode: 'typeof'});      // ignored mine, runs it now
  createValidateFn<{u: User}>(undefined, {numberMode: 'typeof'}); // ran mine, still does
  ```

- A program without the option keeps its exact output (`output-compare`).
- Known cost: a type used with and without the option gets one function for each, even when it holds no number.
- Tests: Go through the real scan (named child, array item, self-holding type, union member of another file, project-wide
  default, override, disk cache), both call shapes. JS by value: the three parse strategies, `checkUnknowns`,
  `rejectCircularRefs`, a function rebuilt from its data, and validate, errors and parse agreeing on every value.
- Docs: the `numberMode` row of the validation guide, one sentence in "Overriding Generated Functions".
- Fuzzing: no new fuzzer, the behaviour check already calls `numberMode`.
