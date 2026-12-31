---
type: chore
spec: full-plan
status: closed
created: 2026-12-12
---

# Rename the fetch-metadata middleware to the RunTypes modules name

**Closed, not built (owner, 2026-12-31).** The rename touches about 58 files and breaks the route id, with nothing
gained for a user.

## Problem

The middleware that sends generated functions and pure functions to the client is called
`mionFetchMetadata` on the server and `useFetchMetadata` on the client. What it sends is now called
RunTypes modules. The name should say so.

This is a breaking rename with no new ability. Know the cost before building it:

- 99 live files name it (history files left out).
- The route key is the id on the network. An app that writes `{mionFetchMetadata, ...routes}` changes its
  route id when it renames. A tab opened before the deploy still posts the old key and gets a not-found
  error until reload.
- A published API package built with the old core names the old handler type in its `.d.ts`. The new
  compiler no longer recognises it, so the client that uses that package fails the build with
  `rpc-client-no-metadata-route` until the package is rebuilt.
- One honest caveat on the name: the payload also carries the route rows (`methods`), not only modules.

No alias, no old-name export, no "renamed to" hint. The old names fail like any unknown name.

## Plan

### 1. The names

| Today | After |
| --- | --- |
| `mionFetchMetadata` (server export and default route id) | `mionFetchModules` |
| `useFetchMetadata` (client installer) | `useFetchModules` |
| `fetchRemoteMethodsMetadata` (client, public) | `fetchRemoteModules` |
| `FetchMetadataHandler`, `FetchMetadataMode`, `FetchMetadataOnly`, `FetchMetadataOnlyData`, `FetchMetadataRestRefused` | `FetchModulesHandler`, `FetchModulesMode`, `FetchModulesOnly`, `FetchModulesOnlyData`, `FetchModulesRestRefused` |
| `FETCH_METADATA_MODE_ABSENT` | `FETCH_MODULES_MODE_ABSENT` |
| files `fetchMetadata.ts`, `fetchMetadata.spec.ts`, `fetchMetadata.generated.ts`, `fetchRemoteMethodsMetadata.ts` | `fetchModules.ts`, `fetchModules.spec.ts`, `fetchModules.generated.ts`, `fetchRemoteModules.ts` |
| website page `01.fetch-metadata.md` | `01.fetch-modules.md` |

### 2. Server (`packages/rpc-router`, 13 files)

- `src/middlewares/fetchMetadata.ts:110-117`: the middleware. Move the file to `fetchModules.ts`.
- `middlewares.ts:10`: the export line.
- `test/middlewares/fetchMetadata.spec.ts` moves with it. The other 5 test files and 2 config files that
  name it: fix the names.

### 3. Client (`packages/rpc-client`, 23 files)

- `src/middlewares/fetchMetadata.ts:19` and `middlewares.ts:10`: the installer and its export.
- `src/lib/fetchRemoteMethodsMetadata.ts:15,23`: the default route id is written here by hand.

  ```ts
  // before
  const FETCH_METADATA_ID = 'mionFetchMetadata';
  // after
  const FETCH_MODULES_ID = 'mionFetchModules';
  ```

- `index.ts:16`: the public export of the fetch function.
- Error text that names the middleware: `src/lib/metadataFetcher.ts:55`, `src/dispatch.ts:247`.
- 14 test files, `test/middlewares/fetchMetadata.spec.ts` moves.

### 4. Core (`packages/core`, 4 files)

- `src/types/middlewares.types.ts:27-52`: the five types. `middlewares.ts:11-15`: their exports.
- `src/constants.ts:13`: the constant export and the generated file it reads.

### 5. Go compiler (`ts-go-runtypes`, 10 files)

- `pkg/compiler/apimeta/tree.go:49` and `:356`, `apimeta/clientfetch.go:15`: the three names the compiler
  looks for. Rename the Go constants too.

  ```go
  // before
  const fetchMetadataName = "mionFetchMetadata"
  const fetchMetadataHandlerName = "FetchMetadataHandler"
  const useFetchMetadataName = "useFetchMetadata"
  // after
  const fetchModulesName = "mionFetchModules"
  const fetchModulesHandlerName = "FetchModulesHandler"
  const useFetchModulesName = "useFetchModules"
  ```

- `cmd/gen-ts-constants/main.go:24,55-64`: the generated file path and the constant name it writes.
- `pkg/diagnostics/codes_apimeta.go:25-42,74-116`: headline, summary and fix text name both middlewares.
  The diagnostic codes themselves do not change.
- `pkg/cli/cli.go:160` (flag help), `pkg/constants/constants.go:497,499` (comments),
  `pkg/compiler/resolver/apigen.go` (6 lines), `pkg/diagnostics/AGENTS.md`.
- Tests: `pkg/compiler/resolver/apigen_test.go` (about 30 lines), `pkg/compiler/apitypes/drizzle_test.go:68,78`.

### 6. Regenerate, never edit by hand

Run `pnpm miondevx core codegen all`. It rewrites:

- `packages/core/src/go-generated/fetchModules.generated.ts` (delete the old file)
- `packages/devtools/src/core/go-generated/diagnosticCatalog.generated.ts`
- `container/website/site-layers/shared/app/components/content/go-generated/diagnostics-catalog.json`

Then update the snapshot `packages/devtools/test/__snapshots__/cli-surface.test.ts.snap` and rebuild
`@mionjs/devtools` (other packages test against its built output). Devtools has 2 source files that name
the middleware.

### 7. Apps, examples and end-to-end folders

- `packages/private-examples` (5 files), `packages/private-test-server` (3),
  `packages/private-drizzle-example-app` (2).
- `container/pre-publish-e2e` (7 files: `mion-api-types` 3, `mion-bun` 2, `mion-consumer` 2).

### 8. Website (12 files)

- Move `container/website/content/01.rpc/03.middlewares/01.fetch-metadata.md` to `01.fetch-modules.md`
  (the page name is the export name minus `mion`, `container/website/AGENTS.md:82`; fix the example in
  that rule too). 17 mentions inside the page.
- 8 pages link to it or name the middleware: `02.sync-routes.md`, `02.server/02.middleware.md`,
  `02.server/04.headers.md`, `04.client/00.client-overview.md`, `04.client/03.batch.md`,
  `07.devtools/02.vite.md`, `07.devtools/03.cli.md`,
  `02.runtypes/01.introduction/04.configuration.md`.
- `container/website/site-layers/mion-io/public/_redirects:78` points at the old page. Point it at the
  new one and add a line from the old page address to the new one, so links from outside keep working.

## Tests

- The moved spec files pass under their new names with no case removed.
- Go: `apigen_test.go` and `drizzle_test.go` with the new names; one case that a router exporting the old
  name is treated as having no modules route (it is just an unknown name now).
- `packages/devtools/test/cli-surface.test.ts` snapshot updated on purpose, reviewed line by line.
- A search for `FetchMetadata`, `fetchMetadata`, `FETCH_METADATA` and `fetch-metadata` over the repo
  returns only history files and the old-address line in `_redirects`.
- The end-to-end lanes in `container/pre-publish-e2e` pass: they prove a freshly built API package and
  client agree on the new names.

## Docs

- The page and the 8 pages listed in step 8.
- `container/website/AGENTS.md:82` (the naming example).
- `ts-go-runtypes/pkg/diagnostics/AGENTS.md`.
- `CHANGELOG.md`: a breaking-change entry that says to rename both imports, that the route id changes,
  and that published API packages must be rebuilt.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Error type strings: `metadata-only`, `rpc-metadata-not-found`, `metadata-load-error`,
  `metadata-cache-error`, `serialization-error`. Apps match on them.
- Diagnostic codes: `rpc-client-no-metadata-route`, `rpc-client-fetch-not-set-up`,
  `rpc-client-route-id-widened`.
- Options and flags: `getAllRemoteMethodsMaxNumber`, `apiVersionCheck`, `clientRoutes` /
  `--client-routes fetch`.
- The client store names (`MetadataStore`, `MetadataKind`, `MetadataRecord`, `StorageEngine`) and the
  internal `metadataFromServer*.ts` files. The store also holds route rows.
- Any change to what the middleware sends.

## Done when

- Both packages export only the new names, and the default route id is `mionFetchModules`.
- The compiler finds the route and the installer by the new names; generated files were regenerated, not
  edited.
- No old name is left outside history files and the one old-address redirect line.
- `CHANGELOG.md` has the breaking-change entry.
- Go tests, `pnpm test`, `pnpm run lint`, `pnpm miondevx core codegen all --check` and the end-to-end
  lanes pass.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Is the name only in TypeScript?** No. The Go compiler matches it by text in three places
  (`apimeta/tree.go:49,356`, `apimeta/clientfetch.go:15`) and writes it into a generated file
  (`cmd/gen-ts-constants/main.go:24`).
- **Is the route id derived from the export?** On the server, yes: the route key is the id. On the
  client it is a hand-written default (`fetchRemoteMethodsMetadata.ts:15`). Both must move together.
- **Do old API packages keep working?** No. The handler type name sits in their `.d.ts`
  (`apimeta/tree.go:356-384`). They must be rebuilt.
- **Do error strings and diagnostic codes have to move?** No. They are separate text. Left out on
  purpose.

## Not settled here

The planning host had no built compiler, so nothing could be run.

- The new names are the planner's pick (swap "Metadata" for "Modules", keep the rest). A different pick
  is a find and replace in step 1.
- One `metadata-only` hit in `packages/run-types` and one in Go (`pkg/constants/constants.go:265`) look
  unrelated. Not opened.
- Private apps outside the listed folders and the bench containers were not searched.
- Whether the old-address redirect line counts as keeping an old name. It is a web address, not a code
  name, so the plan keeps it.
