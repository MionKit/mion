---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-25
---

# Object rules are checked on every type that takes them

## Size

complex: one format family, but it crosses the generator and the mock runtime, and some types stop building.
Final: as sized.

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
- Collection rules on a class that extends `Array`, `Map` or `Set` were not checked: look at them too. The exception is
  `contains`: validate checked it on an `Array` subclass, and found no item at all in a `Map` or `Set` subclass.

## Direction

- A class with declared members is the real use: check its rules like an object shape's.
- An array or tuple: its keys are its indexes, so a key count is the item count. Check it, as `object` already does.
- `Map`, `Set`, `Date`, `URL`, Temporal: a key rule means nothing there. Refuse it with the existing "invalid format
  params" build error instead of dropping it.
- Validate, get validation errors and mocking must agree. The JSON Schema document warns that it leaves these rules
  out: once a base is checked or refused, that warning must still be true for it.
  - On an array or tuple the document prints `minProperties` / `maxProperties`, which JSON Schema ignores there. The
    validator now checks them, so the document accepts more. The work on what documents leave out covers it.

## Tests

- Every rule on every base: checked, or refused at build time. None silent. Both `getRunTypeId` call shapes.
- Mocked values pass the validator.

## Docs

"Collections" type format page: which types take object rules. Then the simplify-docs pass, its own commit.

## Done when

- No object rule is dropped in silence, tests above passing.
- The simplify-docs and simplify-comments passes ran, each its own commit.

## Plan: checked or refused, one list (approved 2026-12-25)

1. Node and type id: a builtin class with a format keeps its `patternProperties` / `propertyNames` too. Both were lost
   on `FormattedObject<FormattedMap<…>, {propertyNames: …}>`.
2. Check: the object rules run on classes, arrays and tuples, with the walk `object` already uses. The validation
   errors of a class run its key rules: their guard asked for a `Date`.
3. Refuse: one function lists every wrong param of a node, a rule on a type that takes none included. Validate,
   validation errors, parse, a mock-only site and a JSON Schema site all report it.
   - Object rules, key rules included: refused on `Map`, `Set`, `Date`, `URL` and Temporal types.
   - Collection rules, `contains` included: refused on a class or interface that extends `Array`, `Map` or `Set`. It is
     checked by its members, so the value is never seen as a collection.
   - A type that is not data already has its own error.
4. Mock: arrays and tuples draw within `minProperties` / `maxProperties`, and follow `patternProperties` and
   `propertyNames`, as does `object`.
   - A key's value fits every matching pattern and its declared type. On an object shape the pattern alone was used.
   - `maxProperties` drops absent optional keys first: one holding `undefined` counted, so the mock always threw.
   - A pattern whose value is `never` means no such key. `closed` drops the optional keys it does not list.
   - `contains` puts its items on the indexes the key rules allow.
   - A required slot or property no value can fill throws "Cannot mock …", and a union then tries its next member.
5. Disk cache version bump: other code for the same ids, and a new id for a builtin class with a format and a key rule.

Decisions: subclasses of `Map` / `Set` refuse every collection rule, for one simple rule. A formatted `{}` stays in its
own todo.

## Release note

These built before and now fail with `format-invalid-params`. Most were never checked. `patternProperties` and
`propertyNames` read the platform class's own getters, and `contains` worked in validate on a class extending `Array`.

- `minProperties`, `maxProperties`, `patternProperties`, `propertyNames` or `closed` on a `Map`, `Set`, `Date`, `URL`
  or Temporal type. Fix: remove the rule, or use `FormattedMap` / `FormattedSet` with `minItems` / `maxItems`.
- `minItems`, `maxItems`, `uniqueItems` or `contains` on a class or interface that extends `Array`, `Map` or `Set`.
  Fix: put the rule on the plain `Array`, `Map` or `Set`.
- A rule that contradicts itself (`minItems` above `maxItems`), on a site that only asks for validation errors or a JSON
  Schema document. For `contains` bounds, also on a site that only asks for mock data. Other sites already failed.

These build as before, and the rule is now checked: `minProperties`, `maxProperties` and `closed` on a class, an array
or a tuple. A class reports its `patternProperties` and `propertyNames` errors.

Mock data follows the same rules, so it passes its own validator on every type that takes them.
