---
type: feature
spec: full-plan
status: ready
created: 2026-12-12
---

# RunTypes modules: public call to register a generated module

## Problem

A generated file exports one entry. Only run-types can register it: `initFromTuple` is not exported
(`packages/run-types/src/runtime/index.ts:5-34`). So `packages/core/src/runtypes/inputMappers.ts:31-41`
calls `registerPureFn` through a local alias that hides the call from the build scanner. `registerPureFn`
is a build marker, not a loader. The alias breaks the day the scanner follows local aliases.

There is also a small hole. `registerInputMapperTuple` adds the id to the allow-list for any object, even
one that is not an entry (`inputMappers.ts:46-53`).

## Plan

1. `packages/run-types/src/runtypes/entryTuple.ts`, right after `initFromTuple` (L569-583), add the public
   call. `initFromTuple` stays internal and silent: its internal callers check `isEntryTuple` first.

   ```ts
   /** Registers the entry a generated file exports, with all it depends on. Throws when `entry` is not one. **/
   // oxfmt-ignore
   export function registerGeneratedModule(entry: unknown): void { // scriptc-allow SC6107
     if (isMissingTuple(entry)) return;
     if (!isEntryTuple(entry)) throw new Error('registerGeneratedModule: the argument is not an entry exported by a generated file');
     initFromTuple(entry);
   }
   ```

   Match the message style of the throws in `packages/run-types/src/runtypes/pureFn.ts:37-82`.

2. `packages/run-types/src/runtime/index.ts`: export it.

   ```ts
   export {registerGeneratedModule} from '../runtypes/entryTuple.ts';
   ```

   No new package.json subpath. `./runtime` already exists.

3. `packages/core/src/runtypes/inputMappers.ts`:
   - L8: import `registerGeneratedModule` instead of `registerPureFn`.
   - Delete the comment and the alias at L31-41.
   - L46-53 becomes:

   ```ts
   // before
   registerPureFnUntracked(tuple, id);
   allowedMapperKeys.add(id);
   // after
   registerGeneratedModule(tuple);
   if (!getRTUtils().hasPureFnByKey(id)) throw new Error(`[mion inputMappers] the generated entry for '${id}' did not register it`);
   allowedMapperKeys.add(id);
   ```

   Keep the first guard (warn and skip when `id` is empty or `tuple` is not an object). Keep
   `allowedMapperKeys`, `getInputMapper` and `hasInputMapper` as they are: the allow-list is a security
   boundary.

4. No Go change. `ts-go-runtypes/pkg/compiler/resolver/rpcgen.go:192,205` still writes
   `registerInputMapperTuple`.

## Tests

- New `packages/run-types/test/features/registerGeneratedModule.test.ts`, importing from
  `@mionjs/run-types/runtime`: registers a pure function entry and its dependencies; a second call is a
  no-op; a missing stub registers nothing and does not throw; `{}`, `[]`, `null`, a string and a function
  each throw. List the file in `scripts/core/scriptc-suites.mjs` (`SUITES`, or `JS_ONLY_FILES` at L586-601
  with a reason if it needs `new Function`), or the scriptc lane fails.
- `packages/run-types/test/features/publicCompiledFnExports.test.ts`: add the new name to the `/runtime`
  exports it pins.
- `packages/core/test/runtypes/inputMappers.spec.ts`: keep every case (L52-61 direct registration
  rejected, L89-94 `undefined` skipped, idempotent re-register). Add: an object that is not an entry
  throws and its id does not resolve; an entry whose key differs from `id` throws and `id` does not
  resolve.

## Docs

- `container/website/content/02.runtypes/02.guide/09.pure-functions.md`: new section "Registering a
  Generated Module by Hand", placed after "Looking Up a Pure Function at Runtime" (L99-111). One sentence,
  then a `<code-import>`. No existing section title fits.
- New example `packages/private-examples/src/guide/register-generated-module.ts` (5 to 10 lines): import
  `registerGeneratedModule` and `type PureFnEntry` from `@mionjs/run-types/runtime`, `declare const entry`,
  call it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Any change to entry layouts, to `initFromTuple`, or to `registerPureFn`.
- Renaming `registerInputMapperTuple`.
- The wrong import lines in other sections of the same docs page.

## Done when

- `inputMappers.ts` has no alias and no cast of `registerPureFn`.
- `registerGeneratedModule` is exported from `@mionjs/run-types/runtime` and throws on a non-entry.
- An id is allow-listed only after its entry registered it.
- The new test file is listed in `scripts/core/scriptc-suites.mjs` and the scriptc lane is green.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Scanner mistakes the call for a marker**: no. The name pre-filter is exact equality on
  `registerPureFn` and `registerPureFnFactory`
  (`ts-go-runtypes/pkg/cachegen/purefunctions/registration.go:14-15,52`). A match then needs a branded
  parameter pair (`registration.go:66-91`). `analyzeCall` keys on parameter-type brands
  (`ts-go-runtypes/pkg/compiler/resolver/scan.go:490+`). An `unknown` parameter has no brand.
- **JS-side probes**: `packages/devtools/src/core/markerImports.ts:54` and
  `packages/devtools/src/vite/sfcTransform.ts:39` test for the text `registerPureFn`. The new name does
  not contain it.
- **Go change needed**: no. `rpcgen.go:192,205` names only `registerInputMapperTuple`.
- **Internal callers of `initFromTuple` change behaviour**: no. All of them pre-check `isEntryTuple`
  (`getRunType.ts:36-38`, `overrideRTFunctions.ts:37-38`, `builderCore.ts:25-26,59-61`,
  `classSerializerRegistry.ts:97-98`, `createMockData.ts:28-30`, `markers.ts:165-166`, `pureFn.ts:50-51`).
- **Wrong id today**: `registerCore` already throws when the entry does not register its id
  (`pureFn.ts:50-56`). The new check keeps that.
- **New subpath needed**: no. `./runtime` is in `packages/run-types/package.json` exports.

## Not settled here

The planning host had no built compiler, so nothing could be run.

- Whether the batch fixtures pass real entries (`packages/rpc-router/test/batches.spec.ts:773-776`,
  `packages/devtools/test/helpers/batchFixture.ts:38`). A fake object would now throw.
- The exact `SUITES` line format for the new test (entries are listed by test name there).
- Whether the new function compiles under scriptc.
- The name. `registerGeneratedModule` is the pick here. `registerModule` is the shorter option.
