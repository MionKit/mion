---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-25
---

# Object rules are checked on every type that takes them

## Size

medium: one format family, but each kind of base needs its own answer.

## Intent

`FormattedObject` accepts any object type, yet its rules are checked only on object shapes, records and `object`.
On any other base the author writes a rule, the build says nothing, and the validator lets everything through.

## Context

Found while comparing JSON Schema documents with the validator. The document prints the rule, the validator skips it:

```ts
class Box { a = 1; b = 2 }
createValidateFn<TF.FormattedObject<Box, {maxProperties: 1}>>()({a: 1, b: 2}); // true, should be false
createValidateFn<TF.FormattedObject<string[], {minProperties: 1}>>()([]);      // true, should be false
```

- `minProperties`, `maxProperties` and `closed` are lost on a class, an array, a tuple, a `Map`, a `Set`, a `Date`,
  a `URL` and a Temporal type.
- `patternProperties` and `propertyNames` take another road and are checked on every base. On a `URL` they read the
  getters of the platform class (`href`, `origin`, …) as keys, which no author means.
- Collection rules (`FormattedArray`) on a class that extends `Array` were not checked: look at them too.

## Direction

- A class with declared members is the real use: check its rules like an object shape's.
- An array or tuple: its keys are its indexes, so a key count is the item count. Check it, as `object` already does.
- `Map`, `Set`, `Date`, `URL`, Temporal: a key rule means nothing there. Refuse it with the existing "invalid format
  params" build error instead of dropping it.
- Validate, get validation errors and mocking must agree. The JSON Schema document warns that it leaves these rules
  out: once a base is checked or refused, that warning must still be true for it.

## Tests

- Every rule on every base: checked, or refused at build time. None silent. Both `getRunTypeId` call shapes.
- Mocked values pass the validator.

## Docs

"Collections" type format page: which types take object rules. Then the simplify-docs pass, its own commit.

## Done when

- No object rule is dropped in silence, tests above passing.
- The simplify-docs and simplify-comments passes ran, each its own commit.
