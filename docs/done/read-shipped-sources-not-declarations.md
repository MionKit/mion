---
type: chore
spec: guidelines
status: done
created: 2026-12-11
---

# Investigate reading the shipped `src` `.ts` instead of the `.d.ts` in mion's compiler and `mion api-types`

## Intent

mion's Go compiler and `mion api-types` read a mion package's `.d.ts` because the packages shipped no
source. `.d.ts` emit loses information (inferred types, function bodies, `private` member types), so several
mechanisms exist only to win it back or to work around it. `@mionjs/run-types` now ships `src/**/*.ts` for
scriptc (each export's `scriptc` condition names it). Find out what reading that source, and dropping the
workarounds, would take.

Plain TypeScript users keep reading the `.d.ts`: a strict NodeNext client pointed at the shipped `src`
fails with 99 errors (TS5097 on the `.ts` import paths, then errors from its own strict flags), since
`skipLibCheck` does not skip a `.ts`. Only mion's own tools would switch.

## What the declaration emit and `mion api-types` do specially today

The declaration emit (`mion compile`, `ts-go-runtypes/pkg/compiler/batchcompile/declarations.go`):

- Every `private` member is written `protected`: tsc erases a private member's type, so a consumer would read
  `any` (`marker-untyped-private-member`). `protected` keeps the type, its imports and the class's nominal check.
- Value splices are kept in the `.d.ts` (`resolver/apiversion.go` `DeclarationReplacements`): the injected
  build version and pure-fn ids, as quoted values importing nothing, since marker arguments import untyped modules
  and would widen inferred types. A splice locator maps errors and `.d.ts.map` back to the source as written.

Built-in pure fns (the package side):

- The dist `.js` of the built-in pure fns ships hollowed (`scripts/core/hollow-builtin-purefns.mjs`). A
  consumer, which sees only the `.d.ts`, gets the bodies from the `mion-pure-fns/` artifact
  (`ts-go-runtypes/pkg/cachegen/purefnindex/`). The shipped `src` is not hollowed.
- Pure-fn types: typed text is built only under emit mode `ts`, so a package built in another emit mode (run-types builds in `code`)
  ships a `mion-pure-fns/index.json` without `typedCode`. A `ts` consumer build types each served pure fn from
  the package's shipped `src` instead (`purefnindex` `typedCodeOf`: one typed side program per package; a `src`
  body differing from the artifact hashes to another id). A package shipping no `src` serves its pure fns loosely
  typed.

`mion api-types` (`ts-go-runtypes/pkg/compiler/apitypes/`), which builds the types-only package a client installs:

- Trim (`trim.go`, `items.go`): keeps only the exports carrying a server build version and what they reach,
  statement by statement, augmentations and globals included when kept code reaches them.
- Private cut (`private.go`): private and raw middlewares are cut from routes a `PublicApi<…>` names, mirroring
  the router's private check; a cut declaration also read elsewhere is refused.
- Outside types (`outside.go`): a type from another, non-mion package is printed from the reflected type into
  `_outside/<pkg>.d.ts`, keeping its id, so the client installs none of those packages; lib and `types` reference
  lines are added so the client loads the same platform types. The mion packages stay peers.
- Vendored pure fns (`vendor.go`): other packages' pure fns are copied from their installed artifacts.
- Self-check (`trim.go` `Check`, `ids.go`): the trimmed files are type-checked alone and every API member's
  type id is recomputed; any id that moved fails the build.
- Marker (`apitypesmeta/meta.go`): the package.json `mion.apiTypes` field and a marker file identify the package.
- `packageTypesEntry` (`ts-go-runtypes/pkg/cli/apitypes_cli.go`) reads `types`, `typings`, or `exports["."].types`.

## Direction

The implementer investigates and plans. For each item above, find out whether reading the source removes
it, changes it, or must stay:

- The published types package stays `.d.ts`-only for its clients, so its trim, private cut and outside
  printing likely stay; what may change is where they read from.
- How the resolver would pick the source: the `scriptc` condition (or a mion-owned one), and what happens
  to packages that ship no `src` (every `@mionjs` package but run-types today).
- What shipping `src` in more packages costs: tarball size, and the hollowed-bundle saving.
- Pure fns: whether the shipped `src` could replace the artifact as the source of a package's rows, not only of
  their types, and what reading it costs a `ts` build per package.
- Output: a findings doc (per item: what source changes, what can go, what must stay) and a recommendation.
  Follow-up work becomes its own specs.

## Docs

None for the investigation itself, because it changes no behavior. A follow-up that changes what a
package ships names its page then.

## Done when

- Each item above is listed with whether source removes it and what that takes.
- A recommendation, with the shipped-size and plain-TS-user impact, is recorded for the owner.
- If any code or comment changed: the simplify-comments pass ran on every touched source file, committed
  on its own.

## Findings

### How the tools pick a dependency's entry today

No mion lane adds a resolution condition: `program.New` and `ParseInferredConfig` keep the user tsconfig's
`customConditions` as they are (`pkg/compiler/program/program.go`, `inferred_config.go`). A consumer with no
condition reads `@mionjs/run-types` through `types.default`, the dist `.d.ts`. Only scriptc reads the `scriptc`
condition and the `"scriptc": {"source": true}` flag; no Go code does. The one place mion reads `src` today is
`purefnindex` (`ScanRegistrations` + `ExtractSources`), straight from the package root, with no module resolution.

`mion api-types` never reads a built `dist` of the server: it compiles the server's own `.ts` in memory
(`DeclarationsOnly`), then trims those `.d.ts`. Dependencies resolve as in any consumer build.

### Measured: a consumer reading run-types' shipped `src`

Setup: `pnpm run check:builds`, `pnpm pack` of `packages/run-types` (the tarball a consumer installs), unpacked into
a scratch project's `node_modules`. One file: a `User` interface with a `UUIDv4` field, `createValidateFn<User>()` and
`createGetValidationErrorsFn<User>()`. Strict NodeNext tsconfig (`strict`, `noUncheckedIndexedAccess`,
`exactOptionalPropertyTypes`, `noPropertyAccessFromIndexSignature`, `skipLibCheck`). The `src` lane adds
`customConditions: ["scriptc"]` and `allowImportingTsExtensions`. Times are the median of 3 to 5 runs on this host.

| | reads `.d.ts` (today) | reads `src` (`scriptc` condition) |
| --- | --- | --- |
| `tsc --noEmit` errors | 0 | 21 in 5 files (TS2412 x6, TS4111 x7, TS2538 x5, TS2375 x3) |
| same, without `allowImportingTsExtensions` | 0 | 99 (78 more: TS5097 on the `.ts` import paths) |
| `tsc` check time / total | 0.04 s / 0.39 s | 0.70 s / 1.08 s |
| `tsc` lines of TypeScript checked | 5 | 9,337 |
| `mion compile --no-emit` | 0.09 s, 1 file checked, exit 0 | 0.18 s, 51 files checked, exit 1 (the same 21 errors) |

`mion compile` reports a dependency's `.ts` errors and fails the build: `GetSemanticDiagnostics` is collected with no
`node_modules` filter (`batchcompile/compile.go`), and `skipLibCheck` skips only `.d.ts`. Every error is in
run-types' own code under flags it does not build with.

Pure-fn typing in a `ts` build (same project, `.d.ts` lane): `--emit-mode code` 0.16 s, `--emit-mode ts` 0.20 s. The
`ts` build served `_isUUID(value: string, params: {version: string})` typed from the shipped `src` through one side
program; the 0.04 s gap holds that program and the typed emit.

### Measured: what shipping `src` costs

run-types tarball from `pnpm pack`: 581 KB gzipped, 2.30 MB unpacked. `src` is 731 KB of it unpacked, 206 KB gzipped
(35 percent of the tarball). Dist: `.js` 247 KB, `.d.ts` 215 KB, `.js.map` 1.05 MB, `mion-pure-fns/` 55 KB.

Shipping `src` in the other published packages (non-test `.ts`, `tar | gzip -9`, KiB): devtools 112,
rpc-router 60, rpc-client 43, core 23, drizzle-orm 18, drizzle-orm-pg-core 13, drizzle-orm-mysql-core 10,
drizzle-orm-sqlite-core 7, platform-uws 5, platform-node 4, platform-bun / gcloud / vercel 3 each, platform-aws /
cloudflare 2 each. Their `.d.ts.map` left the tarballs together with `src`, since they point at it; editors'
"go to definition" would need them back (run-types ships `src` and still drops its maps).
No package but run-types registers pure fns or is built by scriptc, so none of them gains anything from it.

Hollowed built-in bodies save about 11 KB in every consumer bundle (42 registrations in 4 dist files). That saving
is on the dist `.js` bundlers read, so it does not depend on which file mion's tools read.

### Per item

| Item | Reading `src` would | What it takes | Stays until |
| --- | --- | --- | --- |
| Private written `protected` in the declaration emit | Stay | Nothing: the emit serves the published `.d.ts`, which plain TS users and `mion api-types` read | `.d.ts` stops shipping, and api-types stops reading `.d.ts` |
| `marker-untyped-private-member` + "typeless private reads optional" id rule (`typeid.IsTypelessPrivateMember`) | Go for that package (ambient-only check) | Every dependency read as source | Some dependency is still read as `.d.ts` (all but run-types ship no `src`, and third-party packages never will) |
| Value splices kept in the `.d.ts` + splice locator + `.d.ts.map` composition | Stay | `api-types` `findEntry`, `Check` and `reachedArtifact` read the spliced version and pure-fn ids off the `.d.ts`; a consumer of a types-only package reads `ApiBuildVersion<"…">` | api-types finds the version and ids another way and no client reads them from types |
| Hollowed built-in dist `.js` | Stay | Bundlers read `dist`, never `src` | Bundles stop carrying the built-ins (no change planned) |
| `mion-pure-fns/` artifact as the source of rows | Could go for run-types, should not | The `src` lane already exists (`purefnindex` falls back to `extractSource` when no artifact). It costs one side program per package per session, misses registrations made through a wrapper, and cannot carry override rows (index only) | Overrides and wrapper registrations come from source, and a side program per package is accepted in every build, not only `ts` |
| Pure-fn typed text from `src` (`typedCodeOf`) | Already reads `src` | Nothing | n/a |
| Pure-fn dep ids off a `.d.ts` (`deps.go` `stringLiteralTypeOf`, `declaredBindingID`, `UnbuiltPackage`) | Change: the source path (`registrationIDOfBinding`) takes over for that package | Same extraction as the `src` lane, in the main program | Some dependency is read as `.d.ts` |
| Override seeding by `.d.ts` file (`resolver/overrides.go`) and published fetch metadata (`apimeta/tree.go`) | Change: the dependency's calls are scanned like user code | Scan filters for external-library files, which exist only for diagnostics today (`scan.go` `dropExternalLibraryDiagnostics`) | Some dependency is read as `.d.ts` |
| Server build-version cross-check (`apimeta.ServerBuildVersion`, `rpc-client-server-version-mismatch`) | Stay | It reads a types-only api package, which ships `.d.ts` only | n/a: api packages never ship `src` |
| api-types trim (`trim.go`, `items.go`) | Stay | Slices whole statements, sound only for declarations (no bodies, written types) | n/a: it reads its own in-memory `.d.ts`, never a dependency's `src` |
| api-types private cut (`private.go`) | Stay | Matches `PropertySignature` / `PropertyDeclaration`, `.d.ts` shapes | Same as trim |
| api-types outside types (`outside.go`) | Stay; source does not matter | `originOfFile` is path-based; `reachesOutside` reads declared types of the in-memory `.d.ts` | Same as trim |
| api-types vendored pure fns (`vendor.go`) | Stay | Reads installed artifacts, not types | The artifact goes |
| api-types self-check + id parity (`trim.go` `Check`, `ids.go`) | Stay | Both sides are the in-memory `.d.ts` | Same as trim |
| api-types marker (`apitypesmeta/meta.go`) | Stay | Reads `package.json` + marker file only | n/a |
| `packageTypesEntry` (`cli/apitypes_cli.go`) | Stay | Only a hint, matched by suffix against the in-memory `.d.ts`. Found here: it ignored an `exports["."].types` conditions object (run-types' own shape), so a server with a re-exporting entry stopped on "several files export an API". Fixed in this PR: it reads the object's `default` | Same as trim |

Two things would have to exist before any tool could read a dependency's `src`:

- A diagnostics filter in `mion compile` for external-library `.ts` (and the same in the lint and vite lanes), or
  run-types' `src` clean under every strict flag a user may set. Without one, the 21 errors above fail the build.
- A condition only mion's tools set (the `scriptc` one would also switch the user's own `tsc` / editor if they put
  it in the shared tsconfig), with the `.d.ts` lane kept for every package that ships no `src`.

## Recommendation

Do not switch mion's compiler or `mion api-types` to the shipped `src`. Keep the `.d.ts` plus the pure-fn artifact.

- Nothing goes: every workaround serves the published `.d.ts` that plain TS users and api-types clients read, or
  the types-only api package, or bundlers. The few that would go (the ambient-private rule, the `.d.ts` dep-id paths,
  the `.d.ts` override seeding) must stay anyway for third-party packages and every `@mionjs` package without `src`.
- Reading `src` costs: about 2x `mion compile` time on the smallest consumer (0.09 s to 0.18 s), tsc check time
  0.04 s to 0.70 s, 9,337 lines checked instead of 5,
  and a failing build (21 errors) under common strict flags until a filter or a cleanup lands.
- Shipping `src` in more packages costs 2 to 112 KiB gzipped each plus their declaration maps, for no gain: only
  run-types has pure fns or a scriptc build.
- Plain TS users: no impact either way. They keep reading `.d.ts`; the 99 errors above are what reading `src` would
  give them.
- Pure fns: keep the artifact as the source of rows. The `src` lane stays the fallback for a package without an
  artifact and the source of typed text, as today.

No follow-up spec: nothing here is worth building now. The one bug found (`packageTypesEntry`) is fixed in the
same PR. Revisit only if `.d.ts` stops shipping for plain TS users.
