---
type: chore
spec: full-plan
status: ready
created: 2026-12-12
---

# RunTypes modules in the compiler: `rtmodules` package, one entry layout, one lookup name

## Verdict from the investigation

Three parts, each its own PR, in this order. They get more costly and less useful as they go.

| Part | What | Cost | Changes output? |
| --- | --- | --- | --- |
| A | Go package `entrymodules` becomes `rtmodules` | small, mechanical | no |
| B | generated functions and pure functions share one entry layout | medium | file layout only, no body text, no id |
| C | generated code uses one lookup name | large | every body text, some pure function ids, saved browser caches |

Part C is a rename with no new ability. Do it only together with a change that already rewrites every
generated body. If no such change is planned, do A and B and close this todo with C dropped.

## Problem

The compiler writes one small module per generated function and per pure function. The Go package that
knows what such a module is, is called `entrymodules` (`ts-go-runtypes/pkg/compiler/entrymodules`). The
feature is called RunTypes modules, so the package name does not say what it is.

The two kinds of function entry have two layouts for the same facts
(`entrymodules.go:762-763`, mirrored in `packages/run-types/src/runtypes/entryTuple.ts:202-216`):

```
type fn : [familyTag, deps, ini, rtFnHash, typeName,   code, isNoop, rtDependencies, pureFnDependencies, createRTFn, alwaysThrowMessage]
pure fn : [2,         deps, ini, key,      paramNames, code, pureFnDependencies, createPureFn]
```

Same id, same body text, same dependency ids, same live factory, but four different names and different
positions. Every reader carries both: two key lists in Go and in TypeScript, two register functions
(`entryTuple.ts:740-783`), a slot reader in the package artifact (`purefnindex/artifact.go:131-223`), a
slot reader in the fuzz runner (`packages/run-types/test/fuzz/security/generatedCodeRunner.ts:68-70`).

Generated bodies also reach a dependency through three names with two return shapes:

```js
const X = utl.getRT('<key>')        // a record, called as X.fn(v)      emitter.go:264, json_composite.go:278
const a = utl.getPureFn('<id>')     // the function itself              emitter.go:355, json_composite.go:326
const f = utl.usePureFn('<key>')    // the function, throws if missing  override.go:79
```

## Plan

Go paths are under `ts-go-runtypes/`.

### Part A. Package rename (no output change)

1. Move `pkg/compiler/entrymodules` to `pkg/compiler/rtmodules` and rename the package. 189 references in
   35 files across 8 packages use the `entrymodules.` qualifier: `pkg/cachegen/purefnindex` (3 files),
   `purefunctions` (5), `runtype` (2), `typefunctions` (10), `pkg/compiler/apimeta` (1), `apitypes` (1),
   `resolver` (12), `pkg/scriptcbuild` (1).
2. Error text prefix `entrymod:` (6 sites, for example `entrymodules.go:673,679,782`) becomes
   `rtmodules:`. Fix any test that matches the old prefix.
3. Comments and docs that name the package: `pkg/cachegen/purefnindex/artifact.go:131`,
   `ts-go-runtypes/AGENTS.md:52`, and the Go source comment that is copied into
   `packages/devtools/src/core/go-generated/runtypes-constants.generated.ts:128`. Regenerate that file
   with `pnpm miondevx core codegen all`, never by hand.
4. Delete the unused constants `TupleKindRunType`, `TupleKindPureFn`, `TupleKindMissing`,
   `TupleKindRunTypeBundle`, `TupleKindRunTypeFacade` (`pkg/constants/constants.go:605-611`). Nothing in
   Go reads them and they are not exported to TypeScript; `rtmodules.Kind` is the real list. Confirm with
   a search first.
5. The three generators (`typefunctions`, `runtype`, `purefunctions`) and `purefnindex` stay separate
   packages. `rtmodules` stays the one place that knows the module layout.

### Part B. One entry layout

6. New shared member order from slot 3 on, for both kinds:

   ```
   slot : 3    4     5       6        7           8       9
   type : id,  code, depIds, factory, typeName,   isNoop, alwaysThrowMessage
   pure : id,  code, depIds, factory, paramNames
   ```

   Slot 0 stays as today (family tag text for a generated function, `2` for a pure function). Slots 1 and
   2 (`deps` thunk, `ini`) stay. The id list is called `depIds` because the object form already has a
   `deps` member (the thunk, `entryTuple.ts:187`).

7. `pkg/compiler/rtmodules` (today `entrymodules.go:753-768`): replace `FnTypeKeys` and `PureFnKeys` with

   ```go
   ModuleKeys      = []string{"id", "code", "depIds", "factory"}
   TypeFnExtraKeys = []string{"typeName", "isNoop", "alwaysThrowMessage"}
   PureFnExtraKeys = []string{"paramNames"}
   ```

   and build `objectKeys[KindTypeFn]` and `objectKeys[KindPureFn]` from them. `entryObject` (`:771-801`)
   and `entryExport` (`:691-711`) need no other change.

8. `pkg/cachegen/typefunctions/module.go`: reorder the args at `:677-685` and the noop short form at
   `:658-663`. One id list: `depIds` is what `rtDependenciesSlot` (`:1055-1063`) returns today plus the
   pure function ids (`pureFnDepsJS`). `DropUnrenderedLookups` (`:1068`) must still find its targets in
   the merged list.

   ```
   before: [tag,deps,ini,'Eq2V_a','A','<code>',,['Eq2V_b'],['_rt:VJiknJ2exR']]
   after : [tag,deps,ini,'Eq2V_a','<code>',['Eq2V_b','_rt:VJiknJ2exR'],,'A']
   ```

9. `pkg/cachegen/purefunctions/module.go:43-49`: reorder the args to `id, code, depIds, factory,
   paramNames`. `trimTrailingHoles` keeps working; `paramNames` is now last, so a pure function with no
   parameters trims one more slot.

10. `packages/run-types/src/runtypes/entryTuple.ts`: one shared key list plus the two extras lists in
    place of the arrays at `:202-216`; update the required/trimmed split comment (`:191-195`), the head
    pins (`:307-349`), `FnTypeRecord` / `PureFnRecord` (`:152-168`) and the typed entry types
    `FnTypeEntry` / `PureFnEntry` (`:283-295`). `CREATE_RT_FN_SLOT` and `CREATE_PURE_FN_SLOT` (`:632-633`)
    become one `FACTORY_SLOT`. `registerTypeFnTuple` and `registerPureFnTuple` (`:740-783`) read the new
    names. If the runtime record still keeps two id lists at that point, split `depIds` there: a pure
    function id always has a colon (`pkg/cachegen/purefunctions/id.go:26-30`), a generated function key
    never has one (`pkg/cachegen/hashid/hashid.go:18-19`).

11. Slot readers:
    - `pkg/cachegen/purefnindex/artifact.go:131-223`: key 3, code 4, ids 5, factory 6, params 7 (today
      3, 5, 6, 7, 4). Bump `ArtifactFormat` to 2 (`:21`). An index with format 1 is reported as an
      `ArtifactProblem` that says to rebuild the package, in the style of the message at
      `purefnindex.go:272-276`. No second reader for the old layout.
    - `packages/run-types/test/fuzz/security/generatedCodeRunner.ts:70`: `slots[5]` becomes `slots[4]`.
    - `pkg/cachegen/diskcache/format.go:101`: `RTEntry.Args` stores the tail of the layout. Bump
      `FormatVersion` (`:47`) by one with a history line.

12. Body text, ids and the network format do not change in Part B. Pin that: the `code` string of every
    entry in the Go golden tests is byte-identical before and after.

### Part C. One lookup name (only under the condition in the verdict)

13. Runtime, `packages/run-types/src/runtypes/rtUtils.ts`: add one member that answers for both kinds and
    returns the record, built, or `undefined` when the id is not registered.

    ```ts
    getModule<Fn extends AnyFn = AnyFn>(id: string): {fn: Fn} | undefined
    ```

    It does what `getRT` (`:77-81`) and `getPureFn` (`:131-136`) do today for their own kind. Remove
    `getRT`. Host callers move to it: `packages/core/src/routerUtils.ts:134-165`,
    `packages/core/src/runtypes/mionAdapter.ts:193,247`,
    `packages/rpc-router/src/lib/remoteMethods.ts:142,162-184`,
    `packages/run-types/src/runtypes/entryTuple.ts:820`.

14. Pure function lookups. Precondition: authors no longer write `utl.getPureFn(id)` by hand, the build
    writes every lookup line in a stored body. Then `getPureFn` and `usePureFn` are removed too. If
    authors still write lookups when this is picked up, keep `getPureFn` as the author name, rename only
    the sites the compiler writes for generated functions, and no pure function id moves.

15. Emit sites, `pkg/cachegen/typefunctions`:

    | Site | Today | After |
    | --- | --- | --- |
    | `emitter.go:264` | `const X = utl.getRT<T>('k')!` | `const X = utl.getModule<T>('k')!` |
    | `emitter.go:294` | `X.fn(v)` | same |
    | `json_composite.go:278` | `utl.getRT<T>('k')!.fn` | `utl.getModule<T>('k')!.fn` |
    | `emitter.go:355` | `const a = utl.getPureFn('id' as PureFnId)!` | `const a = utl.getModule('id')!.fn` |
    | `json_composite.go:326` | same shape | same shape |
    | `override.go:79` | `const f = utl.usePureFn('k' as PureFnId)` | `const f = utl.getModule('k')!.fn` |

    Reading `.fn` when the factory runs is safe for a pure function (a cycle of pure functions is a build
    error, `pkg/cachegen/purefunctions/deps.go:100-112`). A generated function keeps reading `.fn` at call
    time, because generated functions may form a cycle. The guarded sites (`json_prepare.go:473`,
    `parse.go:166-168,380-382`, `parse_union.go:353-361`) keep `X?.fn(v) ?? true`.
    `lookupSignature` (`typefunctions/tssignature.go`) is unchanged. Update the comments at `emitter.go:260,345-350`.

16. What moves because the body text moves:
    - `pkg/cachegen/diskcache/format.go:47`: bump `FormatVersion`. Keys do not move: a key is
      `<fnHash>_<typeId>` and neither half hashes the body (`pkg/cachegen/operations/fnhash.go:14-24`).
    - Pure function ids hash the stored body (`pkg/cachegen/purefunctions/walker.go:493`). Every pure
      function whose body holds a lookup line gets a new id. Regenerate the built-in ids with
      `pnpm miondevx core codegen builtinpurefns`. Published packages must rebuild their artifact.
    - Saved browser caches hold old body text. Bump `DB_VERSION` in
      `packages/rpc-client/src/lib/metadataStore.ts:16`; its upgrade handler drops the store.
    - Tests that pin lookup text, Go (lines per file): `typefunctions/json_composite_test.go` 11,
      `union_inline_leaf_test.go` 9, `module_test.go` 6, `walker_test.go` 3, `union_keys_test.go` 3,
      `cross_family_deps_test.go` 3, `parse_recursive_test.go` 2, one each in
      `callable_interface_dataonly_test.go`, `json_schema_doc_test.go`, `module_typed_lookups_test.go`;
      `resolver/inlinemode_test.go` 5, one each in `scriptc_mode_test.go`, `typed_input_test.go`,
      `typed_emit_test.go`; `purefunctions/deps_test.go` 28, `typedtext_test.go` 4, `module_test.go` 4;
      `resolver/purefn_recording_tripwire_test.go` 13, `package_purefns_test.go` 5, `overrides_test.go` 5;
      `purefnindex_test.go` 5; `apitypes/pkg_test.go` 3.
    - Tests that pin lookup text, JS: `packages/core/test/runtypes/mionAdapter.spec.ts`,
      `packages/rpc-router/test/lib/remoteMethods.spec.ts`,
      `packages/rpc-router/test/middlewares/fetchMetadata.spec.ts:402` (a pattern over `utl.getRT('…')`),
      `packages/devtools/test/pure-fns-cache.test.ts`, `pure-fn-artifact.test.ts`,
      `compile-cli-mion.test.ts`, `packages/run-types/test/features/pureFn.test.ts`,
      `entryTuplePureFn.test.ts`, `pureFnHelpers.ts`, `test/third_party/package-pure-fns-e2e.test.ts`,
      and the description text in `test/fuzz/security/generatedCodeOracle.ts:199-202`.

## Tests

- Part A: the whole Go suite passes with no golden file changed. That is the proof nothing in the output
  moved.
- Part B, Go: `objectkeys_test.go:51` (`TestObjectKeys_MatchEntryTuple`) and `:85`
  (`TestEntryExport_ObjectPerKind`) pin the new lists against `entryTuple.ts`; `entrymodules_test.go` and
  `typed_test.go` for both forms; a test that a format 1 artifact index is reported and not read; a warm
  disk-cache build equals a cold one.
- Part B, JS: `packages/run-types/test/features/entryTuple*.test.ts`,
  `test/types/markerSlotTypes.test.ts`, `packages/devtools/test/pure-fns-cache.test.ts:55`,
  `test/helpers/entryModules.ts:75`, `packages/devtools/test/helpers/typedEmit.ts` (`entryValues`
  compares by slot order, so both sides of its comparison move together).
- Part B, both: the byte-identical `code` pin from step 12.
- Part C: the files in step 16, plus one new runtime test: `getModule` answers both kinds, returns
  `undefined` for an unknown id, and a cycle of two generated functions still resolves.
- The `typedemit` fuzz lane and the generated-code checks stay green after each part.

## Docs

- `ts-go-runtypes/AGENTS.md:52`: the package name in the directory layout (Part A).
- `ts-go-runtypes/pkg/cachegen/purefunctions/AGENTS.md`: member and lookup names (Parts B and C).
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, section on typed output:
  the example entry shows the member names (Part B) and a lookup line (Part C).
- `container/website/content/02.runtypes/02.guide/09.pure-functions.md` and
  `packages/private-examples/src/guide/pure-fn-compose.ts`: lookup name, only if step 14's precondition
  does not hold and authors still write lookups (then nothing changes here).
- `.agents/docs/architecture.md`: add one line naming `rtmodules` as the owner of the module layout, if
  the page describes generated entries.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- The runtime caches and the network format.
- The folder layout under the generated folder (`rt/`, `pf/`, `t/`, `w/`, `rpc/`, `api/`).
- Run type description entries (kinds 0, 4, 5) and their `rtu.useRunType` lookup
  (`entrymodules.go:682-688`). They are data, not functions.
- The missing-entry stub (kind 3) and the type-only module (kind 6).
- Merging the generator packages into `rtmodules`.

## Done when

- No Go file, comment, error text or doc names `entrymodules`.
- One shared key list describes both function kinds, in Go and in `entryTuple.ts`, and one Go test pins
  the two against each other.
- A package artifact in the old format is reported with a rebuild message.
- Part C is either done as in steps 13-16, or dropped with the reason written in the PR that closes this
  todo.
- Go tests, `pnpm test`, `pnpm run lint`, `pnpm miondevx core codegen all --check` and the scriptc lane
  pass.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Does Part B move any id or body?** No. A pure function id hashes only the body
  (`purefunctions/walker.go:493`, `hash.go:17-21`). A generated function key is `<fnHash>_<typeId>`
  (`operations/fnhash.go:14-24`). The layout is not an input to either.
- **Can one id list hold both kinds?** Yes for ids the build makes: a pure function id always has a
  colon, a generated function key never has one (`purefunctions/id.go:26-30`, `hashid/hashid.go:18-19`).
- **Who reads entries by slot number?** Only `purefnindex/artifact.go:131-223`,
  `generatedCodeRunner.ts:68-70`, two devtools tests that read slot 0, and the disk cache tail
  (`diskcache/format.go:101`). Everything else goes through the key lists.
- **Are old package artifacts a compatibility promise?** Override rows already need the exact compiler
  version and tell the user to rebuild (`purefnindex.go:272-276`). A format bump follows the same rule.
- **Does the typed output keep its type names?** Yes. `FnTypeEntry` and `PureFnEntry` stay
  (`entrymodules.go:742-749,860-871`); only their members change.
- **Does one lookup break cycles?** No, as long as generated functions keep reading `.fn` at call time
  (step 15).
- **Does the object form clash?** It would with `deps`, so the id list is `depIds`.

## Not settled here

The planning host had no built compiler, so nothing could be run.

- The lookup name. `getModule` is the pick here. It is 4 characters longer than `getRT` on every lookup
  line sent to browsers; the size change was not measured.
- A browser tab opened before the deploy gets new body text that calls a member its old runtime does not
  have, and fails at first use. This is the same for any change that adds a runtime member. What the
  build-version check does in that case was not traced.
- Apps that supply their own store have no version to bump. After Part C their saved body text calls a
  removed member. Needs a decision: a format stamp on saved records, or a documented "clear the store".
- Whether `DropUnrenderedLookups` relies on the generated function ids being in their own list.
- Whether a Go or JS test builds an entry by hand in the old slot order outside the files listed.
- Whether the benches or private apps read entry members by name.
- Whether merging the two id lists changes what the router sends, if the runtime record still keeps two
  lists (step 10 splits them back, so it should not).
