---
type: feature
spec: full-plan
status: ready
created: 2026-12-12
---

# RunTypes modules: one registry and one wire format

## Problem

run-types keeps compiled functions in two caches with two record types: `rtFnsCache` (`CompiledTypeFn`)
and `pureFnsCache` (`CompiledPureFunction`) in `packages/run-types/src/runtypes/rtUtils.ts:56-57`. Every
host repeats the split:

- The router walks both by hand (`packages/rpc-router/src/lib/remoteMethods.ts:113-149,189-207`).
- The wire has two maps, `deps` and `purFnDeps` (`packages/core/src/types/method.types.ts:90-96`).
- Core restores both by hand (`packages/core/src/runtypes/mionAdapter.ts:132-162`).
- The client stores two record kinds and branches on them four times
  (`packages/rpc-client/src/lib/clientMethodsMetadata.ts:142-188,227-252,293-349,409-422`).

The wire also carries `fnID`, `args` and `defaultParamValues`. No production code reads them. Hydration
treats a record of an unknown kind as a method row (`clientMethodsMetadata.ts:326-329`).

This is TypeScript only. Entry layouts, the names generated code calls, and the compiler stay as they are.

## Plan

### A. Record type (run-types)

1. `packages/run-types/src/runtypes/types.ts`: replace `PureFunctionData` (L29-38), `CompiledPureFunction`
   (L40-46), `CompiledFnArgs` (L149), `CompiledFnData` (L156-184), `CompiledTypeFn` (L186-195),
   `InitializedTypeFn` (L198), `TypesFunctionsCache` (L213) and `PureFunctionsCache` (L215) with:

   ```ts
   export type RunTypesModuleKind = 'typeFn' | 'pureFn';

   /** A compiled function as plain data: what crosses a wire or sits in a store. */
   export interface RunTypesModuleData {
     kind: RunTypesModuleKind;
     id: string;
     code?: string;
     /** ids of the modules this one looks up, of either kind */
     deps?: string[];
     /** pure functions only: the factory's own parameter names */
     paramNames?: string[];
     familyTag?: string;
     typeName?: string;
     isNoop?: boolean;
     alwaysThrowMessage?: string;
   }

   export interface RunTypesModule<Fn extends AnyFn = AnyFn> extends RunTypesModuleData {
     factory?: (utl: RTUtils) => Fn;
     fn?: Fn;
   }

   export type InitializedRunTypesModule<Fn extends AnyFn = AnyFn> = RunTypesModule<Fn> & {fn: Fn};
   ```

   `fn`, `isNoop`, `typeName`, `familyTag` and `code` keep their names: generated code reads `.fn`, and
   the router and client read `isNoop`. `fnID`, `args` and `defaultParamValues` are dropped. Delete the
   unused aliases at L206-211.

2. `packages/run-types/src/runtypes/entryTuple.ts`: `FnTypeRecord` (L152-160) and `PureFnRecord`
   (L163-168) are `Pick<>`s of the old types. Make them standalone interfaces with the same member names.
   Entry layouts and the key arrays (L40, L78, L187, L202-215) do not change.

### B. One cache (run-types)

3. New `packages/run-types/src/modules/registry.ts`: the one map
   `Record<string, RunTypesModule | undefined>`, plus add (first wins), remove (leaves an `undefined`
   slot), raw get, and the type-lookup memo, cleared on every add and remove. It must not import
   `rtUtils.ts`. Do not add the folder to `sideEffects` in `packages/run-types/package.json`.

4. `packages/run-types/src/runtypes/rtUtils.ts`: delete the two caches (L56-57) and the memo (L63).
   Members:

   | Today | After |
   | --- | --- |
   | `addToRTCache` (L67), `addPureFn` (L113-122) | `addModule(module)`, first wins |
   | `removeFromRTCache` (L71) | `removeModule(id)` |
   | `hasRTFn` (L110) | `hasModule(id)` |
   | `getRTFn` (L105) | removed |
   | `findRTForType` (L86-104) | `findModuleForType`, same memo |
   | `getRT` (L77) | same name, returns only `kind === 'typeFn'` |
   | `usePureFn`, `getPureFn`, `getCompiledPureFn`, `hasPureFn`, `getPureFnByKey`, `hasPureFnByKey`, `getCompiledPureFnByKey` (L124-163) | same names, return only `kind === 'pureFn'` |
   | `knowsType` (L189-196) | same name, the key scan skips pure functions |
   | `getRTFnCaches` (L238-243) | `getModules()`, one read-only map |
   | `entryCode` (L303-315) | `moduleCode`, type functions only derive from the factory |
   | `buildFactoryFromCode(code)` (L293) | `buildFactoryFromCode(code, paramNames = ['utl'])` |
   | `buildPureFnFactoryFromCode` (L270) | removed |
   | `initPureFunction` (L248), `materializeRTFn` (L319-343) | one `materialize(module)` |

   `materialize` keeps what each kind does today: a type function with no factory and no code is returned
   as is, the cycle placeholder stays, and the `EvalError` label from `buildOrNameEntry` (L278) stays.
   Members generated code calls keep their names: `getRT`, `getPureFn`, `usePureFn`, `hasPureFn`,
   `getCompiledPureFn`, `useRunType`, `invalid`, `isInvalid`, `circularError`, `csEpoch`,
   `getClassSerializer`, `deserializeClass`.

5. `packages/run-types/src/runtypes/entryTuple.ts`:
   - `registerTypeFnTuple` (L740-766) builds a `RunTypesModule`:

   ```ts
   // before
   rtFnHash: record.rtFnHash, fnID: meta.fnID, args: meta.args(), defaultParamValues: meta.defaultParamValues(),
   rtDependencies: record.rtDependencies, pureFnDependencies: record.pureFnDependencies, createRTFn: ...
   // after
   kind: 'typeFn', id: record.rtFnHash,
   deps: [...(record.rtDependencies ?? []), ...(record.pureFnDependencies ?? [])], factory: ...
   ```

   The noop `fn` from `familyMeta` and the `alwaysThrowFactory` factory stay.
   - `registerPureFnTuple` (L768-783): `kind: 'pureFn'`, `id: record.key`,
     `deps: record.pureFnDependencies`, `factory: record.createPureFn`.
   - `fillLiveFactory` (L637-652): read the one map, fill `factory`.
   - `isStillRegistered` (L657-668): `hasRTFn` becomes `hasModule`.
   - `FamilyMeta` (L477-482) keeps only `noop`. Drop `fnID`, `args`, `defaultParamValues` and the helper
     arguments that fed them (L495-497).
   - The comment at L563 names a removed member. Reword it.

6. Other run-types readers: `runtypes/classSerializerRegistry.ts:120` (raw read of `typeName`, must not
   materialize), `mocking/mockType.ts:52` (`findModuleForType`), `runtypes/pureFn.ts:37-82`
   (`addModule`, `factory`).

### C. One wire pair (run-types)

7. New `packages/run-types/src/modules/wire.ts`, exported from `packages/run-types/src/runtime/index.ts`:

   ```ts
   export function packModules(rootIds: string[], into: Record<string, RunTypesModuleData> = {}): Record<string, RunTypesModuleData>
   export function unpackModules(modules: Record<string, RunTypesModuleData>): void
   ```

   `packModules`: walks `deps` with a work list, `into` is the visited set. Skips ids that start with
   `RUN_TYPES_PURE_FN_ID_PREFIX`. Throws when an id is not registered. Throws when a module has no body
   text (`moduleCode` empty) unless it is a noop or has `alwaysThrowMessage`. Copies data fields only,
   never `factory` or `fn`.

   `unpackModules`: the map key is the id, never `data.id`. Skips an id already registered. Skips a record
   whose `kind` it does not know. A pure function gets `factory: buildFactoryFromCode(code, paramNames)`.
   A type function with `alwaysThrowMessage` gets `alwaysThrowFactory(message)`. A noop gets `fn` from
   `familyMeta[familyTag].noop`.

8. `packages/run-types/src/runtime/index.ts` L5-6 and `packages/run-types/src/index.ts` L23-34: export the
   new names and types, drop the old ones, rewrite the comment at L23-25.

### D. Core, router, client

9. Core (`packages/core`):
   - `src/types/general.types.ts`: L113-124 (comment, re-exports, `MionTypeFn` over
     `InitializedRunTypesModule`); delete `FnsDataCache` and `PureFnsDataCache` (L164-168).
   - `src/types/pureFunctions.types.ts`: drop the re-exports and `SerializablePureFunction` (L12).
   - `src/types/method.types.ts:90-96`:

   ```ts
   // before
   {methods: MethodsCache; deps: FnsDataCache; purFnDeps: PureFnsDataCache; batches?: string[]}
   // after
   {methods: MethodsCache; modules: Record<string, RunTypesModuleData>; batches?: string[]}
   ```

   - `src/runtypes/mionAdapter.ts`: delete `addSerializedJitCaches` (L132-162) and `resolveCompiledPureFn`
     (L166-168); `fabricateEntry` (L177-189) and `resolveFn` (L192-196) build the new record.
   - `src/routerUtils.ts`: `hasJitFnsForMethod` (L176-193) uses `hasModule`; `fakeJitFn` (L227-243).
   - `src/testing.ts:14-20`: `resetJitFnCaches` removes only `kind === 'typeFn'`.
   - `src/runtypes/inputMappers.ts:22-24`: the header comment names a removed function. Reword it.

10. Router, `packages/rpc-router/src/lib/remoteMethods.ts`: delete `serializePureDeps` (L113-137),
    `serializeJitFn` (L139-149) and `getSerializableJitCompiler` (L189-207). `serializeMethodDeps`
    (L151-187) becomes `(method, modules)`: it still computes the root ids, keeps the `foundAny` throw,
    keeps only roots that are registered, then calls `packModules(roots, modules)`.
    `src/middlewares/fetchMetadata.ts`: L63 `{methods: {}, modules: {}}`, L98 call.

11. Client (`packages/rpc-client`):
    - `src/lib/storage.ts:14`: `MetadataKind = 'm' | 'r'`. Fix the comment at L16-17 (it describes pure
      function ids in a shape they do not have; a real id looks like `@acme/text:Kq3f_xN9pQ`).
    - `src/lib/metadataEviction.ts`: `CacheGraph {methods, modules}` (L14-21, same comment fix), one walk
      over `deps`, `findOrphans` returns `['r', id]` (L44-78).
    - `src/lib/clientMethodsMetadata.ts`: graph init (L71); `persistPayloads` writes one kind (L165, L172
      merge); `evictOldest` (L247-249) and `sweepOrphans` (L418-420) lose their kind branches;
      `addToCaches` (L443-446) calls `unpackModules(data.modules)` then `addRoutesToCache`. Keep the
      unsafe-name filter (L93).
    - `hydrate` (L293-349): a `'r'` record is kept only when it parses to an object with a known `kind`
      (and a string `code` for a pure function). An `'m'` record is a method row. Any other kind, and any
      malformed record, is removed from the store. The existing path at L336-348 still drops method rows
      whose modules are gone.
    - `src/lib/metadataStore.ts:16`: `DB_VERSION = 3`. The existing upgrade handler (L142-147) drops the
      store.

12. Go, comments only (no code): `ts-go-runtypes/pkg/cachegen/typefunctions/walker.go:135`,
    `ts-go-runtypes/pkg/cachegen/typefunctions/module_test.go:127`,
    `ts-go-runtypes/pkg/cachegen/purefunctions/AGENTS.md:26-27`.

## Tests

run-types (`packages/run-types/test/features/`):

- `compiledFnDataWire.test.ts`: pins `args` and `defaultParamValues` on the record. Rewrite as the wire
  test for `packModules` and `unpackModules`: closure, built-ins skipped, no body refused, JSON round
  trip, `createValidateFn<RunTypesModuleData>()` accepts real records. Update
  `scripts/core/scriptc-suites.mjs` L178 and L405-406.
- `rtUtils.test.ts`: writes into both caches; memo describe (3 tests). Move to the one map and the new
  names. Add: a pure function id never answers `getRT`, a type function key never answers
  `getPureFnByKey`, `knowsType` ignores a pure function id that ends in `_<typeId>`. Update suites L249,
  L520-525.
- `knowsType.test.ts`, `entryTupleReregister.test.ts` (suites L192, L443-444),
  `entryTupleLiveFactoryFill.test.ts`, `entryTuplePureFn.test.ts`, `pureFn.test.ts`: new member names.
- `publicCompiledFnExports.test.ts`: pin the new exports and drop the old.
- `precompiledLibraryDedupe.test.ts`: pins keyed overwrite. Change to first wins for both kinds.
- `classSerializerNoGraph`, `generatedCodeAudit`, `serializationNoop`, `unionUnknownKeys`,
  `unusedBuilderElision`: read `getRTFnCaches().rtFnsCache`. Use `getModules()` filtered by kind.
- `countEnumKeys.test.ts:27`: reads `createPureFn`. Use `factory`.
- `familyMetaCoverage.test.ts`: still one row per family tag.
- `test/util/deserializeRTFunctions.ts`; stale comments in `test/util/validationAsserts.ts:156,267,462`
  and `test/suites/validation/types.ts:72,107`.

core: `test/runtypes/mionAdapter.spec.ts:373-467` (restore cases move to `unpackModules`; the L416-437
case keeps only `familyTag`); `test/runtypes/inputMappers.spec.ts:52-61` (`addModule`).

router: `test/lib/remoteMethods.spec.ts` (L208-245 is deleted, it pins the dropped fields);
`test/middlewares/fetchMetadata.spec.ts` (payload literals L86, L114, L135, L877; codec L311-316;
L336-404; L576-592); `test/lib/formats.spec.ts:180-196`; `test/batches.spec.ts:907-914`.

client (`packages/rpc-client/test/`): `lib/metadataEviction.spec.ts`; `lib/metadataStore.spec.ts` (kind
literals; L113-133 still passes with version 3); `lib/metadataCache.spec.ts` (L46-60, L137-186, L193,
L215, L319); `lib/clientMethodsMetadata.security.spec.ts:54-90`; `lib/parity.ts:71-100`;
`middlewares/syncRoutes.spec.ts`, `lib/apiBuildVersion.spec.ts`, `bundled/bundled.spec.ts:345` (payload
literals); `client.spec.ts:682,693`. New cases: a record of an unknown kind is removed and never becomes a
method; a malformed module record is removed; one module shared by two methods is written once.

devtools: `test/compile-cli-mion.test.ts:140` reads `pureFnDependencies` (use `deps`);
`test/rt-validate.test.ts:7,56-57` stale comments.

container: `container/pre-publish-e2e/pure-fns/consumer/src/main.ts:17-25` reads `pureFnDependencies`.

## Docs

- `container/website/content/02.runtypes/02.guide/09.pure-functions.md`, section "Sharing Compiled
  Functions Across Bundles" (L113-130): same title, new body. Pack on one side, unpack on the other.
  Replace the inline fence with a `<code-import>` of a new example under
  `packages/private-examples/src/guide/`. The fence there imports a helper from `@mionjs/run-types` that
  is exported only from `@mionjs/run-types/runtime`; the new example fixes that.
- Same page, "Looking Up a Pure Function at Runtime" (L99-111): the names stay. Fix the import at L104 to
  `@mionjs/run-types/runtime`.
- `container/website/content/01.rpc/03.middlewares/01.fetch-metadata.md`, "Using Your Own Store"
  (L142-150): add that a record's `kind` is an opaque string and that the client removes records it cannot
  read. "Saving Fetched Metadata" (L122-140): add that an upgrade starts the saved cache again.
- `docs/FUZZING.md:409` names a renamed member.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Entry layouts, key arrays, and the Go compiler's code.
- `runTypesCache` and the run type registry.
- Renaming the metadata middleware or its client installer.
- A payload format check with a reload error for stale tabs.
- `getPureFnByKey`, `hasPureFnByKey`, `getCompiledPureFnByKey`: Go diagnostic text names them.

## Done when

- run-types has one module map and one record type; no old name is left in source, tests, comments or
  docs.
- `packModules` and `unpackModules` are the only code that walks or restores a closure.
- The wire is `{methods, modules, batches?}` and the client stores kinds `'m'` and `'r'` only.
- Hydration removes unknown kinds and malformed records.
- `pnpm miondevx website client-size` was rerun and its result committed.
- The scriptc lane, the Go test that parses `entryTuple.ts`, and `bundleSplit.spec.ts` are green.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Do `args`, `defaultParamValues`, `fnID` need to travel**: no. They are only produced
  (`entryTuple.ts:747-751`), copied (`remoteMethods.ts:192-199`, `mionAdapter.ts:138-142`) or faked
  (`mionAdapter.ts:180-183`, `routerUtils.ts:230-233`). No production code reads them.
- **Generated code reads a renamed field**: no. It reads only `.fn` off `utl.getRT(key)`
  (`json_composite.go:278`, `emitter.go:264`). No emitter reads a field of a pure function record.
- **Id collision between kinds**: not possible for build-made ids. A type function key is
  `<4 chars>_<typeId>` from letters and digits (`cachegen/hashid/hashid.go:18-19`,
  `operations/fnhash.go:14`), or the `x_c<n>_` fallback (`runtype/serialize.go:486`). A pure function id
  always has `:` (`purefunctions/id.go:26-30`, prefix `_rt:`). Hand-made ids can collide; first wins and
  the kind check makes the other lookup miss.
- **`knowsType` in one map**: it needs the kind check. A built-in id such as `_rt:GaLOTE4b_F` can end in
  `_<typeId>` when `hashLength` is short (`cli.go:162`).
- **Type-lookup memo**: already safe. It filters on `familyTag` (`rtUtils.ts:97`), which pure functions
  lack.
- **First wins breaks a caller**: no production caller relies on overwrite. `registerTypeFnTuple` and the
  core restore both guard with `hasRTFn` (`entryTuple.ts:741`, `mionAdapter.ts:136`). Only
  `precompiledLibraryDedupe.test.ts` pins overwrite.
- **Names that must stay**: the three `...ByKey` members
  (`ts-go-runtypes/pkg/diagnostics/codes_marker.go:287,300`); `entryTuple.ts` path and key arrays
  (`entrymodules/objectkeys_test.go:19`); `RTUtils`, `FnTypeEntry`, `PureFnEntry`, `PureFnId`
  (`entrymodules.go:860-867`).
- **No body text**: mion allows only emit modes that carry `code` (`packages/devtools/src/options.ts:22-33`).
  The router copies `comp.code` without deriving it (`remoteMethods.ts:200`), so pack deriving it is a
  gain for other hosts.
- **An app that wrote its own store**: the `MetadataStore` interface does not change. Nothing to do if
  `kind` is stored as a string. Code that hardcodes the old letters must change. `remove` may be called
  with a kind stored before the upgrade.
- **IndexedDB**: bumping `DB_VERSION` drops the store (`metadataStore.ts:142-147`). An old tab closes on
  `onversionchange` (L151) and falls back to memory.
- **Stale tab**: an old client that gets the new wire throws a `TypeError` before any state is written.
  The call fails with `parsing-json-response-error` (`serializer.ts:218-223`) or a fetch error
  (`fetchRemoteMethodsMetadata.ts:53-57`). It never crashes the page and never shows a clean reload
  error. Only clients that fetch metadata are affected.
- **Bundle split test**: none of its markers is a renamed name (`bundleSplit.spec.ts:39-61`).
- **Types location**: the record types go in `src/runtypes/types.ts` (the package rule for shared types);
  the code goes in `src/modules/`.

## Not settled here

The planning host had no built compiler, so nothing could be run. The planner was also stopped before
finishing its reading, so these are open, not guessed.

- Client size: the committed figure is 22438 B gzipped, 68079 B minified. The new figure cannot be
  measured without a build. CI checks it (`.github/workflows/ci.yml:791`).
- Whether the new files and the single record with optional fields compile under scriptc.
- Whether `familyMetaCoverage.test.ts` reads `fnID`, and whether the Go comments that name `familyMeta`
  (`pkg/constants/constants.go:615`, `json_composite.go:148,259`) describe the dropped fields.
- Whether noop entries carry `code`; unpack sets the noop `fn` either way.
- The store kind letter `'r'` and the kind values `'typeFn'` / `'pureFn'` are the planner's picks.
- Removing unknown-kind records means an older tab on a shared app store deletes a newer tab's records.
  The cache refetches, but the owner should confirm this is fine.
- Whether stale tabs should get a format check and a reload error. Out of scope here.
- Whether `.agents/docs/architecture.md` or other agent docs name the two caches. Not searched.
- `getRTFn` is removed with no replacement beyond `getRT(id)?.fn`. The owner should confirm.
- Private apps and benches (`container/mion-bench`, `packages/private-test-server`) were not searched for
  the renamed names.
