---
type: fix
spec: guidelines
size: small
final-size: complex
status: done
created: 2026-12-31
---

# Some calls skip a user's override

## Size

`small`: the redirect to an override exists, these calls do not reach it.

Final size `complex`: case D changes what parse accepts, and four more calls skipped an override (E1 to E4).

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

## Plan: the override runs in every matching call (approved 2027-01-02)

Found with the cases above, same fault, fixed here:

- **E1**: parse skipped `overrideParse` of a text or number member of a union (`Text | number`).
- **E2**: parse with `compact` skipped `overrideParse` of an object member of a union.
- **E3**: the JSON encoder skipped `overrideValidate` of a literal when it picks the member of a union.
- **E4**: an override of `any` or `unknown` counted as "nothing to do".

Steps:

1. **B**: `renderEntry` in `module.go` drops the `typedInput` exception.
2. **C**: an entry made for `rejectCircularRefs` checks for a cycle, then calls the user's function.
3. **A**: a parse of a type that reaches an `overrideParse` or `overrideValidate` is not written in the typed form.
4. **D**: a type with `overrideValidate` is decoded, rewritten, then checked by the user's function alone:
   `v = restore(v); v = formatTransform(v); if (!validate(v)) throw ...`. So the override sees a real `Date`.
   - An `overrideParse` on the same type wins. One on a part of the type runs, then the outer `overrideValidate`.
   - In a union the override picks the member. With `compact`, a union of objects is decoded whole, then validated.
   - It is asked only for JSON of the member's own kind: an override of a text type never sees a number.
   - Under `checkUnknowns` the override answers for the keys of its own type, as in validate.
5. **E1 to E4**: the places that ask "does the user parse this type?" use one helper for both overrides.

Not changed: an encoder or decoder override runs only for the whole value. `createGetValidationErrorsFn`
asks `overrideGetValidationErrors` only, and so does `createStandardSchema` for its list of issues. Mocks ask no `overrideValidate`.

## As built

- As planned. The copy that keeps the caller's input unchanged is `copyJson`, a built-in pure function, not
  `JSON.parse(JSON.stringify(v))`. It is a loop, so deep input cannot overflow the stack. `compact` uses it too.
- With `mutate`, a value of the wrong shape is a parse error, as the decode of `mutate` reads the shape unchecked. So
  a `TypeError` thrown by a class's own `deserialize` becomes one there too.
- With `compact`, in a union of objects where one member has an override, extra items at the end of a list are dropped,
  not refused, as decode does.
- In a scriptc build a looser `overrideValidate` cannot let parse return a value its type cannot hold: it throws. The
  native guide says so, and that functions calling an override do not pass `--strict`.
- Cache version 87.
