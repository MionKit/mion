---
type: fix
spec: guidelines
status: done
created: 2026-12-11
---

# scriptc: typed uniqueItems and canonical JSON helpers

## Intent

The `uniqueItems` checks (`_uniqueArrayItems`, `_uniqueSetMembers`, `_uniqueMapEntries`) and `_canonicalJson`
(`packages/run-types/src/runtypes/pure-fns-utils.ts`) take `unknown` and walk any value, so under
`mion compile --target scriptc` they run on scriptc's slower dynamic tier and carry a hand-written
`// scriptc-allow SC6107`. Typing them generically does not help: a pure function is always called through
`utl.getPureFn`, and scriptc compiles a generic helper reached that way on the dynamic tier. The generator knows
the item type at each call site, so a per-type typed check can run statically.

## Direction

- The call sites are `uniqueItemsCheck` (`ts-go-runtypes/pkg/cachegen/typefunctions/formats/structural/arrayformat.go:98`,
  `:118`) and the `uniquePureFn` rows of `collectionformat.go:38-40`.
- Under `target: 'scriptc'`, emit a typed per-type comparison instead of the shared helper: for atomic items a
  typed `Set`-based check, for object items a typed canonical key built from the item's declared fields
  (`T_<id>` holds declared keys only). Node output and pure-function ids stay unchanged, or the per-type form
  is the same JS on both targets; probe which keeps Node behavior identical, never a silent change.
- Today `TF.FormattedArray` does not compile at all under the strict build (SC2009 on a branded array member),
  so a strict test of `uniqueItems` needs that fixed or probed first; record what is found.
- The implementer plans the details; measure with `scriptc coverage --explain-dynamic` before and after.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop
`uniqueItems` and canonical JSON from the dynamic-by-design line once they are static.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `uniqueItems` on arrays, `Set` and `Map`, and canonical JSON, run statically under `target: 'scriptc'` with the
  same results as Node; their `// scriptc-allow` comments are gone.
- No strict pin rises; Go tests pass; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan (as built)

Probed with scriptc 0.5.1 (`--strict --tier static-only`):

- A branded array, `Set` or `Map` (`number[] & {readonly [sym]?: P}`) fails SC2008 / SC2009 in user code too, and
  `// scriptc-allow SC2009` does not help, so `uniqueItems` never built under scriptc.
- canonicalJson keyed every `Date`, `Map` and `Set` as `{}`, so `[new Date(1), new Date(2)]` failed `uniqueItems`.
- A per-type key on Node would ignore undeclared keys the Node validator accepts, so it is scriptc only.

Built:

1. `#collection-brand` (`packages/run-types/package.json` `imports`, `src/formats/collectionBrand*.ts`): its
   `scriptc` condition, under `types` too (scriptc resolves through `types`), gives `TF.FormattedArray`,
   `TF.FormattedSet` and `TF.FormattedMap` no brand. TypeScript and the Go resolver keep it.
2. Under `target: 'scriptc'` with `{typedInput: true}`, `uniqueItems` emits a typed check from the item type
   (`ts-go-runtypes/pkg/cachegen/typefunctions/unique_key.go`): a `Set` of primitives directly, else a typed key per
   item (strings, numbers, literals, unions of atoms, arrays, fixed tuples, objects by declared properties, `Date`,
   `Set`, `Map`). An item it cannot key (`unknown`, `any`, index signature, optional or rest tuple, other class)
   keeps the shared pure function; a `Set` or `Map` reaches it as an `unknown` copy (scriptc 0.5.1 refuses the typed
   one, SC1090). An untyped input keeps the pure function too: it can hold invalid items or undeclared keys, which a
   typed key would throw on or ignore.
3. canonicalJson keys a `Date` by its JSON string and a `Map` / `Set` by its entries, in the mock twin
   (`src/mocking/structuralFormat.ts`) and the Go IIFE too.

### Node behaviour change

`uniqueItems` now compares a `Date`, `Map` or `Set` inside an item by its JSON value:

```ts
const isUnique = createValidateFn<TF.FormattedArray<Date[], {uniqueItems: true}>>();
isUnique([new Date(1), new Date(2)]); // before: false (every Date keyed as {}), now: true
```

The pure function ids change with the canonicalJson body: `canonicalJson`, `uniqueArrayItems`, `uniqueSetMembers`
and `uniqueMapEntries`.

### Deviation: the shared helpers stay `unknown` with their `scriptc-allow`

A pure function is always called from untyped code, and scriptc 0.5.1 throws at that boundary on a typed `Set` of a
recursive union (`expected set<union> at $[0], got Set`, filed in the scriptc upstream bug list). Typed
helpers crashed the native suites, so they stay the dynamic fallback, reached only for items step 2 cannot key.

### Deviation: a `Set` or `Map` uniqueItems builds only with `target: 'scriptc'`

`emitMode: 'ts'` output for another target passes a typed `Set` / `Map` to the shared helper, which scriptc 0.5.1
refuses (SC1090). `features/uniqueItemsDeepCollections` pins it in the native lane.

### Deviation: an optional property set to `undefined` counts as missing under scriptc

The typed key follows JSON: `{note: undefined}` and `{}` are equal. Node's canonicalJson counts them as different.
Documented in Compiler Limits.

### Found and fixed on the way

- scriptc 0.5.1 cannot lower `v[i].getTime()` on a `Date[]` element (SC2020); typed validators now write
  `v[i]!.getTime()` (`depValExpr`).
- `ts-go-runtypes/pkg/scriptcbuild` tests never registered the format emitters, so every format was dropped there.
- The mock's `uniqueItems` copied a `Set` or `Map` into an array, so the native binary refused to adopt the members into
  a typed `Set` at run time. It now walks the collection in place (`setHasDuplicates`, `mapHasDuplicates`), keyed
  without array literals so the strict `inlineFactoryCalls` pin does not rise.
- With the brand gone, `format-validation/StructuralFormat` builds all its `Set` / `Map` cases (pin 84 no-compile
  to 0) once their samples are typed (`new Set<unknown>(...)`), and the `parse/Iterables` no-run case runs.

### Fixed after review

- The typed check first ran for untyped input too: `getValidationErrors` threw on an invalid item, and undeclared keys
  were ignored. It now needs `{typedInput: true}`.
- A `Set` or `Map` whose members have no typed key failed to build under `target: 'scriptc'` (SC1090); it now hands
  the shared helper a copy (`features/uniqueItemsFallback`, run natively under `--target scriptc`: 3/3 pass).
- The website playground, `tools/drizzle-type-cost` and the scriptc bench staged the package without its `imports`,
  so `#collection-brand` did not resolve and every collection format became `any` there.
- The key walk had a second kind switch for "every value is a primitive"; it is now one more output of the same walk.
- `features/typedInput` called its typed validators with wrong values under `@ts-expect-error`; scriptc rejects those
  calls (SC2002), so the file checks the rejected types at the type level instead.
- `id-integrity/dataonly` and `id-integrity/validators` build the StructuralFormat Set / Map samples now: no-compile
  pins 41 to 34.

### Measured

`scriptc coverage --explain-dynamic` on the strict `features/uniqueItemsDeepValues` build: no validator is left on
the dynamic tier; its 5 SC6107 are the native runner and the shared runtime's error class.

## Tests

- Go: `unique_key_test.go` (scriptc output per collection, Node output unchanged, untyped input keeps the pure fn,
  fallback and its Set / Map copy, key and atomic coverage over every kind, Set / Map keys, the `Date[]` `!`); `scriptcbuild` real strict build + run of array / `Set` / `Map`
  `uniqueItems` in both marker shapes.
- JS: `features/uniqueItemsDeepValues` and `features/uniqueItemsDeepCollections` (Node, both native lanes, strict
  pins), mock agreement in `mocking/respectCollectionKeywords`, brand kept for plain TypeScript in
  `test/types/structural.test.ts`, `features/uniqueItemsFallback` (index signature items), the playground overlay
  and a playground `TF.FormattedArray` case.
