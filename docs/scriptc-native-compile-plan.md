# mion + run-types on scriptc (native TypeScript compiler): general plan

Created 2026-12-02. Status: investigation and prototypes done, work split into separate specs.

## Goal

Run a mion server as a native binary built by [scriptc](https://github.com/vercel-labs/scriptc), the Vercel Labs
TypeScript-to-native compiler. Later the same groundwork serves Bun precompiled binaries.

- Main goal is **memory**, not speed. Nothing is expected to beat V8 JIT code on throughput for now.
- First deliverable: a generated file that parses each route's full request body with a typed `JSON.parse`, and a
  generated file that calls each handler with its exact arguments.
- End deliverable: the bench app running as a scriptc binary, same answers as the Node lane, plus a benchmark lane.

## The strict rule (user decision)

A static (native) build is fully typed across the whole program. No `any` and no `unknown`:

- not in user types that reach a route or a run-type function. A written `any`, `unknown`, `object` or `{}` there
  is a build error in a static build. Other emit modes keep today's rule: it is data;
- not in generated code, not in mion's runtime on the static path, not in the platform adapter.

So a build that passes is known to compile fully static. No escape hatch is designed now.

**The gate**, the same everywhere in the native work (proven on 0.4.17):

- `scriptc coverage <entry> --tier static-only --fail-on blockers` exits 0, AND
- the report has no `in dynamic tier` line (count 0).

`--tier static-only` turns every fall to the runtime-typed tier into a blocker. The count catches statements on a
runtime-typed value that static-only still lets through. `--fail-on dynamic` only catches likely-hot functions and
`--fail-on dynamic-slots` only one warning code, so neither proves the rule. There is no `--strict` flag in 0.4.17.

**Named exceptions**, the only two. Both are ACCEPTED by the user:

| # | Place | Why | Measured |
| --- | --- | --- | --- |
| E1 | `JSON.parse(s) as <type>` | TypeScript types that one call result `any`. The word is never written, and no untyped value exists at run time: scriptc parses straight into the target type | reported as a checked conversion, 0 dynamic statements |
| X1 | `catch (e)` bindings | TypeScript allows only a loose annotation there, so none is written. The binding is narrowed with `instanceof Error` in the same statement | 0 dynamic statements |

**Every refusal is a proper error** (user rule). Anything a static build does not support stops the build with
a clear, located message. Each item of "What a static build refuses" has a named mion build diagnostic, except
where scriptc itself reports a clear, located error, which is then quoted there.

Nothing else is an exception. A raw request or response is a `RawHandle` class passed on with a class cast, which
is static. The response body is a typed record per route.

## What scriptc is (v0.4.17, tested on Linux x64)

- TypeScript goes through the real type checker, then a typed IR, then LLVM, then a native binary. No JS engine inside.
- Install: `npm install scriptc` (needs Node 24+ and clang for linking). Contract types: `@scriptc/types`.
- Commands used: `scriptc build file.ts -o out --tier static-only`, `scriptc coverage file.ts` (lists what compiles
  and every blocker), `--explain-dynamic` (lists what sits in the runtime-typed tier).
- `eval`, `new Function`, `vm`: not available.
- `any` / `unknown` values compile into a slower "checked dynamic" tier. The strict rule keeps that tier empty.
- `node:http` server works.
- A file must be an ES module by Node's rules (`"type": "module"` or `.mts`).
- `strict` is required in tsconfig. scriptc type checks every source it loads, type-only ones included, with the
  user's flags.
- It is pre 1.0. Found so far: a segfault at start from code that passed coverage, and an internal compiler error
  after a clean report. "Coverage passes" is not "the binary runs": comparing the binary with Node is the proof.

### `JSON.parse(x) as T`

- Parses straight into the native layout of `T` and checks the shape. A mismatch throws a catchable `TypeError`
  with a path: `expected number at $.sum[1], got string`. Broken JSON throws a `SyntaxError`.
- Checked: primitive kinds, object members, tuple length, unions of primitives, nested arrays.
- NOT checked: literal unions (`'admin' | 'user'` accepts any string), formats, number ranges, unknown keys.
- So mion validators still run after it. Dropping the `typeof` checks that the parser already did is a later
  optimisation, out of scope for now.
- A tuple with an optional or rest item cannot be a value in a static build at all (hard blocker). Nothing is
  parsed as `unknown[]`. See blockers 1 and 3 for the typed forms.
- A union written with exact literal indexes (`[0, number] | [1, string[]]`) is never a parse target: scriptc
  drops the literal, accepts a wrong pair, and the later narrowing aborts the process.
- Two parse routes. The fast typed parse reads straight into the layout and takes records, optional members and
  unions told apart by a string literal. A tuple, or a union told apart by a number literal, always takes the
  slow untyped route plus a checked conversion (measured with `--emit llvm`, counting `scr_json_parse_schema`
  calls). So a static build sends route params and union envelopes as objects (blocker 3).
- Under Node the same line checks nothing. So under Node the validators give the answer, as today.

### Error classes

- A single plain subclass of `Error` works, with `instanceof` and `JSON.stringify` like Node.
- mion's three-class generic error chain does not: the base is a cast, a generic class extends a generic class,
  and with `Object.defineProperty` in the constructors the binary segfaults at start.
- `Object.setPrototypeOf(this, new.target.prototype)` and `this.stack = …` compile, but each puts statements in
  the runtime-typed tier, so the gate refuses them.
- Two instances of a generic class with different type arguments are different native classes. One cannot be
  passed where the other is expected.
- So mion gets static twins of the error classes: no `defineProperty`, no `setPrototypeOf`, no `stack` write, and
  one class with no type parameters under `RpcError`, `AnyRpcError`, that every "any mion error" slot names. Both
  core entries export that name. Measured: 100% static, 0 dynamic, same output as Node.
- `error.name` is typed as the literal `'Error'` in EVERY build, Node too (user decision), so nobody relies on
  it. Clients use `type` or `instanceof`. A small breaking change for code that reads `error.name`.
- User error data goes through declaration merging into one `ErrorData` interface.
- A user class instance passed where a structural object type is expected is adapted at run time, so user
  classes as data are refused in a static build for now (mion's own error classes excepted).

### Measured (4 cores, one run each, rough)

First hand-written prototype: switch on route id, typed parse, direct handler call, `node:http`.

| Runtime | Requests/s | Memory after load | Binary |
| --- | --- | --- | --- |
| scriptc | about 86k | 3 MB | 870 KB |
| Bun | about 94k | 53 MB | n/a |
| Node | about 67k | 108 MB | n/a |

Micro test, 300k parse + validate loops: scriptc typed parse 198 ms, scriptc untyped parse 163 ms, Node 157 to 209 ms,
Bun about 90 ms. Typed parse is not a speed win by itself. Accepted, because memory is the goal.

Prototypes under the gate:

| Prototype | Result |
| --- | --- |
| Static router (generated body parser + calling file, written by hand as the plan prints them, over a stand-in router) | 457 of 457 statements static, 0 blockers, 0 in the dynamic tier. Binary 962 KB. Valid requests answer like Node |
| mion's runtime with the fixes applied by hand, plus a hand-written adapter | 420 of 420 statements static and 0 blockers. It ran before the strict rule: 23 statements were still in the dynamic tier, each with a typed form proven alone. RSS 3.3 MB at rest, 3.7 MB after 310 requests |
| Static function sample (validate, errors, JSON encode and decode for one model) | 246 of 246 statements static. Baseline of today's typed output: 16% |

## Blockers found, and the decision for each

### 1. Handler calls

mion calls `executable.handler(context, ...params)` with `params: any[]`, from one shared table of handlers.
scriptc refuses three things there:

- spread of `any[]` / `unknown[]` into a function with fixed params,
- a tuple with an optional or rest item as a value,
- storing functions with different signatures in one `(ctx, ...args: any[]) => any` slot.

**Decision:** generate a calling file. One function per chain member that gets the context and the parsed params
and calls the handler with the exact argument list the build knows. Every route's params are decoded into the
**params form** `TP_<id>`: an object keyed by position, over the data types. A missing optional is a left out
key, read as `undefined`; the rest is one array member, `[]` when the wire left it out. TypeScript reads key
`'0'` through `p[0]`, so the call stays positional.

| Handler params | Params type | Generated call |
| --- | --- | --- |
| none declared | `TP_<id>` (`{[key: string]: never}`) | `h()` |
| context only | `TP_<id>` (`{[key: string]: never}`) | `h(ctx)` |
| fixed: `(ctx, a: number, b: number)` | `TP_<id>` = `{'0': number; '1': number}` | `h(ctx, p[0], p[1])` |
| trailing optional: `(ctx, a: string, b?: number)` | `TP_<id>` = `{'0': string; '1'?: number}` | `h(ctx, p[0], p[1])` |
| rest: `(ctx, n: number, ...names: string[])` | `TP_<id>` = `{'0': number; '1': string[]}` | `h(ctx, p[0], ...p[1])` |
| optional then rest: `(ctx, o: Order, note?: string, ...tags: string[])` | `TP_<id>` = `{'0': Order; '1'?: string; '2': string[]}` | `h(ctx, p[0], p[1], ...p[2])` |

No `slice`, no cast of a param, no `unknown[]`.

Built by spec 2: the static emit writes `TP_<id>` (in `t/<id>.ts`, beside the user's tuple `T_<id>`) for every
params root, and every function of a params id takes or returns it. Error paths stay positional: slot `i`
reports `[i]`, rest item `j` reports `[fixed + j]`. Nothing is parsed as `unknown[]`, and a tuple with an
optional or rest slot anywhere but a route's own params is refused (`static-data-tuple-layout`).

**How the generated file reaches the handlers** (was the open design point, now proven under scriptc): the
generated file exports a function typed against the routes object, and the build appends three lines to the
module that calls `initRoutes`:

```ts
import {bindStaticRouter as __mionBind} from 'rtrouter:/calls.generated.ts';
export type __MionStaticRoutes = typeof routes;
__mionBind(routes);
```

Inline handlers work, because each handler is read off the typed object: `routes.orders.save.handler`.

Findings that shape mion's own code (fixed by the static entries of blocker 7):

- A generic helper held as a value loses the handler type. A **class method** keeps it. So the route helpers of a
  native build are class methods.
- `HeadersSubset` with a mapped field over a type parameter is refused. A class holding a plain string record is
  static.
- An object literal method with optional params is refused (`initRoutes(routes, buildVersion?)`).
- A function passed where the parameter type differs in optional params, a class instance passed as a structural
  object, a fixed-shape object passed as a string record, `Object.hasOwn` in a generic helper: each compiles into
  the dynamic tier. The typed steps avoid all four.

### 2. Generated functions are not compilable today

`mion compile --emit-mode ts` writes a TypeScript tree, but scriptc compiles 16% of it. Refused: the entry tuples
(mixed arrays with optional slots, exported as `any`), the `createValidateFn` style exports, and everything after
them. Functions also find each other through a string registry and their inner bindings are all `any`.

**Decision:** a new emit mode, `static`. One module per entry, `<genDir>/types/<fnHash>_<typeId>.ts`, exporting
ONE plain typed function `__rt_<fnHash>_<typeId>`. Direct imports, no tuples, no registry, no `try` outside a pure fn
helper (`new RegExp` throws; scriptc 0.4.17 compiles `try` natively, pinned by the `regex` case of
`static-emit-scriptc.test.ts`).

- Every function takes and returns real types. Validators are `(v: T) => boolean`. No function takes `unknown`.
- Only the `clone` JSON strategy exists in a static build.
- A `createX<T>()` call site is replaced by the imported function. Route helpers get no injected functions: the
  build lists the function names per route slot in `<genDir>/static-sites.json`, and the static router imports
  them by name.
- The request path is always: typed parse, restore `(v: WP) => T`, validate `(v: T) => boolean`, handler, prepare
  `(v: T) => W`, `JSON.stringify`.

**Result (spec 2, scriptc 0.4.17):** built. Each case of `static-emit-scriptc.test.ts` (objects, tagged and
primitive unions, Map or Set, a recursive tree) passes `scriptc coverage --tier static-only` with no statement in
the dynamic tier, its native run answers like Node, and a valid document or route params body takes the fast
typed parse only (gdb breakpoints on `scr_json_parse` and `scr_json_parse_schema`). Typed inputs only: there is
no `unknown` form of any function, since one is a runtime-typed read (dynamic tier, 23 times slower).
Strategies refused: `mutate` and `compact` (a member changes type in place, or the wire has no printed type),
`checkUnknowns` and `rejectCircularRefs` (they read a value without its type), overrides, and loose types. The
full list is in the configuration page, "Static Output".

### 3. Wire types

The JSON on the wire is not `T`: Dates, bigint and URL are strings, Map and Set are arrays, and a union can travel
in an envelope. In a static build route params travel as an object keyed by position (`{"0": …, "2": […]}`) and
an envelope as `{"i": "<index>", "v": value}`, the index a JSON string: scriptc's fast typed parse takes neither a
tuple nor a number literal discriminant. Normal builds keep tuples (`[index, value]`, optional tuple slots
`null`). The index is not the written order: it is the checker's member order after one reorder, and object
literal members share one `{i: '-1', v: merged}` arm.

**Decision:** the resolver prints the wire of every type, read from the same code the encoders use. Module
`<genDir>/types/w/<id>.ts` exports two types:

- `W_<id>`: the exact wire type. Right for TypeScript and for the stringify side.
- `WP_<id>`: the **parse form**, the only safe `JSON.parse` target. It is fully typed, never `unknown`:
  - an enveloped union is split per index like `W_` (`{i: '0'; v: string} | {i: '-1'; v: {…}}`), or
    `{i: string; v: <its payloads merged into one type>}` when merged. The decoder reads `a.i === '2'`, then
    `a.v`, and narrows a merged payload with `typeof`, `Array.isArray`, a tag or `in`. It never casts a payload
    to an arm;
  - route params are an object keyed by position, `{'0': A; '1'?: B; '2'?: C[]}`, for `W_` too: an absent
    optional is a left out key (no `null`), the rest is ONE optional array member, no params is
    `{[key: string]: never}`;
  - a type with no fully typed parse form has no `WP_`, and a static build refuses it.

Both forms are read in every build: the dynamic router turns a params object keyed by position into the params
list (`packages/rpc-router/src/lib/paramsObject.ts`), and the generated union decoders read `{i, v}` after the
array test. Responses follow the server's build. The generated static router (spec 4) picks its parse target by
the first byte of each member's params value: `{` takes the object form, the fast path; `[` takes a tuple
fallback set, generated apart and only for params roots and the envelopes inside them, whose slow scriptc route
is expected.

The printer never falls back to `unknown`: a type it cannot spell is a build error. A TypeScript mapped type is
not used: it cannot follow the union rules.

Also decided: client and server are always the same build (the version is in every type id and the client checks
it), so union arm numbers need no cross-build guard.

A bigint travels only as a string (user decision). Encoder and decoder use ONLY strings, in every build: the JS
decoder stops accepting a bigint sent as a JSON number. A `string | number` wire slot was tested and rejected: it
compiles static, but a JSON number above 2^53 silently loses digits in every runtime.

### 4. Int32

scriptc's `Int32` is a build time check on one slot, not a data type. It is refused inside interfaces, type
aliases and nested types, which is where all mion data lives. scriptc already stores a value in 32 bits whenever
it can prove it, with or without the annotation. Numbers from `JSON.parse` are always floats. The one position
that could be mapped (a local at the generated call site, after validation) measured no gain in memory or time.

**Not decided.** Whether to build the mapping at all is the user's call before any work starts (work split 6).

### 5. Full execution chain at build time

**Built.** `manifest.json` still lists public methods only; `chain.json` adds raw, private, start, end and
internal members, the not-found chains, and member order read from source. A parity suite and the `chainparity`
fuzz lane compare it with the chain the running router builds.

**Decision:** the build writes a server-only `<genDir>/api/chain.json` with every member and every route's
ordered chain. Facts come from types, order from source. What cannot be proven is marked `complete: false` in every
build and reported as a `static-chain-*` warning in a static build only, which turns it into an error. The file also records where a
raw, context or shared data type is loose (`loose`, `sharedLoose`), which only a static build refuses.

**Raw middlewares** (DECIDED by the user). `mion.rawMiddleware` does not change, in any build: same helper, same
handler `(ctx, request, response, opts)` that may return an error, same options. A raw middleware takes no
params and returns no data, so it is not part of the JSON types: no key in a generated body type, no key in a
response record, no type module, no generated function. The generated calling file calls its handler directly,
in chain order. One rule in static builds only: the `request` and `response` parameters must be written with a
real type, the adapter's classes (they extend `RawHandle`). There is no `withTypes` in a native build: types are
written on the handlers. Run as a stand-in of the real signature: 45 of 45 statements static, 0 in the dynamic
tier. Not yet run against the real native router entry.

### 6. `any` and `unknown`

They compile and run, in the slow tier. The strict rule above bans them from static builds. Who refuses what, so
nothing is reported twice:

- inside a params, return or headers type: the static function emit (`static-data-untyped`);
- a raw request, raw response, context or shared data type: the static router (`static-rpc-loose-type`);
- in generated code and in mion's static runtime: nobody may write one. Golden tests, lint, a closure check and
  the fuzz lanes fail on the word.

Gate for generated code: `scriptc coverage --tier static-only --fail-on blockers` passes and reports no statement
in the dynamic tier. No `unknown` place is left in a static module (SE1 of the `typedemit` fuzz lane).

### 7. Packaging

`@mionjs/*` packages point at their TS source through a custom `source` export condition, which scriptc ignores.
The built JS holds the same blockers as the source.

**Decision:** `@mionjs/core` and `@mionjs/router` each get a second, static entry selected by the `scriptc`
export condition, and ship their TypeScript beside the built JS. The proven export map:

```json
"scriptc": {"source": true},
"exports": {".": {"source": "./index.ts", "scriptc": "./index.static.ts",
  "default": {"types": "./.dist/esm/index.d.ts", "default": "./.dist/esm/index.js"}}}
```

The adapter is its own package, `@mionjs/platform-scriptc`, plain `node:http` code.

## What a static build refuses

Each is a build error with its own code. Nothing falls back to a dynamic path: there is none in a static build.

| Refused | Code |
| --- | --- |
| A written `any`, `unknown`, `object` or `{}` in a params, return or headers type, at any depth | `static-data-untyped` |
| A raw request, raw response, context or shared data type that is loose. For a raw middleware: a `request` or `response` parameter with no annotation, typed `any` / `unknown`, or typed with something that is not a class extending `RawHandle` | `static-rpc-loose-type` |
| A tuple with an optional or rest slot as data (allowed only as the root of a route's params). Left out for now (user decision) | `static-data-tuple-layout` |
| Two different object shapes in one parse payload (an enveloped union, a sub wrapped key) | `static-data-union-overlap` |
| A type that is not data (no `w/` module) | its encoder's existing per-site error; a static build still refuses it when that error is silenced (code owned by the static emit work) |
| A type the data printer cannot spell | `static-marker-type-not-printable` |
| A user class as data (mion's own error classes excepted). Left out for now | `static-data-class-instance` |
| A class with a custom `serialize` | `static-json-prepare-class-serializer` |
| The `mutate` or `compact` JSON strategy | `static-json-prepare-strategy`, `static-json-restore-strategy` |
| A `checkUnknowns` validator. Left out for now (user decision) | `static-unknown-keys-strict` |
| A site armed with `rejectCircularRefs` | `static-marker-circular-guard` |
| An override (`overrideX<T>(pureFn)`), a `jsonEncoder` / `jsonDecoder` one included | `static-override-unsupported` |
| A pure function that is not fully annotated | `static-purefn-untyped` |
| A wrapper function with an injected functions slot, `getRunType`, a demanded function that did not render | `static-marker-wrapper-slot`, `static-marker-reflection`, `static-marker-entry-missing` |
| A chain the build cannot prove | `static-rpc-chain-incomplete` |
| Batches | `static-rpc-batches-unsupported` |
| `mionFetchMetadata` or `mionSyncRoutes` in a chain (accepted by the user) | `static-rpc-member-unsupported` |
| `createMionRouter.withTypes` | `static-rpc-with-types-unsupported` |
| `getRouteExecutable`, `getMiddlewareExecutable`, `getAnyExecutable` (they would return nothing) | `static-rpc-api-unsupported` |
| Error data with a member not declared in `ErrorData` | `static-rpc-error-data-undeclared` |
| A routes object, or a needed global middleware list, with no module-scope name in the `initRoutes` module | `static-rpc-routes-not-named` |
| More than one `initRoutes` call | `static-rpc-many-routers` |
| A member slot with no static function | `static-rpc-function-missing` |

Refused by scriptc itself, with a message that is clear and located (measured, 0.4.17). No mion code is added:

| Refused | What the user sees |
| --- | --- |
| An import of a name the native router entry does not export: `dispatchRoute`, `replyFetch`, `readRequestBody`, `getPublicApi`. They work in a static build run by Node | `routes.ts:1:27 - error SC0001: Module '"@mionjs/router"' has no exported member 'dispatchRoute'.` with the source line and a caret |
| A user's own `any` or `unknown` in code no route type names | the gate fails, and `scriptc coverage --explain-dynamic` names the file, line and column |

Routes must be a named const (accepted by the user). HTTPS is out of version 1 (accepted by the user).

Known differences from Node, accepted for now:

- **A body with the wrong layout.** Natively the typed parse refuses it and the answer is error type
  `typed-parse-error` (status 422, `errorData.parseError` holds the parser's path). That covers a wrong primitive,
  a missing required param key, a member sent as `null` or as neither an object nor an array, a missing required
  member and a missing required header. Node answers `validation-error` or `serialization-error` for the same
  body. A wrong literal, format or range is a `validation-error` on both. One later, separate piece of work makes
  one parse function with the same errors everywhere.
- `request.body` and `response.body` are empty in a static build. The answer text is `response.rawBody`, written
  by every adapter through `responseText(response)`.
- Error classes natively: the stack of `originalError` is not copied, `isFatal` is an accessor, and error data
  must be declared in `ErrorData`. `error.name` is `'Error'` in every build, so that one is no difference.

## Work split

Each item below is its own spec. Order matters where noted.

1. **Wire types.** Resolver prints `W_<id>` and `WP_<id>` per type. Per-run-type tests and fuzzing. Needs nothing.
2. **Static function emit.** Emit mode `static`: named, directly imported, fully typed functions, and the build
   errors for types with no typed form. Needs 1.
3. **Full chain at build time.** `chain.json` with raw, private, start, end and internal members. Needs nothing. Built.
4. **Static router files.** The generated body parser and calling file, the typed steps they call, how they are
   injected, and the `typed-parse-error` type. Needs 1, 2 and 3.
5. **Platform adapter and running binary.** Static entries of core and router, the `node:http` adapter, packaging,
   the build recipe, the bench app as a binary compared with Node, the CI gate. Needs 2 and 4. Its shared
   refactors, static entries, adapter and packaging can start before them.
6. **Int32 mapping.** After 2 and 4. NOT decided: `Int32` turned out to be a build time check, not a data type,
   and the mapping measured no gain. Whether to build it is decided with the user before any work starts.
7. **Benchmark lane.** Memory first, then throughput. After 5. Decided by the user: the native row stays off the
   home page while it is experimental, and a failing native lane fails the website deploy like any other lane.
8. **Optional: binary serialization, native builds only.** A short test first, then a go or no-go with the user.
   run-types had binary serializers on `DataView` and typed arrays; they were removed because JS could not beat
   the engine's JSON. Binary already won on number-only data before, so that is not news. The real question is
   objects and mixed models against compact JSON under scriptc, with memory measured. After 5.

Later, separate: one parse function per type that joins parse, restore and validate and gives the same errors
under scriptc, Node and Bun. It removes `typed-parse-error`. After 4 and 5.

Out of scope for now: Bun precompiled, the compact parser, batches, removing duplicate `typeof` checks, an escape
hatch for loose types.

## Reference experiments

Each line was built and run with scriptc 0.4.17.

```ts
// Typed parse per route + direct call: compiles 100% static.
async function dispatch(id: string, ctx: Ctx, raw: string): Promise<string> {
  switch (id) {
    case 'sum': {
      const b = JSON.parse(raw) as {sum: [number, number]};
      return JSON.stringify({sum: await sum(ctx, b.sum[0], b.sum[1])});
    }
    default:
      throw new RpcError(404, 'not found');
  }
}
```

```ts
// Refused: SC1090 "variadic function values where another signature is expected".
type Handler = (ctx: Ctx, ...args: any[]) => unknown;
route('sum', async (_c: Ctx, a: number, b: number) => a + b);

// Refused: SC1090 "spread arguments are not supported yet".
await ex.handler(ctx, ...(params as any[]));
```

```ts
// Passes `--tier static-only` but counts 1 statement in the dynamic tier: only the count catches it.
const w = JSON.parse(raw) as [number, unknown];
```

```ts
// Refused: SC1090, two native classes. Fixed by a base class with no type parameters.
function mark(e: RpcError<string, ErrorData>): void {}
mark(new RpcError<'not-found', {methodId: string}>({type: 'not-found'}));
```

```ts
// Refused: SC7006, Int32 inside an interface member.
interface P {
  id: Int32;
}
```
