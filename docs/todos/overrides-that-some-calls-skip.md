---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# Some calls skip a user's override

## Size

`small`: the redirect to an override exists, these calls do not reach it.

## Order

Any time. It edits `typefunctions/module.go`, so not beside another change of that file.

## Intent

The guide says every matching `createX` call returns the override instead of the generated body. Some kinds of call do not.

## Context

Seen by running each call, 2026-12-31. `mine` accepts a value the generated body refuses.

**A. `createJsonParseFn` ignores a nested `overrideParse`**, with no option at all. At the root it runs it. The `mutate`
strategy runs it too (read in the code). Under the scriptc target `createParseFn` should ignore it the same way (not run).

```ts
overrideParse<User>(mine);
createParseFn<{u: User}>()(value); // runs mine
createJsonParseFn<{u: User}>()(text); // generated body, throws on what mine accepts
```

**B. `typedInput` ignores `overrideValidate` and `overrideGetValidationErrors`**, at the root and nested.

```ts
overrideValidate<User>(mine);
createValidateFn<User>(undefined, {typedInput: true}); // ignores mine
createValidateFn<{u: User}>(undefined, {typedInput: true}); // ignores mine
```

**C. `rejectCircularRefs` ignores every override at the root**: validate, errors, parse, JSON encoder. The generator does it
on purpose, since an override has no cycle check, but the guide does not say so.

```ts
createValidateFn<User>(undefined, {rejectCircularRefs: true}); // ignores mine
```

**D. Parse ignores `overrideValidate`**, at the root and nested (run on `main`, 2027-01-01). An override that accepts only
`'ok'`, and `createParseFn` takes `'no'`.

A and B look like one cause: a function that takes an already typed value is written from the type, never from the
override. No prior discussion.

## Direction

Owner, 2026-12-31: the user's override always runs, in every case. D was found later.

- A, B: the typed function redirects to the override like the plain one: `renderEntry` in `typefunctions/module.go` drops its
  `typedInput` exception. An override takes `unknown`, so it accepts a typed value.
- C: the cycle check runs first, then the override.
- D: where parse would check the value itself, it asks the override. An `overrideParse` for the same type wins. Say in the
  plan when the override runs for a type whose JSON differs from its value, such as an object with a `Date`.

## Limits

None known.

## Docs

"Overriding Generated Functions" in the pure functions guide: with `rejectCircularRefs`, the cycle check runs first, then the
override.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change
touched, review its report against the code, and commit it as its own commit.

## Done when

- Each case runs the override, at the root and nested, with a test, in JavaScript and in a scriptc build.
- A circular value still throws the cycle error before the override is called.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
