---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-18
---

# A mapped or empty formatted object keeps its format check

## Size

small: one lift on one object shape, in the projection and the type id together.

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

- `Pick` and `Omit` of the sentinel keys stay unreachable: TypeScript removes the keys before mion sees the type.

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
