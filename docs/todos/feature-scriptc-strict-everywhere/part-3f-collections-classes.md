---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3f: Map, Set and classes typed, a class serializer's wire in the public return type

## Size

`complex`, at the top: one PR across the Go resolver (the call-site rewrite's type argument edit, the entry module
writer's same-name type, the encoder's root signature) and the Go emitters (class slot, class rebuild, class registry
gate, value copy gate, the class handler module), plus the public run-types types (a new first overload on the encoder
factory). It adds one abstraction shared with part 5b (a factory call returns the generated function's own type),
changes a public type (owner-visible) and lifts a scriptc refusal for test-local classes. `feature` because users see
the return type change. If the plan review finds it too big, split it in two parts that merge in order: first the shared
call result rewrite with root agreement and the `Price` row (stages 2 and 3 of the Design), then the class slot,
rebuild, removeUnknownKeys, `id` and test-local classes (stages 4 to 6).

## Problem

After parts 1a to 3e, collections and classes still leave these gaps:

- **A class with its own `serialize` handler has the wrong public return type.** Under scriptc
  `PrepareForJsonFn<Money>` returns `JSONShape<Money>`, the declared props, while the value is what `serialize`
  returns, so the binary throws a `TypeError`. The `class with its own serialize handler` row of the wire types suites
  runs on Node only for that reason (the strict tests work's leftovers; in the suite the class is `Price`, registered
  `registerClassSerializer<Price, string>`). The JSON string functions hold it natively today
  (`wireTypesClasses.test.ts` runs only them natively). The general gap behind it: a factory call returns its public
  type, not the generated function's own type, and no channel carries the generated type to the user's call.
- **On the plain typed build (`emitMode: 'ts'`) a registry-serialized class makes the wire walks loose**
  (`registrySerializedClass`: the class registry is untyped without static class handlers, a scriptc-only capability),
  and the class slot is `let cs_x: any`.
- **The class rebuild** writes `const ci0: any = utl.newClassInstance(cs)` then sets members by name.
- **A loose decoder of a class root** returns `T_<id>` through `returnsRegisteredClass` (an `any` instance would hit
  the dynamic tier): a patch on the loose path.
- **Non-public class members**: `canTypeRestoreShape` refuses a non-public member, so the restored object is `any`.
- **On the plain typed build removeUnknownKeys is loose** on any reachable Map, Set, class kind or non-data node.
- **Test-local classes are refused under scriptc** (`marker-scriptc-class-not-importable`: the typed code imports the
  class type, so the class must be a non-generic top-level exported class or come from a package). Owner rule: in
  scope.
- **The class handler module's `id` parameter** is `id?: unknown` (an unread parameter receiving the injected entry or a
  user string). This part takes it.
- **The wireTypesClasses pin** `{SC6101: 4, SC6107: 41}` was raised from 9 with the owner's approval; "the
  generated-code typing work brings it back down".

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version (the
  owner's note of 2026-12-25 adds an external spec forcing `unknown` and an exception the owner listed explicitly).
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Sites `--target scriptc` refuses today are in scope: test-local classes (this part), rest-not-last tuples (part
  3a). `mutate` is the owner's explicit exception: still refused under scriptc (2026-12-25), typed on the plain typed
  build by part 3g.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.

### Decided: the shared call result rewrite is built here (owner, 2026-12-25)

- **3f** (owner, 2026-12-25): add the public encoder overload, probe-gated.
- **3f / 5b order** (owner, 2026-12-25, "3f builds it, 5b reuses"): this part's first plan (a type parameter on
  `FnTypeEntry`) cannot type an explicit `createPrepareForJsonFn<Price>()`. Part 5b's planner designed a working
  mechanism for the same job, but part 5b comes after this part. Decided: this part builds the shared "a call returns
  the generated function's own type" rewrite from that design (each entry module exports a type named like its entry,
  the function's own type; the call-site rewrite replaces the call's type arguments with it; a new first overload in
  run-types picked only by a function type argument). Part 5b reuses it for the compact families and only adds
  `CompactJSONShape<T>` and its compile rewrite. Order stays: 3f, then 5, then 5b. Never two channels.

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the loose gate on every typed build. Cost here: the class slot, the registry gate and the
removeUnknownKeys collection / class predicates exist only on the plain typed build (scriptc has static class handlers
and data-only values). Superseded by the decision: "if the owner says no, those drop out of this part".

### How it works today (main `ce9995ede`, 2026-12-30)

- **Class wires**: `registerClassSerializer<T, W>(Class, {serialize, deserialize})` states the class's wire type `W`;
  the resolver reads it into the build's class wires (`ClassWires`), and `W_` of the class prints it. A `W` of `any` /
  `unknown` warns `marker-scriptc-class-wire-any` under scriptc.
- **Under scriptc** (`StaticClassHandlers`, scope `scriptc`): "A runtime class registry is untyped: a registered class
  calls its typed `h/<id>` handler instead, and `registerClassSerializer` calls are rewritten to typed register fns."
  The handler module is TypeScript only, compiled by scriptc, never shipped as JS.
- **On the plain typed build** the JSON functions look the serializer up at run time: an epoch slot pair `let cs_x: any`
  / `let cs_x_ep = -1` refreshed when `utl.csEpoch()` moves (`classSerializerLookup`), then `cs_x.serialize` or the
  structural copy; decode calls `cs_x.deserialize` or rebuilds (`classRebuild`: `utl.newClassInstance(cs)`, members
  written by name because a computed-key write makes every scriptc method call dynamic, bug 30
  `computed-write-class-dispatch`). A registry-serialized class in a wire walk trips `registrySerializedClass`
  (`walker.go`) and the walk goes loose.
- **The public type** `PrepareForJsonFn<T> = (value: T) => JSONShape<T>` (`packages/run-types/src/createRTFunctions.ts`).
  `JSONShape` is a type-level mapping of `T`'s props; it cannot see a runtime registration. The emit mode `ts` call
  site rewrite passes the typed entry as the third argument (`createPrepareForJsonFn<DateMap>(undefined, undefined,
  __rt_A0Qb_x)`); entries are typed `FnTypeEntry`, whose factory returns `unknown`.
- **Factory calls are marker sites.** A `createX` factory declares a trailing `InjectTypeFnArgs<T, family>` slot; the
  Go scanner finds the call on the original program, resolves `T`'s id, and the source rewrite inserts the generated
  entry's binding as the trailing argument, with a value import line at the top of the file. Both call shapes get the
  same entry (`createPrepareForJsonFn<Price>()` and `createPrepareForJsonFn(price)`). The rewrite never changes a
  call's type arguments today. Options are compile time: `T`, the family and the data-only depth are baked into the
  entry key.
- **Entries are one plain `FnTypeEntry` on purpose.** scriptc copies a list that holds entries of several declared types
  (SC6001), and deps thunks hold entries (the deps-list copy rule). The same rule keeps pure function entries a plain
  `PureFnEntry`; "a typed entry per pure fn" was rejected for that reason.
- **The same-name type precedent.** A typed pure function module exports `export type __rt_pf… = <signature>` beside
  its entry const of the same name, and generated code fetches it as `utl.getPureFn<__rt_pf…>(…)`. One import of the
  name brings both the value and the type.
- **Root tuples carry a batch `null` placeholder.** Under fixed tuples (always on under scriptc), a root tuple whose
  slot cannot hold `null` takes the batch `null` placeholder: `[bigint, Date]` gets an encoder typed
  `(v: [null | T_x[0], null | T_x[1]]) => [null | W_x[0], null | W_x[1]]` (the client places the `null` for a batch
  mapping; the wire shape model work typed those slots `null | T` so a typed encoder takes it). Same for
  `[number, string?, ...Date[]]`. Today nobody sees it: the call returns the public type.
- **Bug 14** `typed-set-as-unknown` (capability `CopiesTypedCollectionsToUnknown`): a typed Set or Map cannot be passed
  where `ReadonlySet<unknown>` / `ReadonlyMap<unknown, unknown>` is expected (SC1090), so the unique items helper gets
  an `unknown` copy. A listed exception; it stays in this part. Part 7c later keys unique items by type on every
  target (owner, 2026-12-25), so the helper and this copy lose their last caller there.

### Facts found (re-check the scriptc and TypeScript ones)

Probe recipe: as in part 3a (`mion-bin/mion compile --target scriptc --gen-dir gen`; `--emit-mode ts --fixed-tuples`
for the plain typed build; read after `createRTFn:`). scriptc could not run on the planning host.

- Under scriptc, `Map<string, Date>`, `Set<bigint>`, `Map<Date, {a: bigint}>` and a plain class `Coin` are typed in
  every family; a Map keyed by a union and `Set<[Date, string]>`'s typed validator hoist an `any` entry function
  (part 4).
- On the plain typed build: removeUnknownKeys of Map, Set and class types is loose; the class slot is `let cs_x: any`.
- Seed table note: "Each new class in a build adds one branch to these untyped functions, which is why class rows live
  in their own suite."
- wireTypesClasses pin comment: "native runner's expects and the class registry's error path; each class adds a branch
  to untyped code … +2 per object-wire class row: the generated restore entry's `(v: unknown)` cast into an object wire
  (`dyn.adoptable`); typing the entry input removes it (verified) but moves the shape error out of the entry. Raised
  from 9 with the owner's approval … The generated-code typing work brings it back down." The entry input is part 5's;
  the untyped class branches are this part's.
- Rows of the class suite: classes `Price` (serialize → string), `Coin`, `Stamp`, `Tock`, `Bag` (an index signature
  class); rows `Price`, `Coin`, `Stamp`, `TocksOrTexts`, `TockPropOrTexts`, `BagsOrTexts`, `BagOrCounts`.
- TypeScript facts from part 5b's planning (`tsc --strict`, 6.0.3, over a tiny file; re-check):
  - **No second type parameter is inferred next to an explicit one.** With `create<Price>(…, entry)` every type
    parameter the user did not write takes its default; inference from the entry argument never runs (a `<T, F>`
    overload and a conditional on the entry's type both lost `F`). So an entry whose declared type carries the
    function type cannot type the common static shape `createX<T>()`.
  - **An unused interface type parameter still infers** from a reference to the same generic interface, but trips
    TS6133 under `noUnusedLocals`, which a project compiling run-types from source (the `source` condition) may set.
  - **An explicit function type argument selects an overload.** With a first overload
    `<F extends (v: never) => unknown>(…): F` and the plain overloads after it: `create<Price>(…)` and
    `create<Price, 2>(…)` skip it (the constraint fails) and keep the plain types; `create<__rt_x>(…, __rt_x)`, where
    `__rt_x` is both the entry const and a function type alias, returns the alias type; the value-first
    `create<__rt_x>(price, …)` accepts the user's value through the function type's parameter.
  - **The factory has no declared result type** ("nobody reads the header"; the entry's field type types `utl`), so the
    generated function's type is written only on the inner function.

### What landed under this plan (2026-12-30, main `ce9995ede`)

- The `h/` module is one node tree; its register functions take `(cls, handler, id?: unknown)`. The slot pair is two
  declarations, `let cs_x: any;` and `let cs_x_ep = -1;`. Clone and compact share one Map / Set encoder.
- No factory header type, no `utl` annotation, no return cast.
- **The pure fn alias is spelled out**: `export type __rt_pf… = (value: string) => number`, from the signature the entry
  carries (`TypeText`). Reading it off the body (`ReturnType<typeof f>`) never landed: it needs a second module-level
  name, which can clash when many entries share one file. This part uses the spelled form too.
- The encoder factory has four overloads: the two `strategy: 'compact'` ones first, then the two plain ones.
- A new refusal, `marker-scriptc-class-registrations-differ`: every registration of one class needs the same `serialize`
  and `deserialize`. The class form chosen for test-local classes must keep it.
- **scriptc facts found since:** bug 33 `collection-behind-two-types` (a Map or Set holding its own record, or a class
  with a private or protected member, fails the checked cast from `T_x` to the program's type), bug 36 and
  `value-of-another-object-type` (a value of one object type does not compile where another is expected unless each
  member fits). They bear on a user value passed to a function typed `(v: T_x) => W_x`: stage 1 probes both.
- **Generated mocks.** Family `mk` prints no `any` for a class or collection; its refusals of such types are listed
  under "Native Mock Limits" on the guide page. The class rebuild, the registry gate and the slot do not concern it.
- New kind switches carry a `//mion:visitor`, `//mion:every-kind` or `//mion:kind-subset` label and a row test.
- **Parts 1a to 3e, still to come:** gap reasons "Map / Set in a value copy", "unique items copy (bug 14)",
  "registry-serialized class", "class slot", "class rebuild instance", "class member guards" (the guard is part 3e's
  typed member guard; this part types the class side it calls).

### Who joins the shared rewrite later

Build the three pieces (Blockers) so a family joins by being listed, never by a second channel:

- **part 5b**: the compact families (`cj`, `cjr`, `prc`, `prck`);
- **part 7**: the mock family (`mk`), so `createMockDataFn` gets its value type and settings type from the generated
  function. It differs in two ways. Its rewritten call passes the **run type** entry, not the function entry
  (`createMockDataFn<Tup>(undefined, undefined, __rt_TbHf18a)`, the function is then found by type id), so the function
  entry's type has to be imported on its own. And the factory returns a closure over the options, not the function, so
  its overload maps the function type to the public one instead of returning `F`.

So the family list, the type import and the overload's result are three separate choices per family, not one hard-wired
to the encoder.

## Blockers

- **The public return type of a class with its own `serialize`: a channel from the generated function's type to the
  user's call.** TypeScript cannot learn a runtime registration from `JSONShape<T>`, and the call must return exactly
  the generated function's type, or scriptc adapts the function value (proven for validators in part 5: public
  `(value: T) => boolean` against generated `(v: T_x) => boolean` keeps native structs). Decided (owner, 2026-12-25):
  add the public encoder overload, probe-gated, built as the shared mechanism part 5b reuses (Context). Solution,
  three pieces:
  - **A same-name type.** In typed builds every clone encoder entry module (family `pjs`) also exports a type named like
    its entry: `export type __rt_x = (v: T_x) => W_x`, the generated function's own type. It is spelled out, the form
    main uses for pure functions, and printed from the same signature row and refs the generator already uses for the
    function and its lookups, so the two cannot differ. A Go test compares them. Every entry of the family exports it,
    used or not: entry modules are disk cached by key, so module text must not depend on call sites.
  - **A typed first overload** on the run-types encoder factory, selected only by a function type argument (`<F extends
    (v: never) => unknown>`): a plain `<Price>` or `<Price, 2>` fails the constraint and keeps the plain overloads. Its
    value slot is typed from the function type (the encoder's input), so the static shape passes `undefined` and the
    value-first shape passes the user's value with no `unknown` parameter; its options accept every option the plain
    clone overload accepts; it returns `F`. It goes before the two compact overloads, and must not catch their calls (a
    compact site keeps its user type argument until part 5b).
  - **A type argument edit at the call site.** At a clone encoder site in a typed build the rewrite replaces the call's
    type argument list with the same-name type, or inserts one when the call has none (value-first shape). `T` and the
    data-only depth are already baked into the entry, so nothing the user wrote is lost; the value import line already
    brings the name. `createPrepareForJsonFn<Price>()` becomes `createPrepareForJsonFn<__rt_x>(undefined, undefined,
    __rt_x)` and returns `(v: T_x) => W_x`, where `W_x` of `Price` is `string`. Scope: every clone encoder site in every
    typed build (emit mode `ts`, which `target: 'scriptc'` forces), not only classes: the same-name type exists for
    every entry anyway, a per-site condition would be a second rule, and every clone encoder call then holds its
    generated type under scriptc whether or not `JSONShape<T>` matches `W_x`. JS builds keep `PrepareForJsonFn<T>`. The
    mutate encoder keeps `PrepareForJsonFn<T>` (Limits). Part 5b adds the compact families to the same three pieces.
    Gate (stage 1, `tsc` and the pinned scriptc under `--strict --tier static-only`): the overload resolves at the
    rewritten call, both call shapes; the call result is static (0 SC6107 at a call of the result); the spelled alias
    resolves through the one import that brings the entry; the value slot probes: a value whose type has non-data
    members (methods) may be copied into `T_x` at that one call per factory (SC6001), a class with a private member or a
    self-holding Map or Set may not cross from the program's type to `T_x` at all (bug 33), and the `RunType<T>` first
    argument must be assignable to the overload's run type form (if either fails: the value slot takes the run type form
    only and the value-first call keeps its argument typed by an inserted second type argument; if neither holds, stop
    and ask); the user's own declared variable type (if they annotate `PrepareForJsonFn<Price>`) is reported (a type
    error in the typed build, or SC6107 in the strict build), not silently wrong. The overload is decided (owner,
    2026-12-25); if its probe fails, stop and report before stage 2. Rejected:
  - **Deriving the alias from the body** (`ReturnType<typeof f>` over a factory bound to a module-local name), this
    plan's earlier form: main tried it for pure functions and dropped it, the extra name can clash in single-file module
    mode.
  - **`FnTypeEntry` gaining a type parameter for its factory's result**, with an encoder overload returning that
    function type when the third argument is such an entry: this part's first plan, superseded (owner, 2026-12-25, "3f
    builds it, 5b reuses"). An explicit type argument blocks the inference it needs: with
    `createPrepareForJsonFn<Price>()`, the common static shape, the entry's type parameter takes its default (fact
    above), so it cannot type the call; an unused type parameter that does infer trips TS6133 under `noUnusedLocals`;
    and per-entry declared types break the deps-list copy rule (SC6001) that keeps every entry a plain `FnTypeEntry`.
  - Teaching `JSONShape` the class: TS cannot see a runtime registration, and structural matching would hit every
    class with the same props.
  - A cast of the function at the call site: scriptc adapts the cast with SC6107.
  - An annotation on the user's variable: does not reach inline calls, and adapts when the types differ.
  - Replacing the whole call with a direct typed getter: loses the factory's identity fallback, its value-first id
    override and its name in errors.
- **Root agreement: a user value must still get the plain wire back.** Once the call returns the generated type, a
  fixed root tuple with batch `null` slots (Context) returns the placeholder form from `enc(t)`, which no decoder
  input ever accepts. Solution: at such a root, the encoder's function type gets **two call signatures**:
  `(v: T_x) => W_x` first, the placeholder form after. A user value of `T` picks the first, so its result is the plain
  wire; a batch caller passing a `null` placeholder picks the second. The JS body is unchanged. Probe: scriptc keeps a
  call through an overloaded function type static (overloads and interfaces with call signatures already are, per the
  inline factory call fix) and accepts the overloaded type on a generated function. A Go row test over every kind
  (under the visitor contract rule) pins the encoder's first result type as `W_x`, with and without fixed tuples;
  part 5 compares it with the clone restore and parse input, part 5b adds the compact rows. Rejected: `null` in the
  decoders' root input (the restore body would need checked casts that throw natively where Node copies the value,
  for a placeholder no decoder ever receives); dropping the placeholder typing (re-breaks the batch encoder it was
  added for); a cast in user code.
- **The plain typed build's registry gate and slot.** Solution: type the slot from the class wire the build already
  knows: `let cs_x: ClassSlot<T_x, W_x> | undefined` (a run-types type the generated code imports, or the structural
  `{serialize?: (v: T_x) => W_x; deserialize?: (w: W_x) => T_x}` printed inline), so `cs_x.serialize(v)` returns
  `W_x` and the walk is typed; `registrySerializedClass` leaves the gate. Rejected: widening `StaticClassHandlers` to
  the plain typed build (it rewrites the user's `registerClassSerializer` calls on Node, a runtime change for no
  typing gain).
- **The class rebuild's `any` instance.** Solution: `utl.newClassInstance` (returns `object` today) becomes generic over
  the slot's class, so `const ci0: T_x = utl.newClassInstance(cs_x)`; members are written by name (bug 30), each value
  typed. Then `returnsRegisteredClass` has nothing to patch and goes. Rejected: a cast of the instance.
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
- **The handler module's `id` parameter.** Nothing reads it; it only exists because the rewritten register call passes
  the third argument. Solution: the rewrite stops passing it to the typed register function, and the parameter goes (no
  `unknown`, no `FnTypeEntry` import). Rejected: `id?: unknown` (the rule); `FnTypeEntry | string` (an import per module
  for an unread value).
- **removeUnknownKeys on the plain typed build.** Solution: the Map, Set, class and non-data predicates go; Map and Set
  copies are typed already under scriptc (same body); a user class copy goes through its slot or rebuild (above); a
  non-data member is dropped the same way scriptc's typed body does only under `DataOnlyValues`: on the plain typed
  build the body keeps it, typed by its member type (functions are copied by reference). Re-check byte for byte
  against scriptc where shapes match.

None other found. Checked: no wire change (types only; the JS bodies and module code strings stay byte for byte); no
new runtime path on Node. The marker call shapes are unchanged, but the rewrite at clone encoder marker sites changes
(the type argument edit), so its tests pair both `getRunTypeId` call shapes (the Marker test coverage rule).

## Design

### End state

- **The shared call result rewrite.** In every typed build each clone encoder call returns the generated function's own
  type, both call shapes: every `pjs` entry exports its same-name type, the encoder factory has the typed first
  overload, the call-site rewrite edits the type arguments. Part 5b reuses all three for the compact families, part 7
  for the mock family.
- **Root agreement.** The encoder's first signature returns `W_x` for a user value; fixed root tuples with batch
  `null` slots carry the placeholder form as a second signature.
- A class with its own `serialize` therefore returns its wire type from the encoder factory at a rewritten call site;
  the `Price` row runs in the native class suite with its JSON checked there.
- No `registrySerializedClass` or `returnsRegisteredClass`; the class slot and rebuild are typed; non-public members
  are written by literal key.
- Test-local classes build under scriptc; no `marker-scriptc-class-not-importable`.
- No `id` parameter in the handler module.
- removeUnknownKeys has no Map / Set / class / non-data predicate.
- Bug 14 stays the one named exception here, until part 7c removes the helper call its copy feeds.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the class rows, both builds; with `tsc` and
   the pinned scriptc: the call result rewrite's gate (Blockers), the overloaded root encoder type, the typed slot,
   the generic `newClassInstance`, the literal-key private write, the test-local class candidates. Record each answer
   in the todo's first commit. The public overload is decided (owner, 2026-12-25); if its probe fails, stop and report
   before stage 2.
2. **Call result rewrite.** The same-name type on every `pjs` entry, the typed first overload, the type argument edit
   at clone encoder sites, both call shapes, with paired marker tests.
3. **Root agreement and the `Price` row.** The two-signature encoder type at fixed root tuples with batch `null`
   slots; the every-kind row test; the `Price` row moves to the native class suite.
4. **Slot, rebuild, private members.** The typed slot, the generic rebuild; drop the two gate predicates.
5. **removeUnknownKeys gate, `id`.**
6. **Test-local classes.** The chosen form; delete the refusal with every trace.
7. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, the
   wireTypesClasses pin lowered to the measured value, part 2's gap list shrunk.

## Tests

- Go, resolver (Marker test coverage rule: paired tests, both `getRunTypeId` shapes, at least one asserting the ids
  are equal): `createPrepareForJsonFn<Price>()` and `createPrepareForJsonFn(price)` are rewritten with the same entry
  and the same same-name type argument; a call with `<Price, 2>` loses both type arguments; mutate and compact encoder
  sites, restore and parse sites, and every JS build keep today's rewrite (no type argument edit, no alias export).
- Go, type functions: every `pjs` entry module exports its same-name type, equal to the type its lookup prints, in every
  module mode (one file per entry and one file for all), other families do not; the every-kind row test of the encoder's
  first result type (`W_x`, fixed and not fixed tuples).
- Go: typed slot and rebuild in clone and compact (plain typed profile); a private member written by literal key;
  removeUnknownKeys of Map, Set and a class typed on the plain typed build; the handler module without `id`; the
  test-local class's typed code.
- TS type tests (run-types): the factory returns the function type argument `F` when called with one (for `Price`,
  a function returning `string`), `PrepareForJsonFn<T>` with a data type argument or none; the value-first shape
  accepts the user's value through `F`'s parameter.
- devtools: the compile-CLI typed emit check builds a program with clone encoder calls of `Price`, a plain object and
  a root tuple `[bigint, Date]`, both call shapes, and type checks the rewritten output under every strictness flag
  it already uses.
- JS: the class suites on Node and in the ts-emit project; the `Price` row in `features/wireTypesClasses` with its JSON
  checked.
- devtools: the scriptc target test no longer expects the not-importable code (deleted, not inverted).

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits", the row
  "Classes and methods" (the not-importable refusal, the `TypeError` of `createPrepareForJsonFn` on a class with
  `serialize`): drop what this part types; say a class with its own `serialize` returns its wire type; existing section
  "Native Fast Path": a clone encoder call holds the generated function's own type in typed builds.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "Custom JSON for a Class":
  the return type sentence.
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
- The compact families on the shared call result rewrite, `CompactJSONShape<T>` and its compile rewrite: part 5b. The
  mock family on it: part 7.
- Clone restore and parse call results, and `JSONShape<T>` against `W_x`: part 5 (its blockers), with part 5b
  extending this rewrite to them when part 5's probe needs it.

## Limits

- Bug 14: `uniqueItems` on a Set or Map keeps its `unknown` copy until part 7c keys unique items by type (no helper
  call left), or scriptc fixes the bug.
- The public return type is precise only at a call site the build rewrites (emit mode `ts` and scriptc); elsewhere it
  stays `PrepareForJsonFn<T>`.
- The mutate encoder keeps `PrepareForJsonFn<T>`: under scriptc every mutate pick is refused (owner, 2026-12-25), so
  no call is adapted; on the plain typed build a mutate encoder of a class with its own `serialize` keeps the
  declared-props return type in its types only (no runtime effect).

## Done when

- In every typed build each clone encoder call returns the generated function's own type, both call shapes, with
  paired marker tests; the every-kind root agreement test passes.
- The `Price` row runs in the native class suite with its JSON checked; every touched pin went down.
- No class slot / rebuild `any`, no registry gate, no `id` parameter, no not-importable refusal; removeUnknownKeys has
  no collection or class predicate.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
