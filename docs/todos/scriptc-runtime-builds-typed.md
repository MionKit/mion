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
  packages' shipped JS statically as program modules … auto opts in every eligible direct import: own .d.ts, no
  build-transform markers"). Why the dist does not qualify was not found: the first lead.
- tsconfig `customConditions: ["source"]` next to the emitted entry (the package exports carry a `source`
  condition pointing at `src/*.ts`). The scriptc binary contains the string `customConditions`, but the build kept
  reading `dist/*.js`.
- An installed package whose exports point at `.ts` files: SC1010 "the '@mionjs/run-types' package (nothing
  installed resolves it) is not supported yet"; with the dist removed, SC2013 "cannot compile npm package
  '@mionjs/run-types' statically: no runtime JS entry resolves".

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

## Plan

1. **Find why `--npm-static` refuses the dist.** Run `scriptc build --npm-static @mionjs/run-types` with
   `--print diagnostics` and `scriptc coverage --explain-dynamic` on the one-file project above; read which
   preflight check fails ("own .d.ts, no build-transform markers"). If a dist change makes it eligible (for example
   the `.d.ts` next to each `.js`, or dropping what scriptc reads as a build-transform marker), make it and pass
   `--npm-static @mionjs/run-types` from `scriptcbuild.Run` (`ts-go-runtypes/pkg/scriptcbuild/scriptcbuild.go`).
2. **Otherwise ship the runtime as TypeScript** and have `mion compile` hand it to scriptc as project code:
   - publish `src/**/*.ts` in `@mionjs/run-types` (`files`), next to `dist`;
   - under `target: 'scriptc'` with a `scriptcEntry`, mion writes the build's resolution the way `linkPackage()`
     does, without touching the user's `package.json` or `node_modules`: a staging folder under `<genDir>` holding
     the emitted tree, a `package.json` naming the runtime with `source` exports, and the runtime source linked in;
     scriptc builds the entry from there. Check first that the self-name trick works with the user's own package
     name in place (two names: the user's package and the runtime).
3. Recommendation: step 1 first, it is a flag and maybe a dist tweak; step 2 only if scriptc will not compile the
   dist statically.
4. Clear the runtime warnings listed above where a typed rewrite is small; a needed dynamic boundary gets a
   hand-written `// scriptc-allow <code>` with the reason in the line's comment.
5. `scripts/core/scriptc-suites.mjs` and `scripts/website/bench-data/scriptc-bench.mjs` keep `linkPackage()` only if
   the chosen path still needs it for in-repo sources.

## Tests

- Go, gated on a real scriptc (skip with a reason when absent, like `scriptcbuild/build_test.go`): a project that
  installs the real package (`testfixtures.RealMarkerPackage`, no source link) and builds a flat typed program
  (`createJsonEncoderFn`, a `{typedInput: true}` validator) reports no `internal-scriptc-runtime-error`; both
  `getRunTypeId` call shapes as paired tests.
- If the runtime warnings are cleared: the same test asserts no warning either.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, section "Compiler Limits": drop the
  runtime bullet from the warning, and the runtime mention in the warning under "Building a Native Binary".
- `container/website/content/01.rpc/07.devtools/03.cli.md`: none unless a new flag appears.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Typing the generated code (validators, parse, decoders, compact, pure functions): separate work.
- `TypeFormat` brands under `--tier static-only`: a scriptc limit.

## Done when

- A strict build of a flat typed project that installs `@mionjs/run-types` from its tarball reports no
  `internal-scriptc-runtime-error`.
- The gated test above passes; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
