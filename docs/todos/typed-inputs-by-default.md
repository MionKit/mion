---
type: chore
spec: guidelines
size: small
status: ready
created: 2026-12-14
---

# Investigate typed inputs by default for generated functions

## Size

Small: an investigation that ends in a written decision and, if the answer is yes, a sized follow-up todo. No code
change here.

## Intent

The owner sees no benefit left in generated functions taking `unknown` input. A caller holding an untyped value can
cast it (`value as unknown as T`, or pass it through `any`) before the call. Today it is the other way around:
`unknown` is the default and typed input is opt-in (`typedInput: true` on validators). Under scriptc an `unknown`
input costs a dynamic conversion at every call (SC6107 in strict builds; about 50x slower on a flat struct when
`typedInput` was added), and every test feeding untyped values pays it in its strict pin.

Question to answer: is there real value in keeping `unknown` inputs, or should typed inputs be the default
(possibly the only form), with a cast at the few call sites that start from untyped data?

## Direction

The investigator plans the details. Pointers and the points the answer must cover:

- Two things are tied together today and must be judged apart:
  - the **parameter type**: `(value: unknown)` vs `(value: T)`;
  - **what is checked**: `typedInput: true` checks only `TF.*` formats and bounds, and skips the structural checks.
    The validation page says "Never use it for untrusted input". A typed-by-default validator still has to check
    structure on untrusted input, or validation of a request body loses its point.
- List every generated function that takes untyped input today, from the scriptc page's list
  (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, "Generated code that takes untyped
  values"): validators, validation errors, parse, JSON parse / decode / restore, remove unknown keys, prepare /
  encode, JSON schema, format transforms, pure functions. For each: what its input really is (a typed `T`, a wire
  value, untrusted data), and whether a typed parameter fits.
- Validators' main job is untrusted input (a request body in the router, `createStandardSchema`). Check how
  `rpc-router`, `client` and `createStandardSchema` call them, and what a `T`-typed parameter would mean there
  (a type guard `value is T` taking `T` proves nothing to TypeScript).
- Node-side cost and gain: does a typed parameter change anything off scriptc, or only types?
- Tests: how many cases pass deliberately wrong values today, and how they would read with a cast.
- Option `typedInput` itself (`createRTFunctions.ts` `ValidateOptions`, `fnHash.ts`): keep, flip the default, or
  drop.
- Breaking-change scope and release note if the default flips.

## Docs

None, because this is an investigation. The follow-up todo, if any, names the pages (validation, native scriptc,
typed-validation benchmark).

## Done when

- A findings section in this todo answers the question per generated function, with evidence from call sites and
  a scriptc strict build of one validator both ways.
- A recommendation the owner decides on: keep as is, flip the default, or typed only.
- If the answer is a change: a follow-up todo with its size, filed with create-todo. This one moves to `docs/done/`
  with `final-size`.
