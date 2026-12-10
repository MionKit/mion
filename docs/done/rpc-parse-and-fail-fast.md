---
type: feature
spec: full-plan
status: done
created: 2026-12-10
---

# Adopt RunTypes `parse` in mion RPC with `parseFailFast`

## Problem

Every mion RPC route currently runs wire decoding (`restoreFromJson*` / `compactFromJson`) and validation (`validate*`) as two separate walks over the request parameters, then runs `validationErrors*` on failure (`packages/rpc-router/src/dispatch.ts:249-257, 295-369`).

`@mionjs/run-types` now compiles the fused `parse*` family (`parseCloneUnionKeys`, `parseMutate`, `parseMutateStrict`, `parseCompactUnionKeys`), which decodes and validates in a single pass and fails fast with `utl.invalid(expected)` (`Error('rt-parse-validation-error: ...')`, checked by `isParseValidationError`).

mion RPC does not yet emit `parse*` alongside route/middleware functions or use it on dispatch. In addition, the server always collects the full `RunTypeError[]` array on invalid requests even though `@mionjs/client` already validates params locally before sending.

## Plan

Keep all existing emitted functions (`validate`, `validationErrors`, `encode`, `decode`, `formatTransform`) in the build for now, add `parse` for both `params` (excluding `ctx`) and `return`, and switch server parameter handling to `parse` behind a server-only `parseFailFast` option (default `true`) that stays transparent to `@mionjs/client`.

### 1. Core tables, types, and errors (`@mionjs/core`)

- `packages/core/src/errors.ts:21-29`:
  - Keep `ValidationError = RpcError<'validation-error', ValidationErrorData>` unchanged.
  - Export `export type ParseError = RpcError<'parse-error'>;` (server fail-fast error, no `errorData`).
  - Export `export type UnexpectedParseError = RpcError<'unexpected-parse-error'>;` (client `@thrownErrors` fallback when server returns `'parse-error'` and local `typeErrors` finds 0 errors).
- `packages/core/src/constants.ts:82-111` (`PARSE_MODES`):
  Add a `parse` key to every strategy row (all 4 hashes already exist in `packages/core/src/go-generated/jitFunctionIds.generated.ts:24-31`, so no hash codegen is needed):
  - `clone`: `parse: 'parseCloneUnionKeys'`
  - `mutate`: `parse: 'parseMutate'`
  - `mutateStrict`: `parse: 'parseMutateStrict'`
  - `compact`: `parse: 'parseCompactUnionKeys'`
- `packages/core/src/runtypes/mionAdapter.ts`:
  - `MION_FN_KEYS` (lines 37-52): add `'parseCloneUnionKeys'`, `'parseMutate'`, `'parseMutateStrict'`, `'parseCompactUnionKeys'`.
  - `buildJitFnsFromMarker` (lines 213-250): fail closed if `fns[row.parse] === undefined` (matching the `validationErrors` check), resolve `parse = getRTFunction<'parseClone'>(fns[row.parse], identity as ParseFn)`, and attach `parse: resolveFn(parse as AnyFn, row.parse, label, hashes.parse)` on `json`.
- `packages/core/src/types/general.types.ts:126-159`:
  - Add `parse: MionTypeFn<ParseFn<any>>` (reusing `ParseFn` from `@mionjs/run-types`) to `JitJsonFunctions` and `parse: string` to `JitFunctionsHashes`.
- `packages/core/src/routerUtils.ts`:
  - `getJitFnHashes` (lines 110-121): include `parse: `${JIT_FUNCTION_IDS[row.parse]}_${jitHash}``.
  - `getJitFunctionsFromHash` (lines 124-155): look up `utl.getRT(hashes.parse)`, include `'parse'` in the missing-key check (lines 139-142), and populate `json.parse`.
  - `hasJitFnsForMethod` (lines 177-190): require `utl.hasRTFn(hashes.parse)`.
  - `noopJitFns` (lines 213-217): add `parse: fakeJitFn(JIT_FUNCTION_IDS.parseMutate)`.
  - Note: `packages/rpc-client/src/lib/metadataEviction.ts:24-40` (`methodRootHashes`) and `packages/rpc-router/src/lib/remoteMethods.ts:146-177` (`serializeMethodDeps`) walk `getJitFnHashes(...)`, so both automatically cover `parse` and keep bundled/fetched parity (`packages/rpc-client/test/lib/parity.ts:134-138`) intact.

### 2. Go bundled-API mirror (`ts-go-runtypes`)

- `ts-go-runtypes/pkg/compiler/resolver/apigen.go:702-737`:
  - Add `parse string` to `parseModeRow`.
  - Populate `parseModes`:
    - `"clone"`: `"parseCloneUnionKeys"`
    - `"mutate"`: `"parseMutate"`
    - `"mutateStrict"`: `"parseMutateStrict"`
    - `"compact"`: `"parseCompactUnionKeys"`
  - Append `row.parse` to both `paramsMarkerKeys()` (line 731) and `returnMarkerKeys()` (line 736), keeping the exact same family order as `MarkerSlots` so `apimeta/manifest.go:161` matches server and client manifests.
- Update `ts-go-runtypes/pkg/compiler/resolver/apigen_families_test.go:12-64` and `ts-go-runtypes/pkg/compiler/resolver/apigen_test.go:471` to include the new `parse` slot.
- Rebuild the Go binary (`pnpm miondevx go build`) and refresh `@mionjs/devtools` dist if any generated constants change.

### 3. Router marker slots and `parseFailFast` option (`@mionjs/router`)

- `packages/rpc-router/src/types/parser.ts:78-93` (`MarkerSlots`):
  - Append `ParamsFn<RouteOpts, RouterOpts, 'parse'>` to `paramsFns` (6th family key; `InjectTypeFnArgs` supports up to 12) and `ReturnFn<RouteOpts, RouterOpts, 'parse'>` to `returnFns` (5th family key).
  - `HandlerParams<H>` and `HeaderHandlerParams<H>` already drop `ctx` (and `HeadersSubset`), so `parse` excludes `ctx` automatically.
- `parseFailFast` option (server-only, default `true`):
  - `packages/rpc-router/src/types/general.ts:25-69`: add `parseFailFast: boolean` to `RouterOptions`.
  - `packages/rpc-router/src/constants.ts:10-25`: add `parseFailFast: true` to `DEFAULT_ROUTE_OPTIONS`.
  - `packages/rpc-router/src/types/remoteMethods.ts`:
    - Add flat `parseFailFast: boolean` to `RemoteMethod` (beside `alwaysRun: boolean`, lines 14-15).
    - Add `parseFailFast?: boolean` to `RouteOptionsBase` (line 47) and `MiddlewareOptionsBase` (line 57) for per-route/middleware overrides (verified under `packages/private-type-budget` with zero budget overrun).
  - **Keep `parseFailFast` server-only (do NOT add it to `RemoteMethodOpts`, `ResolvedRouteOptions`, or `PublicApi`):**
    - Avoids `CodeApiMetaOptionWidened` diagnostics when users pass runtime booleans such as `parseFailFast: isProd`.
    - Keeps zero type-budget impact on `PublicApi` / `ClientRoutes` and avoids leaking an unknown option into `clientRowView.ts` / `parity.ts`.
  - `packages/rpc-router/src/router.ts:527-552, 610-631` (`getExecutableFromMiddleware` / `getExecutableFromRoute`):
    - Destructure `parseFailFast` out of `middleware.options` / `route.options` before spreading `...restOptions` into `executable.options`, so it never leaks into `getSerializableMethod` (`packages/rpc-router/src/lib/remoteMethods.ts:83-85`).
    - Set flat `executable.parseFailFast = optionParseFailFast ?? routerOptions.parseFailFast`.

### 4. Server dispatch with `parse` and `parseFailFast` (`packages/rpc-router/src/dispatch.ts`)

- `runRouteOrMiddleware` and `runHeadersMiddleware`:
  Replace the two-step decode + validate call with a single `parseBodyParamsOrThrow(request, executable)` helper:
  1. Own-key lookup on `request.body`:
     - If `!rawParams`: if `executable.paramsCount === 0`, return `EMPTY_PARAMS` directly; otherwise validate `EMPTY_PARAMS` directly via `validateParametersOrThrow(EMPTY_PARAMS, executable)` and return `EMPTY_PARAMS` without calling `parse` (so `fixedTuples` wire-length checks never reject omitted all-optional handlers and frozen `EMPTY_PARAMS` is never passed to `parseMutate`).
     - If `!Array.isArray(rawParams)`: throw the existing `'serialization-error'` (`params must be an array`).
  2. **Routes with active `sanitizeParams`** (`executable.options.sanitizeParams && executable.paramsJitFns.formatTransform && !executable.paramsJitFns.formatTransform.isNoop`):
     - Format transforms (`trim`, `uppercase`, etc.) are not yet folded into `parse` and must run after decode and before validation. Run `decodeBodyParamsOrThrow` -> `formatTransform.fn` -> `validateParametersOrThrow`, throwing `ParseError` when `executable.parseFailFast` is `true` vs `ValidationError` (with `typeErrors`) when `false`.
  3. **Mapped batch targets (`inputFrom`)** (`packages/rpc-router/src/batches.ts`, `guardMappedTarget`):
     - `createMappingHandler` writes live JS values (including `Date`, `Map`, `Set`, `bigint`) into `ctx.request.body[toId]` before the target runs, while `parse` rejects live non-string `Date`/`bigint`/`URL` values.
     - Mark the guarded copy in `guardMappedTarget` with `hasMappedParams: true` and route `hasMappedParams` targets through `decodeBodyParamsOrThrow` -> `validateParametersOrThrow`, honoring `executable.parseFailFast` for the error shape.
  4. **Standard path (no active `sanitizeParams`, no live mapped params):**
     - `parse.isNoop`: return `rawParams`.
     - If `executable.parseFailFast` is `true` (default):
       - Call `const parsed = executable.paramsJitFns.json.parse.fn(rawParams);`, write `(body as Mutable<MionRequest['body']>)[executable.id] = parsed;`, return `parsed`.
       - In `catch (err)`:
         - `isStackOverflow(err)` -> throw `nestingTooDeep(executable, err)`.
         - `isParseValidationError(err)` -> throw `new FatalError<'parse-error'>({statusCode: StatusCodes.UNEXPECTED_ERROR, type: 'parse-error', publicMessage: \`Invalid params in '${executable.id}', validation failed.\`, originalError: err})`.
         - Any other error -> existing `'serialization-error'` handling (preserving `UNSAFE_PROPERTY_NAME_MESSAGE` passthrough).
     - If `executable.parseFailFast` is `false`:
       - For `clone` / `compact` (input is never mutated by `parse`): run `parse.fn(rawParams)` on the hot path; on `isParseValidationError(err)`, decode with `decodeBodyParamsOrThrow` and collect `typeErrors.fn(decoded)` -> throw `ValidationError` (`type: 'validation-error', errorData: {typeErrors}`), or `'serialization-error'` if post-decode `typeErrors` is empty (e.g. keyed object sent to a `compact` route).
       - For `mutate` / `mutateStrict`: `parseMutate` mutates earlier fields in place before throwing on a later field, so re-running `restoreFromJsonMutate` on `rawParams` in `catch` is unsafe. Run `decodeBodyParamsOrThrow` -> `validateParametersOrThrow` (throwing `ValidationError` with `typeErrors`) instead.
- `validateHeaderParamsOrThrow`:
  - When `!executable.headersParam.jitFns.isType.fn(headers)`:
    - If `executable.parseFailFast` is `true`: throw `FatalError<'parse-error'>` (skipping `typeErrors.fn`).
    - If `executable.parseFailFast` is `false`: throw `FatalError<'validation-error', ValidationErrorData>` with `typeErrors` (current behavior).

### 5. Transparent client handling (`@mionjs/client`)

Client `.call()`, `batch()`, `.typeErrors()`, and middleware listeners keep their exact current return values and types (`ValidationError` stays the typed param error; client still validates fully before sending).

- `packages/rpc-client/src/middlewares/fetchMetadata.ts`:
  - `failedOnWire`: add `type === 'parse-error'` and `type === 'unexpected-parse-error'` alongside `'validation-error'`.
  - `noteRefusal`: add `error.type !== 'parse-error'` alongside `'validation-error'`.
- `packages/rpc-client/src/dispatch.ts` (`resolveSubRequests` + `getMiddlewareSubRequests`):
  - When `thrownError.type === 'parse-error'` (after any metadata resend already happened):
    - Call `resolveServerParseError(context, id, subRequest, thrownError)` in `packages/rpc-client/src/lib/validation.ts`:
      - If `subRequest?.mappings && subRequest.mappings.length > 0`, return `UnexpectedParseError` immediately (local params hold `null` placeholders for server-computed `inputFrom` values).
      - Resolve `method = useMethodFns(id)` inside the `try` block (returning `UnexpectedParseError` if absent or throwing).
      - Collect local `typeErrors: RunTypeError[]`:
        - For a `headersMiddleware` (`method.type === HandlerType.headersMiddleware && method.headersParam`): merge `context.options.fetchOptions?.headers` with any non-null headers from `subRequest?.params?.[0]` (case-insensitively matched against `method.headersParam.headerNames`), check via `method.headersParam.jitFns.typeErrors.fn(...)`, plus body params (`subRequest?.params?.slice(1) ?? []`) via `method.paramsJitFns.typeErrors.fn(...)`.
        - For body params on routes and middlewares: if `method.options?.sanitizeParams` is active and `!isSanitizedParams(subRequest.params)`, deep-clone and apply `formatTransform.fn` before `typeErrors.fn` (never mutating caller params and never double-sanitizing).
      - If `typeErrors.length > 0`:
        - Return `ValidationError` (`type: 'validation-error', statusCode: thrownError.statusCode, publicMessage: thrownError.publicMessage, errorData: {typeErrors}`).
        - `resolveSubRequests` puts it at its path via `setResponseValue(response, id, effectiveError)` and records `errors.set(id, effectiveError)`. After metadata resends settle, `getMiddlewareSubRequests(context, errors)` synthesizes a middleware target for any non-thrown middleware error without an `onRequest` subrequest so `onError('validation-error', ...)` fires consistently with R3 without corrupting `context.subRequestList` across resends.
      - If `typeErrors.length === 0` (impossible under normal matched client/server; only reachable via drift or server-computed `inputFrom`):
        - Return `UnexpectedParseError` (`type: 'unexpected-parse-error'`) and record it in `@thrownErrors` via `setThrownError(context, id, effectiveError, errors)`.
- Client return values (`packages/rpc-client/src/lib/serializer.ts` + `packages/rpc-client/src/dispatch.ts`):
  - When `validateServerResponses` is `false` (default): keep calling `method.returnJitFns.json.decode.fn(returnValue)`.
  - When `validateServerResponses` is `true`:
    - For `clone` / `compact` returns (and after the existing `isRpcError` intercept): use `method.returnJitFns.json.parse.fn(returnValue)` on the hot path and record `validatedIds?.add(method.id)` to skip a second validation walk; if `isParseValidationError(err)`, decode + run `returnJitFns.typeErrors.fn` and report `'response-validation-error'` with `errorData: {typeErrors}` (omitting `errorData` if `typeErrors` is empty on a wire-shape mismatch) in `@thrownErrors` (preserving contract R7, not `'deserialization-error'`).
    - Exclude client-side `'response-validation-error'` from `mayHaveStopped` in `resolveSubRequests` so a failing middleware return never suppresses a missing-route-answer check.
    - For `mutate` returns (or `HeadersSubset` / missing response slots): keep the existing `decode` + `getResponseError` path so `parseMutate` never half-mutates before error collection.

## Tests

- **Go (`ts-go-runtypes`):**
  - Update `pkg/compiler/resolver/apigen_families_test.go` and `pkg/compiler/resolver/apigen_test.go` for the added `parse` key on params and return.
  - Keep marker test coverage paired (both static and reflection `getRunTypeId` shapes if any marker test is added).
- **Core (`packages/core/test/`):**
  - `parser.spec.ts`: assert `PARSE_MODES` includes distinct `parse` families for all 4 strategies.
  - `constants.jitFunctionIds.spec.ts`: already verifies every `PARSE_MODES` family exists in `JIT_FUNCTION_IDS`.
  - `runtypes/mionAdapter.spec.ts`: update synthetic tuple tests (`fakeRoute`, `fakeCompactRoute`, `buildJitFnsFromMarker`) to include `parse` entries and add a fail-closed test when `parse` is missing.
- **Router (`packages/rpc-router/test/`):**
  - New `parseFailFast` test block in `dispatch.spec.ts`:
    - Default (`parseFailFast: true`): returns `type: 'parse-error'` with no `errorData` across `clone`, `mutate`, `mutateStrict`, `compact`, headers middleware, missing body, and `sanitizeParams`.
    - `parseFailFast: false` (router-wide and per-route/middleware override): returns `type: 'validation-error'` with full `errorData.typeErrors` across all 4 strategies (including `mutate`/`mutateStrict` multi-field failures with `Date`/`Map` fields so half-mutation fallback is verified).
    - Decode errors (`__proto__`, invalid URL, non-array params) still return `'serialization-error'`; stack overflow still returns `'request-nesting-too-deep'`.
    - `parsedBody` with live `Date` instance rejects with `'parse-error'` because `parse` expects JSON wire values.
  - `batches.spec.ts`: batch `inputFrom` passing live `Date`/`Map`/`bigint` into a mapped target succeeds under `parseFailFast: true` and `false`, and invalid mapped values respect `parseFailFast`.
  - `lib/remoteMethods.spec.ts`: `headersParam` strips `jitFns` and `serializeMethodDeps` emits `headersParam` `isType` + `typeErrors` hashes.
  - Update existing raw-dispatch tests that expect `validation-error` + `typeErrors` on default routers (`dispatch.spec.ts`, `lib/formats.spec.ts`, `lib/headers.spec.ts`, `parser.spec.ts`, `mionRouter.spec.ts`, `security.spec.ts`, `middlewares/fetchMetadata.spec.ts`) to assert `'parse-error'` on default routers and keep full `typeErrors` assertions under `{parseFailFast: false}`.
- **Platform adapters (all 7 packages):**
  - Update raw HTTP invalid-param expectations in `platform-node`, `platform-uws`, `platform-bun`, `platform-aws`, `platform-gcloud`, `platform-vercel` (3 specs), and `platform-cloudflare` (2 specs, plus `parseFailFast: false` on `test-server-cloudflare-storage.ts` for refined `minLength` checks).
- **Client (`packages/rpc-client/test/`):**
  - `errorDispatch.spec.ts`:
    - Server returns `'parse-error'` (with `validateParams: false`, cold-cache optimistic call, `sanitizeParams` both sanitized and unsanitized, and missing auth header): client runs local `typeErrors` and delivers a normal `ValidationError` (`type: 'validation-error'`, populated `errorData.typeErrors`) to `.call()`, `batch()`, and middleware `.onError('validation-error', ...)`.
    - Server returns `'parse-error'` when client local `typeErrors` returns `[]` or on mapped batch targets: routed to `response['@thrownErrors']` with `type: 'unexpected-parse-error'` and clear `publicMessage`, no listener fires, route error slot is `undefined`.
    - `validateServerResponses: true` with `clone`, `compact` (valid, invalid, keyed-object mismatch), and `mutate` (valid, invalid) returns, plus middleware invalid answer not suppressing missing route answer check.
  - `lib/validation.spec.ts`: `resolveServerParseError` unit tests for `headersMiddleware` with body params, `headers: null` guard, and `fetchOptions.headers` case-insensitive merge.
  - `middlewares/fetchMetadata.spec.ts`: `'parse-error'` triggers stale-metadata resend and `fixedTuples` form fallback.
  - `lib/metadataCache.spec.ts`: include `hashes.parse` in synthetic cached `deps`.
- **Type budget (`packages/private-type-budget`):**
  - Verified `modelPipeline.compile.test.ts`, `laneComparison.compile.test.ts`, and `routerOptionKeys.test.ts` all pass with per-route `parseFailFast` enabled.
- **Dispatch benchmark (`packages/rpc-router/src/routes/dispatch.bench.ts`):**
  - Run to confirm single-pass `parse` performance on valid requests.

## Docs

- `container/website/content/01.rpc/02.server/06.validation.md`:
  - Existing section "Automatic Validation" / "Validation Errors": document that the server uses single-pass `parse` and fails fast by default with `parse-error` (`parseFailFast: true`), while `@mionjs/client` still surfaces full `ValidationError` (`typeErrors`) transparently.
  - Add a short section or table entry for `parseFailFast: false` (router-wide and per-route/middleware) for non-mion callers or forms that need full server-side `typeErrors`.
- `container/website/content/01.rpc/02.server/05.error-handling.md`:
  - Existing section "Throwing Errors (Discouraged)": mention `parse-error` alongside `validation-error` as router-thrown validation errors.
- `container/website/content/01.rpc/04.client/02.error-handling.md`:
  - Existing section "The Result Pattern": brief note that server fail-fast `parse-error` is upgraded to `ValidationError` locally (and falls back to `unexpected-parse-error` in `@thrownErrors` only if local validation cannot reproduce it).
- Update `packages/private-examples/src/router/validation-error-example.ts` and add `packages/private-examples/src/router/parse-fail-fast-example.routes.ts`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

- Extend `packages/private-test-router-fuzz/test/fuzz/security/` (`sechttp` lane, run via `pnpm miondevx core fuzz sechttp --quick`):
  - Add an oracle asserting that for arbitrary hostile JSON inputs across `clone`, `mutate`, `mutateStrict`, and `compact`, a route with `parseFailFast: true` accepts/rejects the exact same inputs as `parseFailFast: false` (and never leaks raw engine errors or crashes on half-mutated inputs or frozen `EMPTY_PARAMS`), returning `'parse-error'` when `parseFailFast: true` and `'validation-error'` with non-empty `typeErrors` when `parseFailFast: false`.

## Out of scope

- Removing `restoreFromJson*`, `validate*`, or `validationErrors*` from server or client bundles (kept for now for client pre-validation, `.typeErrors()`, `parseFailFast: false`, `sanitizeParams`, and `mionFetchMetadata`).
- Integrating format transforms (`trim`, `uppercase`, `lowercase`, `stripSeparators`, etc.) directly into RunTypes `parse` (tracked separately; until then, routes with active `sanitizeParams` transforms stay on `decode` -> `formatTransform` -> `validate`).
- Changing `@mionjs/client`'s default `validateServerResponses: false` behavior.

## Shipped adjustments

- **Router (`@mionjs/router`):**
  - `packages/rpc-router/src/lib/remoteMethods.ts`: stripped `jitFns` from serialized `headersParam` (matching `headersReturn`) and serialized `headersParam` `isType` + `typeErrors` deps in `serializeMethodDeps` so `fetchMetadata` clients can validate headers locally just like bundled clients.
  - `packages/rpc-router/src/dispatch.ts`: under `parseFailFast: false` on `clone`/`compact`, if `parse` rejects a wire-shape mismatch (e.g. a keyed object sent to a `compact` route) and post-decode `typeErrors` returns `[]`, throws `'serialization-error'` instead of emitting an empty `ValidationError`.
  - `packages/rpc-router/src/dispatch.ts`: `parsedBody` passed directly to `dispatchRoute` must hold JSON wire values (ISO strings, not live `Date` instances) because `parse` enforces wire types.
- **Client (`@mionjs/client`):**
  - `packages/rpc-client/src/dispatch.ts`: `getMiddlewareSubRequests(context, errors)` synthesizes middleware targets only after `resendsForMetadata` settles, so middleware `onError('validation-error', ...)` fires without polluting `context.subRequestList` across metadata resends.
  - `packages/rpc-client/test/client.spec.ts`: optimistic keyed object on a `compact` route is refused by strict `parseCompactUnionKeys` on round trip 1 and retried in positional compact form on round trip 2.
- **Fuzzing (`packages/private-test-router-fuzz`):**
  - Added the `SH-PARSE-PARITY` lane in `test/fuzz/security/httpFuzzRunner.ts` and `httpFuzz.integration.test.ts` verifying accept/reject, success output, and error-shape parity between `parseFailFast: true` and `false` across all 4 strategies (`clone`, `mutate`, `mutateStrict`, `compact`), with forged negative controls.

## Done when

- All 4 parser strategies emit `parse` for route/middleware params (no `ctx`) and return in both server markers and Go bundled API (`apigen.go`).
- Server dispatch uses `parse` with `parseFailFast` defaulting to `true` (returning `ParseError`), supports `parseFailFast: false` (returning `ValidationError` with full `typeErrors`), supports router-wide and per-route/middleware overrides, handles `sanitizeParams` and batch `inputFrom` cleanly, and passes `private-type-budget`.
- `@mionjs/client` transparently upgrades server `'parse-error'` into `ValidationError` via local `typeErrors` (and routes zero-error mismatches to `@thrownErrors` as `'unexpected-parse-error'`), with `useFetchMetadata` retrying on `'parse-error'` and `validateServerResponses: true` using `return.parse` on `clone`/`compact`.
- Go tests, core/router/client/platform/devtools tests, `sechttp` `SH-PARSE-PARITY` fuzz oracle, `pnpm run lint`, and `pnpm run check-format` all pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
