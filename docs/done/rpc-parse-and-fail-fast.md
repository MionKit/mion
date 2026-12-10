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
  - `buildJitFnsFromMarker` (lines 213-250): fail closed if `fns[row.parse] === undefined` (matching the `validationErrors` check at lines 223-228), resolve `parse = getRTFunction<'parseClone'>(fns[row.parse], identity as ParseFn)`, and attach `parse: resolveFn(parse as AnyFn, row.parse, label, hashes.parse)` on `json` (or top-level `JitCompiledFunctions`).
- `packages/core/src/types/general.types.ts:126-159`:
  - Add `export type JsonParseValueFn = (value: JSONValue) => any;` (or `ParseValueFn`).
  - Add `parse: MionTypeFn<JsonParseValueFn>` to `JitJsonFunctions` (lines 127-131) and `parse: string` to `JitFunctionsHashes` (lines 142-148).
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
    - Add `parseFailFast?: boolean` to `RouteOptionsBase` (line 47) and `MiddlewareOptionsBase` (line 57) for per-route/middleware overrides.
    - Check `packages/private-type-budget` (`modelPipeline.compile.test.ts` step 4). If per-route `parseFailFast?: boolean` (or the extra `MarkerSlots` keys) pushes step 4 over budget, fall back to `RouterOptions`-only for `parseFailFast` and document any remaining `MarkerSlots` cost.
  - **Keep `parseFailFast` server-only (do NOT add it to `RemoteMethodOpts`, `ResolvedRouteOptions`, or `PublicApi`):**
    - Avoids `CodeApiMetaOptionWidened` diagnostics when users pass runtime booleans such as `parseFailFast: isProd`.
    - Keeps zero type-budget impact on `PublicApi` / `ClientRoutes` and avoids leaking an unknown option into `clientRowView.ts` / `parity.ts`.
  - `packages/rpc-router/src/router.ts:527-552, 610-631` (`getExecutableFromMiddleware` / `getExecutableFromRoute`):
    - Destructure `parseFailFast` out of `middleware.options` / `route.options` before spreading `...restOptions` into `executable.options`, so it never leaks into `getSerializableMethod` (`packages/rpc-router/src/lib/remoteMethods.ts:83-85`).
    - Set flat `executable.parseFailFast = optionParseFailFast ?? routerOptions.parseFailFast`.

### 4. Server dispatch with `parse` and `parseFailFast` (`packages/rpc-router/src/dispatch.ts`)

- `runRouteOrMiddleware` (lines 249-257) and `runHeadersMiddleware` (lines 230-247):
  Replace the two-step decode + validate call with a single `parseBodyParamsOrThrow(request, executable)` helper:
  1. Own-key lookup on `request.body`:
     - If `!params`: if `executable.paramsCount === 0`, return `EMPTY_PARAMS` directly (avoids calling `parse` on empty routes); otherwise pass a fresh `[]` (never the frozen `EMPTY_PARAMS` sentinel, which `parseMutate` could attempt to mutate on optional params).
     - If `!Array.isArray(params)`: throw the existing `'serialization-error'` (`params must be an array`, lines 303-309).
  2. **Routes with active `sanitizeParams`** (`executable.options.sanitizeParams && executable.paramsJitFns.formatTransform && !executable.paramsJitFns.formatTransform.isNoop`):
     - Format transforms (`trim`, `uppercase`, etc.) are not yet folded into `parse` and must run after decode and before validation. Keep the `deserializeBodyParamsOrThrow` -> `sanitizeParams` -> `validateParametersOrThrow` path for these routes, and have `validateParametersOrThrow` throw `ParseError` when `executable.parseFailFast` is `true` vs `ValidationError` (with `typeErrors`) when `false`.
  3. **Mapped batch targets (`inputFrom`)** (`packages/rpc-router/src/batches.ts:330-344, 415-426`):
     - `createMappingHandler` writes live JS values (including `Date`, `Map`, `Set`, `bigint`) into `ctx.request.body[toId]` before the target runs, while `parse` rejects live non-string `Date`/`bigint`/`URL` values.
     - Mark the guarded copy in `guardMappedTarget` (`batches.ts:332`) with a flag (e.g. `hasMappedParams: true`), and verify whether `decode -> validate` handles live mapped values or if `parse` breaks on them; route `hasMappedParams` targets through the safe path while still honoring `executable.parseFailFast` for the error shape.
  4. **Standard path (no active `sanitizeParams`, no live mapped params):**
     - `parse.isNoop`: return `params`.
     - If `executable.parseFailFast` is `true` (default):
       - Call `const parsed = executable.paramsJitFns.json.parse.fn(params);`, write `(body as Mutable<MionRequest['body']>)[executable.id] = parsed;`, return `parsed`.
       - In `catch (e)`:
         - `isStackOverflow(e)` -> throw `nestingTooDeep(executable, e)`.
         - `isParseValidationError(e)` -> throw `new FatalError<'parse-error'>({statusCode: StatusCodes.UNEXPECTED_ERROR, type: 'parse-error', publicMessage: \`Invalid params in '${executable.id}', validation failed.\`, originalError: e})`.
         - Any other error -> existing `'serialization-error'` handling (preserving `UNSAFE_PROPERTY_NAME_MESSAGE` passthrough).
     - If `executable.parseFailFast` is `false`:
       - For `clone` / `compact` (input is never mutated by `parse`): run `parse.fn(params)` on the hot path; on `isParseValidationError(e)`, decode with `decode.fn(params)` (if `!decode.isNoop`) and collect `typeErrors.fn(decoded)` -> throw `ValidationError` (`type: 'validation-error', errorData: {typeErrors}`).
       - For `mutate` / `mutateStrict`: `parseMutate` mutates earlier fields in place before throwing on a later field, so re-running `restoreFromJsonMutate` on `params` in `catch` is unsafe. Run `deserializeBodyParamsOrThrow` -> `validateParametersOrThrow` (throwing `ValidationError` with `typeErrors`) instead.
- `validateHeaderParamsOrThrow` (lines 371-383):
  - When `!executable.headersParam.jitFns.isType.fn(headers)`:
    - If `executable.parseFailFast` is `true`: throw `FatalError<'parse-error'>` (skipping `typeErrors.fn`).
    - If `executable.parseFailFast` is `false`: throw `FatalError<'validation-error', ValidationErrorData>` with `typeErrors` (current behavior).

### 5. Transparent client handling (`@mionjs/client`)

Client `.call()`, `batch()`, `.typeErrors()`, and middleware listeners keep their exact current return values and types (`ValidationError` stays the typed param error; client still validates fully before sending).

- `packages/rpc-client/src/middlewares/fetchMetadata.ts`:
  - `failedOnWire` (line 39): add `type === 'parse-error'` alongside `'validation-error'`.
  - `noteRefusal` (line 62): add `error.type !== 'parse-error'` alongside `'validation-error'`.
- `packages/rpc-client/src/dispatch.ts` (`resolveSubRequests`, lines 280-289):
  - When `thrownError.type === 'parse-error'` (after any metadata resend already happened):
    - Call a new helper `resolveServerParseError(context, id, subRequest, thrownError)` in `packages/rpc-client/src/lib/validation.ts`:
      - Look up `method = getMethod(id)`. If absent, return an untyped `UnexpectedParseError`.
      - Collect local `typeErrors: RunTypeError[]`:
        - For a `headersMiddleware` (`method.type === HandlerType.headersMiddleware && method.headersParam`): check header param (`subRequest?.params?.[0] ?? trustedHeadersSubset({})`) via `method.headersParam.jitFns.typeErrors.fn(...)`, plus body params (`subRequest?.params?.slice(1) ?? []`) via `method.paramsJitFns.typeErrors.fn(...)` (sanitizing a copy first if `method.options?.sanitizeParams && context.options.sanitizeParams` and the request was optimistic / skipped local sanitize).
        - For a route or regular middleware: check `subRequest?.params ?? []` via `method.paramsJitFns.typeErrors.fn(...)` (sanitizing a copy first when needed).
      - If `typeErrors.length > 0`:
        - Build `ValidationError` (`type: 'validation-error', statusCode: thrownError.statusCode, publicMessage: thrownError.publicMessage, errorData: {typeErrors}`).
        - Update `subRequest.error`, put it in `response` via `setResponseValue(response, id, validationError)`, and record `errors.set(id, validationError)` so middleware `.onError('validation-error', ...)`, `.call()`, and `batch()` see the exact `ValidationError`.
      - If `typeErrors.length === 0` (impossible under normal matched client/server; only reachable via drift or server-computed `inputFrom`):
        - Build `new RpcError<'unexpected-parse-error'>({type: 'unexpected-parse-error', statusCode: thrownError.statusCode, publicMessage: \`Server rejected params for '${id}' with a parse error that local validation did not reproduce.\`})` and record it in `@thrownErrors` via `setThrownError(context, id, unexpectedErr, errors)`.
- Client return values (`packages/rpc-client/src/lib/serializer.ts:216-224` + `packages/rpc-client/src/dispatch.ts:291-315`):
  - When `validateServerResponses` is `false` (default): keep calling `method.returnJitFns.json.decode.fn(returnValue)`.
  - When `validateServerResponses` is `true`:
    - For `clone` / `compact` returns (and after the existing `isRpcError` intercept): use `method.returnJitFns.json.parse.fn(returnValue)` on the hot path; if `isParseValidationError(err)`, decode + run `returnJitFns.typeErrors.fn` and report `'response-validation-error'` with `errorData: {typeErrors}` in `@thrownErrors` (preserving contract R7, not `'deserialization-error'`).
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
    - Batch `inputFrom` passing `Date`/`Map`/`bigint` into a mapped target succeeds under `parseFailFast: true` and `false`.
  - Update existing raw-dispatch tests that expect `validation-error` + `typeErrors` on default routers (`dispatch.spec.ts`, `lib/formats.spec.ts`, `lib/headers.spec.ts`, `parser.spec.ts`, `mionRouter.spec.ts`, `security.spec.ts`, `middlewares/fetchMetadata.spec.ts`) to assert `'parse-error'` on default routers and keep full `typeErrors` assertions under `{parseFailFast: false}`.
- **Platform adapters (all 7 packages):**
  - Update raw HTTP invalid-param expectations in `platform-node`, `platform-uws`, `platform-bun`, `platform-aws`, `platform-gcloud`, `platform-vercel` (3 specs), and `platform-cloudflare` (3 specs) for default `parseFailFast: true` (`parse-error`) and keep a `parseFailFast: false` check where appropriate.
- **Client (`packages/rpc-client/test/`):**
  - `errorDispatch.spec.ts`:
    - Server returns `'parse-error'` (with `validateParams: false`, optimistic call, and missing auth header): client runs local `typeErrors` and delivers a normal `ValidationError` (`type: 'validation-error'`, populated `errorData.typeErrors`) to `.call()`, `batch()`, and middleware `.onError('validation-error', ...)`.
    - Server returns `'parse-error'` when client local `typeErrors` returns `[]` (simulated via `withServerAnswer`): routed to `response['@thrownErrors']` with `type: 'unexpected-parse-error'` and clear `publicMessage`, no listener fires, route error slot is `undefined`.
    - `validateServerResponses: true` with `clone`/`compact`/`mutate` returns still reports `'response-validation-error'` with `typeErrors` in `@thrownErrors`.
  - `middlewares/fetchMetadata.spec.ts`: `'parse-error'` triggers stale-metadata resend and `fixedTuples` form fallback.
  - `lib/metadataCache.spec.ts`: include `hashes.parse` in synthetic cached `deps`.
- **Type budget (`packages/private-type-budget`):**
  - Run `modelPipeline.compile.test.ts`, `laneComparison.compile.test.ts`, and `routerOptionKeys.test.ts` to verify budgets stay green (and fall back to router-wide-only `parseFailFast` if per-route exceeds budget).
- **Dispatch benchmark (`packages/rpc-router/src/routes/dispatch.bench.ts`):**
  - Run before/after to confirm the single-pass `parse` speedup on valid requests.

## Docs

- `container/website/content/01.rpc/02.server/06.validation.md`:
  - Existing section "Automatic Validation" / "Validation Errors": document that the server uses single-pass `parse` and fails fast by default with `parse-error` (`parseFailFast: true`), while `@mionjs/client` still surfaces full `ValidationError` (`typeErrors`) transparently.
  - Add a short section or table entry for `parseFailFast: false` (router-wide and per-route/middleware) for non-mion callers or forms that need full server-side `typeErrors`.
- `container/website/content/01.rpc/02.server/05.error-handling.md`:
  - Existing section "Throwing Errors (Discouraged)": mention `parse-error` alongside `validation-error` as router-thrown validation errors.
- `container/website/content/01.rpc/04.client/02.error-handling.md`:
  - Existing section "The Result Pattern": brief note that server fail-fast `parse-error` is upgraded to `ValidationError` locally (and falls back to `unexpected-parse-error` in `@thrownErrors` only if local validation cannot reproduce it).
- Update `packages/private-examples/src/router/validation-error-example.ts` if needed to show `parseFailFast: false`.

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
- **Client (`@mionjs/client`):**
  - `packages/rpc-client/src/dispatch.ts`: when a middleware without an `onRequest` hook receives a typed `ValidationError` (including upgraded `'parse-error'`), adds a resolved middleware subrequest so its `onError('validation-error', ...)` listeners fire consistently with R3.
  - `packages/rpc-client/test/client.spec.ts`: optimistic keyed object on a `compact` route is refused by strict `parseCompactUnionKeys` on round trip 1 and retried in positional compact form on round trip 2.
- **Fuzzing (`packages/private-test-router-fuzz`):**
  - Added the `SH-PARSE-PARITY` lane in `test/fuzz/security/httpFuzzRunner.ts` and `httpFuzz.integration.test.ts` verifying accept/reject, success output, and error-shape parity between `parseFailFast: true` and `false` across all 4 strategies (`clone`, `mutate`, `mutateStrict`, `compact`), with forged negative controls.

## Done when

- All 4 parser strategies emit `parse` for route/middleware params (no `ctx`) and return in both server markers and Go bundled API (`apigen.go`).
- Server dispatch uses `parse` with `parseFailFast` defaulting to `true` (returning `ParseError`), supports `parseFailFast: false` (returning `ValidationError` with full `typeErrors`), supports router-wide and per-route/middleware overrides, handles `sanitizeParams` and batch `inputFrom` cleanly, and passes `private-type-budget`.
- `@mionjs/client` transparently upgrades server `'parse-error'` into `ValidationError` via local `typeErrors` (and routes zero-error mismatches to `@thrownErrors` as `'unexpected-parse-error'`), with `useFetchMetadata` retrying on `'parse-error'` and `validateServerResponses: true` using `return.parse` on `clone`/`compact`.
- Go tests, core/router/client/platform/devtools tests, `sechttp` `SH-PARSE-PARITY` fuzz oracle, `pnpm run lint`, and `pnpm run check-format` all pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
