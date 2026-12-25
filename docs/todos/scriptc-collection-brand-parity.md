---
type: fix
spec: guidelines
size: small
status: blocked
created: 2026-12-12
---

# One collection metadata encoding on every target

## Size

small: once the scriptc release lands: bump the pin, delete the scriptc-only brand files, one guide row.

## Intent

Collection formats (`TF.FormattedArray`, `TF.FormattedSet`, `TF.FormattedMap`) must carry their metadata the same
way under `--target scriptc` as under Node and plain TypeScript. No scriptc-only type, no scriptc-only behaviour.

Owner's direction, in order:

1. Fix the support in scriptc itself, so a collection intersected with a brand compiles.
2. Then revisit how collection metadata is carried, so nothing in run-types special-cases scriptc.

## Status

Blocked on an upstream scriptc release that compiles branded collections. Owner's decisions (2026-12-12):

1. mion waits for an upstream scriptc release. No fork build, no own npm publish, no CI build of the fork.
2. The fork stays as is: main not synced, Actions not enabled. Draft MionKit/scriptc#1 keeps the fix for later.
   The owner opens the upstream pull request, with the text prepared in entry 6 of the upstream bug list.
3. The phantom brand stays (option C below).
4. The typed `Set` / `Map` widening limit is not part of this todo: entry 14 of the upstream bug list.

Next session, once a scriptc release fixes upstream bug list entry 6: bump the `scriptc` pin, delete
`#collection-brand` (its two files and its `imports` entry), use the brand directly in `structural.ts`, drop the
`TF.Formatted*` row of the scriptc guide's "Waiting on scriptc Fixes" table, then move this spec to `docs/done/`.

## Where things stand

- A collection format is the base type intersected with a phantom brand: optional members keyed by `declare`d unique
  symbols (`__rtFormatName`, `__rtFormatParams`, `__rtContains`), never set at run time. The Go resolver reads them
  at `mion compile` time and emits the `minItems` / `maxItems` / `uniqueItems` / `contains` checks.
- scriptc 0.5.1 refuses that intersection on an array, `Set` or `Map` (SC2008 on the type, SC2009 on every function
  taking it; `scriptc-allow` does not help). A branded `string` compiles, and so does a brand on the element.
  Repro: the "array, `Set` or `Map` intersected with a brand" entry in the scriptc upstream bug list.
- Workaround today: the `#collection-brand` package import (`packages/run-types/package.json` `imports`,
  `src/formats/collectionBrand.ts` and `collectionBrand.scriptc.ts`). Its `scriptc` condition resolves the brand to
  `unknown`, so scriptc's checker sees a bare collection. The Go resolver does not use that condition, so the
  generated checks are the same on every target. Run time and wire are the same too.
- What `#collection-brand` still covers: only types inferred from the package, such as a value-first builder
  (`RT.array(TF.number(), {uniqueItems: true})` is `RunType<FormattedArrayFrom<...>>`). `mion compile` strips
  collection formats written in user code before scriptc reads them.
- What differs: under scriptc `FormattedArray<number[], A>` and `FormattedArray<number[], B>` are the same type, and
  two files must stay in step. Only collections have this switch; `TypeFormat` brands on primitives use one encoding.

## Direction

### 1. Fix scriptc

- scriptc is the `mionkit/scriptc` fork of `vercel-labs/scriptc`. Fix SC2008/SC2009 for a collection intersected
  with an object of optional symbol-keyed members there: lower the intersection to the collection's own runtime
  shape. Members that never exist at run time add nothing to it.
- Tests in the fork, then an upstream pull request. mion takes the fix through a scriptc release (Status).

### 2. Remove the scriptc-only path

- Once mion builds with the fixed scriptc: delete `#collection-brand`, its two files and its `imports` entry; the
  collection formats use the brand directly, as before.
- The `Set` / `Map` `uniqueItems` row of the guide's "Waiting on scriptc Fixes" table and its no-compile pins
  (`uniqueItemsDeepCollections`, `uniqueItemsFallback`, SC1090) stay: that limit is unrelated to the brand. It is a
  typed `Set` / `Map` passed where `ReadonlySet<unknown>` is expected, entry 14 of the upstream bug list.

### 3. Revisit how metadata is carried

The owner dislikes metadata as an extra (phantom) property: it forces `StripRunTypeMeta` / `DataOnly` to remove it
later to get the original collection back. Look for a clean way to attach metadata to a type without extending it.
Investigate and bring options to the owner before building any:

- A named wrapper type the resolver matches by name, with no extra member (works for arrays; check `Set`, `Map`,
  tuples, and survival through `Pick` / `Partial` / inferred types).
- Metadata outside the type: a JSDoc tag on the declaration, or value-first builders keeping params at run time only.
  Check positions with no declaration (tuple item, generic argument).
- Keep the phantom brand (if nothing cleaner holds up), with one encoding on every target.
- Note: a generic alias like `type F<B, P> = B` returns the same type as `B`, so its params are gone before the
  resolver sees them.

For each option: what the resolver must change, what happens to format ids, `DataOnly` / `StripRunTypeMeta`, user
code, `.d.ts` output, and scriptc.

## Metadata options (owner picked C)

Probes: tsc 6.0.3 declaration emit, and the fork's compiler with the brand fix.

| Option | Resolver change | Format ids | `DataOnly` / `StripRunTypeMeta` | User code / `.d.ts` | scriptc |
| --- | --- | --- | --- | --- | --- |
| A. Named wrapper (`interface FormattedSet<T, P> extends Set<T> {}`) | Match the interface by name, read `P` from the type arguments | Same inputs, from type args instead of members | Wrapper is structurally the base: no stripping needed | Same spelling; `.d.ts` keeps `FormattedSet<string, P>` | `Set` / `Map` wrappers compile; an `Array` wrapper is a dynamic slot (SC6104), so needs another fork fix |
| B. JSDoc tag or value-first only | New reader for tags, or params kept at run time | Tag text or run-time value | Nothing to strip | Breaks type-first use; no tag spot on a tuple item or generic argument | No effect |
| C. Keep the phantom brand, one encoding | None | Unchanged | Unchanged (still strips) | Unchanged | Compiles once the fork fix ships |

Findings that rule things in or out:

- A: TypeScript ignores an unused type parameter, so `FormattedSet<string, {minItems: 1}>` and
  `FormattedSet<string, {maxItems: 2}>` assign to each other. Today's brand tells them apart.
- A: a tuple can only be wrapped as `interface X extends [number, string] {}`. It keeps `length: 2` but is no longer a
  tuple type for the checker, so the resolver and scriptc treat it as a plain object.
- A: the wrapper survives `Pick`, `Partial` and inferred object types (`.d.ts` keeps the name). It is lost through
  array methods (`filter` returns `number[]`), the same as the brand.
- B: a type with no declaration (tuple item, generic argument, inferred type) has nowhere to put a tag.
- `type F<B, P> = B` returns `B` itself: `P` is gone before the resolver sees it (confirmed).

Recommendation and owner's pick: C (zero work after the scriptc fix, keeps params distinct, keeps tuples).

## Done when

- scriptc compiles a branded array, `Set` and `Map`: done in the fork (draft MionKit/scriptc#1); upstream pull
  request opened by the owner, then a release.
- `#collection-brand` is gone; collection formats are the same type on every target (after the upstream release).
- The metadata options are written up and the owner's pick recorded (done: C).
- The scriptc guide's waiting list and the upstream bug list are updated.
- simplify-docs and simplify-comments passes, each its own commit.
