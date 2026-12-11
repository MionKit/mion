---
type: fix
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: the installed `@mionjs/run-types` builds as typed code under the strict build

## Problem

`mion compile --target scriptc` with a `scriptcEntry` runs `scriptc build --strict --tier static-only` and reports
each scriptc error at the user's code. In a real project every such build fails on mion's own runtime, whatever the
user writes: scriptc resolves `@mionjs/run-types` to its shipped `dist/*.js` and treats it as an untyped JavaScript
file. Measured with `scriptc 0.5.1` on a one-file project (`createValidateFn<User>()` + `createJsonParseFn<User>()`):

- SC6107 on 104 runtime functions ("untyped JavaScript file"), first at `dist/runtypes/classSerializerRegistry.js:86`.
- SC6101 on 16 runtime functions ("a for…of loop over `any`, because the file is untyped JavaScript"), first at
  `dist/runtypes/entryTuple.js:306`.

mion reports both as `internal-scriptc-runtime-error` (`ts-go-runtypes/pkg/scriptcbuild/report.go`, by the nearest
`package.json` name starting with `@mionjs/`). The user can do nothing about them.

What was tried, none changed the result:

- `--npm-static @mionjs/run-types` and `--npm-static auto` (`scriptc build --help`: "compile the named npm
  packages' shipped JS statically as program modules"). With TypeScript beside the JS (route 2 below) it is not
  needed.
- tsconfig `customConditions: ["source"]` next to the emitted entry. Two reasons it fails: the npm package does not
  ship `src`, and scriptc picks its own `scriptc` export condition, not `source` (or any tsconfig condition).
- An installed package whose exports point at `.ts` files: SC1010 "the '@mionjs/run-types' package (nothing
  installed resolves it) is not supported yet"; with the dist removed, SC2013.

How the in-repo builds avoid it: `scripts/core/scriptc-suites.mjs` `linkPackage()` writes the output folder's
`package.json` as `{"name": "@mionjs/run-types", "exports": <each subpath's source condition>}` and symlinks
`node_modules/@mionjs/run-types` to that folder. scriptc then resolves the package as a self-name reference of the
project and compiles the TypeScript source. `ts-go-runtypes/pkg/scriptcbuild/build_test.go` `linkRuntimeSource`
does the same for the gated end-to-end tests. A user cannot: the npm package ships `dist` only (`files` in
`packages/run-types/package.json`).

Built from TypeScript source the runtime is close to clean. The one error (SC6107 on the `source[key]` read in
`deserializeClass`, `src/runtypes/classSerializerRegistry.ts:239`) got the same hand-written allow as its next line.
A flat typed project then builds, with these warnings left in the runtime (from `TestBuild_TypedProjectBuilds`):

- SC6001 (a conversion copies): `src/runtypes/rtUtils.ts:99,240,320,321,342`, `src/runtypes/entryTuple.ts:446-449,711`,
  `src/standard/jsonSchemaDoc.ts:34`, `src/standard/issueMapping.ts:59` (3 findings).
- SC6014 (key enumeration order): `src/runtypes/rtUtils.ts:99,320`, `src/runtypes/entryTuple.ts:711`.
- SC6107 (dynamic tier): `deserializeClass` (`classSerializerRegistry.ts:220`) and 4 `tupleToRecord` instances
  (`entryTuple.ts:354`).

### The two packaging routes, probed on `scriptc 0.5.1`

Probed with a real copy of the package in `node_modules/@mionjs/run-types` (no link), on the flat typed project of
`TestBuild_TypedProjectBuilds` (`createJsonEncoderFn<User>()` + a `{typedInput: true}` validator):

| Layout | Strict build |
| --- | --- |
| Today: `dist` only | fails: SC6107, the runtime read as untyped JS |
| Route 1: `src/*.ts` shipped, a `scriptc` condition first in each export (`"scriptc": "./src/index.ts"`, then `types`, `import`, `default` on `dist`) | fails: SC2013 "cannot compile npm package '@mionjs/run-types' statically: no runtime JS entry resolves" |
| Route 2: `"scriptc": {"source": true}` in `package.json`, each `src` `.ts` copied beside its `dist` `.js` | passes (exit 0): warnings only (SC6001 14, SC6014 3, SC6107 1, the list above); the binary prints `true {"id":1,"name":"Ada"}` |
| `"scriptc": {"source": true}` with `.ts` in `src/`, not beside the `.js` | fails: SC6101 + SC6107, the JS is still read |

The `scriptc` condition exists in 0.5.1 (`packages/compiler/src/frontend/scriptc-condition.ts` in the binary, shipped
in 0.4.13).

Facts that bear on the layout:

- `src` imports use `.ts` extensions (332 imports), so a copied `.ts` resolves its siblings in the same tree.
- The build runs `scripts/core/hollow-builtin-purefns.mjs` after `mion compile`: the shipped `.js` of the built-in
  pure functions is hollowed, the `.ts` beside it is not. scriptc compiles the `.ts`; check that this is right.
- `@mionjs/run-types` imports no other `@mionjs` package. A native app that imports `@mionjs/core` or another
  `@mionjs` package needs the same layout there.
- `.d.ts` beside `.ts`: the exports `types` condition still points at the `.d.ts`, but a relative import inside a
  `.d.ts` (`./x.js`) resolves to `x.ts` before `x.d.ts` in TypeScript's lookup. A plain-TS consumer may then
  type-check mion's sources under its own compiler flags (`skipLibCheck` does not skip `.ts`).
- No consumer lane builds with scriptc today: `container/pre-publish-e2e/` (lanes in `scripts/ci/lanes.mjs`, CI job
  "pre-publish e2e" in `.github/workflows/pr-heavy.yml`) runs `mion-consumer`, `mion-api-types`, `mion-bun` and the
  bundler matrix against packages packed and published to a throwaway registry.
- `mion api-types` (`ts-go-runtypes/pkg/compiler/apitypes`, page `01.rpc/07.devtools/04.api-types.md`) builds the
  types-only package a client installs instead of the server: `.d.ts` files, `_outside/`, `mion-pure-fns/`,
  `.mion/vendor/`, a manifest, peer dependencies on the mion packages. It ships no JavaScript entry, so scriptc does
  not read it, but it reaches the mion packages' `.d.ts` and must keep working with the new layout.

## Plan (as built)

The owner chose the src route over copying the `.ts` into `dist`. A first build copied each `src` `.ts` beside its
`dist` `.js` and moved declarations to `dist/types` (a `.d.ts` beside a shipped `.ts` lets `./x.js` resolve to `x.ts`,
98 errors in a strict plain-TS client). Probing why the src routes above failed found both causes in scriptc's
resolution (`packages/compiler/src/frontend/` in `mionkit/scriptc`), and a src layout that passes:

- No flag → SC2013. A package without `"scriptc": {"source": true}` compiles from its JavaScript only
  (`npm-static.ts` `npmStaticIneligibleReason`): the runtime entry resolves "js-only", the `scriptc` condition answers
  a `.ts`, so no JS entry resolves.
- Flag, but `types` → `dist/*.d.ts` → SC1090 + SC2013. Mixed resolution: "in a world that matches types, a types
  entry leads the scriptc branch" (`scriptc-condition.ts`), so the checker binds `createJsonEncoderFn` to the bodiless
  `.d.ts` ("a binding form with no lowering") and the `src` implementation never joins the program.
- Flag, and both runtime and types point scriptc at `src` → passes; the dist `.js` is never read.

| Layout (`scriptc 0.5.1`, packed package) | Strict build | Strict plain-TS client |
| --- | --- | --- |
| flag, `"scriptc": "./src/x.ts"`, `types` plain `.d.ts` | SC2013 + SC1090 x2 | clean |
| no flag, `scriptc` in runtime and `types` | SC2013 | clean |
| **flag, `scriptc` in runtime and `types`** | **passes, binary prints `true {"id":1,"name":"Ada"}`** | **clean** |

1. `@mionjs/run-types`: `dist` stays as built (`.js` + `.d.ts` side by side). `package.json` gets
   `"scriptc": {"source": true}`, `files` adds `src/**/*.ts` minus specs and tests, and each export
   `{"source", "scriptc": "./src/x.ts", "types": {"scriptc": "./src/x.ts", "default": "./dist/x.d.ts"},
   "default": "./dist/x.js"}`. The shipped `src` is un-hollowed: scriptc builds the full built-in pure-fn bodies, as
   the in-repo scriptc suites do. The `.d.ts` stay: pointing plain TS at the shipped `src` instead fails a strict
   NodeNext client with 98 errors in 37 files (TS5097 on the `.ts` import paths, TS4111, TS2412, ... from its own
   flags), since `skipLibCheck` does not skip a `.ts`. The Go resolver and `mion api-types` read the `.d.ts` too.
2. The twoslash VFS and `scripts/website/site.mjs` (`rootTypesEntry`) read a `types` object's `default`. Go
   `testfixtures.withoutSourceCondition` dropped every `source` key at any depth, `"scriptc": {"source": true}`
   included: now `exports` / `imports` only, like `scripts/lib/publish-manifest.mjs`.
3. Other `@mionjs` packages: unchanged. The scriptc lane's flat typed app reaches `@mionjs/run-types` only.
4. `mion api-types`: no change. The mion packages stay peers, nothing is copied from them.
5. In-repo source links kept in `scriptc-suites.mjs` and `scriptc-bench.mjs` `linkPackage()`: they compile the repo's
   `src` and tests together, no rebuild between edits. Go `linkRuntimeSource` removed: every Go scriptc build now
   installs the shipped layout.
6. Runtime warnings kept, each line already carrying a hand-written `scriptc-allow`: SC6001 (`rtUtils.ts:99,240,320,
   321,342`, `entryTuple.ts:446-449,711`, `jsonSchemaDoc.ts:34`, `issueMapping.ts:59`), SC6014 (`rtUtils.ts:99,320`,
   `entryTuple.ts:711`), SC6107 (`deserializeClass`, `classSerializerRegistry.ts:220`). They are one-time setup
   copies and the class rebuild boundary; warnings never fail the strict build.
7. The `tsrt-e2e` image (clang + scriptc) has deps hash `3ed55ee0fb475158`. `container-images.yml` pushes `:latest`,
   so the owner pushes it after merge; until then CI rebuilds it on the hash drift.

## Tests (as built)

- Pre-publish e2e, `container/pre-publish-e2e/mion-scriptc/` (run in the mion container lane by
  `scripts/release/e2e.mjs`, paths in `scripts/ci/lanes.mjs`): a flat typed app built with `npx mion compile --target
  scriptc --scriptc-entry src/index.ts` against the packed packages; asserts no `internal-scriptc-runtime-error`, exit
  0, and the binary prints `true {"id":1,"name":"Ada"}`. The image bakes scriptc (`_deps-mion`, the root's pin,
  checked by `repo-contracts.test.ts`) and clang (Containerfile).
- `mion-consumer` `packaged-sources.spec.ts`: a strict plain-TS client (NodeNext and Bundler,
  `exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`, `verbatimModuleSyntax`, ...) importing every public
  subpath lists no shipped `.ts` and type-checks clean; only `@mionjs/run-types` ships `.ts`, all under `src/`, and
  each `scriptc` condition names a shipped file.
- `mion-api-types`: the types tarball carries no `.ts` source.
- Go, gated on a real scriptc: `TestBuild_ShippedPackageBuilds_StaticForm` / `_ReflectionForm` build against
  `testfixtures.ShippedMarkerPackage()` (dist + `src` as the tarball ships them, no source link) and run the binary;
  without the flag they fail. `realmarker_test.go` pins the manifest strip and the shipped layout. The `go suite` CI
  job now runs `pnpm rebuild scriptc`, so these tests run in CI instead of skipping.
- `repo-contracts.test.ts`: the exports shape, `files` ships `src` TypeScript only for a `scriptc` source package,
  and no build output in `packages/run-types/src`.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: the runtime bullet dropped from
  "Compiler Limits", the runtime mention dropped from the warning under "Building a Native Binary", and a note that
  the installed runtime compiles as typed code with nothing to set up.
- `04.api-types.md`, `03.cli.md`: unchanged (types package and flags unchanged).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Typing the generated code (validators, parse, decoders, compact, pure functions): separate work.
- `TypeFormat` brands under `--tier static-only`: a scriptc limit.

## Done when

- In the pre-publish e2e scriptc lane, a flat typed app that installs the packed packages builds strict with no
  `internal-scriptc-runtime-error` and its binary runs.
- The consumer lanes confirm the `.d.ts` choice (no shipped `.ts` type-checked by a plain-TS client) and the
  `mion-api-types` lane passes on the new layout.
- The gated Go test passes; CI green, the pre-publish e2e lanes included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
