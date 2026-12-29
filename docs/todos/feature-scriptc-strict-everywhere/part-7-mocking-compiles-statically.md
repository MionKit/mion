---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7: the rest of mocking compiles statically

## Re-plan needed (owner, 2026-12-26)

The owner chose a generated mock function per type, as its own feature built before this one, and the runtime mock
walker is deleted there. Before building, a planning session rewrites this todo against main: the value type design
below (one shared `MockValue`, converted to `T` per call) is superseded for the walker; options, registry, hook,
Temporal / `URL` and format params facts below still apply to whatever the generated family leaves. The reasons, from
the owner discussion: a dictionary value converted to an interface like `User` was never proven to compile
statically (the probe list below never tests it), and the owner prefers removing the dynamic path over a test-only
exception. The hook described below is gone: typed `values` replaced it, so skip every hook step.

## Size

`complex`: one PR in the run-types library (the mock generator under `packages/run-types/src/mocking/`, the format
mock registry, the mock option types), plus one new strict scriptc suite and the scriptc bug registry. It changes
public mocking types (options, hook, registered format functions), each a decision listed in the PR. TS only, no Go.
If the first probe shows scriptc refuses the value type outright, the walker stage shrinks to registry entries and
marks, and the size drops to `medium`.

## Problem

The mock generator (`createMockDataFn<T>()` and the walker behind it) is a runtime interpreter: it walks the run type
tree of `T` and builds a value. Under `scriptc build --strict --tier static-only` most of it runs on scriptc's
dynamic tier, so every strict build of code that mocks fails, and part 8 cannot build the test suites strict: every
validation suite mocks each case (the mock family of the validation asserts calls `createMockDataFn` per case).

Measured (#813, 2026-12-15, scriptc 0.5.1): in the strict build of the atomic validation suite, 77 mocking functions
are still dynamic (83 before #813), 610 statements on the dynamic tier (664 before). Not re-measured since #815
changed the walkers' writes (2026-12-16) nor since parts 1a to 6: stage 1 re-counts.

Tiny example of the shape that boxes, today's walker:

```ts
function mockVisitor(runType: RunType, options: ResolvedMockOptions, stack: RunType[]): unknown {
  const kind = runType.kind as RunTypeKindValue; // `kind` is typed `unknown` on the node
  ...
  case RunTypeKind.array: { const items: unknown[] = []; ... return items; }
}
```

`unknown` in, `unknown` out, `unknown` node fields read and cast: each is a boxed value in scriptc.

Goal (unchanged from the original request): the mock generator compiles strict with no `any` / `unknown` slow path.
Typing only: the same mocks on Node, same public behaviour, same seeded values.

## Status

Blocked, like every part: the generated code optimisation feature and the visitor contract test feature merge first,
then parts 1a to 6 of this feature. The build session re-checks this plan against main before planning (see
"What the prerequisites will likely change" below).

## Context

### How the mock generator works today

- `createMockDataFn<T>(valOrSchema?, options?)` finds the run type of `T` in the runtime cache, merges the factory
  options over the defaults once, and returns a function. Each call merges the call options over that, picks the
  random source (`new MockRandom(seed)` when a seed is set, else the shared native instance), then runs the walker
  (`mockRunType`) or, with `invalid: true`, the invalid walker (`mockRunTypeInvalid`).
- Mocking has no per-type generated function. Unlike every other family, the Go resolver emits nothing for it: the
  walker reads the run type tree at runtime.
- The walker (`mockType.ts`) is one visitor over every kind (`mockVisitor`, a `switch` with
  `default: kind satisfies never`), plus helpers: object building (index signatures, `formattedObject` key bounds,
  `patternProperties`, `propertyNames`), Map and Set (`drawCollectionEntries`, shared `contains` / `uniqueItems`
  draw), template literal strings, Promise, the non-data mocks (`nonDataTypes`).
- Rejection sampling: a structural format node (`formattedArray`, `formattedObject`, ...) draws up to 32 candidates
  and keeps the first that `structuralFormatAccepts`; `contains`, `patternProperties` and `propertyNames` test
  candidates with the loose matcher (`childMatch.ts`, `childMatchVisitor`, another kind visitor over values).
- The invalid walker (`mockInvalid.ts`) mocks a valid value, collects every position by walking the value with its
  node, picks one by depth, and replaces it with a value of the wrong type, copying the path (never mutating).
- Format mocks: `registerMockingFunction(kind, fn)` keeps one function per kind (string, number, bigint); each is a
  switch on the format name. Users register their own (public, guide page "Format-Aware Mocks"). String formats can
  name a generator (`registerMockGenerator`, typed `(ctx) => string` already).
- After the kind mock, a node with a format annotation runs its generated format transform (`fmt` family, looked up
  through `findRTForType`), so a mock of a lowercased format comes out lowercased.
- Hooks (`MockNodeHook<C>`): a caller cursor of their own type `C`, stepped down per property / item / slot / Map key
  or value / Set member; the hook can supply a value, bounds, a length or presence.
- Randomness: every draw goes through one `MockRandom` instance carried on the options. Seeded output depends on the
  exact order of draws (`mockSeed.test.ts` pins it); native mode must call `Math.random()` live (the fuzz harness
  swaps it).

### History (what earlier PRs already did)

- #813 (2026-12-15): the walker reads a typed, fully resolved options bag (`ResolvedMockOptions`, internal) merged
  once per call; typed helpers (`injectedIdOf`, `runTypeIdOf`, `hasFlag`, `mergeMockOptions`, `shortArrays`, ...);
  `DeepPartial` keeps a hook whole; a call-time hook needs `root`. Dynamic mocking functions 83 → 77. Strict pin
  `features/inlineFactoryCalls` SC6001 6 → 5, SC6107 167 → 159. No `scriptc-allow` mark added.
- #815 (2026-12-16): removed every computed-write trigger of scriptc bug 30 (`computed-write-class-dispatch`: a
  computed write, `Object.assign`, `Reflect.set` or `defineProperty` into an object scriptc did not see built as a
  `{}` literal in the same function makes every class method call in the program dynamic). The mock walkers now
  write only into literals they built; the invalid walker copies the path; `MockOptions.parentObj` is gone. Its probe:
  `MockRandom` + a class with a method + the old rebuild, 71 dynamic functions; with only the computed write removed,
  41, every `MockRandom` method static.
- Still: in a real program `MockRandom` stays dynamic. #815's bisect points at the untyped entry walker
  (`runtypes/entryTuple.ts`) and the native test runner, not at a write. Part 6 types both.

### Known causes of the 77 (from the original request, re-measure first)

- **`MockRandom` method calls**: every class method call in the program is dynamic. No computed write causes it any
  more; the untyped entry walker and the native test runner still do. Re-measure once part 6 has typed them.
- **`MockOptions` keeps open pools**: `unknown[]` (`anyValuesList`) and `unknown` (`promiseReject`), and per-kind
  options read by key (`optionalPropertyProbability[name]`, `tupleOptions[index]` / `paramsOptions[index]`, format
  params read by name off a `Record<string, unknown>`).
- **The walker** (`mockType.ts`, `mockInvalid.ts`, `childMatch.ts`, `generators/`) dispatches on the run type tree and
  returns values of any shape.
- **`mergeMockOptions` takes `DeepPartial<RunTypeMockOptions>`**, a conditional mapped type.
- The strict-tests plan's first PR listed the same leftover: "`MockOptions` and the mocking helpers take open
  records and run dynamic", pinned meanwhile, each pin naming the work that removes it.

Found while planning (re-check each):

- Every node field the walker reads is typed `unknown` on the public `RunType` (`kind`, `subKind`, `name`, `literal`,
  `values`, `flags`, `optional`, `typeName`), "typed permissively, the concrete schema lives on the Go side". Each
  read is a cast of a boxed value. Re-check: the `RunType` interface in `runtypes/types.ts`.
- `FormatAnnotation.params` defaults to `Record<string, unknown>`; the format mocks cast it per format name
  (`params as StringParams`, `as Partial<UUIDParams>`, ...).
- The format transform is looked up as `(value: unknown) => unknown` and called with the mock.
- The hook cursor is stored as `unknown` (`hookCursor`), so every hook call passes a boxed cursor to the user's typed
  method.
- The Temporal mocks reach `globalThis.Temporal` through a cast and type every instance `unknown`. scriptc 0.5.1 has
  no lowering for Temporal, nor for `URL` (SC2020): nine suite or file pins in `scripts/core/scriptc-suites.mjs` give
  "Temporal" or "URL/Temporal (scriptc 0.5.1 SC2020)" as their reason (`mocking/mockSeed` among them), and no scriptc
  bug registry entry names either.
- `MockFormatFn` returns `unknown`; a registered user function is a function value typed loosely.

### Owner rules that apply (umbrella, 2026-12-15)

- Nothing stays on the dynamic tier by choice. The only allowed exception is a real scriptc bug: an entry in the
  scriptc bug registry (`ts-go-runtypes/pkg/target/scriptc_workarounds.json` + its repro under
  `testdata/scriptc-bugs/`) with a minimal repro and the scriptc version.
- Pins only go down.
- Typing changes annotations and casts only: same JS behaviour on Node.
- From the original request: a public type change is listed in the PR with its reason; prefer none.
- Overall note (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed).
- The rest of the library after this part is split three ways (owner, 2026-12-25): 7b the runtime library (runtime
  utilities, class registry, schema helpers), 7c generated code stops calling the untyped built-ins (a typed cycle
  walk per type, a typed unknown-key check, typed unique items), 7d pure function modules write no `any` (7d may run
  beside 7b). Code that never runs under scriptc (the `new Function` rebuild, the runtime class registry) is left out
  of the scriptc build through a scriptc-only import file, like the collection brand one: not an exception. Part 7b
  was later split (2026-12-25) into 7b1 (runtime library) and 7b2 (generic wrappers typed, owner decision).

The original request allowed one exception: "code that really walks a value of unknown shape carries a
`scriptc-allow SC6107` mark naming the scriptc bug that blocks the typed form". Under the rules above that holds only
when a registered scriptc bug blocks the typed form. A value "of unknown shape" has a typed form here (the value type
below), so a mark needs the bug that refuses it.

## Blockers

**1. The prerequisites move code under this plan.** The optimisation feature, the visitor contract test feature and
parts 1a to 6 merge first. Solution: the build session's re-check reads "What the prerequisites will likely change"
below and re-measures before planning. Rejected: building before them (owner, 2026-12-25).

**2. `MockRandom` is dynamic until part 6.** Every `MockRandom` method call is dynamic in a real program (bug 30 style
class-method dispatch, today traced to the entry walker and the native runner). Solution: part 6 makes them static;
this part starts by re-measuring. If `MockRandom` is still dynamic after part 6, stop and report: part 6's done-when
says no `MockRandom` function is dynamic. Rejected: replacing the class with free functions (a public class users
receive in registered format functions; a public change for a cause part 6 removes).

**3. Values whose shape is known only at runtime.** The walker builds a value from a run type tree, so its result has
no static type; `unknown` is the dynamic tier. Solution: one closed value type for everything a mock can hold
(below, "the value type"). Every walker and helper takes and returns it. Rejected:
- keep `unknown` and mark each walker `scriptc-allow SC6107`: no scriptc bug blocks a typed form, so the owner rule
  forbids it;
- `any`: the same dynamic tier;
- a non-recursive top type (`string | number | ... | object`): reading the keys of an `object` is dynamic (the strict
  fast path suite's pin is exactly a for-in over `object`);
- per-type generated mock functions in this part: the full fix, but a new generated family (see Out of scope).

Known scriptc bugs this value type will likely hit, each already in the registry:
- bug 7 `recursive-union-set-map-arm`: a recursive union with a Set or Map arm does not compile (SC2009), nothing
  works around it. So the Map and Set arms cannot hold the value type itself;
- bug 3 `recursive-json-union-literal`: an object literal typed as a recursive JSON union throws at run time
  (generated code builds such rows field by field);
- bug 9 `typed-set-recursive-union-from-untyped`: a typed Set of a recursive union, passed from untyped code, throws;
- bug 15 `record-union-literal-as-unknown`: once an object literal fills a `Record<string, number>` union, `typeof` on
  a record seen as unknown segfaults;
- bug 14 `typed-set-as-unknown`: a typed Set or Map cannot be passed where `ReadonlySet<unknown>` is expected (the
  structural format checks take those today).
Solution: probe first (stage 1). Where scriptc refuses or misruns a form, the refusal is one of these bugs (or a new
one, registered with a repro): that function keeps the narrowest untyped slot (for bug 7, Map / Set entries typed
`unknown`) with a `scriptc-allow` mark naming the bug. No mark without a bug.

**4. Node fields are `unknown`.** The walker cannot read a node statically while `RunType`'s fields are `unknown`.
Solution: the node's fields get their real types (`kind: RunTypeKindValue`, `subKind`, `name: string | number`,
`flags: string[]`, `values`, `literal` as the literal union plus the template literal envelope, format params by
format name). This overlaps part 6, which types the entry walker that builds the nodes: if part 6 typed the node's
fields, this part only reads them; if not, this part types them (a public type change on `RunType`, listed in the
PR). Re-check which at the start. Rejected: per-read typed readers (`kindOf(node)` with `typeof` checks): each still
reads a boxed field. Risk: a field typed as the kind union makes every `switch` on it fall under the visitor rule
(`ts-go-runtypes/AGENTS.md`): a switch over node kinds names every kind and ends in
`default: { kind satisfies never; ... }`. The template literal placeholder switch and the index signature key switch
(both `switch (kind as number)` with a plain `default`) then either list every kind or stay a typed subset with a
reason.

**5. Format params are a `Record<string, unknown>` cast per format.** Solution: the format annotation becomes a union
keyed by format name, each with its own params type (the params types already exist: `StringParams`, `UUIDParams`,
`DateParams`, `FormattedCollectionParams`, ...). The format mocks narrow on the name and read typed params. The
registry gets one typed slot per kind: the string slot returns `string | undefined`, number `number | undefined`,
bigint `bigint | undefined` (overloads of `registerMockingFunction` by kind). Public change: `MockFormatFn`'s return
type. The guide example (returns a string or `undefined`) still compiles. Rejected: keep `unknown` returns: a
registered function then returns a boxed value to the walker. Depends on blocker 4 for the annotation's type.

**6. The hook cursor is a caller type.** `MockNodeHook<C>` is generic over the caller's cursor; the options bag types
the hook `MockNodeHook` (so `C = unknown`) and the walker stores the cursor as `unknown`. Solution: bind the hook once
where its `C` is known: the factory interface (`CreateMockDataFn`) and the returned function each take a type
parameter for the cursor, inferred from the passed hook, and an internal generic `bindHook<C>(hook)` turns it into a
cursor-free bound hook (descend returns the next bound hook or `undefined`; value / bounds / length / presence take
only the node). The walker sees only the bound hook. Probe in stage 1: if scriptc still boxes the cursor of a generic
instance, that is a scriptc bug to register (repro: a generic function closing over a `C` value), and the binding
carries its mark. Rejected: a cursor-free public hook API (a hook returning a new hook from `descend`): breaks every
user hook; the owner prefers no public change.

**7. The format transform is looked up untyped.** Solution: only string formats declare a transform (the Go format
transform family: string transforms at any position, objects / arrays / tuples only recurse to reach them; Map, Set,
Date and union arms pass through). So the walker looks the transform up as a typed string-to-string function and
applies it at string nodes only. Risk: today a compound node with its own format annotation (a `formattedObject`, a
`formattedArray`) also runs its type's transform, which re-runs the leaf transforms already applied below. That is
harmless for idempotent transforms (trim, case); check `replace` and `stripSeparators`: if a compound node applies a
non-idempotent leaf transform twice today, that is a bug, fixed here with its own test. Rejected: keeping the
compound call: it needs the transform typed by the compound's own type, which the walker does not have.

**8. Temporal and `URL`.** scriptc 0.5.1 lowers neither (SC2020), so the Temporal mocks and the `URL` object mock
cannot be static. Solution: a registry entry each, with a repro (if still missing when this part builds), and a mark
naming it on the access; their values join the value type as opaque arms. Rejected: typing the instances as
interfaces only (the global read stays dynamic).

**9. Seeded draw order.** Seeded output is a function of the exact order of `random.*` calls. Solution: no stage
reorders a draw; `mockSeed.test.ts` and the invalid-mock distribution test are the check. The native `MockRandom`
soundness contract (call the platform source inside each method) stays.

None found for: bundle size (mocking is its own entry, off the main one), the wire, the Go side.

## Design

### End state

- **The value type** (exported from the mocking entry as `MockValue`): `string | number | bigint | boolean | symbol |
  null | undefined`, arrays of it, records of it keyed by string or number, `Date`, `RegExp`, `Error` (for
  `promiseReject`), `Promise<MockValue>`, the non-data function mock, the non-serializable natives the walker builds
  (`ArrayBuffer`, `DataView`, typed arrays), Map and Set (entries typed `unknown` while bug 7 holds, marked),
  Temporal and `URL` instances (opaque, blocker 8). Every walker and helper takes and returns it: the walker, the
  object / collection / template / promise helpers, the invalid walker (targets, `negativeFor`, the path copy), the
  loose matcher, the structural format checks and the unique tracker.
- **Options**: pools typed with the value type (`anyValuesList: MockValue[]`, `objectList` as records of it,
  `promiseReject?: MockValue`); per-property and per-element tables stay keyed tables of typed values. Call-time and
  factory-time options use `Partial<MockOptions>` in place of `DeepPartial`. Fact (re-check by reading the type): over
  `MockOptions`, `DeepPartial` equals `Partial` but for `optionalPropertyProbability` values also allowing
  `undefined`, since every other field is a primitive, an array, a `Date`, a `MockRandom` or a hook, all kept whole;
  and `mergeMockOptions` reads only the `mock` slot and the hook, so a field a user augments onto
  `RunTypeMockOptions<T>` is not read by the walker either way (`mockOptionsAugmentation.test.ts` keeps passing).
- **Registry**: typed per kind (blocker 5); format params typed by format name.
- **Hook**: bound once, cursor-free inside the walker (blocker 6).
- **Nodes**: typed fields (blocker 4).
- **Format transform**: typed string-to-string lookup at string nodes (blocker 7).
- **Boundary**: the function `createMockDataFn` returns keeps its public type `(options?) => DataOnly<T>`; the value
  type is converted to `DataOnly<T>` once per mock call there (Limits).
- **Lock-in**: a new strict scriptc suite (a `features/scriptcStrictMocking`-style suite in the strict pool of
  `scripts/core/scriptc-suites.mjs`) mocking one type per kind group (atomic, array, tuple, object, index signature,
  union, Map / Set, template literal, Promise), a seeded mock, an invalid mock, a hook and a registered format
  function, pinned at its measured count (the goal: only bug marks, no finding). Part 8 later moves every suite to
  strict; this one already is.
- Each `scriptc-allow` mark in the mock generator names a registry bug; the strict build of the atomic validation
  suite lists only those functions as dynamic.

### Stages (each leaves the tree working)

1. **Re-check, measure, probe.** Re-check this plan against main (prerequisites landed). Measure: keep a copy of the
   atomic validation suite (`pnpm miondevx core scriptc-suites --suite validation/Atomic --keep`; the suite is not in
   the strict pool), compile it with `--target scriptc`, run `scriptc build --strict --tier static-only`, then
   `scriptc coverage --explain-dynamic`; count the dynamic functions defined under `src/mocking/` and group them by
   cause (`MockRandom`, options, node reads, values, hook, registry, Temporal / `URL`). Record the before count for
   the PR.
   Probe in small strict builds, one at a time: the value type with records and arrays (build, return, read back);
   with Map and Set arms (expect bug 7); a record literal filled then returned as the value type (bug 3 / 15); a
   generic hook binding closing over a `string` cursor; a typed per-kind registry slot called through the Map; a
   typed string-to-string transform lookup. Each answer decides its stage below; a refusal is matched to its
   registry bug or registered as a new one with a repro.
2. **Options and registry.** `Partial<MockOptions>` in place of `DeepPartial`, pools typed, the registry typed per
   kind, format params typed by name (with blocker 4's annotation type), generator signatures checked (already
   `(ctx) => string`). Node behaviour unchanged; type tests updated.
3. **Node fields** (only if part 6 left them `unknown`): the real field types on `RunType`, every switch on a typed
   kind following the visitor rule.
4. **The value type through the walkers**: walker, helpers, invalid walker, loose matcher, structural checks, unique
   tracker. Same draws in the same order. The typed transform lookup.
5. **Hook binding.**
6. **What scriptc refuses**: Temporal, `URL` and every probe refusal get their registry entry (repro + scriptc
   version) and a mark naming it, on the narrowest line.
7. **Lock-in suite and pins**: the new strict suite at its measured pin; every strict pin that drops (mocking code is
   in `features/inlineFactoryCalls` today) lowered to the measured value; none raised.

## What the prerequisites will likely change under this plan

- **Optimise generated code, part 6 (types said once)**: the typed factory header loses its function type and its
  `utl: RTUtils`; the entry's `createRTFn` stays typed `(utl) => unknown`, and each typed lookup names its own type.
  The walker's format transform lookup (blocker 7) must name its type the same way generated lookups do. Format
  helpers type their locals with known types: no effect on the mock walker.
- **Optimise part 5 (never compile dropped work)**: may change which noop `fmt` entries exist; the walker already
  treats a missing or noop transform entry as "no transform". Re-check that path.
- **Optimise part 7 (nodes for text)**: Go internals only (locals like `cyR`, the class handler module, the format
  helper context); no effect on mocking.
- **Optimise parts 3, 3b, 4**: output bytes and hoisting; no effect on the walker. They may move strict pins: read the
  pins on main, not the numbers above.
- **Visitor contract test, part 3 (TS)**: adds a per-kind Vitest row test (one row per kind and `ref`, run against
  the real function) for every TS `...Visitor` without one. `mockVisitor` and `childMatchVisitor` have none today, so
  they will have one. Those row tests are this part's safety net: typing keeps every row's answer. A new switch over
  kinds added here is a `...Visitor` with its own row test.
- **Part 6 of this feature**: `MockRandom` static (blocker 2); possibly the node fields typed (blocker 4). Read part
  6's merged PR for both.
- **Parts 1a to 5**: generated code, not the walker. Part 5 (typed inputs by default) may change the validators the
  validation suites call after mocking; no effect on the mock values.

## Tests

- Node: every mocking suite (`test/suites/mocking/`) passes unchanged, including the seeded values (`mockSeed`), the
  invalid mocks and their depth distribution, hooks, per-element options, collection keywords, credit cards.
- Fuzz lanes (`unit`, `types`, `nondata`) pass: they mock through the same generator.
- Type tests (`test/types/mockCallOptions`, `mockReturnType`, `mockOptionsAugmentation`, `mockGenerators`): updated
  for each public change; new ones pin the typed registry slots (a string slot returning a number is refused) and a
  hook whose cursor type is inferred.
- The visitor row tests of `mockVisitor` and `childMatchVisitor` (from the visitor contract feature) keep every row.
- If blocker 7's check finds a double-applied transform: a test of a compound annotated node over a `replace` format.
- scriptc: the new strict suite at its pin; `pnpm miondevx core scriptc-suites --strict` with no pin raised; the
  mocking suites in the plain scriptc lane as today; each new registry entry's repro in the registry test.
- The atomic validation suite's strict build: dynamic mocking functions before and after, in the PR.

## Docs

- Native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing section
  "Compiler Limits": the mocking lines (mocks of classes, callables and types with methods; index signatures crashing
  in mocking) re-checked against the strict build and updated; the section's list of code that runs dynamic gains
  whatever mocking keeps marked, with its scriptc bug. Fix the generated files table line that lists "mock functions"
  among the compiled per-type functions in `<genDir>/types/*.ts`: mocking has no per-type function.
- Mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`), existing sections "Mock
  Options" (pool types), "Per-Node Hook" (cursor type inferred) and "Format-Aware Mocks" (typed return per kind).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new fuzz test: typing only, no new behaviour. The existing fuzz lanes already use the generator as an oracle (every
mock validates); they must stay green.

## Out of scope

- **Per-type generated mock functions** (the generator emitting a typed mock per type): the full fix for the walker,
  removing the runtime interpreter and the boundary conversion. The original request said they "belong to the
  generated-code typing work", but no part of this feature takes them: parts 1a to 4 type the families that exist, and
  mocking is not one. It is a new generated family over every kind, hooks, registered format functions, structural
  rejection sampling, invalid mocks and seeded draw-order parity: feature-sized. Taken by nobody: they stay out of
  this feature (owner, 2026-12-25). Any walker this part leaves marked is listed in the PR as a gap a generated mock
  would close.
- **The cycle walker** (`nav` / `dfs` of the circular reference check, the `findCycle` pure function) also walks
  values of any shape: it reads `value[key]` through `as any`, iterates arrays, Sets, Maps and own keys, and stores a
  descent stack of `unknown`. It is not mocking: the armed `{rejectCircularRefs: true}` validators, error collectors,
  parse and JSON functions call it inline with their own input and a skeleton the Go side bakes per type. A typed
  value cannot reach an `unknown` parameter without boxing, so its static form is a typed walk generated per type from
  that skeleton: generated-code work on input checks. Owner: part 7c (owner split, 2026-12-25; part 5 did not take
  it). The earlier proposals (part 5, else a part of its own after part 6) are superseded. Not taken here.
- Moving the mocking suites and the validation suites to strict: part 8.
- Typing the entry walker and the native test runner: part 6.

## Limits

- The value a mock call returns is built as the value type and converted to `DataOnly<T>` once per call, at the
  function `createMockDataFn` returns: a scriptc checked conversion, not a native struct built in place. Only per-type
  generated mocks remove it.
- User callbacks stay function values: a registered format function, a generator and a hook run through their typed
  slot; one whose type differs from the slot's is adapted at the call.
- Map and Set mocks hold `unknown` entries while scriptc bug 7 holds; Temporal and `URL` mocks stay unavailable
  natively while scriptc lowers neither. Each such line carries a mark naming its bug.
- Public type changes (each listed in the PR): `MockOptions` pool types, `MockFormatFn` return per kind, the hook's
  value type and inferred cursor, `RunTypeMockOptions.mock` as `Partial<MockOptions>`, the new exported `MockValue`,
  and the node fields if this part types them.

## Done when

- The mocking functions in the strict build of the atomic validation suite drop to the marked ones only, each mark
  naming a registered scriptc bug; the count before and after is in the PR.
- The new strict mocking suite builds strict at its measured pin; no strict scriptc pin rises; pins that drop are
  lowered to the measured value.
- Node mocks unchanged: the mocking tests (seeded values included) and the fuzz lanes pass.
- Every public type change is listed in the PR with its reason; the type tests pin each.
- Every walker left marked is listed in the PR as a gap per-type generated mocks would close.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner decisions

- **Per-type generated mock functions: nobody in this feature** (owner, 2026-12-25, as recommended). Mocks run in
  tests, not on hot paths; a generated mock family is feature-sized; this part's value type already removes every
  dynamic function scriptc does not refuse. The cost: one checked conversion per mock call (Limits). The rejected
  alternative: a new part after part 7, sized as its own feature.
