---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3a: atomic types, arrays and tuples typed, rest-not-last tuples included

## Size

`complex`: one PR across the Go resolver (the marker scan, the API types check, the diagnostics catalog, the tuple
wire model and the JSON emitters of every family) and the typed output contract. It removes a user-facing diagnostic
(`marker-tuple-rest-not-last`) and gives a refused type a wire under `fixedTuples`: a decision the owner sees in the
plan. The atomic and array leftovers are small; the rest-not-last tuple is most of the work.

## Problem

After parts 1a (printers answer type nodes) and 1b (the typing contract) and part 2 (the coverage test with its pinned
gap list), the atomic, array and tuple kinds still own these gaps:

- **Rest-not-last tuples are refused.** A tuple whose rest is not its last element (`[...string[], number]`,
  `[boolean, ...string[], number]`) fails any `fixedTuples` build with `marker-tuple-rest-not-last`, and
  `target: 'scriptc'` forces `fixedTuples` on. So a scriptc user cannot use such a type at all. Owner rule
  (2026-12-15): sites `--target scriptc` refuses today are in scope and get a typed form like any other kind.
- **The tuple trim helper takes `any`.** Without `fixedTuples`, an encoder of a tuple with an optional item trims the
  literal back to the value's length through one hoisted helper, `function trimTuple(tuple: any, length: number)`. A
  precise tuple parameter would need a generic helper. That `any` is this part's (part 4 takes it only if this part did
  not).
- **A readonly array or tuple written in place loses its types.** The format transform family writes formatted members
  back into the value. TypeScript refuses a write into a readonly array or tuple, so any walk that reaches a readonly
  node takes the loose body (inner `any`, result `any`).
- **List locals typed `any[]` / `unknown[]`**, in the plain decoders and for optional / rest tuples. A tuple decoded
  into a list (`const t0: any = [ctxFn0(el0), o0]` / `const t0: any[] = []`), the plain array restore's `unknown[]`,
  parse's `new Array(v.length)` lists (`const r0: unknown[] = new Array(el0.length)`). One type per list, the item's own
  where it has one.
- **The plain typed build (`emitMode: 'ts'`) puts `Date` and every builtin class behind the loose gate** in the
  removeUnknownKeys family (see Context), though its body is the same as the scriptc one.

Tiny example, the refusal today (fixedTuples on, so every scriptc build):

```ts
type Scores = [boolean, ...string[], number];
createJsonEncoderFn<Scores>(); // error marker-tuple-rest-not-last: no function built
```

After: the build writes `[true,["a","b"],3]` for `[true, "a", "b", 3]` (every slot at its position, the rest's items
one array in the rest's own slot), and reads it back.

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` and no `unknown` in generated code, inputs
  included. Nothing stays on the dynamic tier by choice; no limit is "parked", "kept dynamic" or "by design".
- The only allowed exception is a real scriptc bug: an entry in the scriptc workaround registry
  (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`, its repro under `testdata/scriptc-bugs/`) with a minimal
  repro and the scriptc version.
- Pins only go down: no part raises a strict scriptc pin, moves a suite or row to non-strict, or skips a strict row. A
  part that finds new findings types them in the same PR or stops and asks.
- Sites `--target scriptc` refuses today are in scope: rest-not-last tuples (this part) and test-local classes (part
  3f). Only a root the user typed `any` / `unknown` stays refused, and `strategy: 'mutate'`, which the owner keeps
  refused as an explicit exception (2026-12-25; part 3g).
- Typing changes annotations and casts only: the JS behaviour, the wire and the errors stay the same on Node. The one
  wire this part adds is for a type every `fixedTuples` build refuses today, so no existing wire changes.
- Fix with a general pattern, not issue by issue (the original part 3 text): per-kind parts, in the node order the
  wire types work used (atomic, arrays, objects, recursive, unions, others). Each part gives its kinds a typed form
  through the contract (part 1b) and removes their predicates from the loose path; part 4 then deletes the loose path.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode. Node types follow the same rule.
- **History, superseded:** the fixed-length tuple wire work (2026-12) decided "leading and middle rests are unsupported
  by design (user decision)" and added the refusal. The 2026-12-15 owner rule above replaces that decision: the
  refusal goes.

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the one loose gate on every typed build. So this part types its kinds on the plain typed build
(`emitMode: 'ts'`, the JS target) as well as under `target: 'scriptc'`. The owner confirmed it (2026-12-25), as the
part planners recommended. Cost here: the `Date` / builtin class predicate of the removeUnknownKeys gate (below) and
the trim helper (only reachable without `fixedTuples`, so only on the plain typed build) exist only because of this
rule. Superseded by the decision: "if the owner says no, both drop out of this part".

### How it works today (main `ce9995ede`, 2026-12-30)

- The Go resolver generates each type function as a tree of code nodes, printed once as JS and once as TypeScript.
  A family (clone encoder `pjs`, clone decoder `rjs`, compact encoder `cj` / decoder `cjr`, parse `prs`, validate
  `val`, validation errors `verr`, removeUnknownKeys `ruk`, format transform `fmt`, JSON parse `jpCL`) walks the run
  type with a walker. The walker's loose gate (`useLooseInner`) decides per walk whether the body is typed or loose;
  each predicate in it is a node kind with no typed form yet. Part 1b turns each predicate into a named gap reason with
  an owner part; this part owns the tuple, array and atomic ones.
- **The tuple wire model** lays out a tuple's slots once for every family. Without `fixedTuples` the wire is short (a
  missing optional inside is `null`, trailing absent items make it shorter, a rest spreads inline). With `fixedTuples`
  it is full length: a missing optional is its absent marker (the first of `0`, `null`, `false` the type cannot hold),
  and the rest's items are one nested array in the rest's slot. The model already knows a "middle rest" (a rest slot
  with items after it): its fixed-length check tests the rest's own position (`v.length !== n || !Array.isArray(v[r])`),
  and the batch `null` placeholder types bail out on it ("indexed access past a middle rest names the rest's type").
  The decoders read items after a middle rest from the end (`v[v.length - k]`) in the short wire, a fix of the
  encoder wire inconsistencies work (every family read them at their declared index before).
- **The refusal** lives in the marker scan (`compiler/resolver/tuple_rest_walk.go`): under `fixedTuples` it walks the
  marker's type, finds the first tuple whose rest is not last, and reports `marker-tuple-rest-not-last` (level error,
  no function built). The API types build repeats the check for route methods, since the client bundle never sees the
  marker call. The schema document's `tsTuple.rest` is an index, and today the slot it names is always the last.
- **Optional and rest tuple values under scriptc** are a real scriptc bug: bug 13 `optional-rest-tuple-value` (a tuple
  type with an optional or rest element cannot hold a value, SC2001; capability `UntypedOptionalRestTuples`, scope
  typed). So a typed-input decoder of such a tuple stays loose under that capability. The bug's repro says strict
  refuses the user's own value type too, while a non-strict build holds it as a checked dynamic value (SC6104). Bug 4
  `spread-tuple-parse-unchecked` (scope all, capability `UntypedSpreadTupleDecode`): a typed `JSON.parse` or cast never
  checks a spread tuple, so without `fixedTuples` a wire reaching one is read untyped. Under `target: 'scriptc'`
  `fixedTuples` is forced on, so bug 4 only reaches the plain typed build and the scriptc suites lane's non-fixed
  builds.
- **The removeUnknownKeys gate on the plain typed build.** The value-copy body (`typedBody: value`) is loose when the
  type is not data-only (`DataOnlyValues` is a scriptc-scope capability) and reaches an index signature, a Map, a Set,
  any class kind, an optional or non-enumerable property, or a non-data node. `Date` is a class kind, so
  `removeUnknownKeys<Date[]>` and `removeUnknownKeys<[Date, bigint]>` are loose on the plain typed build, while their
  bodies are the same as on scriptc.
- **The format transform gate**: the in-place body (`typedBody: inPlace`) is loose when any reachable node is
  readonly (array, tuple or property). This part takes readonly arrays and tuples; part 3b takes readonly properties
  with the same mechanism.

### Facts found (probes run again on 2026-12-30)

Probe recipe used for every fact below: a scratch project with a tsconfig (`strict`, `customConditions: ['source']`,
`outDir`, `rootDir`, `plugins: [{name: 'mion', onlyDataTypes: false}]`), `node_modules/@mionjs/run-types` linked to
`packages/run-types`, one file calling every family on a few aliases, then `mion-bin/mion compile --target scriptc
--gen-dir gen` (and `--emit-mode ts --fixed-tuples --gen-dir gents` for the plain typed build). Read each
`gen/types/<hash>_<id>.ts` after `createRTFn:`. The TypeScript errors about `.ts` import extensions are harmless here.
scriptc itself could not be run on the planning host (its native install was not built), so every scriptc answer below
is a gate of stage 1.

- Under `target: 'scriptc'`, the types `{s: string; n: number; b: boolean; big: bigint; d: Date; l: 'on'; nu: null;
  u?: undefined}`, `Date[]`, `readonly Date[]`, `bigint[]`, `[Date, bigint]`, `readonly [Date, bigint]`,
  `[at: Date, n: bigint]`, `Date[][]`, `{a: Date}[]`, `[{a: Date}, string]`, `bigint` and `Date` produce no `any` /
  `unknown` in any family's body except: the plain validators' inner `v: any` and outer `unknown` (part 5), and
  removeUnknownKeys' array item function `v.map(function(e0: any){…})` (part 4, see Out of scope). So under scriptc
  these kinds are typed today, apart from the gaps in Problem.
- `[Date, ...bigint[]]` (trailing rest) and `[Date, string?]` (optional) under scriptc: their wire is fixed (`W =
  [string, string[]]`), the encoders are typed, the typed-input decoders and parse are loose under bug 13 (`function
  Tkkg_x(v: any): any`, `const t0: any = [ctxFn0(el0),...a0]`).
- On the plain typed build, removeUnknownKeys of `Date`, `Date[]`, `[Date, bigint]`, `readonly Date[]` and `[{a: Date},
  string]` is loose (inner `(v: any): any`), purely through the class predicate (`Date`). The plain wire-side decoders
  of every type are loose there too: that is part 5's (fromJson families).
- `tsc --strict` accepts the trim done on a typed local, no helper:
  `const t: [string, number?] = [v[0].toISOString(), v[1]]; while (t.length > v.length) t.pop(); return t;`
  and a mutable mapped view of a readonly object, `const r: {-readonly [K in keyof T]: T[K]} = {…}` (probe,
  TypeScript 5).
- The wireTypesEveryNodeJs rows `tuple with optional slots` and `tuple with a rest` run on Node only: scriptc refuses
  the value types (SC2001 / SC2009), bug 13. They stay there; this part does not move them.

### What landed under this plan (2026-12-30, main `ce9995ede`)

- No factory header type, no return cast; the trim helper is `(tuple: any, length: number)`; batch `null` slots have one
  helper. Arrows are function nodes, so inline item callbacks have real parameter positions.
- Under scriptc, and in a typed parse, the list locals of a tuple with no optional or rest item are typed already
  (`const t0: T_x = […]`, `const a0: T_x = new Array(…)`). Left: the plain typed build's lists, and every list of an
  optional / rest tuple.
- **A mock builds an optional or rest tuple with no `any`.** `mockTuple` fills a list and casts it once:

  ```ts
  const items0: T_x[number][] = [first];
  for (…) items0.push(…);
  return items0 as T_x;
  ```

  This builds and runs natively in the suite `mock-types/TupleNative` (`[number, string?]`, `[number, ...string[]]`,
  `[...string[], number]`, `[boolean, ...string[], number]`), on the non-strict build. No strict suite holds such a
  tuple. A decoder can take the same form, see the bug 13 blocker.
- A mock writes into a readonly array or tuple through the run-types type `MockMutable<T_x>`, the precedent for the
  mutable view below.
- New kind walks carry a `//mion:visitor`, `//mion:every-kind` or `//mion:kind-subset` label and a row test.
- **Part 1b (contract), still to come:** the gap reasons this part removes are named "short tuple variadic wire;
  optional / rest tuple value (bug 13); rest-not-last tuple; tuple trim helper" and "readonly array or tuple written in
  place".
- **Part 2 (coverage test), still to come:** its pinned gap list holds this part's rows; this part shrinks it.

## Blockers

- **The fixed wire of a middle rest.** Today's fixed wire puts the rest last, so the batch placeholder types and the
  JSON schema's `tsTuple.rest` assume the rest is the last slot. Solution: the fixed wire keeps every declared slot at
  its own position and the rest's items one array in the rest's slot: `[...A[], B]` → `[A[], B]`,
  `[A, ...B[], C]` → `[A, B[], C]`. Fixed length = number of slots, the rest slot an array, exactly the check the wire
  model already prints for a middle rest. Items after the rest sit at fixed positions on the wire, so no family needs
  the read-from-the-end logic in fixed mode (it stays for the short wire). The `W_` / `C_` printers print the slot
  list in order (`[string[], number]`), a plain tuple type with no variadic, which scriptc can hold. The schema's
  `tsTuple.rest` index names the rest's slot wherever it is. Rejected: moving the rest to the end on the wire
  (`[A, C, B[]]`): every family would map positions back and forth, and the wire would no longer read in declared
  order; keeping the refusal: the owner rule.
- **The value side is bug 13 under scriptc.** `[boolean, ...string[], number]` cannot hold a value under strict
  (SC2001), like a trailing rest. Solution, first choice: every optional / rest tuple decoder takes the mock's form
  above, a typed list and one cast, on every typed build. Then no generated code goes loose for bug 13:
  `UntypedOptionalRestTuples` and its loose branches go, and what strict still refuses is the user's own type, scriptc's
  error on the user's line. Stage 1 checks two things: a strict build of such a decoder reports nothing of its own
  beyond the type, and `JSON.parse` output reaches the list typed (the wire is a plain tuple under `fixedTuples`). If
  either fails: typed encoders, decoders loose under the capability as today, which part 4 turns into a build-failing
  marker naming bug 13. That is the allowed exception (a listed bug with its repro, scriptc 0.5.1), not a choice.
  Rejected: a different value type for the user's tuple (the user's own code holds the tuple type; mion cannot change
  it).
- **The batch `null` placeholder types bail out on a middle rest.** Function parameters cannot have a middle rest in
  TypeScript, so a route's root params tuple never has one, and a nested tuple is never a batch root. Solution: keep
  the bail-out, add a test that a middle-rest root still builds typed (no placeholder). Rejected: printing placeholder
  types for it (no route can produce one).
- **The API types check and the client.** The API types build repeats the refusal for route methods. Solution: it goes
  with the marker one. A client and a server agree on `fixedTuples` already (`rpc-client-types-other-tuple-wire`).
  Nothing else in the client reads tuple slots.
- **A removed thing leaves no trace (root rule).** The diagnostic code, its catalog entry (generated devtools
  `diagnosticCatalog.generated.ts`, the website's `diagnostics-catalog.json`), its slot fixture
  (`pkg/diagnostics/testdata/slots.json`), the devtools tests that expect it, the Go tests that pin it, the scan walk,
  the docs sentence and the "stays out of the fixedTuples suite" test comment all go; the old code then fails like any
  unknown name. No "was removed" hint, no test for its absence.
- **The trim helper has one shared body for every tuple.** A precise parameter needs a generic, a form scriptc may not
  keep static (why main stopped at `number`). Solution: no helper. The encoder declares the literal as a local of the
  tuple's wire type and trims it in place (`while (t0.length > v.length) t0.pop()`), then returns it: same JS cost
  (`pop` allocates nothing), one loop per encoder that trims instead of one shared function. Rejected: a generic
  `trimTuple<T extends unknown[]>` (an `unknown` in the constraint and a generic body scriptc may run dynamic); keeping
  `any` (the owner rule). Only reachable without `fixedTuples` (the plain typed build): under scriptc an optional slot
  keeps its absent marker and the length is fixed.
- **A readonly array or tuple written in place.** TypeScript refuses `v[i] = x` on `readonly T[]` and on a readonly
  tuple. Solution: the transform writes through a local of the mutable view of the node's type: `T_x` with its readonly
  modifiers removed (`{-readonly [K in keyof T_x]: T_x[K]}`, which maps arrays and tuples too; the mocks' `MockMutable`
  is that type), bound once per readonly node (`const m0: <view> = v`), and the writes go to it. `tsc --strict` accepts
  the mapped form on an object (probe); arrays and tuples are a stage-1 gate with tsc and scriptc. Watch bug 30 there: a
  write into an object scriptc did not see built in the same function can make every class method call dynamic, so check
  that an index write through the view adds no SC6107 elsewhere in the program. The view is a contract answer, printed
  by part 1a's printers (1a makes every printer answer the views bodies need), so part 3b reuses it for readonly
  properties. Rejected: a cast at each write (`(v as T[])[i] = x`, one cast per write, and a cast scriptc checks at run
  time); rebuilding the array (breaks the in-place behaviour the family promises).
- **`Date` in the plain typed removeUnknownKeys gate.** Its body is the same as on scriptc (probe). Solution: the class
  predicate of the value-copy gate stops matching builtin classes whose copy the family already writes typed (`Date`,
  and every builtin class the value copy rebuilds with its own constructor: re-check the list in the copy emitter);
  user classes stay part 3f's. Rejected: turning `DataOnlyValues` on for the plain typed build (it shapes the wire:
  `shapesWire: true`, a Node behaviour change).

None other found. Checked: no cache format change; no marker API change (the refusal sits in the scan, not the
marker API, so the paired `getRunTypeId` call shapes are not involved); no change to an existing wire.

## Design

### End state

- **Rest-not-last tuples build everywhere.** No `marker-tuple-rest-not-last`. Under `fixedTuples` the wire keeps every
  slot in declared order, the rest's items one array in the rest's slot; without `fixedTuples` the short wire stays as
  it is (rest inline, items after it read from the end). Every family (validate and errors are value-side and already
  handle a middle rest; encoders clone, compact and mutate; decoders clone, compact and mutate; parse in its three
  strategies; the circular skeleton; the JSON schema document) reads and writes that wire. `W_` / `C_` print it as a
  plain tuple. Under scriptc its value type still hits bug 13, like a trailing rest.
- **No trim helper.** A short-wire tuple encoder with an optional slot trims its own typed local.
- **Readonly arrays and tuples written in place** through their mutable view, a contract answer.
- **List locals typed** by the contract: a tuple decoded into a list is a local of the tuple's value type (a literal
  where it is built at once), an array restore list is `T_x[number][]` or the item's own name, parse's
  `new Array(n)` list takes the same type. No `any[]` / `unknown[]` list in these kinds' bodies. Where the list sits
  in a body another part owns (a union's member, an object's member), that part's body declares it through the same
  contract answer.
- **The removeUnknownKeys gate no longer matches `Date`** (and the builtin classes the copy rebuilds) on the plain
  typed build.
- **Gap reasons left for this group**, listed scriptc bugs only: bug 4 (spread tuple read untyped without
  `fixedTuples`), and bug 13 (optional / rest tuple value) if stage 1 says the typed list form does not hold. Part 4
  turns what is left into its build-failing marker.

### Stages (each leaves the tree working)

1. **Re-check and measure.** Check this todo against main (parts 1a, 1b and 2 merged). Re-run the probe recipe on the
   types above, both builds. List part 2's gap rows this part owns. With the pinned scriptc: build a middle-rest tuple's
   fixed wire type (`[boolean, string[], number]`) and its typed encoder; an optional and a rest tuple decoder in the
   mock's list form, strict and non-strict; the mutable view on a readonly array and tuple; the trim on a typed local.
   Record each answer; a refusal that is a scriptc bug gets a registry entry with repro and version, or stops and asks.
2. **Middle rest fixed wire.** The model's fixed layout for a middle rest, the `W_` / `C_` printers, then each family
   in turn with a Go test per family; the schema's rest index. Still refused at the scan, so no user sees it yet.
3. **Lift the refusal.** Remove the scan walk, the API types check, the diagnostic and every trace (Blockers). The
   short-wire test of a rest before other items gets a fixed-tuples twin with its fixed-wire expectations.
4. **Optional / rest decoders, trim, readonly view, lists, `Date` gate.** Each its own commit and test.
5. **Proof.** Go suite, JS suites (node, fixed-tuples, ts-emit projects), scriptc suites full and `--fixed-tuples`
   with no pin raised (lower the ones this part moves to the measured value), part 2's gap list shrunk.

## Tests

- Go, wire model: the fixed layout of `[...A[], B]`, `[A, ...B[], C]` (and an optional before the rest if TypeScript
  allows it): slots, rest index, fixed-length check; the short layout unchanged.
- Go, printers: `W_` / `C_` of a middle-rest tuple print the plain slot list; the printers' row tests stay green.
- Go, per family: encode and decode of a middle-rest tuple under `fixedTuples` (clone, compact, mutate, parse three
  strategies), nested in an object and in an array; the circular skeleton of a self-holding middle-rest tuple; the
  schema document's rest index.
- Go, typed bodies: no `any` / `unknown` in the encoders of a middle-rest tuple; its decoders, and those of a trailing
  rest and an optional slot, too (or, if stage 1 kept bug 13, their loose body carries that gap reason and no other);
  the trim on a typed local (plain typed build); the readonly array and tuple format transform typed through the mutable
  view; the list locals typed; removeUnknownKeys of `Date[]` typed on the plain typed build.
- JS (fixed-tuples project): round trip of `[...string[], number]`, `[boolean, ...string[], number]` and
  `{scores: [boolean, ...string[], number]}` in every strategy, with the JSON text checked (`[["a","b"],3]`). The
  existing short-wire file keeps running in the plain project.
- devtools: the scriptc target test and the diagnostics test no longer expect the code (deleted, not inverted).
- scriptc suites: the new fixed-tuples rows build; pins only go down.

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "What the JSON Looks Like"
  (the `fixedTuples` bullet): drop "A rest must come last … `marker-tuple-rest-not-last`", say the rest's items are one
  array in the rest's own slot.
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`: the `[A, B?, ...C[]]` row ("the rest items one
  array in the last slot") and the row on a tuple with items after its rest item, if the fixed wire changes what the
  schema checks there.
- The same "one array in the last slot" sentence in `01.introduction/04.configuration.md` (the `fixedTuples` row), in
  `01.rpc/07.devtools/02.vite.md` and in the option's comment (`packages/devtools/src/options.ts`).
- The diagnostics catalog page is generated: it loses the entry with the regenerated catalog.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: the `fixedTuples` sentence ("an array in the
  last slot for rest items"), and the bug 4 / 13 row under "Waiting on scriptc Fixes" ("Decoders read such tuples
  untyped") if the typed list form holds.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz harness generates tuples; extend its tuple shape generator with a rest at the front or in the middle
under `fixedTuples`. Cheap oracle: the round trip (decode of encode deep-equals the value) and the generated code
oracle's base vs head comparison.

## Out of scope

- **Hoisted function parameters (handed over by the generated code optimisation):** `?: any` even where the caller
  knows the type (`typeCtxFn`, `createFnInContext`); a function hoisted from a tuple's rest item or a Set or Map entry
  takes `e0?: any` where one hoisted from an array item takes `e0: T_x` (only the array arm stores the item type,
  `setTypeLocal`). Also removeUnknownKeys' array item function `function(e0: any)` (probe above). Part 1b routes
  "hoisted function `?: any` of an unsigned walk" to part 4; part 4 types them.
- The plain validators' inner `v: any` / outer `unknown` and the plain wire-side decoders: part 5.
- Object, index signature and union locals: parts 3b, 3c, 3d, 3e (they declare their lists through this part's
  contract answers). The body-locals evidence bullet below lists their sites.
- Readonly properties written in place: part 3b (same view).
- The Node-only rows `tuple with optional slots` and `tuple with a rest`: bug 13, nobody until scriptc fixes it.

### Body locals evidence (handed over by the generated code optimisation, router corpus, 2026-12-24)

Kept whole here; each site's owner is named. Re-check:
`pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`, then count in each
file's text after `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`.

- Body locals (`const r0: any = {}`, `const t0: any[] = []`, `unknown[]` lists) sit in the loose restore and parse
  bodies: `ts` run 88 `r0: any`, 49 `t0: any[]`, 124 `unknown[]`; `scriptc` run 6, 0, 7. Sites: the restored object of
  a keyed walk with an index signature or a loose one (`restoredObject`, `canTypeRestoreShape`: part 3c for the index
  signature, part 3b for the other shapes), a merged union object (part 3d), a tuple's list (`emitTupleRestoreClone`:
  this part), the plain array restore's `unknown[]` (`emitArrayRestoreClone`: this part), parse's object with an index
  signature (part 3c) or an optional readonly property (part 3b), parse's `new Array(v.length)` lists (this part).
  "One type per list, the item's own where it has one."

## Limits

- Under scriptc a tuple with an optional or rest element (rest-not-last included) still cannot hold a value (bug 13):
  the user's own code using the type does not build strict. Effect: the type builds and runs on Node and on the plain
  typed build; under scriptc it fails like a trailing rest does today.
- Without `fixedTuples`, a spread tuple's wire stays read untyped under bug 4.

## Done when

- `marker-tuple-rest-not-last` is gone with every trace, and a rest-not-last tuple round-trips in every strategy under
  `fixedTuples` and without it, with its fixed wire `[head, rest[], tail]`.
- No trim helper; no `any[]` / `unknown[]` list local in atomic, array or tuple bodies; readonly arrays and tuples
  written in place typed; removeUnknownKeys of `Date` typed on the plain typed build.
- Part 2's gap list lost every row this part owns, apart from bug 4 rows (and bug 13 rows, only if stage 1 found the
  typed list form refused) naming their registry entry.
- Go and JS suites pass; scriptc suites pass with no pin raised, each pin this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
