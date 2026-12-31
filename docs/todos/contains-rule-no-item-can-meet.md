---
type: fix
spec: guidelines
size: small
status: blocked
created: 2026-12-31
---

# A `contains` rule that no item of the list can meet builds with no message

## Size

`small`: one more question in a check that exists. Breaking: such a type stops building.

## Order

Blocked: the owner decides if it is worth it. After `object-joined-with-a-primitive`, which refuses a `contains` whose
own type has no value.

## Intent

A list type with no valid value is a mistake of its author. The build can say so.

## Context

```ts
createValidateFn<TF.FormattedArray<string[], {contains: number}>>(); // builds, and refuses every list
```

- The items are texts and one of them must be a number, so no list is valid. The mock throws "no value can satisfy it".
- `contains: never` has the same effect, and is a build error with the todo above.
- About four mock tests use such a type on purpose. They would have to change.

## Direction

Ask only for kinds that can be told apart for sure (text, number, bigint, boolean, literals). When in doubt, build.
`minContains: 0` stays fine.

## Docs

The generated diagnostics page.

## Done when

- The example is a build error, for lists, sets and maps.
- A `contains` that some item can meet never is.
- The simplify-comments pass ran on every touched source file, as its own commit.
