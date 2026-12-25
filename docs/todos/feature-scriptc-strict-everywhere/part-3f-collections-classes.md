---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3f: Map, Set and classes typed, a class serializer's wire in the public return type

## Size

`complex`: one PR across the Go emitters (class slot, class rebuild, class registry gate, value copy gate, the class
handler module) and the public run-types types (the encoder factory's return type for a class with its own
`serialize`). It changes a public type (owner-visible) and lifts a scriptc refusal for test-local classes. `feature`
because users see the return type change.

## Problem

After parts 1 to 3e, collections and classes still leave these gaps:

- **A class with its own `serialize` handler has the wrong public return type.** Under scriptc
  `PrepareForJsonFn<Money>` returns `JSONShape<Money>`, the declared props, while the value is what `serialize`
  returns, so the binary throws a `TypeError`. The `class with its own serialize handler` row of the wire types suites
  runs on Node only for that reason (the strict tests work's leftovers; in the suite the class is `Price`, registered
  `registerClassSerializer<Price, string>`). The JSON string functions hold it natively today
  (`wireTypesClasses.test.ts` runs only them natively).
- **On the plain typed build (`emitMode: 'ts'`) a registry-serialized class makes the wire walks loose**
  (`registrySerializedClass`: the class registry is untyped without static class handlers, a scriptc-only capability),
  and the class slot is `let cs_x: any, cs_x_ep = -1`.
- **The class rebuild** writes `const ci0: any = utl.newClassInstance(cs)` then sets members by name.
- **A loose decoder of a class root** returns `T_<id>` through `returnsRegisteredClass` (an `any` instance would hit
  the dynamic tier): a patch on the loose path.
- **Non-public class members**: `canTypeRestoreShape` refuses a non-public member, so the restored object is `any`.
- **On the plain typed build removeUnknownKeys is loose** on any reachable Map, Set, class kind or non-data node.
- **Test-local classes are refused under scriptc** (`marker-scriptc-class-not-importable`: the typed code imports the
  class type, so the class must be a non-generic top-level exported class or come from a package). Owner rule: in
  scope.
- **The class handler module's `_id` parameter** becomes `_id?: unknown` with generated code optimisation part 7 (an
  unread parameter receiving the injected entry or a user string). Part 4 types it only if this part does not: this
  part takes it.
- **The wireTypesClasses pin** `{SC6101: 4, SC6107: 41}` was raised from 9 with the owner's approval; "the
  generated-code typing work brings it back down".

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version.
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Sites `--target scriptc` refuses today are in scope: test-local classes (this part), `mutate` (part 3g),
  rest-not-last tuples (part 3a).
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.

### Assumption: every typed build (open owner question, recommended yes)

Part 4 deletes the loose gate on every typed build. Cost here: the class slot, the registry gate and the
removeUnknownKeys collection / class predicates exist only on the plain typed build (scriptc has static class handlers
and data-only values). If the owner says no, those drop out of this part.

### How it works today (main, 2026-12-25)

- **Class wires**: `registerClassSerializer<T, W>(Class, {serialize, deserialize})` states the class's wire type `W`;
  the resolver reads it into the build's class wires (`ClassWires`), and `W_` of the class prints it. A `W` of `any` /
  `unknown` warns `marker-scriptc-class-wire-any` under scriptc.
- **Under scriptc** (`StaticClassHandlers`, scope `scriptc`): "A runtime class registry is untyped: a registered class
  calls its typed `h/<id>` handler instead, and `registerClassSerializer` calls are rewritten to typed register fns."
  The handler module is TypeScript only, compiled by scriptc, never shipped as JS.
- **On the plain typed build** the JSON functions look the serializer up at run time: an epoch slot pair
  `let cs_x: any, cs_x_ep = -1` refreshed when `utl.csEpoch()` moves (`classSerializerLookup`), then `cs_x.serialize`
  or the structural copy; decode calls `cs_x.deserialize` or rebuilds (`classRebuild`: `utl.newClassInstance(cs)`,
  members written by name because a computed-key write makes every scriptc method call dynamic, bug 30
  `computed-write-class-dispatch`). A registry-serialized class in a wire walk trips `registrySerializedClass`
  (`walker.go:933`) and the walk goes loose.
- **The public type** `PrepareForJsonFn<T> = (value: T) => JSONShape<T>` (`packages/run-types/src/createRTFunctions.ts`).
  `JSONShape` is a type-level mapping of `T`'s props; it cannot see a runtime registration. The emit mode `ts` call
  site rewrite passes the typed entry as the third argument (`createPrepareForJsonFn<DateMap>(undefined, undefined,
  __rt_A0Qb_x)`); entries are typed `FnTypeEntry`, whose factory returns `unknown`.
- **Bug 14** `typed-set-as-unknown` (capability `CopiesTypedCollectionsToUnknown`): a typed Set or Map cannot be passed
  where `ReadonlySet<unknown>` / `ReadonlyMap<unknown, unknown>` is expected (SC1090), so the unique items helper gets
  an `unknown` copy. A listed exception; it stays.

### Facts found (re-check each)

Probe recipe: as in part 3a (`mion-bin/mion compile --target scriptc --gen-dir gen`; `--emit-mode ts --fixed-tuples`
for the plain typed build; read after `createRTFn:`). scriptc could not run on the planning host.

- Under scriptc, `Map<string, Date>`, `Set<bigint>`, `Map<Date, {a: bigint}>` and a plain class `Coin` are typed in
  every family; a Map keyed by a union and `Set<[Date, string]>`'s typed validator hoist an `any` entry function
  (part 4).
- On the plain typed build: removeUnknownKeys of Map, Set and class types is loose; the class slot is
  `let cs_x: any, cs_x_ep = -1`.
- Seed table note: "Each new class in a build adds one branch to these untyped functions, which is why class rows live
  in their own suite."
- wireTypesClasses pin comment: "native runner's expects and the class registry's error path; each class adds a branch
  to untyped code … +2 per object-wire class row: the generated restore entry's `(v: unknown)` cast into an object wire
  (`dyn.adoptable`); typing the entry input removes it (verified) but moves the shape error out of the entry. Raised
  from 9 with the owner's approval … The generated-code typing work brings it back down." The entry input is part 5's;
  the untyped class branches are this part's.
- Rows of the class suite: classes `Price` (serialize → string), `Coin`, `Stamp`, `Tock`, `Bag` (an index signature
  class); rows `Price`, `Coin`, `Stamp`, `TocksOrTexts`, `TockPropOrTexts`, `BagsOrTexts`, `BagOrCounts`.

### What the prerequisites will likely change under this plan (re-check here first)

- **Optimisation part 7:** the `h/` module becomes one tree printed once with a method form and `_id?: unknown`; the
  slot pair is split into two declarations (`let cs_x: any;` and `let cs_x_ep = -1;`, type still `any`); one Map / Set
  encoder for clone and compact. Look at: the slot, the handler module's parameter.
- **Optimisation part 6:** loose return casts and `utl: RTUtils` go. Look at: the class root decoder's return.
- **Visitor contract test:** a new kind switch is labelled and row-tested.
- **Parts 1 to 3e:** gap reasons "Map / Set in a value copy or mutate prepare" (the mutate half is part 3g), "unique
  items copy (bug 14)", "registry-serialized class", "class slot", "class rebuild instance", "class member guards"
  (the guard is part 3e's typed member guard; this part types the class side it calls).

## Blockers

- **The public return type of a class with its own `serialize`.** TypeScript cannot learn a runtime registration from
  `JSONShape<T>`. Solution (recommended, owner decision): the typed entry the emit mode `ts` rewrite already passes
  carries its function type (`FnTypeEntry` gains a type parameter for its factory's result), and the encoder factory
  gets an overload that returns that function type when the third argument is such an entry. The generated entry for
  `Price`'s encoder is typed `(v: T_x) => W_x`, so the call site returns `(value: Price) => string`. Builds without
  the rewrite keep `PrepareForJsonFn<T>`. Gate: probe with `tsc` and the pinned scriptc that the overload resolves at
  the rewritten call and that the user's own declared variable type (if they annotate `PrepareForJsonFn<Price>`) is
  reported, not silently wrong. Rejected: teaching `JSONShape` the class (TS cannot see a runtime registration, and
  structural matching would hit every class with the same props); a cast of the function at the call site (scriptc
  adapts the cast with SC6107).
- **The plain typed build's registry gate and slot.** Solution: type the slot from the class wire the build already
  knows: `let cs_x: ClassSlot<T_x, W_x> | undefined` (a run-types type the generated code imports, or the structural
  `{serialize?: (v: T_x) => W_x; deserialize?: (w: W_x) => T_x}` printed inline), so `cs_x.serialize(v)` returns
  `W_x` and the walk is typed; `registrySerializedClass` leaves the gate. Rejected: widening `StaticClassHandlers` to
  the plain typed build (it rewrites the user's `registerClassSerializer` calls on Node, a runtime change for no
  typing gain).
- **The class rebuild's `any` instance.** Solution: `utl.newClassInstance` becomes generic over the slot's class, so
  `const ci0: T_x = utl.newClassInstance(cs_x)`; members are written by name (bug 30), each value typed. Then
  `returnsRegisteredClass` has nothing to patch and goes. Rejected: a cast of the instance.
- **Non-public members.** TypeScript refuses `ci0.secret = …` for a private member from outside the class, but allows
  element access with a literal key (`ci0['secret'] = …`). Solution: a non-public member is written `ci0['name']`;
  probe that scriptc keeps a literal-key element write static and that bug 30 (computed-key writes) does not count it
  as computed. If scriptc refuses, the site is a new registry entry with repro, or the part stops and asks. Rejected:
  a cast to a public view (needs `as unknown as`).
- **Test-local classes under scriptc.** The typed code imports the class type from its module; a class declared inside
  a function or not exported cannot be imported. Solution candidates, decided in stage 1 with the pinned scriptc:
  (1) the rewrite of the `registerClassSerializer` call, which sits where the class is in scope, passes the typed
  handler the class value and the generated module types the class by its data shape (the printed structural type of
  its data members) plus `instanceof` through the passed value; (2) the resolver hoists the class's handler into the
  user's module next to the call (a rewrite the user does not see, like the call-site rewrites today). If neither
  holds, stop and ask the owner. Once typed, `marker-scriptc-class-not-importable` goes with every trace (catalog,
  slots fixture, tests, docs). Rejected: keeping the refusal (owner rule).
- **The handler module's `_id` parameter.** Nothing reads it; it only exists because the rewritten register call
  passes the third argument. Solution: the rewrite stops passing it to the typed register function, and the parameter
  goes (no `unknown`, no `FnTypeEntry` import). Rejected: `_id?: unknown` (the rule); `FnTypeEntry | string` (an import
  per module for an unread value).
- **removeUnknownKeys on the plain typed build.** Solution: the Map, Set, class and non-data predicates go; Map and Set
  copies are typed already under scriptc (same body); a user class copy goes through its slot or rebuild (above); a
  non-data member is dropped the same way scriptc's typed body does only under `DataOnlyValues`: on the plain typed
  build the body keeps it, typed by its member type (functions are copied by reference). Re-check byte for byte
  against scriptc where shapes match.

None other found. Checked: no wire change; no marker API change (the overload is on the factory, the marker call
shapes are untouched; if the build session finds a marker API change, add the paired `getRunTypeId` tests).

## Design

### End state

- A class with its own `serialize` returns its wire type from the encoder factory at a rewritten call site; the
  `Price` row runs in the native class suite with its JSON checked there.
- No `registrySerializedClass` or `returnsRegisteredClass`; the class slot and rebuild are typed; non-public members
  are written by literal key.
- Test-local classes build under scriptc; no `marker-scriptc-class-not-importable`.
- No `_id` parameter in the handler module.
- removeUnknownKeys has no Map / Set / class / non-data predicate.
- Bug 14 stays the one named exception here.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the class rows, both builds; with `tsc` and
   the pinned scriptc: the typed entry overload, the typed slot, the generic `newClassInstance`, the literal-key
   private write, the test-local class candidates. Record each answer; ask the owner about the public overload before
   stage 4.
2. **Slot, rebuild, private members.** The typed slot, the generic rebuild; drop the two gate predicates.
3. **removeUnknownKeys gate, `_id`.**
4. **Public return type.** The typed entry's function type, the factory overload, the `Price` row moves to the native
   class suite.
5. **Test-local classes.** The chosen form; delete the refusal with every trace.
6. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, the
   wireTypesClasses pin lowered to the measured value, part 2's gap list shrunk.

## Tests

- Go: typed slot and rebuild in clone and compact (plain typed profile); a private member written by literal key;
  removeUnknownKeys of Map, Set and a class typed on the plain typed build; the handler module without `_id`; the
  test-local class's typed code.
- TS type tests (run-types): the factory returns `(value: Price) => string` at a rewritten call with the typed entry,
  `PrepareForJsonFn<T>` without it.
- JS: the class suites on Node and in the ts-emit project; the `Price` row in `features/wireTypesClasses` with its JSON
  checked.
- devtools: the scriptc target test no longer expects the not-importable code (deleted, not inverted).

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compile Checks" (the
  class refusal) and "Compiler Limits" (the class lines): drop what this part types; say a class with its own
  `serialize` returns its wire type.
- The run-types page that documents `registerClassSerializer` and the JSON encoder factory (find it with a search for
  `registerClassSerializer` under `container/website/content/`): the return type sentence.
- The diagnostics catalog page is generated: it loses the not-importable entry.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: the class rows are hand-written (registration is user code the type fuzz harness does not generate); the
generated code oracle's base vs head comparison covers Map and Set.

## Out of scope

- The generated restore entry's `(v: unknown)` input (+2 per object-wire class row in the class pin): part 5.
- Hoisted entry functions `e0?: any` (Map keyed by a union, Set entries): part 4.
- Class members inside union guards (the typed member guard): part 3e.
- `mutate` on Map / Set (`const ml0: any[]`): part 3g.

## Limits

- Bug 14: `uniqueItems` on a Set or Map keeps its `unknown` copy until scriptc fixes it.
- The public return type is precise only at a call site the build rewrites (emit mode `ts` and scriptc); elsewhere it
  stays `PrepareForJsonFn<T>`.

## Done when

- The `Price` row runs in the native class suite with its JSON checked; every touched pin went down.
- No class slot / rebuild `any`, no registry gate, no `_id` parameter, no not-importable refusal; removeUnknownKeys has
  no collection or class predicate.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
