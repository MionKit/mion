---
type: feature
spec: full-plan
size: complex
status: ready
created: 2026-12-18
---

# User metadata on any type, recognised on every union arm

## Size

complex: a new public helper type, a new sentinel the resolver recognises on every base kind, and changes to the
scriptc strip, the JSON schema extension and the type projections.

## Problem

Users attach their own metadata to a type today by intersecting a primitive with an object:
`number & {dbIndex: true}`. Reflection hands the object back in the run type's `typeMeta`, untouched, so the
user's code can read it at runtime. This only works on a primitive or literal base, because the rule is positional:
a primitive cannot hold properties, so the object must be metadata.

On an object base the same intersection means a real property, and on a union that mixes both it means two things
at once:

```ts
type V = (string | Readonly<Record<string, string>>) & {readonly tag?: 'x'};
// TypeScript distributes it:
type V = (string & {readonly tag?: 'x'}) | (Readonly<Record<string, string>> & {readonly tag?: 'x'});
// string arm: `tag` is metadata. record arm: `tag` is a real optional property the validator checks.
```

There is no way for a user to say "this is metadata" on an object, an array, a class, or on both arms of such a
union. mion's own code already needs exactly that: the request-batch id marker is
`(string | Readonly<Record<string, string>>) & {readonly __rtInjectBatchIdBrand?: Routes}`, a tag meant for neither
arm's value. Consumers may want the same, so the owner wants it supported, not rejected.

## Context

- **Two metadata channels exist today.**
  - **Open, `typeMeta`:** user-space objects from `atomic & {obj}`, carried through reflection untouched. The engine
    never acts on them. The run type's type declaration documents it as "the OPEN metadata extension point".
    Recognised by position only (a primitive or literal base).
  - **Closed, sentinels:** run-types' own encodings (format name and params, the nominal format brand,
    contains, patternProperties, propertyNames, tuple labels) ride `unique symbol` keys declared in the run-types
    package's sentinel-keys module. The Go resolver recognises them by declaration name (the sentinel-name check in
    the type id package's formats code), on any base: primitive, object, array, `Set`, `Map`, `Date`. Recognised
    sentinels are lifted out before the object merge, so they never become real members. The property name never
    reaches the id hash, and a plain-string spelling of the name is recognised too, so hand-written fixtures and
    the fuzz oracle can use it.
  - The sentinel-keys module says its names are a wire contract with the resolver: renaming one on either side
    alone silently degrades the brand to its base type.
- **Owner's direction, in their words:** "I thought we already had a way to add metadata to runtypes, so just write
  the plan and do not implement anything yet". The key problem: "being able to identify right side as metadata".
  If the shared side of a mixed union is known metadata, strip it from every arm; if it is not, "we would not strip
  and let scriptc fail if that is not supported".
- **This replaces a planned dev error.** A compile error for metadata on mixed primitive and object arms was
  planned and never started. The owner dropped it: metadata on both kinds of arm is a legitimate pattern. Unknown
  members on mixed arms keep today's behavior (below); no new error.
- **Today's behavior on mixed arms, kept for unmarked members.** The cache follows TypeScript's distribution: the
  primitive arm carries the member as `typeMeta`, the object arm merges it as a real property. Tests pin both
  marker shapes. The scriptc strip lifts run-types marker brands from every arm and leaves any other mixed union
  exactly as written, so scriptc reports its own error if it cannot build it.
- **Rejected: a name convention** (`__meta*` string keys). It collides with real properties and is a guess.
  Rejected: reading metadata from JSDoc tags. Not part of the type, so reflection cannot carry it.
  Rejected: making `atomic & {obj}` positional metadata on object arms too. It would change the meaning of every
  existing `Base & {prop}` object extension.

## Blockers

None found. Checked:

- **The resolver already lifts sentinels on every base kind.** Primitive, object literal, array, `Set`, `Map` and
  built-in class bases all route their sentinel members away from the object merge. A new sentinel name joins the
  same checks.
- **`typeMeta` exists on every run type node**, not only primitives. An object, array or class node can carry it
  without a wire format change. The serialized entry already has a `typeMeta` slot read by the bundle loader for
  any kind.
- **The scriptc strip removes recognised sentinels** by the same check it uses for format brands, so the new
  sentinel is stripped on every arm once the shared "is this known metadata" check knows it.

## Design

End state:

- **A new sentinel key** `__rtMeta` in the sentinel-keys module, matched by name in the resolver like the others
  (both the symbol and the plain-string spelling).
- **A public helper type** `Meta<M extends object>`, exported from run-types, that expands to
  `{readonly [__rtMeta]?: M}`. Optional, so a plain value stays assignable, and no runtime footprint. Usage:

  ```ts
  type Price = number & Meta<{dbIndex: true}>;
  type Row = {id: string} & Meta<{table: 'rows'}>;
  type Key = (string | Readonly<Record<string, string>>) & Meta<{kind: 'batch'}>;
  ```

- **Resolver:** on any intersection, a member carrying the `__rtMeta` sentinel is lifted before the object merge,
  and its `M` is serialized into the node's `typeMeta`, the same field `atomic & {obj}` fills. So
  `number & Meta<{dbIndex: true}>` and `number & {dbIndex: true}` reflect the same `typeMeta` content. On a
  distributed union each arm carries it. It never becomes a real member and never reaches validation.
- **Ids:** `M` contributes to the id the way a `typeMeta` object does today (two types differing only in their
  metadata hash differently). Recommendation: `number & Meta<M>` and `number & M` hash the same, since they reflect
  the same. Decide when building, and pin it with a test either way.
- **One "is this known metadata" check**, shared by the cache and the scriptc strip: run-types marker brands (the
  scanner's marker list), format sentinels, check sentinels, and `__rtMeta`. The strip removes known metadata from
  every arm. Anything else on a mixed union stays as written.
- **Type projections:** `StripRunTypeMeta` and `DataOnly` add `__rtMeta` to the sentinel set they remove or keep.
- **JSON schema extension:** the `tsMeta` keyword today wraps a base and a list of metadata objects for primitive
  bases. It accepts any base, so a schema round trip keeps `Meta<M>` on an object or array.
- **Unchanged:** `atomic & {obj}` keeps working, as the short form for primitive bases. Run-types marker brands keep
  their own scanner-recognised shape. Whether to move them onto `Meta` is out of scope.

Stages, each a working step:

1. Sentinel key, `Meta<M>` helper and resolver lift on every base kind and every union arm, with reflection tests.
2. The shared known-metadata check, used by the cache and the scriptc strip. The strip removes `Meta` from every
   arm.
3. Type projections and the JSON schema `tsMeta` extension on non-primitive bases.
4. Guide pages.

## Tests

- Go unit: `Meta<M>` on string, number, literal, object, array, `Set`, `Map`, `Date` and on both arms of
  `(string | Record<string, string>) & Meta<M>` reflects `typeMeta` = `M` and no extra property. Both marker shapes
  (`getRunTypeId` call shapes).
- Go unit: `number & Meta<M>` and `number & M` reflect the same `typeMeta`; the id rule chosen above is pinned.
- Go unit: an unmarked member on a mixed union keeps today's split (metadata on the primitive arm, property on the
  object arm).
- Strip: `Meta` is removed from every arm. An unmarked mixed union is left byte for byte as written.
- JS unit: reflection returns `typeMeta` for an object base; validation ignores it; `StripRunTypeMeta` and
  `DataOnly` handle it; the JSON schema round trip keeps it.
- scriptc suites: a value typed with `Meta` on a mixed union builds under `--target scriptc`.

## Fuzzing

Extend the type fuzz that already draws intersections: wrap a random drawn type in `& Meta<M>`. Oracle: the
reflected node equals the unwrapped type's node plus `typeMeta` = `M`, and the stripped source equals the
unwrapped source.

## Docs

- Reflection guide, existing section on reading metadata (or a new "Metadata" section if none): `Meta<M>` on any
  type, and `atomic & {obj}` as the primitive short form.
- scriptc guide, "Generated Typed Output": `Meta` is stripped on every arm; an unmarked mixed union is left as
  written.
- JSON schemas guide, "Branded and Metadata Types": `tsMeta` on non-primitive bases.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Moving run-types' own marker brands onto `Meta`: nobody yet. They work and the scanner matches them by brand.
- Any new compile error for unmarked mixed unions: dropped by the owner.

## Done when

- `Meta<M>` is exported, reflects on every base kind and union arm, and is stripped for scriptc on every arm.
- The tests above pass on Go, JS and the scriptc suites.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
