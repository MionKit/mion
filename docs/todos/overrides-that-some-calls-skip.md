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

The guide says every matching `createX` call returns the override instead of the generated body. Three calls do not.

## Context

Seen by running each call, 2026-12-31. `mine` accepts a value the generated body refuses.

**A. `createJsonParseFn` ignores a nested `overrideParse`**, with no option at all. At the root it runs it.

```ts
overrideParse<User>(mine);
createParseFn<{u: User}>()(value); // runs mine
createJsonParseFn<{u: User}>()(text); // generated body, throws on what mine accepts
```

**B. `typedInput` ignores `overrideValidate`**, at the root and nested.

```ts
overrideValidate<User>(mine);
createValidateFn<User>(undefined, {typedInput: true}); // ignores mine
createValidateFn<{u: User}>(undefined, {typedInput: true}); // ignores mine
```

**C. `rejectCircularRefs` ignores `overrideValidate`** at the root. The generator does it on purpose, since an override has
no cycle check, but the guide does not say so.

```ts
createValidateFn<User>(undefined, {rejectCircularRefs: true}); // ignores mine
```

A and B look like one cause: a function that takes an already typed value is written from the type, never from the
override. No prior discussion.

## Direction

Owner decides, per case: run the override, or keep skipping it and say so in the guide. Blocked until then.

## Limits

None known.

## Docs

"Overriding Generated Functions" in the pure functions guide, for each case that keeps skipping the override.

## Done when

- Each case runs the override, or the guide says it does not, with a test either way.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
