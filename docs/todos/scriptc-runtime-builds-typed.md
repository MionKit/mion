---
type: fix
spec: full-plan
status: ready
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
in 0.4.13). Why route 1 gives SC2013 was not found; recheck it with the next scriptc release before closing it.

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

## Plan

1. **Route 2 for `@mionjs/run-types`** (recommended: the only layout that builds today). The package build copies
   each `src/**/*.ts` beside its `dist/**/*.js` (a step after `mion compile` in the `build` script, before or after
   the hollow step, per the check above), `files` includes them, and `package.json` gets
   `"scriptc": {"source": true}`. Node keeps loading the `.js`; bundlers keep the `default` / `import` entries.
2. **`.d.ts` stays**: keep `types` → `dist/*.d.ts` (a `types` → `.ts` mapping would make every plain-TS consumer
   type-check mion's sources under its own flags). Verify, not assume: the consumer lanes (Tests) type-check a
   plain-TS client with strict flags of its own; if the `.ts` beside each `.d.ts` leaks into that check (the lookup
   order above), ship the `.ts` under a separate folder only route 2 can still find, or bring route 1 back once
   scriptc resolves it.
3. **Other `@mionjs` packages** a native app imports: the same three changes, one package at a time, only for
   packages whose runtime a scriptc build reaches (start with the ones the `mion-consumer` scriptc app imports).
4. **`mion api-types`**: build the types package from the new layout and check it ships no `.ts` source and still
   resolves the mion packages' `.d.ts` only (`apitypes` tests, plus the consumer lane below).
5. Drop the source link from the in-repo builds where the shipped layout now does the job:
   `scripts/core/scriptc-suites.mjs` and `scripts/website/bench-data/scriptc-bench.mjs` `linkPackage()`, and
   `linkRuntimeSource` in `scriptcbuild/build_test.go`, each only if it is no longer needed for in-repo sources.
6. Clear the runtime warnings listed above where a typed rewrite is small; a needed dynamic boundary gets a
   hand-written `// scriptc-allow <code>` with the reason in the line's comment.

## Tests

- Pre-publish e2e, a scriptc consumer lane (`container/pre-publish-e2e/`, registered in `scripts/ci/lanes.mjs`): it
  installs the packed `@mionjs/*` packages from the throwaway registry, runs `mion compile --target scriptc
  --scriptc-entry ...` on a flat typed app, expects a clean strict build, and runs the binary. The lane's image needs
  scriptc and clang.
- The same lanes check the `.d.ts` choice: a plain-TS client with strict flags of its own type-checks against the
  packed packages without reading any shipped `.ts`.
- `mion-api-types` lane: the types package built from the new layout installs and type-checks in its client as today.
- Go, gated on a real scriptc (skip with a reason when absent, like `scriptcbuild/build_test.go`): a project with a
  real copy of the packed package (no source link) builds a flat typed program with no
  `internal-scriptc-runtime-error`; both `getRunTypeId` call shapes as paired tests.
- If the runtime warnings are cleared: the same tests assert no warning either.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, section "Compiler Limits": drop the
  runtime bullet from the warning, and the runtime mention in the warning under "Building a Native Binary".
- `container/website/content/01.rpc/07.devtools/04.api-types.md`: only if the types package changes.
- `container/website/content/01.rpc/07.devtools/03.cli.md`: none unless a new flag appears.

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
