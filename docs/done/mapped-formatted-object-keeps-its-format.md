---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-18
---

# A mapped or empty formatted object keeps its format check

## Size

complex: one lift on one object shape, in the projection and the type id together, but it refuses
`Readonly<TF.FormattedArray<…>>` and its Set / Map twins, which built before. First sized small.

Final size: complex, as planned.

## Intent

`Readonly<TF.FormattedObject<{id: string}, {minProperties: 1}>>` and its `Partial<…>` twin lose the
`minProperties` check. The validator accepts `{}`. Validation is silently weaker than the type the user wrote.
`TF.FormattedObject<{}, {minProperties: 1}>` loses it too.

## Context

- Confirmed with the resolver, `getRunTypeId<T>()`:
  - `TF.FormattedObject<{id: string}, {minProperties: 1}>` → object with `id`, format `formattedObject`.
  - `Readonly<…>` and `Partial<…>` of it → object with `id`, no format. Same id as `Readonly<{id: string}>`.
- Cause: a mapped type flattens the branded object into ONE object holding `id` and the format sentinel keys
  (`__rtFormatName`, `__rtFormatParams`). Only the intersection collapse lifts a format onto the node, so a single
  object never gets one. The property walks skip the sentinel keys, so they vanish without a trace.
- Not affected: a format on a property inside a mapped object (`Readonly<{email: TF.Email}>` keeps the email
  check). A mapped type keeps property types.
- An empty object loses its format the same way: TypeScript simplifies `{} & Brand` to one object that carries the
  sentinel keys and no data. Confirmed at runtime, 2026-12-24:

  ```ts
  createValidateFn<TF.FormattedObject<{}, {minProperties: 1}>>()({}); // true, should be false
  createValidateFn<TF.FormattedObject<object, {minProperties: 1}>>()({}); // false
  getRunTypeId<TF.FormattedObject<{}, {minProperties: 1}>>() === getRunTypeId<{}>(); // true, should be false
  ```

  `mion convert` therefore prints it as `RT.object({})`: the rule is gone before the converter sees the type.
  A constructor type (`new () => string`) reflects as `{}`. A rule on it works, but printed as a type it becomes a
  formatted `{}` and is lost.

  With two kinds of rule on it, the type becomes `unknown` and only the key rule stays:

  ```ts
  type Both = TF.FormattedObject<{}, {minProperties: 1; patternProperties: {'^a': number}}>;
  createValidateFn<Both>()({}); // true, should be false
  ```
- `Pick<TF.FormattedObject<…>, 'id'>` also has no format, but there TypeScript itself drops the sentinel keys (only
  `id` is picked). Nothing reaches the collapse to lift, so it is out of reach for this fix.
- The intersection shape (`Readonly<Row> & Brand`) already keeps its data and lifts the brand: both collapse passes
  ask `typeid.HasDataProperties` before dropping a member that carries a format.

## Direction

- Lift the format from a single object that carries the format sentinels, beside data or alone: the projection sets the
  format, the type id folds the same format key. Both passes together, or equal ids share one wrong node.
- With two kinds of rule every member carries only sentinels: project the base as `{}`, not `unknown`.
- The implementer plans the details. Check the output change against the run-types fixtures: only this shape moves.

## Limits

- `Pick` stays unreachable: TypeScript removes the sentinel keys before mion sees the type.
- `Omit` of a data key keeps them, so its rules are checked on what is left of the object.

## Tests

- Both `getRunTypeId` call shapes: `Readonly<…>` and `Partial<…>` of a formatted object, and a formatted `{}`, carry
  the format, and a value breaking it fails validation.
- `mion convert` keeps the params of a formatted `{}` both ways.

## Docs

Docs: none, because it restores the documented behavior.

## Done when

- `Readonly` / `Partial` of a formatted object and a formatted `{}` keep the format, both call shapes, tests above
  passing.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: lift the rules of a single object (approved 2026-12-25)

- The readers of `contains`, `patternProperties` and `propertyNames` find their key among other keys, so a flattened
  object keeps those rules too.
- One lift function per side (projection, type id). The collapse uses it, and so does a single object that carries
  rules. An `interface X extends TF.FormattedObject<…>` is such an object too.
- A single object lifts only the four structural formats, the key rules and `contains`. `Partial<TF.Email>` is an
  object of string methods: `convert` and the mocks pick by format name and would treat it as an email.
- Every member holds rules only → the base is `{}`, not `unknown`.
- One base left in the collapse → its id is hashed in place. Its own rules are not counted twice, and a recursive
  mapped formatted type gets the id of its hand-written twin.
- An index signature counts as data in the metadata split.
- `mion convert`: the "rules on `unknown`" arm goes, nothing makes it any more. A formatted `{}` with two rules prints
  as a real builder.
- `Readonly<TF.FormattedArray<…>>` and its Set / Map twins become an object listing the collection's methods. The rule
  cannot be checked there, so the build refuses it with the existing `format-invalid-params`.
- Disk cache format bumped: a recursive formatted type now has an id that an older build gave to another type.

Found while testing:

- `parse` drops undeclared keys before it counts, on every object. So `TF.FormattedObject<{}, {minProperties: 1}>`
  validates `{x: 1}` but `parse` refuses it. Same as a declared shape, left as is.
- The mocks could not add keys to `{}`, so a formatted `{}` with `minProperties` could not be mocked. Now they add keys
  as they do for `object`.

## Release note

Breaking: `Readonly` / `Partial` of a formatted array, Set or Map now fails the build with `format-invalid-params`.
Before, the type built and the rule was silently ignored.

```ts
type Before = Readonly<TF.FormattedArray<string[], {minItems: 1}>>; // now: format-invalid-params
type After = TF.FormattedArray<readonly string[], {minItems: 1}>;
```

Object rules are now checked on `Readonly`, `Partial`, `Omit`, an extending interface and a `{}` base. Values that
break them passed before and fail now.
