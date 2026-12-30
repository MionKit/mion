---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7b2: generic wrappers that pick a function family get a typed form

## Size

`complex`: one PR across the run-types public types (`getRTFunction`, `RTFunctionByKey`, the multi-family marker's
injected value), core's route adapter, and possibly the Go call-site rewrite (if a wrapper's family types have to be
filled at the user's call, Blocker 3). It changes public types (TypeScript only, breaking) and may change a marker
API (paired `getRunTypeId` tests). Split from part 7b on 2026-12-25: the owner added this scope to 7b, and with it
7b crossed `complex`.

## Problem

A generic wrapper asks for several function families for a type `T` through one marker
(`InjectTypeFnArgs<T, 'validate', 'validationErrors', 'jsonDecoder'>`) or recovers one family from an injected entry
with `getRTFunction<'validate'>(fns?.[0])`. Inside the wrapper `T` is a type parameter, and the public types answer
every generic family at `T = unknown`. So the functions a wrapper holds take `unknown` (or core's own `any`), and a
wrapper built with scriptc calls them on the dynamic tier: the slow path the feature removes.

Tiny example, today:

```ts
function guard<T>(fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors'>) {
  const isT = getRTFunction<'validate'>(fns?.[0]);       // (value: unknown) => boolean, whatever T is
  return (v: T) => isT(v);                               // under scriptc: the call is adapted, dynamic
}
```

After this part:

```ts
function guard<T>(fns?: InjectTypeFnArgs<T, 'validate', 'validationErrors'>) {
  const isT = getRTFunction<'validate', T>(fns?.[0]);    // (value: T) => boolean
  return (v: T) => isT(v);                               // static once scriptc specialises guard<User>
}
```

## Context

### Status and order

- Blocked by the order of the feature (next line). The feature's prerequisites (optimised generated code, visitor
  contract test, generated mocks) are merged; checked against main on 2026-12-30.
- Order inside the library work: 7 → 7b1 → 7b2 → 7c → 7d → 8a. This part waits for part 3f (the shared call result
  rewrite), parts 5 and 5b (the families' public types at `T`: validators take `T`, clone wire `JSONShape<T>`, compact
  wire `CompactJSONShape<T>`), part 6 (the receiving functions' typed injected slot) and part 7b1 (the `createX` file,
  `getRTFn` / `usePureFn` type parameters). It may run beside parts 7c and 7d (different files), and merges before part
  8a.
- The build session re-checks this plan against main first.

### Owner decisions

- **Generic wrappers** (owner, 2026-12-25), asked what should happen to wrappers that pick a function family at run
  time (`getRTFunction`, markers covering several families), which cannot know `T` and so keep `unknown`, noting that
  in mion this is only core's route adapter, never built with scriptc: "Add to step 7b". Decided: they get a typed
  form, core's route adapter included; no exception.
- **Split** (2026-12-25): part 7b was re-sized with this scope and the typed Standard JSON Schema boundary; it crossed
  `complex` and became 7b1 (runtime library) and 7b2 (this part).
- Overall rule (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or a decision the owner
  listed explicitly). This part adds none.
- Umbrella rules: nothing stays on the dynamic tier by choice; pins only go down; typing changes annotations and
  casts only, so JS behaviour, the wire and the errors stay the same on Node; types on every typed build; a caller
  holding an untyped value passes it `as any`, never `as unknown as T`.

### How it works today (checked 2026-12-30)

- **`getRTFunction<K>(injected: unknown, fallback?)`** (run-types, exported on `./runtime`) recovers any family's
  compiled function from an injected entry and returns `RTFunctionByKey[K]`, or the fallback (identity) on a key
  miss. `RTFunctionByKey` maps every family key `getRTFunction` can recover to its function type; its comment: "Generic
  families get `T = unknown`; `createX<T>()` keeps `T`." Three marker names are not in it: `mock` (its slot holds `T`'s
  own entry, and the typed mock lookup is part 7's), `jsonSchema` and `classSerializerReg`. They stay out.
- **The multi-family marker.** `InjectTypeFnArgs<T, F1, …, F12>`: the injected value is an array of entries, one per
  named family in declaration order; a wrapper destructures it positionally or projects it by family tag. A family
  named twice reports `marker-duplicate-function-family`. Helper signatures must spell the marker out (the scanner
  does not follow a local alias over it).
- **Core's route adapter** (the one mion case): `route()` / `middleware()` definitions carry the marker payload for
  the params and the return type. The adapter projects the injected array by family tag, picks the parser strategy
  row by which families are present, resolves each family with `getRTFunction<'validate'>(…)` and friends, and
  stores them in the router's per-route function set (`JitCompiledFunctions`), whose function types are core's own
  `(value: any) => …`. The router dispatches over that set at run time: one registry over every route, each route of
  a different type. Core's headers check uses a two-family marker the same way.
- **The router is not built with scriptc** by any part of this feature (part 5 Limit). The typed form still lands:
  types go on every typed build, and a user's own wrapper built with scriptc uses the same public types.
- **Part 3f's call result rewrite** (shared with part 5b): at a single-family factory site in a typed build the
  call-site rewrite replaces the call's type arguments with the entry module's same-name type (the generated
  function's own type), and a typed first overload returns it. Inside a generic wrapper the site's `T` is a free type
  parameter, so no entry, and no same-name type, is known there; the entries arrive from the wrapper's caller.
- TypeScript fact (part 3f's facts, re-check): an explicit type argument blocks inference of the others, so a wrapper
  writes every type argument it needs (`getRTFunction<'validate', T>(…)`).

## Blockers

1. **`RTFunctionByKey` answers at `T = unknown`.** Solution: `RTFunctionByKey<T>` types every family at `T` with the
   same function types the `createX<T>()` factories return after parts 5 and 5b (validators `(value: T) => boolean`,
   clone wire functions on `JSONShape<T>`, compact on `CompactJSONShape<T>`, string families on `string`). The
   `unknown` default goes (a default of `unknown` invites the slow path); TypeScript-only breaking, a `!` commit.
   `getRTFunction<K, T>(injected, fallback?)` returns `RTFunctionByKey<T>[K]`; its injected slot takes the typed entry
   slot part 6 gave the receiving functions, never `unknown`. Rejected: keeping the default and documenting the
   explicit form (the untyped form stays the easy one).
2. **A generic wrapper's calls are static only if scriptc specialises the body per instantiation.** It does for the
   plain shape: `guard<T>(is: (v: T) => boolean)` returning `(v: T) => is(v)`, instantiated for an object type and a
   union, builds under `--strict --tier static-only` with no finding (probed 2026-12-30). Stage 1 repeats it with the
   function recovered from an injected entry. If scriptc keeps a generic body dynamic, that
   is a scriptc bug with a minimal repro and a registry entry (the allowed exception kind), and the wrapper's docs say
   so; or the part stops and asks.
3. **Value-level JSON families inside a wrapper meet a public type that is not the generated one.** At `T`, the clone
   encoder's public result is `JSONShape<T>` while the generated function returns `W_x` (part 5 records where they
   differ); compact is opaque. A single-family site gets the exact type through part 3f's rewrite; a wrapper does not.
   Solution, decided at stage 1 in this order:
   - (a) the wrapper's marker site joins part 3f's rewrite: a wrapper that declares a type parameter for the
     families' function types (bounded by the public `RTFunctionByKey<T>` forms) gets it filled at the user's call by
     the call-site rewrite with each requested family's same-name type, as part 3f fills a factory's type argument;
     inside the wrapper `getRTFunction` returns that parameter's member. Marker API change: paired `getRunTypeId`
     tests;
   - (b) if (a) cannot type the common shapes, the wrapper requests only families whose public type at `T` equals the
     generated one (validators, the JSON string families), and value-level wire work goes through those.
   If neither holds for core's adapter, stop and ask the owner. Rejected: a cast of the recovered function (scriptc
   adapts it, SC6107); `unknown` inside wrappers (the slow path, refused by the owner's decision).
4. **Core's per-route registry holds routes of different types.** The router stores one function set per route and
   dispatches at run time over all of them, so the registry itself cannot carry one `T`. Solution: the adapter carries
   `T` from the route definition (where the params and return types are concrete) through generic helpers, so every
   function it resolves is typed at that route's types (Blockers 1 to 3); the router's registry stores per-route
   closures built at definition time whose boundary is a type the router already holds for every route (the decoded
   request body or the JSON text), not `any`. Stage 1 checks this keeps Node behaviour (the router suites, the server
   validation tests) and lists every changed core type. If the closure boundary needs a router change beyond the
   adapter and its types, stop and report the size to the owner before building (the part may split again).
   Rejected: a registry typed `any` per route (the slow path); one registry per type (a router redesign).

None other found. Checked: no wire change; no runtime change on Node (types and closure placement only); the router
stays off the scriptc build.

## Design

### End state

- `RTFunctionByKey<T>` with no `unknown` default; `getRTFunction<K, T>` returns the family's type at `T` from a typed
  injected slot.
- Generic wrappers hold typed functions; their inner calls are static under scriptc once instantiated (Blocker 2's
  outcome recorded), value-level JSON families exact through Blocker 3's chosen form.
- Core's route adapter and headers check resolve typed functions at each route's types; the router's registry holds
  typed per-route closures.
- Reused: part 3f's call result rewrite (if Blocker 3 (a)), part 6's typed injected slot, the public family types of
  parts 5 and 5b. New: the `T` parameter on the family map, the typed wrapper form, the adapter's closures.

### Stages (each leaves the tree working)

1. **Re-check and probe.** This plan against main (parts 3f, 5, 5b, 6, 7b1 as landed). Blocker 2's specialisation
   probe; Blocker 3's (a) with `tsc` and the pinned scriptc; Blocker 4's closure boundary against the router suites.
   Record each answer in the first commit; an answer that says stop goes to the owner.
2. **Public types.** `RTFunctionByKey<T>`, `getRTFunction<K, T>`, the typed injected slot.
3. **Wrapper family types** (Blocker 3's chosen form), with paired marker tests if the rewrite changes.
4. **Core.** The route adapter and the headers check on the typed form; the registry's typed closures.
5. **Tests, pins, docs.**

## Tests

- TS type tests (run-types): `getRTFunction<'validate', User>` returns `(value: User) => boolean`; every key of
  `RTFunctionByKey<User>` matches what the matching `createX<User>()` returns; no `unknown` default left.
- Go, resolver (if Blocker 3 (a)): a wrapper's marker site gets the requested families' same-name types as its type
  arguments, both `getRunTypeId` call shapes paired, one test asserting the ids are equal; JS builds unchanged.
- JS, Node: the router and core suites (route reflection, server validation output, headers) unchanged.
- scriptc: a strict feature suite with a user generic wrapper over a validator and a JSON family, instantiated for two
  types, pinned at its measured value (target: no finding at an inner call).

## Docs

- `container/website/content/02.runtypes/02.guide/10.compiler-markers.md`: sections "Requesting Several Functions in One
  Marker", "Turning a Handle into a Function" and "Wrapping Generated Functions" (the `T` argument, the typed result).
- `06.native-scriptc.md`, "Native Fast Path": generic wrappers are static once instantiated (or the registered bug, per
  Blocker 2).
- Breaking (TypeScript only): a `!` commit with a release note (`RTFunctionByKey` needs `T`; `getRTFunction` takes
  `T`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: types only; the router and core suites and the type fuzz lanes cover the behaviour.

## Out of scope

- The runtime library's other untyped signatures and the typed JSON schema boundary: part 7b1.
- Single-family factory call results: part 3f (clone encoder) and part 5b (compact, clone decoders if needed).
- Building the router with scriptc: no part of this feature.

## Limits

- The router is still not built with scriptc; its typed build (emit mode `ts`) gets the typed form.
- If Blocker 2 finds scriptc keeps a generic body dynamic, wrappers stay dynamic until scriptc fixes it, under a
  registered bug with a repro.

## Done when

- No `unknown` default in `RTFunctionByKey`; `getRTFunction` typed at `T` from a typed slot; core's adapter and
  headers check hold typed functions; the router's registry holds typed closures.
- Blocker 2's and 3's outcomes recorded; the new strict suite pinned at its measured value; no pin raised.
- Node suites and fuzz lanes pass; every public type change listed in the PR, the `!` commit carries the release
  note, `final-size` written.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
