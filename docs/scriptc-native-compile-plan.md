# mion + run-types on scriptc (native TypeScript compiler): general plan

Created 2026-12-02. Status: investigation done, work split into separate specs.

## Goal

Run a mion server as a native binary built by [scriptc](https://github.com/vercel-labs/scriptc), the Vercel Labs
TypeScript-to-native compiler. Later the same groundwork serves Bun precompiled binaries.

- Main goal is **memory**, not speed. Nothing is expected to beat V8 JIT code on throughput for now.
- First deliverable: a generated file that parses each route's full request body with `JSON.parse(x) as RouteBody`
  and a generated file that calls each handler with its exact arguments.
- End deliverable: the bench app running as a scriptc binary, same answers as the Node lane, plus a benchmark lane.

## What scriptc is (v0.4.17, tested on Linux x64)

- TypeScript goes through the real type checker, then a typed IR, then LLVM, then a native binary. No JS engine inside.
- Install: `npm install scriptc` (needs Node 24+ and a C toolchain for linking). Contract types: `@scriptc/types`.
- Commands used: `scriptc build file.ts -o out`, `scriptc coverage file.ts` (lists what compiles and every blocker),
  `--fail-on blockers|dynamic|dynamic-slots` to gate CI.
- `eval`, `new Function`, `vm`: not available.
- `any` / `unknown` values compile, into a slower "checked dynamic" tier: the value carries a runtime type tag.
- `node:http` server works. `Object.defineProperty` and `Object.setPrototypeOf` on `Error` subclasses work.
- A file must be an ES module by Node's rules (`"type": "module"` or `.mts`).
- `strict` is required in tsconfig.

### `JSON.parse(x) as T`

- Parses straight into the native layout of `T` and checks the shape. A mismatch throws a catchable `TypeError`
  with a path: `expected number at $.sum[1], got string`.
- Checked: primitive kinds, object members, tuple length, unions of primitives, nested arrays.
- NOT checked: literal unions (`'admin' | 'user'` accepts any string), formats, number ranges, unknown keys (kept).
- So mion validators still run after it. Dropping the `typeof` checks that the parser already did is a later
  optimisation, out of scope for now.
- In scriptc's own lib, `JSON.parse` returns `unknown`, not `any`.
- A tuple with an optional item (`[User, boolean?]`) has no static layout: it works but lands in the slow tier
  (warning `SC6104`). Parsing as `unknown[]` and casting each item stays static.
- A mapped type works as the target: `JSON.parse(x) as Wire<Order>` (Date to string, bigint to string, Map and Set to
  arrays) compiled fully static.

### Measured (4 cores, one run each, rough)

Hand-written prototype: switch on route id, typed parse, direct handler call, `node:http`.

| Runtime | Requests/s | Memory after load | Binary |
| --- | --- | --- | --- |
| scriptc | about 86k | 3 MB | 870 KB |
| Bun | about 94k | 53 MB | n/a |
| Node | about 67k | 108 MB | n/a |

Micro test, 300k parse + validate loops: scriptc typed parse 198 ms, scriptc untyped parse 163 ms, Node 157 to 209 ms,
Bun about 90 ms. Typed parse is not a speed win by itself. Accepted, because memory is the goal.

## Blockers found, and the decision for each

### 1. Handler calls

mion calls `executable.handler(context, ...params)` with `params: any[]`, from one shared table of handlers.
scriptc refuses three things there:

- spread of `any[]` / `unknown[]` into a function with fixed params,
- spread of a tuple with an optional item,
- storing functions with different signatures in one `(ctx, ...args: any[]) => any` slot.

Every other spread works (array, object, fixed tuple into fixed params, rest into rest, `apply`, `call`, generic
`(...a: A) => fn(...a)` wrappers).

**Decision:** generate a calling file. One function per route id that receives context and parsed params and calls
the handler with the exact argument list the resolver knows:

| Handler | Generated call |
| --- | --- |
| `(ctx, a: number, b: number)` | `h(ctx, p[0], p[1])` |
| `(ctx, a: string, b?: number)` | parse as `unknown[]`, `h(ctx, p[0] as string, p[1] as number \| undefined)` |
| `(ctx, ...names: string[])` | `h(ctx, ...p)` with `p: string[]` |
| `(ctx, n: number, ...names: string[])` | `h(ctx, p[0] as number, ...(p.slice(1) as string[]))` |

A generic wrapper inside `mion.route()` also compiled, but it breaks on optional params and parses the handler type
instead of the wire type, so it is not the chosen path.

**Open design point:** how the generated file reaches the handlers. Handlers are often inline in `mion.route(...)`,
with nothing to import. Candidate: the generated file exports `register(routes)` typed against the routes object,
and the build appends that call to the router module, the same way the batches table import is appended today.
Not yet proven under scriptc.

### 2. Generated functions are not compilable today

`mion compile --emit-mode ts` already writes a TypeScript tree meant for a native compiler. scriptc's coverage on a
small run-types sample: 16% compiles. Refused:

- the entry tuples (mixed arrays with optional slots, exported as `any`),
- the `createValidateFn` style exports (a cast to an intersection of two generic call signatures),
- everything downstream of those.

The functions also resolve their dependencies through a string registry (`utl.getRT('<key>')`) and their inner
bindings are all `any`.

**Decision:** a new static emit for native targets. Plain named exported functions, direct imports between them, no
tuples, no string registry. prepareForJson / restoreFromJson and the other families get real input and output types,
unions included.

### 3. Wire types

The JSON on the wire is not `T`: Dates and bigint are strings, Map and Set are arrays, and a union travels as
`[typeIndex, value]` where `typeIndex` is the member's position in the union. Some unions skip that envelope as an
optimisation.

**Decision:** the resolver prints the final wire type for every type (it already knows which unions take the
envelope). A TypeScript mapped type is not used: it cannot follow the union rules.

**Tests wanted:** one test per run type for `JSON.parse(x) as Wire` and for the stringify side, as paired frontend
tests like the other families, plus fuzz tests over generated types, unions first.

### 4. Int32

scriptc's `Int32` contract only applies to variables, parameters, class instance fields and function results, and
only when written directly as the annotation. It is refused inside interfaces, type aliases and nested types.

**Decision:** map mion's number formats that fit in 32 bits wherever scriptc accepts the contract, fall back to
`number` elsewhere. Every supported position gets a test, and so does every fallback.

### 5. Full execution chain at build time

The Go resolver writes `<genDir>/api/manifest.json` from the `initRoutes(...)` call, with each route's params,
return type and middleware ids. It only lists public methods: ones that receive or return data. Missing: raw
middlewares, private middlewares, and the ones added with `addStartMiddlewares` / `addEndMiddlewares`.

**Decision:** the full chain must be visible at build time, or the build fails with a clear error. Raw middlewares
are not strongly typed today; typing them is part of this work.

### 6. `any` and `unknown` in user code

All of these compiled and ran correctly: a body field typed `unknown` or `any`, `any[]`, `unknown[]`,
`Record<string, unknown>`, a whole param typed `any`.

**Decision:** banned in static (native) builds, for now. The whole program must be fully typed: user types that
reach a route or a run-type function, mion's own runtime on the static path, and every generated file. A written
`any` or `unknown` there is a build error. This way a build that passes is known to compile fully static. The
scriptc gate is `--fail-on dynamic` plus `--fail-on dynamic-slots`, always on. An escape hatch is designed only
after the strict version works. Other emit modes keep today's rule: a written `any` / `unknown` is data.

Generated code may need `unknown` in a few fixed places that scriptc forces (for example the parse form of a union
envelope, `[number, unknown]`, because scriptc does not check a literal index). Each such place is listed by name in
its spec, kept to the smallest scope, cast to a real type on the next line, and covered by a test that fails when a
new one appears.

### 7. Packaging

`@mionjs/*` packages point at their TS source through a custom `source` export condition. scriptc does not read it,
and it also ignores `customConditions`. In a dev checkout the built JS does not exist, so imports fail. tsconfig
`paths` to the sources works. Published packages (built JS + `.d.ts`) are untested.

## Work split

Each item below is its own spec. Order matters where noted.

1. **Wire types.** Resolver prints the final JSON wire type per type. Per-run-type tests and fuzzing.
2. **Static function emit.** Named, directly imported, strongly typed generated functions. Needs 1 for the types of
   the JSON families.
3. **Full chain at build time.** Raw, private, start and end middlewares in the build-time route table.
4. **Static router files.** The generated body parser and the generated calling file, and how they are injected.
   Needs 1 and 3. Can ship first on today's `any` functions in the slow tier, then gets faster with 2.
5. **Platform adapter and running binary.** `node:http` adapter, build recipe, packaging, an end-to-end binary of the
   bench app, CI gate with `scriptc coverage`.
6. **Int32 mapping.** After 2 and 4. NOT decided: `Int32` turned out to be a build time check, not a data type,
   and the mapping measured no gain. Whether to build it is decided with the user before any work starts.
7. **Benchmark lane.** Memory first, then throughput. After 5.
8. **Optional: binary serialization, native builds only.** A short test first, then a go or no-go with the user.
   run-types had binary serializers on `DataView` and typed arrays; they were removed because JS could not beat the
   engine's JSON. A native build may change that. First quick run: the APIs compile static, but scriptc's JSON was
   still twice as fast as naive binary code. Memory not measured yet. After 5.

Out of scope for now: Bun precompiled, the compact parser, batches, GET `?data=` bodies, removing duplicate `typeof`
checks.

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
// Refused: SC7006, Int32 inside an interface member.
interface P {
  id: Int32;
}
```
