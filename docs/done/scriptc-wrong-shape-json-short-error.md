---
type: fix
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: one short parse error for wrong-shaped JSON, no slow fallback

## Problem

Clone JSON decoders and parsers (`createJsonDecoderFn<T>()`, `createJsonParseFn<T>()` with the default `clone`
strategy) read JSON through a typed fast path and fall back to a slow untyped path when the JSON has the wrong
shape. `typedParseBody` in `ts-go-runtypes/pkg/cachegen/typefunctions/json_composite.go:288-299` emits:

```ts
try{return rjsTypedFn(JSON.parse(s) as W_<id>);}catch(e: any){if(!(e instanceof TypeError))throw e;return rjsFn(JSON.parse(s));}
```

When the restore / parse primitive is an identity (nothing to convert, `isLive` false), the same function emits a
second form (`json_composite.go:298`):

```ts
try{return JSON.parse(s) as W_<id>;}catch(e: any){if(!(e instanceof TypeError))throw e;return JSON.parse(s);}
```

The `: any` on `e` is not written by the emitter: `tsannotate.Function` (`ts-go-runtypes/pkg/cachegen/tsannotate/
tsannotate.go:259-260`) annotates every unannotated catch binding `: any`, for every generated factory
(`module.go:1062`), pinned by `tsannotate_test.go:20` ("accumulators and catch bindings") and
`json_composite_test.go:128`.

Under scriptc, `JSON.parse(s) as W_<id>` is a checked conversion: it reads the JSON straight into the native
shape and throws a `TypeError` when the data contradicts `W_<id>`. The catch then re-parses and runs the untyped
`rjsFn` / `pFn` (input `unknown`) only to reproduce the error Node would give. That untyped function is on
scriptc's dynamic tier (runtime-typed objects, slower), so every such module needs a
`// scriptc-allow SC6101 SC6107` to pass the strict build, and `catch(e: any)` adds another untyped value.
Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`): 183 generated modules carry this
`catch(e: any)` fallback.

scriptc's own `TypeError` already says what is wrong. Probed on scriptc 0.5.1 with
`type W = {a: number; b: {c: string; d: number[]}}` and `JSON.parse(s) as W`:

| JSON | `TypeError` message |
| --- | --- |
| `{"a":"1",…}` | `expected number at $.a, got string` |
| `{…,"b":{"c":2,…}}` | `expected string at $.b.c, got number` |
| `{…,"d":[1,"z"]}` | `expected number at $.b.d[1], got string` |
| `{"a":1}` | `expected object at $.b, got undefined` |
| `[1]` | `expected object at $, got array` |

The same probe showed `catch (e) { if (e instanceof TypeError) … e.message }` (no annotation) builds with
`--strict --tier static-only`.

### The existing fail-fast option

The option is the RPC router's `parseFailFast` (`packages/rpc-router/src/constants.ts:25`, default `true`;
per route / middleware override in `src/types/remoteMethods.ts:52-65`). In `dispatch.ts:310-325` the router calls
the compiled parse; on a parse validation error (`isParseValidationError`) it throws a short
`parse-error` when `parseFailFast` is on, and otherwise re-decodes and runs the full validation-errors function.

The generated parse functions themselves are already fail fast: they stop at the first failure and throw
`utl.invalid('<expected>')` (`packages/run-types/src/runtypes/rtUtils.ts:207`), a plain `Error` whose message is
`rt-parse-validation-error: <expected>`, with no path and no actual value. `parseFailFast` is a runtime router
switch, so it cannot change generated code; this change makes the parse functions' own short error carry the
`expected … at …, got …` information on both runtimes. No new option is needed.

## Plan

1. **Shared words.** Node and native name the same `expected` and `got` for the same failure. Shipped: `expected`
   keeps the Node parser's words on both runtimes (orchestrator decision during implementation), and
   `utl.invalidShape` maps scriptc's to them: an optional slot `T | undefined` → `T`, a union `a | b` → `union`,
   `array of length N` → `tuple`, `map<K,V>` and `set<T>` → `array` (their wire form, as Node says). scriptc's own `TypeError` stays on the
   error as `cause`. `utl.kindOf(v)` returns scriptc's `got` words (`Array.isArray` → `array`, `null` → `null`);
   `parseFailureFromScriptc.test.ts` pins the scriptc texts and the scriptc version.
2. **Error shape (both runtimes).** `rtUtils.invalid` gains the location and the actual kind:
   `invalid(expected?: string, path?: string, got?: string)`, message
   `rt-parse-validation-error: expected <expected> at <path>, got <got>` (missing parts left out). It stays the existing plain `Error`
   tagged by its prefix: no new error class and no extra fields (owner decision during implementation, so the
   router's fail-fast `parse-error` keeps reusing the one parse error). `isParseValidationError` stays a
   prefix check, so the router's `parseFailFast` handling and `rpc-client`'s `isInvalid` keep working
   (`packages/rpc-client/src/lib/serializer.ts:190`). Paths use scriptc's spelling: `$`, `.key`, `[index]`,
   and an unsafe key bare too (`.x y`, as scriptc prints it; the page says such a path can be ambiguous); a Map / Set
   entry uses `[index]` like `RTPathSegment`.
3. **Native wrong shape.** `typedParseBody` emits, for clone decoders and all three clone parsers
   (`jdCL`, `jpCL`, `jpCLS`, `jpCLU`), a try / catch around the conversion only, so a `TypeError` the typed body
   raises for its own reasons (an invalid `URL` string, a bad `Temporal` value) stays a decode error and is never
   reported as a wrong shape:
   ```ts
   let w: W_<id>;try{w = JSON.parse(s) as W_<id>;}catch(e){if(!(e instanceof TypeError))throw e;throw utl.invalidShape(e);}return typedFn(w);
   ```
   Shipped extra: the mutate and compact decoders and parsers keep a loose root, and under scriptc its
   `as unknown as T` return is a checked cast too, so each loose root read is wrapped
   `try{return X(JSON.parse(s));}catch(e){throw utl.atPath(e,'$');}` (`looseRead` in `json_composite.go`).
   scriptc 0.5.1 never checks a spread tuple `[A, ...B[]]` in a typed `JSON.parse` / `as W` (upstream bug list,
   bug 4). Without fixed tuples, a type that reaches one skips the typed conversion, the typed delegate (step 7)
   and the typed clone object literal (`reachesSpreadTuple`), so it reads loose like on Node.
   `utl.invalidShape` turns `expected X at P, got Y` into the error of step 2, with the text after the prefix
   kept verbatim when it does not match that form. The loose dep (`rjsFn` / `pFn`), its `resolve(looseVar, …)`
   lookup and the second `JSON.parse` go.
4. **Catch bindings stay unannotated.** Change `tsannotate` (`tsannotate.go:259-260`) to leave a catch binding
   unannotated: TypeScript already types it `unknown`, and scriptc built the unannotated `e instanceof TypeError`
   form strict in the probe above. Every generated catch body that reads `e` must narrow it first; the mion
   typecheck of the generated corpus (`pnpm run lint`) and the typed-emit fuzz lane show any that do not. Update
   `tsannotate_test.go:20` and `json_composite_test.go:128`.
5. **Node wrong shape.** On Node `as W_<id>` checks nothing, so the typed body sees the raw value:
   - Parsers: the typed-input `prs` / `prst` / `pruk` bodies (`emitTypedWireParse*` in `typed_wire.go`, plus
     `parse_union.go`) already check shape and throw `utl.invalid('<expected>')`. Each throw site passes the
     actual kind (`utl.kindOf(v)`, computed on the failure branch only) and its path. A throw site knows its path
     inside its own function; across a dep call, the parent prepends its segment on the way out
     (`try{…dep.fn(x)…}catch(e){throw utl.atPath(e, '<segment>')}` around the dep call, rethrowing anything that
     is not a parse validation error). Measure the cost on the Node parse bench before and after; if the
     try/catch around dep calls costs more than noise, pass the parent path into the dep as an argument instead
     and record the choice here.
     Result (`pnpm miondevx bench parse`, 24 cases, after / before ops per second): valid input median 1.04 (clone)
     and 1.03 (mutate), so the try / catch stays. Wrong input median 0.87 / 0.90, worst 0.70 (`bounded_numbers`,
     a flat type): the cost is building the longer message, not the dep wrap. `atPath` rewrites the message in
     place on the same error, so a deep wrong value adds one string join per level.
   - Decoders: `rjs` does not validate, so a wrong field it never touches still comes back unvalidated (unchanged).
     A field it does touch reaches one of the typed restore's own shape checks, which today
     `throw new TypeError()` (`typed_wire.go`: bigint `:137`, literal bigint `:147`, Temporal / Date / URL
     `:158-164`, object `:245`, array `:273`, Map / Set `:308-335`). The shape checks among them (object, array,
     Map / Set entry, a `string` where a bigint / Date / URL / Temporal string is expected) throw
     `utl.invalid(<wire kind>, path, kindOf(v))` instead; a constructor rejecting a well-shaped string (`new URL`)
     keeps its own error. A raw JS `TypeError` from reading a property of `null` / `undefined` means a read the
     typed restore did not guard: add the guard (the fuzz test below finds them).
   - **Behaviour change on Node, name it in the PR:** today a Node decoder that hits one of those `TypeError`s
     falls back to the loose `rjsFn` and returns whatever it builds; after this change it throws the parse
     validation error. Pin the old result in a test first, then change it to the new error in the same commit.
   - A fixed-tuples wire of the wrong length keeps its own `[mion] Can not json decode tuple: not its fixed-length
     wire form` error on Node: it is not a parse error, so the router answers `serialization-error` and a client
     that sent before it had the fixed-length metadata resends. A native binary's checked read cannot tell that
     wire from a wrong tuple and throws the parse error (`expected tuple at $, got array`); the router does not
     build under scriptc yet.
   - A union envelope with an unknown member index (`[99, x]`) throws the parse error too
     (`expected union at P, got number`, or `expected number` when the index is not a number), so a router with
     `parseFailFast` answers `parse-error` for it.
6. **Same error on Node and native**: for each wrong-shape case the error is a parse validation error with the
   same `expected`, `path` and `got` on both runtimes. Where scriptc reports an inner path Node cannot see
   (a decoder that never touched the field), the spec of the case says so and the test pins both values.
7. **Typed delegate for the plain wire-side entries.** Shipped instead of typing each nested dep: under
   `target: 'scriptc'` a plain `rjs` / `prs` / `prst` / `pruk` entry renders as a delegate over its typed-input
   (`I`) sibling (`typed_delegate.go`): the one checked conversion `v as W_<id>` runs there, inside the same
   try / catch as step 3, and the whole typed body, nested children included, stays on the static tier. The entry
   keeps `(v: unknown) => T_<id>` with no cast. The plain bodies keep their loose `sigFromJson` rows: typing them
   broke the template literal build (`Type 'string' is not assignable to type '`user_${number}`'`).
8. **Re-measure** (forced strict run, nothing committed): no `catch(e: any)` and no loose `rjsFn` / `pFn` dep in
   any clone decoder / parser module, and no `(v: unknown)` lookup of a nested plain wire-side child. Record it
   here before moving the spec to `docs/done/`.
   Result: `scriptcStrictFastPath` goes from `{SC6101: 2, SC6107: 29}` to `{SC6107: 14}`; `inlineFactoryCalls`
   stays at `{SC6001: 6, SC6101: 3, SC6107: 168}`. The bench's strict REALWORLD shard (`scriptc-bench.mjs`) goes from `{SC6101: 2, SC6107: 9}` to `{SC6107: 1}`. A new error class (`instanceof` on a caught `unknown`) and an
   `instanceof TypeError` in `atPath` each cost one dynamic function there, so the error stays the plain `Error`
   and `atPath` narrows with `instanceof Error` plus the scriptc text pattern.

## Tests

- Go, `json_composite_test.go`: the decoder and the three clone parsers emit the step 3 body, live and identity
  forms, no loose lookup, no `: any`.
- Go, `tsannotate_test.go`: a catch binding stays unannotated.
- Go, `module_typed_lookups_test.go`: under `target: 'scriptc'` a plain entry delegates to its `I` sibling, and a
  spread tuple type without fixed tuples keeps the loose read (`TestRenderSpreadTuple_SkipsTypedWire`).
- Go, `json_composite_test.go`: the loose root reads wrap scriptc's shape error (`jdMU`, `jdCO`, `jpMU`).
- Go, `typed_wire_test.go`: parse throw sites carry `got` and a path for an object, array, Map, Set, tuple and union.
- JS (`packages/run-types/test/suites/parse/`, next to `JsonParse.test.ts` and its `oracle.ts`):
  per wrong-shape case, `isParseValidationError(err)` and the full message;
  a decoder fed a wrong shape it touches throws the parse error (the Node behaviour change), and an invalid `URL`
  string still throws the `URL` error, not a shape error.
- scriptc: `packages/run-types/test/features/scriptcStrictFastPath.test.ts` grows the same cases, built with
  `--strict --tier static-only`, asserting the same message as Node (one shared table, so a scriptc wording
  change fails the suite).
- `packages/rpc-router` dispatch tests: `parseFailFast: true` still answers `parse-error`; the `originalError`
  carries the new message.
- Fuzz: extend the typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`) with a wrong-shape
  mutation of each generated valid value; oracle: the parser throws a parse validation error whose path names a
  location that exists in the mutated JSON, and the decoder throws either that error or returns a value, never a
  raw JS `TypeError`. Soak it long.
  Shipped as the TE5 rule. The 10 minute soak at entry seed 3264864230 found one new strict type error
  (`Property 'm0_0' does not exist on type 'never'`: the `got` of a missing required key read the key after the
  `in` test), fixed with a literal `'undefined'`. The rest fail the same on `main`. The rule starts from wire the
  parser accepts, since a required `unknown` key holding `undefined` drops out of the JSON.

## Docs

- `container/website/content/02.runtypes/02.guide/05.parse.md`, existing section "Handling Parse Errors"
  (example `packages/private-examples/src/guide/parse-errors.ts`) gains the message format and a table of its
  `expected` / `at` / `got` parts.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "Checking Decoded
  Data" ("Decoders do not validate"): a decoder still does not validate values, but now throws the parse error
  when the JSON shape contradicts a part of the type it converts.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Native Fast Path"
  ("Typed `JSON.parse`" row: no Node-error fallback any more, a short parse error instead) and "Compiler Limits"
  ("JSON and parse" row: the `createRestoreFromJsonFn` wrong-shape `TypeError` limit becomes the short error).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- The router's `parseFailFast: false` detail path under scriptc (decode, then the plain validation-errors
  function on `unknown` input): `@mionjs/router` does not build under scriptc yet.
- Mutate and compact strategies: no typed parse path today. Whoever types the compact path follows the error
  shape and words this change sets.

## Done when

- Clone decoders and parsers have no loose fallback, no second `JSON.parse` and no `catch(e: any)`; wrong-shaped
  JSON throws one parse validation error with `expected`, `path` and `got`, the same on Node and native.
- Go, JS, scriptc and router tests above pass; Node parse bench shows no regression past noise (numbers in the PR);
  fuzz lane clean at a long soak; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
