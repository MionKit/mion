---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-18
---

# A mapped type over a formatted object keeps its format check

## Size

small: one lift on one object shape, in the projection and the type id together.

## Intent

`Readonly<TF.FormattedObject<{id: string}, {minProperties: 1}>>` and its `Partial<…>` twin lose the
`minProperties` check. The validator accepts `{}`. Validation is silently weaker than the type the user wrote.

## Context

- Confirmed with the resolver, `getRunTypeId<T>()`:
  - `TF.FormattedObject<{id: string}, {minProperties: 1}>` → object with `id`, format `formattedObject`.
  - `Readonly<…>` and `Partial<…>` of it → object with `id`, no format. Same id as `Readonly<{id: string}>`.
- Cause: a mapped type flattens the branded object into ONE object holding `id` and the format sentinel keys
  (`__rtFormatName`, `__rtFormatParams`). Only the intersection collapse lifts a format onto the node, so a single
  object never gets one. The property walks skip the sentinel keys, so they vanish without a trace.
- Not affected: a format on a property inside a mapped object (`Readonly<{email: TF.Email}>` keeps the email
  check). A mapped type keeps property types.
- `Pick<TF.FormattedObject<…>, 'id'>` also has no format, but there TypeScript itself drops the sentinel keys (only
  `id` is picked). Nothing reaches the collapse to lift, so it is out of reach for this fix.
- The intersection shape (`Readonly<Row> & Brand`) already keeps its data and lifts the brand: both collapse passes
  ask `typeid.HasDataProperties` before dropping a member that carries a format.

## Direction

- Lift the format from a single object that carries the format sentinels beside data: the projection sets the
  format, the type id folds the same format key. Both passes together, or equal ids share one wrong node.
- The implementer plans the details. Check the output change against the run-types fixtures: only this shape moves.

## Limits

- `Pick` and `Omit` of the sentinel keys stay unreachable: TypeScript removes the keys before mion sees the type.

## Tests

- Both `getRunTypeId` call shapes: `Readonly<…>` and `Partial<…>` of a formatted object carry the format, and a
  value breaking it fails validation.

## Docs

Docs: none, because it restores the documented behavior.

## Done when

- `Readonly` / `Partial` of a formatted object keep the format, both call shapes, tests above passing.
- The simplify-comments pass ran on every touched source file, committed on its own.
