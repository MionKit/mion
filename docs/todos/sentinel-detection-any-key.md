---
type: chore
spec: guidelines
size: small
status: ready
created: 2026-12-18
---

# Detect run-types metadata by any sentinel key, then remove only the sentinels

## Size

small: one shared check restated, no behavior change, guarded by tests that the cache output, the ids and the
scriptc strip output stay byte-identical.

## Intent

Make the metadata check read the way the owner describes it: "identifying if an object is metadata could be quickly
done by matching any of the existing runtypes symbols". Then "remove all props that belong to the metadata only".

## Context

- Run-types tags its own metadata with `unique symbol` keys: format name and params, the nominal format brand, and
  the check sentinels (contains, patternProperties, propertyNames, tuple labels). A symbol key never carries data,
  so one matching key is enough to know a type carries run-types metadata.
- The shared metadata split, used by both collapse passes (the run type cache and the type id) and by the scriptc
  strip, today asks "is every property of this intersected object a sentinel?" to decide whether to drop the whole
  object. The property walks elsewhere already skip sentinel properties one at a time.
- The two readings give the same result. "Every property is a sentinel" means "removing the sentinels leaves
  nothing". The owner's reading is clearer: find any sentinel, remove the sentinel properties, drop the member only
  if nothing is left.
- Why the whole object must not be dropped on the first match: a mapped type over a branded object flattens it into
  one object holding both data and sentinels. Checked with the TypeScript compiler: `Readonly<Row>` and
  `Partial<Row>` with `Row = {id: string} & StructuralBrand<…>` are a single object with `id` and the format-name
  key, not an intersection. Dropping it on the first match would lose `id`.
- Not in scope: user metadata through the positional `typeMeta` slot (`primitive & {obj}`) and mion marker brands.
  Both keep their current rules. The owner's rule: user metadata goes only through `typeMeta`, and anything mion
  cannot identify as its own metadata passes through as written.

## Direction

- One helper answers "does this object carry a run-types sentinel" (any key matches), and one answers "which of its
  properties are sentinels". The split uses them: the sentinel properties are lifted, and the member is dropped only
  when no other property remains.
- Keep the sentinel-name list in one place. Today the names are spread over several small checks, one per sentinel
  family. A single "is this a sentinel name" check is fine if the families still read clearly.
- The implementer plans the details.

## Tests

- Existing Go suites pass unchanged, and the gen output of the test fixtures is byte-identical.
- New rows: a flattened `Readonly<…>` and `Partial<…>` of a branded object keep their data properties in the cache
  and in the strip output; a brand object holding only sentinels is still dropped.

## Docs

Docs: none, because this changes no behavior and no public name.

## Done when

- The metadata split reads "any sentinel, then remove the sentinels", with the tests above passing.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: any-key detection (approved 2026-12-18)

- Only the scriptc strip calls `typeid.SplitMetadata`. The two collapse passes classify members themselves and
  share only the per-property sentinel skip (`memberIDs` in typeid.go, `projectMembersInto` in serialize.go).
- formats.go: one `IsSentinelPropName` over one list of the seven sentinel bases, grouped by family. The three
  family checks (format, contains, labels) go away; every caller moves to the one check.
- metadata_split.go: `carriesSentinel` (any key matches) and `sentinelProps` (which ones). A member is metadata
  when it carries a sentinel and nothing is left once they are removed.
- Tests: `Readonly<Row>` / `Partial<Row>` rows (Row = `{id: string}` & a brand-only member) in the shared strip
  rows, plus a resolver test that they keep `id` and show no sentinel member, both `getRunTypeId` call shapes.
- Byte-identity: `mion compile` over packages/run-types (js and scriptc targets, pattern samples off) on main
  and on the branch, diffed.
