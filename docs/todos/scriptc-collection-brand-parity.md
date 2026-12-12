---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# One collection metadata encoding on every target

## Intent

Collection formats (`TF.FormattedArray`, `TF.FormattedSet`, `TF.FormattedMap`) must carry their metadata the same
way under `--target scriptc` as under Node and plain TypeScript. No scriptc-only type, no scriptc-only behaviour.

Owner's direction, in order:

1. Fix the support in scriptc itself, so a collection intersected with a brand compiles.
2. Then revisit how collection metadata is carried, so nothing in run-types special-cases scriptc.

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
- What differs: under scriptc `FormattedArray<number[], A>` and `FormattedArray<number[], B>` are the same type, and
  two files must stay in step. Only collections have this switch; `TypeFormat` brands on primitives use one encoding.

## Direction

### 1. Fix scriptc

- scriptc is the `mionkit/scriptc` fork of `vercel-labs/scriptc`. Fix SC2008/SC2009 for a collection intersected
  with an object of optional symbol-keyed members there: lower the intersection to the collection's own runtime
  shape. Members that never exist at run time add nothing to it.
- Tests in the fork, then an upstream pull request.
- Ask the owner how mion should consume the fixed scriptc (fork build or a scriptc release) before changing the
  scriptc version mion pins.

### 2. Remove the scriptc-only path

- Once mion builds with the fixed scriptc: delete `#collection-brand`, its two files and its `imports` entry; the
  collection formats use the brand directly, as before.
- Drop the scriptc limits this removes: the "Set or Map `uniqueItems` builds only with `target: 'scriptc'`" line and
  the no-compile pins it caused on the Node-target native lane (SC1090).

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

## Done when

- scriptc compiles a branded array, `Set` and `Map` (fork tests, upstream PR opened).
- `#collection-brand` is gone; collection formats are the same type on every target.
- The metadata options are written up with a recommendation and the owner's pick recorded; the pick is built, or
  filed as its own todo.
- The scriptc Compiler Limits section and the upstream bug list are updated.
- simplify-docs and simplify-comments passes, each its own commit.
