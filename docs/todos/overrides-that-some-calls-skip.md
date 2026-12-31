---
type: fix
spec: guidelines
size: small
status: blocked
created: 2026-12-31
---

# Some calls skip a user's override

## Size

`small`: the redirect to an override exists, these calls do not reach it.

## Intent

The guide says every matching `createX` call returns the override instead of the generated body. Three kinds of call do not.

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

A and B look like one cause: a function that takes an already typed value is written from the type, never from the
override. No prior discussion.

## Direction

Owner decides, per case: run the override, or keep skipping it and say so in the guide. Blocked until then. To run it:

- A, B: the typed function redirects to the override like the plain one: `renderEntry` in `typefunctions/module.go` drops its
  `typedInput` exception. An override takes `unknown`, so it accepts a typed value.
- C: the cycle check runs first, then the override.

## Limits

None known.

## Docs

"Overriding Generated Functions" in the pure functions guide, for each case that keeps skipping the override.
Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change
touched, review its report against the code, and commit it as its own commit.

## Done when

- Each case runs the override, or the guide says it does not, with a test either way.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
