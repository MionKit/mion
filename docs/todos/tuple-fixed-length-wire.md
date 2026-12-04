---
type: feature
spec: guidelines
status: ready
created: 2026-12-04
---

# Tuples on the wire: fixed length, optional as `null`, rest as one last array

## Intent

mion is getting ready for native builds (scriptc, an ahead-of-time TypeScript compiler). This change does not
depend on scriptc, it is plain mion work, but scriptc measurements (0.4.17) set the rules:

- A **fixed-length tuple** with no optional or rest item parses and runs fully typed natively:
  `JSON.parse('[1,null,[2,3]]') as [number, string | null, number[]]` works.
- A **shorter array** is refused by the typed parse, even when the missing slots are optional:
  `JSON.parse('[1]') as [number, string | null, number[]]` → `Uncaught TypeError: expected array of length 3 at
  $, got array`. Node reads it fine.
- A tuple type with an optional or rest item is not a fixed tuple, so it has no typed native form.
- A positional call `h(p[0], p[1], ...p[2])` into `function h(a: number, b?: string, ...r: number[])` compiles
  fully typed. Spreading an untyped `any[]` into a function with fixed params (`handler(ctx, ...params)`, what the
  router does today) is refused natively.

So every tuple keeps travelling as a JSON array, but always with the same length, whatever the value:

| Tuple type | Value | Wire today (clone) | Wire after |
|---|---|---|---|
| `[number, string?]` | `[1]` | `[1,null]` | `[1,null]` |
| `[number, string?]` | `[1]` (mutate) | `[1]` | `[1,null]` |
| `[number, ...string[]]` | `[1, 'a', 'b']` | `[1,"a","b"]` | `[1,["a","b"]]` |
| `[number, ...string[]]` | `[1]` | `[1]` | `[1,[]]` |
| `[Order, string?, ...string[]]` | `[o]` | `[{...},null]` | `[{...},null,[]]` |

Rules (user decisions):

- **Always full length.** Every slot is written, every time. Never shortened, even when trailing slots are empty.
- **A missing optional item is `null`** on the wire (JSON has no `undefined`). The decoder turns it back into
  `undefined`.
- **A rest item is ONE array in the last slot**, `[]` when empty.
- **Decoders keep reading today's forms** (a shorter array, a flat rest) so older clients keep working. Only the
  written form changes.
- Applies to **every tuple**: route params (a handler's params are a tuple) and tuples inside user data.
- The values on each side stay as the user wrote them: a handler still receives `(ctx, n, ...names)`, a decoded
  `[number, ...string[]]` value is still a flat array.

## Route params and the handler call (user decision)

Route params are a tuple on the wire: `{"users/getUser": [42, null]}`. The router calls the handler **without
spreading an untyped array**, with a call picked once at registration by the handler's param count:

- up to 8 params: hardcoded positional calls, `handler(ctx)`, `handler(ctx, p[0])`, ..., `handler(ctx, p[0], ...,
  p[7])`; a rest param is spread from its own last slot: `handler(ctx, p[0], ...p[1])`;
- more than 8 params: build the argument list and spread it;
- headers middlewares the same, after the headers subset: `handler(ctx, headersSubset, p[0], ...)`;
- raw middlewares take no params: unchanged.

Whether the router keeps the fixed wire layout from decode to the call (params form: rest still nested, read as
`...p[n]` at the call) or flattens to the value form after decode is the implementer's call. Prefer no extra
array copy on the hot path, and validation error paths that read the same as today (`[i]`, rest item `j` at
`[fixed + j]`). State the choice in the PR.

## Where the code is today (main, verified)

Go, `ts-go-runtypes/pkg/cachegen/typefunctions/` (a route's params compile as an ordinary `KindTuple`; nothing is
params-specific, `pkg/compiler/resolver/apigen.go:631-655`):

- clone encode `json_prepare_clone.go:550-600`: builds a new array; an optional member is
  `(v[i] === undefined ? null : expr)` (:592-596, already full length for non-rest tuples); a rest member is
  spread flat: `...v.slice(pos).map(function(e){...})` (:583). Rest becomes one nested array.
- mutate encode `json_prepare.go:343-395`: an optional member is `if (v[i] === undefined) {if (v.length > i) v[i]
  = null}`, so a missing trailing optional leaves the array SHORT. Must fill to full length.
- mutate decode `json_restore.go:234-290` (`emitTupleRestoreFromJson`): `null` → `undefined`, rest via
  `emitElementLoop` from its position. Must read the nested rest and still read a flat rest / short array.
- clone decode `json_restore_clone.go:69-76`; compact restore delegates the tuple arm
  (`json_compact_restore.go:117`); compact encode reuses clone (`json_compact.go:115`).
- validate `validate.go:552-628` (rest loop :642-675, optional :686-690) and validationErrors
  `validationerrors.go:734-765` (rest :937-951) run on the VALUE, not the wire: unchanged unless the router keeps
  the params form (see above).
- formatTransform `formattransform.go:178-210` (rest loop over `v.length`): same note.
- JSON size bound `pkg/cachegen/jsonsize/jsonsize.go:331` (`tupleBytes`, "brackets + every member"): count `null`
  for every optional slot and the brackets of the nested rest.
- JSON schema `pkg/schemadoc/render.go` (tuple `prefixItems` / `items`): the nested rest is its own array slot;
  `minItems` = full length.
- TS type of the wire `packages/run-types/src/runtypes/jsonShape.ts` (:65 "an undefined-capable slot spells
  `null` ... so the array keeps its length", :126 tuple slots): the rest becomes one array slot.
- Disk cache `pkg/cachegen/diskcache/format.go:44` `FormatVersion`: bump, one history line.

Router (`packages/rpc-router/src/`):

- `dispatch.ts`: `deserializeBodyParamsOrThrow` (:286-324; the `params must be an array` check :296-303 stays),
  `EMPTY_PARAMS` (:283-284), decoded params written back to `body[executable.id]` (:306); `sanitizeParams`
  (:254-265); `validateParametersOrThrow` (:341-361). Handler calls: `runRouteOrMiddleware` (:240-248,
  `executable.handler(context, ...params)`), `runHeadersMiddleware` (:221-238), `runRawMiddleware` (:209-219);
  `callerForType` (:269-273) wired in `router.ts:534-536,585,616`.
- Params metadata `paramsCount`, `paramNames`, `paramsRest` (`packages/core/src/runtypes/mionAdapter.ts:329-343`,
  `packages/core/src/types/method.types.ts:22-29`).
- Batches `batches.ts`: `paramIndex` checks (:91-94, :291-303) and the mapping write
  `targetParams[mapping.paramIndex] = mappedValue` (:414-415): a mapping into a rest param must write inside the
  nested rest array. Client batch key `packages/rpc-client/src/batch.ts:71`, Go twin
  `pkg/compiler/requestbatch/batch.go:272-278`.
- Body size `lib/bodyLimit.ts:15-37` from `paramsJsonMaxBytes` (`method.types.ts:100-102`).
- The bare-array body shortcut `routes/serializer.routes.ts:53-58` (`/route1` with `[p1, p2]`) stays.

Client (`packages/rpc-client/src/`):

- `lib/serializer.ts` `stringifyHandlerParams` (:81-96): no key when `!method.paramsCount`; `JSON.stringify(params)`
  when the encoder is a no-op (a short array today: must be full length); `json.encode.fn(params)` otherwise;
  fallback `JSON.stringify(params, wireFormReplacer)` for the batch `null` placeholder. The optimistic path
  (:66-78) writes `body[id] = params` as is, before metadata: it has no param count, so decide (send as is and let
  the router read the legacy form, or wait for metadata) and say which.

## Tests

- Go, per family: fixed tuple, optional middle and trailing, rest only, optional then rest, nested tuples in user
  data, a tuple in a union, a tuple whose optional item type itself includes `null` (`[string, (number | null)?]`:
  keep today's reading and pin it). Both marker call shapes where marker APIs are tested
  (`ts-go-runtypes/AGENTS.md` Marker test coverage rule).
- JS: serialization suites with tuples (`packages/run-types/test/suites/serialization/`), wire-form tests
  (`packages/run-types/test/features/`), `test/types/jsonShape.test.ts`, the JSON size and roundtrip fuzz lanes.
  Each family keeps a test proving the short array and the flat rest still decode.
- Router: handler called with the right arguments for 0..8 params, 9+, rest, optional then rest, headers
  middleware; batches mapping into a rest param; body limit.
- Client: full-length bodies on every path.
- Fuzz: `packages/private-test-router-fuzz/test/fuzz/security/httpFuzzRunner.ts` (array bodies :309-342,
  `json.params-not-array` :280, `json.extra-params` :284): add a too-long array, a rest slot that is not an
  array, `null` in a required slot.
- Optional, to confirm the native rule: a fixed-length params array through scriptc's typed parse in an opt-in
  test (`MION_SCRIPTC_BIN`), skipped when the binary is missing.
- Benchmarks: `pnpm exec vitest bench --project router dispatch` (`packages/rpc-router/src/routes/dispatch.bench.ts`)
  and `pnpm miondevx bench serialization`, before and after, numbers in the PR.

## Docs

- `container/website/content/01.rpc/02.server/03.call-context.md`, existing sections "Request and Response Format"
  and "Request Body Safety": params are a full-length array, optional as `null`, rest as one last array.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "What the JSON Looks
  Like": how a tuple is written.
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`, if it shows a tuple schema.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every encoder writes tuples at full length, optional as `null`, rest as one last array; every decoder reads that
  and still reads the short and flat forms.
- The router calls handlers without spreading an untyped array for up to 8 params.
- JSON size bound, JSON schema and `JSONShape` match the new form.
- Benchmark numbers before and after in the PR; any slowdown reported to the user before merging.
- Marked as a breaking wire change. `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
