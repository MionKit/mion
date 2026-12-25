---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3g: `mutate` typed on the plain typed build, refused under scriptc wherever it is picked

## Size

`complex`: one PR across the resolver (the scriptc mutate refusal reaching every place a mutate strategy is picked,
its diagnostic's wording and slots) and the mutate families' emitters and signatures on the plain typed build
(encode, restore, parse, JSON parse, in their strict and union-keys forms), plus a new printed type per mutated root,
docs and tests. Owner-visible: a new type name family in the plain typed build's output, and the refusal's text.

Re-sized 2026-12-25 after the owner kept the refusal: the scriptc half of the first plan (a clone-twin body under
scriptc, a capability replacing the refusal, the diagnostic removed with every trace) is gone; the refusal widening is
new. Still `complex`: Go resolver and generator, a new printed type family, a diagnostic change.

## Problem

- **Every mutate family is untyped on the plain typed build (`emitMode: 'ts'`).** The mutate encoder (`pj`) is
  `(v: any): unknown` under a header `(v: T) => unknown`; the mutate restore (`rj`) and parse (`prm`) are loose with an
  `unknown` outer input; the mutate prepare of a Map or Set builds `const ml0: any[] = []` (the wire type of an entry is
  known); the mutate lookups are loosened to `(v: any, ...rest: any[])` (generated code optimisation part 6 removes the
  rest). Under the every-typed-build rule (owner, 2026-12-25) the plain typed build has no untyped path either.
- **Under scriptc, `strategy: 'mutate'` stays refused, and the owner wants every way to pick it refused** (owner,
  2026-12-25). Today the refusal is one check in the resolver's marker scan: `--target scriptc` fails a marker site
  whose operation mutates with `marker-scriptc-mutate-strategy` (level error; registry entry `mutate-typed-structs`,
  capability `RefusesMutateStrategy`, scope `scriptc`, no bug: "A mutate strategy transforms a typed struct in place
  into its wire form, which scriptc forbids, so the site is refused"). Gaps against the owner's rule:
  - The router's `parser` option (router-wide, or per route) reaches the scan as mutate fn keys on each route's marker
    slots. Read from code, the scan refuses them too, but the error says "`strategy: 'mutate'` on
    `prepareForJsonMutate`", names neither the option the user wrote nor the route, and fires once per mutate family
    of the route (up to three per side). Not probed yet (stage 1).
  - mion's compile options hold no strategy today (Context), so the "compiler options" half of the owner's rule has
    nothing to refuse yet; nothing records the rule for a later option.
- The `mutatePairs` rows of the wire types suites (the Node-only every-node wire rows file) run on Node only.

Tiny example, what in place means (Node, today):

```ts
const prep = createPrepareForJsonFn<{at: Date}>(undefined, {strategy: 'mutate'});
const v = {at: new Date(0)};
prep(v); // v.at is now the string "1970-01-01T00:00:00.000Z": the value itself was converted
```

## Context

### Owner decisions (2026-12-25)

- **3g (final): mutate is refused under target scriptc, wherever the user picks it.** Owner, verbatim: "User should
  not be able to pick mutate in compiler options or functions options when target scriptc is selected, mion compiler
  will error in that scenario". A deliberate, explicit exception: it changes the 2026-12-15 rule "sites
  `--target scriptc` refuses today are in scope" for mutate only (rest-not-last tuples, part 3a, and test-local
  classes, part 3f, stay in scope).
- **Overall note** (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions. This refusal is one the owner listed explicitly; nothing else in this part may stay untyped.
- **Every typed build** (owner, 2026-12-25; parts 3a to 3g assumed it, now decided): part 4 deletes the loose gate on
  every typed build, so the per-kind parts type their kinds on the plain typed build too. Here that is the whole
  typing half: the transit types, the `ml0` prepare list, the mutate signatures and lookups, and the mutate decoders'
  wire input exist for the plain typed build (scriptc never builds a mutate family).
- **Superseded** (owner, 2026-12-25): the first plan of this part (owner answer of an earlier review round) made
  mutate build under scriptc by returning a new wire value from its clone twin's body, and deleted
  `marker-scriptc-mutate-strategy`, `RefusesMutateStrategy` and the registry entry. Kept as a rejected option in
  Blockers; its scriptc stage, docs notes and Limits line are dropped with it.

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- The only allowed exceptions: a real scriptc bug with a registry entry, minimal repro and scriptc version; an
  external spec forcing `unknown`; or a refusal the owner listed explicitly (mutate under scriptc, 2026-12-25; a root
  the user typed `any` / `unknown`).
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.

### How it works today (main, 2026-12-25)

- The mutate families: `prepareForJsonMutate` (`pj`, typed body none: no typed form at all), `restoreFromJsonMutate`
  (`rj`), `parseMutate` / `parseMutateStrict` / `parseMutateUnionKeys` (`prm`, `prmt`, `prmk`), `jsonParseMutate` and
  its strict / union-keys forms (`jpMU`, `jpMUS`, `jpMUU`), plus the JSON encoder / decoder in mutate mode (`jeMU`,
  `jdMU`, loose signatures). The operations table marks them: its "mutates" test answers yes for a JSON strategy axis
  operation whose strategy is `mutate`, and for the mutate fn keys by name (the four `*Mutate*` parse / restore /
  prepare keys and the three JSON parse ones).
- The refusal: the resolver's marker scan computes each site's operation (the call's `strategy` word swaps the base
  operation for its mutate twin first), then refuses the site when the profile's `RefusesMutateStrategy()` is on and
  the operation mutates; no function is built for it. Docs: the native scriptc page lists it under "Compile Checks"
  (`strategy: 'mutate'` → use `'clone'` (default) or `'compact'`; "`scriptc` cannot change a typed field's type in
  place") and under "Compiler Limits" ("`strategy: 'mutate'` on typed fields or `Date` preparation"); the
  configuration page's `target` row says "It stops the build if you use `strategy: 'mutate'`". The devtools scriptc
  target test expects the code in both marker call shapes (static `<T>()` and value-first).
- Mutate semantics on Node (the JSON round trip page): undeclared properties are kept and go to `JSON.stringify`
  untouched (an undeclared `bigint` makes it throw); the value is converted in place; an object with a class getter or
  setter is copied first, so the instance keeps its values, and the copy replaces it in its parent.
- Under scriptc `DataOnlyValues` (scope `scriptc`, shapes the wire) means a typed value holds only its data members.

### Every place a mutate strategy is picked (read 2026-12-25; re-check each)

1. **A call's options.** `strategy: 'mutate'` on `createPrepareForJsonFn`, `createRestoreFromJsonFn`,
   `createParseFn`, `createJsonParseFn`, and the JSON encoder / decoder factories. The scanner reads a literal from
   the call's options object, following spreads, last write wins (`{...preset, strategy: 'mutate'}`); a `const`
   options object widened to `{strategy: string}` fails with `marker-comptime-arg-widened-const`. Refused today.
2. **The router's `parser`.** `createMionRouter({parser: 'mutate'})` sets both directions router-wide;
   `{parser: {params: 'mutateStrict'}}` one direction; a route's own `parser` overrides the router's. The router's
   types resolve the pair into the fn keys of each route's marker slots (`prepareForJsonMutate`,
   `restoreFromJsonMutate`, `parseMutate` or `parseMutateStrict`, beside the validators). The scan's mutates test
   flags those keys, so under target scriptc each route side with a mutate parser should be refused per family, with
   a message that names the family, not the option. The bundled-routes client mirror reads the same `parser` from the
   method's resolved options type but renders plain functions (not the scriptc profile), so it never meets the
   check. The router itself has no scriptc support yet (a flat follow-up of the umbrella waits for it).
3. **A marker naming a mutate fn key directly** (`InjectTypeFnArgs<T, 'prepareForJsonMutate'>` in a library that
   declares its own helper): same as 2, refused per family.
4. **Compile options: none.** The bundler plugin options, the tsconfig plugin entry (its only project-wide option
   defaults are `validate.numberMode`) and the `mion compile` flags hold no strategy; the scanner states word options
   are site-only, never a project default. Precedent for a compile-option refusal under target scriptc: the target
   option guard refuses an `emitMode` other than `'ts'` and `fixedTuples: false` at startup in the plugin, and the
   CLI exits 2 on the same conflict.
5. Not a pick (checked): the JSON schema document's runtime `encoderStrategy: 'mutate'` option (it describes open
   objects, builds no mutate function); core's runtime hash lookups named `'mutate'` (header validators read only
   the validator hashes; the noop stand-ins are never compiled).

### Facts found (re-check each)

Probe recipe: as in part 3a, with mutate sites (`createPrepareForJsonFn<T>(undefined, {strategy: 'mutate'})`,
`createRestoreFromJsonFn<T>(undefined, {strategy: 'mutate'})`, `createParseFn<T>(undefined, {strategy: 'mutate'})`)
and `mion-bin/mion compile --emit-mode ts --fixed-tuples --gen-dir gents`; `--target scriptc` for the refusal.

- Plain typed build: `pj` is `(v: any): unknown` with header `(v: T) => unknown`; the Set mutate prepare has
  `const ml0: any[] = []`; `rj` and `prm` are loose with outer `(v: unknown)`.
- `--target scriptc` refuses the probe file with `marker-scriptc-mutate-strategy` (10 errors, one per site).
- `tsc --strict` accepts an in-place conversion through a transit type (probe, TypeScript 5):
  `type XT = {d: Date | string; n: bigint | string}; const o: XT = v; o.d = v.d.toISOString(); o.n = v.n.toString();
  return o as W;` with `v: {d: Date; n: bigint}`, no `any` / `unknown`.
- Router corpus (umbrella evidence, 2026-12-24): mutate lookups with `...rest: any[]`: 3 in the `ts` run, 0 in the
  `scriptc` run.
- The every-node wire suite file that holds `mutatePairs` is on the scriptc suites' JS-only list, reason "the scriptc
  target refuses any, unknown, a method, a record of undefined, a template key index and the mutate strategy; the
  binary refuses a serialized class through PrepareForJsonFn". It also runs in the ts-emit project (typed modules on
  Node), which includes every feature file.

### What the prerequisites will likely change under this plan (re-check here first)

- **Optimisation part 6:** the mutate lookup's `...rest` goes; loose return casts go. Look at: the errors lookups in
  mutate parse.
- **Optimisation part 7:** one Map / Set encoder for clone and compact (mutate's iterable prepare may share it).
- **Part 5 (typed inputs by default):** its table gives the mutate restore and parse the wire type in, through this
  part's mutate form. The mutate decoders (`rj`, `prm`) have no typed-input sibling today; whichever of part 5 and
  this part lands first gives them a typed wire input, the other only checks it. Re-check part 5's todo before
  stage 3.
- **Visitor contract test:** a new kind switch is labelled and row-tested.
- **Parts 1a to 3f:** gap reasons "mutate signatures and lookups", "Map / Set in a mutate prepare"; the transit type is
  printed through part 1b's contract by part 1a's printers.

## Blockers

- **scriptc cannot convert a typed struct in place** (a `Date` field cannot hold a string; that is why the refusal
  exists). Solution (owner, 2026-12-25): keep refusing mutate under scriptc, as an explicit exception. Rejected:
  - under scriptc, building the mutate family from its clone twin's body (a new wire value, the input untouched) and
    deleting the refusal, its diagnostic and its registry entry: the first plan of this part, superseded by the owner
    (2026-12-25). A scriptc user would have got a `mutate` that does not mutate.
  - a dynamic in-place body (the strict goal);
  - converting into a transit type under scriptc (assigning a struct to a type with other field layouts copies it in
    scriptc, so it would not be in place anyway, and its union fields run dynamic).
- **The refusal must cover every pick.** Solution: one refusal, read from the same capability, at every place of the
  list in Context:
  - call options: today's check, unchanged;
  - the router `parser` and direct mutate fn keys: stage 1 probes them; then the refusal reports once per marker site
    (not once per family) and names what the user wrote: `strategy: 'mutate'` on a factory, or the `parser` value
    (`'mutate'` / `'mutateStrict'`) on a route call. Same code `marker-scriptc-mutate-strategy` (its name stays
    true); its headline, summary, slots, `Example` and `NestedExample` change through the add-diagnostic checklist
    (catalog and slots fixture regenerated);
  - compile options: none exist, so nothing to refuse. The rule is written where it will be read: the registry
    entry's `why` says every pick is refused (a call's `strategy`, a router's `parser`); a project-wide strategy
    default, if ever added, is refused under target scriptc by the target option guard, like `emitMode`.
  Rejected: silently building `clone` for a mutate pick under scriptc (changes behaviour without a word); a warning
  (the owner said error); a runtime throw (the build would ship a call that cannot work).
- **The plain typed build keeps in place.** Solution: a transit type per mutated root, printed by the contract (part
  1's one printer): each converted field `T | W` (`{d: Date | string}`), nested objects their own transit types, arrays
  `(T | W)[]`. The encoder binds `const o: X_x = v`, converts field by field, returns `o as W_x`; the decoder the
  reverse (`const o: X_x = w`, `return o as T_x`). One cast at the end, no `unknown`. A new printed type family (`X_`,
  final name chosen with the contract's naming) visible in the generated output: owner-visible. Class getters / setters
  keep today's "copy first" rule. Rejected: casting each write (one cast per field); `any` (the rule).
- **The mutate Map / Set prepare `ml0: any[]`.** Solution: the entry list is typed by the entry's wire type (`W_x`'s
  item).
- **The mutate signatures and lookups.** `pj`'s result becomes the wire (`W_x`, the clone encoder's result row), `rj` /
  `prm` take the wire (part 5 seam above) and return `T_x`; the `jeMU` / `jdMU` / `jpMU*` loose signatures go typed
  like their clone twins. A mutate lookup carries its callee's typed signature (the transit or wire type in, the wire
  or value type out) instead of `(v: any, ...rest: any[])`; part 4 then deletes the mutate lookup table. Each change
  is a row in the signature table with its row test.
- **The `mutatePairs` rows cannot join a strict scriptc suite**: the target refuses them. Solution: they stay in the
  Node-only file, and the JS-only reason keeps "the mutate strategy" as the owner's exception; the ts-emit project
  runs them on the typed modules. Superseded (owner, 2026-12-25): the first plan moved them into a strict scriptc
  suite.
- Superseded (owner, 2026-12-25): "the diagnostic goes with no trace" (code, catalog entries, slots fixture, scan
  check, tests, docs rows). The diagnostic, capability and registry entry stay.

None other found. Checked: no wire change on Node; no marker API change (the strategy is an option value; the marker
call shapes are untouched); the bundled client mirror renders plain functions, so the scriptc refusal cannot fire
there.

## Design

### End state

- Under target scriptc every mutate pick fails `mion compile` with `marker-scriptc-mutate-strategy`: a call's
  `strategy: 'mutate'`, a router's or a route's `parser: 'mutate'` / `'mutateStrict'`, a marker naming a mutate fn
  key. One error per marker site, naming what was written; no function built. `RefusesMutateStrategy` and
  `mutate-typed-structs` stay (with `dynamic-roots`, the registry's owner-listed design refusals).
- No compile option holds a strategy; the registry `why` and the configuration page state the rule for any future
  one.
- On the plain typed build mutate converts in place through printed transit types, typed end to end: encoder
  `T_x` in, `W_x` out; decoders `W_x` in, `T_x` out; lookups typed; `ml0` typed by the entry's wire type; `jeMU` /
  `jdMU` / `jpMU*` typed like their clone twins.
- Part 2's coverage test: the mutate entries are gone on the plain typed profiles; the scriptc profile has no mutate
  cells (it never renders them).
- The `mutatePairs` rows run on Node and in the ts-emit project; no strict scriptc suite holds them.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe; a router probe (a router-wide
   `parser: 'mutate'`, a route with `{parser: {params: 'mutateStrict'}}`, a direct mutate fn key marker) through
   `mion compile --target scriptc`, recording each error and its count per route; the transit type form under `tsc`.
2. **The refusal everywhere.** Once per site, naming the option written; diagnostic text and slots through the
   add-diagnostic checklist; registry `why`; tests.
3. **Plain typed build.** Transit types, typed mutate bodies and signatures, typed lookups, the iterable prepare
   list, the decoders' wire input.
4. **Rows and proof.** Go and JS suites (node, fixed-tuples, ts-emit), the scriptc suites full and `--fixed-tuples`
   (no pin moves from this part: scriptc never builds mutate), part 2's gap list shrunk.

## Tests

- Go: mutate bodies typed on the plain typed profile (transit type printed, one cast at the end) for objects, nested
  objects, arrays, Map, Set, Date, bigint, classes with getters; the signature table rows; the typed mutate lookups.
- Go, resolver scan under the scriptc profile: refused once per site for a call's `strategy`, a router-wide `parser`,
  a route `parser` override, `mutateStrict`, a direct mutate fn key; the diagnostic's examples trigger it at the root
  and one level deeper.
- devtools: the scriptc target test keeps expecting the mutate code in both marker call shapes (static `<T>()` and
  value-first, as today) and adds a router `parser` case.
- JS: the JSON strategy suites on Node and in the ts-emit project: the value is still converted in place and undeclared
  keys kept (Node behaviour unchanged).
- Superseded (owner, 2026-12-25): the first plan's scriptc tests (the clone twin's body emitted under the scriptc
  profile, the moved rows built strict, the devtools expectation deleted).

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: "Compile Checks", the `strategy: 'mutate'`
  row stays true; its text also names the router's `parser: 'mutate'` / `'mutateStrict'`. "Compiler Limits": the
  mutate mention in the JSON and parse row repeats the refusal (each fact once): drop it, the Compile Checks row holds
  it.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, the `target` row: "It stops the build
  if you use `strategy: 'mutate'`" stays true; keep one short clause and the link.
- The diagnostics catalog page is generated: it picks up the new wording.
- No router page change: the router has no scriptc support yet.
- Superseded (owner, 2026-12-25): the first plan's notes that under scriptc `mutate` returns a new value and leaves
  the input as it is (guide page and the JSON round trip page's strategy table).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz harness runs the JSON strategies; make sure `mutate` is among them in the ts-emit project. Oracle: the
round trip and the generated code oracle's base vs head comparison (the Node output must not change).

## Out of scope

- The clone bodies of each kind: parts 3a to 3f.
- The fromJson families' `unknown` inputs in general: part 5 (seam above for the mutate decoders).
- Hoisted function parameters inside mutate bodies: part 4.
- scriptc support in the router: the flat router follow-up of the umbrella.
- A project-wide strategy option: nobody (none exists; this part only records the rule).

## Limits

- Under target scriptc there is no `mutate`: users pick `clone` (the default) or `compact`, and a router whose
  `parser` picks `mutate` or `mutateStrict` cannot compile for scriptc. Owner exception, 2026-12-25.
- Superseded (owner, 2026-12-25): "under scriptc, mutate does not change the value in place" (the first plan's
  scriptc body).

## Done when

- Under target scriptc every mutate pick (call `strategy`, router or route `parser`, direct mutate fn key) fails
  `mion compile` with one `marker-scriptc-mutate-strategy` per site naming what was written; the registry `why` and
  the docs state the rule.
- Mutate is typed on every typed build: no `any` / `unknown` in the mutate families, their lookups or the iterable
  prepare list; part 2's gap list lost this part's rows.
- The `mutatePairs` rows run on Node and in the ts-emit project; Go and JS suites pass; scriptc suites pass with no
  pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
