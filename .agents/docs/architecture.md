# Architecture invariants

Load-bearing pipeline rules. Read before touching markers, rewrites, caches, validators / decoders or the router.

## Markers and rewrites

- Marker self-import: marker package's own tests import `@mionjs/run-types` → must resolve to `src/` (not `dist/`)
  via a `source` export condition on BOTH vitest and tsgo.
  Drop either → dev tests break when `dist/` is stale or missing.
- Rewrites use UTF-8 byte offsets, converted via `makeByteToChar` before indexing.
  Applied through an in-house `EditBuffer`, a Go ⇄ JS twin.
- Two wire modes (`transformMode: 'go' | 'edits'`) byte-identical by construction, pinned by a mode-parity corpus.
- Two markers: `InjectRunTypeId<T>` (injects typeId) drives the reflection cache.
  `InjectTypeFnArgs<T, Fn>` (injects typeId + opaque 4-char fnHash) drives per-family caches.
- Caches are demand-driven: hold ONLY the types their own call sites demand.
  A `getRunTypeId`-only file emits ZERO function-cache entries.

## Validate contract: serializable data only

- Validators / decoders operate on the JSON-shaped projection of `T`.
- Non-serialisable members (functions, symbols) drop with a build-time **Info** (hidden unless `levels: 'all'`).
  Decoders return `DataOnly<T>`.
- A `get` / `set` member is a prop in every family, on any shape a mapped type copies it to. JS lists neither, so
  a strict key count only holds on a plain object (`v.constructor === Object`, else key names), and clone never
  counts keys. Mutate works on a copy and a format skips a no-setter member, emitted only for a type naming one.
- `any` / `unknown` the author wrote ARE data, kept for third-party types: accepted at every position in every
  family (a required member only needs its key). An Info at a root, never an error.
- `any` from an unresolved name, import or lib = RuntimeError: `marker-any-from-unresolved-import`,
  `marker-any-from-unresolved-name`, `marker-temporal-lib-missing`, `config-lib-missing-base`.
- Pinned by: `TestNestedDiagCorpus` tests (diagnostics), `writtenAnyUnknown.test.ts` (runtime).
- **Info** = expected drop, fine. **Error** = will throw at runtime, build must fail.

## Decode before validate

- Validation runs on the restored value → the decoder guards the wire shape.
- A JSON restore arm converts only the exact wire form (a Date from a string, a bigint from a whole-number string,
  a Map/Set from an array). Anything else is left for validate.
- Kinds that convert: `reflection.MustValidateJson` (`ts-go-runtypes/pkg/reflection/must_validate_json.go`).
- Arm shipped without its guard → a Go test + the `GC-GUARD` generated-code oracle fail.
- Rule details: [typefunctions/AGENTS.md](../../ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md).

## Request pipeline

- `@mionjs/router` executes typed handlers declared through the helpers `createMionRouter(opts)` returns
  (`mion.route()` / `mion.middleware()`). Rules: [rpc-router/AGENTS.md](../../packages/rpc-router/AGENTS.md).
- Router uses the compiled validators/serializers the runtypes caches provide (via `@mionjs/core`'s reflection
  adapter). `platform-*` adapters wrap the router per runtime.
- `@mionjs/client` calls routes with the same compiled functions serialized into the client bundle
  → `@mionjs/devtools` rejects `emitMode: 'functions'`.
- `emitMode: 'ts'` = `both` plus types. Code string byte-identical to `both`. Stripped factory = the `both` one up to
  the `normalize()` list in `packages/devtools/test/helpers/typedEmit.ts` (`_` renames, `.ts` paths, …).
  Gate: the `typedemit` fuzz lane (TE1 strip parity) + `compile-cli-ts.test.ts`.
- `emitMode: 'static'`: plain typed functions, no `any` / `unknown` anywhere. A mion error's `errorData` defaults
  to `undefined` (no data), so a static build leaves it out. One exception: the `AnyRpcError` catch-all
  (`RpcError<string, unknown>`) sends its errorData untyped, like Node, only at a thrown errors slot root
  (`AnyRpcError` or `Record<string, AnyRpcError>`, outside every route helper slot), encoder side only, or at the
  return slot of a route `@mionjs/router` declares (`mion@thrownErrors`, `mion@platformError`), reader too. Anywhere
  else, and untyped errorData on any other error, is refused (`static-data-untyped`), so a route's fast path never
  holds `unknown`. Pinned by `TestStaticEmit_ThrownErrorsSlot` + `TestStaticEmit_CatchAllOutsideTheSlot`.
  The user opts in to untyped code by downgrading `static-data-untyped` (a RuntimeError): the untyped type's
  functions pass the member through and its parse target reads it as `unknown` (`object` as itself); other types
  stay typed.
  Pinned by `TestStaticEmit_UntypedOptIn` + `TestStaticEmit_UntypedEdges`.
  Writes no tuple, no code string, no registry. Other modes' encoders and both wire modes stay untouched.
  Its JSON: route params as an object keyed by position (`TP_<id>` / `W_<id>`), union envelopes as `{i: '<index>', v}`
  (string index: scriptc's fast parser takes no tuple and no number discriminant), Map entries as `{k, v}`. Other
  builds' router and generated decoders read both forms, the second one only off the tuple path. Pinned by
  `TestWireType_StaticObjectForms`. A static build gives each route params tuple its own id (`Cache.ParamsTwin`), so a
  user's tuple of the same shape keeps its tuple form; other builds keep one shared id. Pinned by `*_ParamsTwin`.
  Gate: the SE rules of the `typedemit` fuzz lane + `static-emit.test.ts` (+ `static-emit-scriptc.test.ts` opt in).
