---
type: feature
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3g: the `mutate` strategy typed, and built under scriptc

## Size

`complex`: one PR across the resolver (the scriptc refusal and its diagnostic), the mutate families' emitters and
signatures (encode, restore, parse, JSON parse, in their strict and union-keys forms), a new printed type per mutated
root on the plain typed build, a scriptc capability, docs and the mutate suites. Owner-visible: under scriptc `mutate`
stops changing the value in place (the value's own type cannot hold the wire), and a new type name family appears in
the plain typed build's output.

## Problem

- **`strategy: 'mutate'` is refused under scriptc.** `--target scriptc` fails every mutate site with
  `marker-scriptc-mutate-strategy` (level error; registry entry `mutate-typed-structs`, capability
  `RefusesMutateStrategy`, scope `scriptc`, no bug: "A mutate strategy transforms a typed struct in place into its wire
  form, which scriptc forbids, so the site is refused"). Owner rule (2026-12-15): sites `--target scriptc` refuses
  today are in scope.
- **Every mutate family is untyped on the plain typed build (`emitMode: 'ts'`).** The mutate encoder (`pj`) is
  `(v: any): unknown` under a header `(v: T) => unknown`; the mutate restore (`rj`) and parse (`prm`) are loose with an
  `unknown` outer input; the mutate prepare of a Map or Set builds `const ml0: any[] = []`
  (`emitNativeIterablePrepareForJson`: the wire type of an entry is known); the mutate errors / lookups take
  `...rest` (generated code optimisation part 6 removes it).
- The `mutatePairs` rows of the wire types suites (`wireTypesEveryNodeJs.rows.ts`) run on Node only.

Tiny example, what in place means (Node, today):

```ts
const prep = createPrepareForJsonFn<{at: Date}>(undefined, {strategy: 'mutate'});
const v = {at: new Date(0)};
prep(v); // v.at is now the string "1970-01-01T00:00:00.000Z": the value itself was converted
```

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- Sites `--target scriptc` refuses today are in scope: `mutate` (this part), rest-not-last tuples (part 3a),
  test-local classes (part 3f). Only a root the user typed `any` / `unknown` stays refused.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version.
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.
- A removed thing leaves no trace (root rule): the refusal's diagnostic goes everywhere.

### Assumption: every typed build (open owner question, recommended yes)

Part 4 deletes the loose gate on every typed build. Cost here: the plain typed build's mutate families (the transit
types below) exist only because of this assumption; scriptc gets its own form. If the owner says no, the plain typed
build keeps its loose mutate families and only the scriptc half stays.

### How it works today (main, 2026-12-25)

- The mutate families: `prepareForJsonMutate` (`pj`, typed body none: no typed form at all), `restoreFromJsonMutate`
  (`rj`), `parseMutate` / `parseMutateStrict` / `parseMutateUnionKeys` (`prm`, `prmt`, `prmk`), `jsonParseMutate` and
  its strict / union-keys forms (`jpMU`, `jpMUS`, `jpMUU`), plus the JSON encoder / decoder in mutate mode (`jeMU`,
  `jdMU`, loose signatures). The operations table marks them (`Operation.Mutates`).
- The refusal: the resolver's marker scan (`scan.go:1118`) reports `marker-scriptc-mutate-strategy` when
  `RefusesMutateStrategy()` and the site's operation mutates. Docs: the native scriptc page lists it under "Compile
  Checks" (`strategy: 'mutate'` → use `'clone'` (default) or `'compact'`; "`scriptc` cannot change a typed field's type
  in place") and under "Compiler Limits" ("`strategy: 'mutate'` on typed fields or `Date` preparation").
- Mutate semantics on Node (the JSON round trip page): undeclared properties are kept and go to `JSON.stringify`
  untouched (an undeclared `bigint` makes it throw); the value is converted in place; an object with a class getter or
  setter is copied first, so the instance keeps its values, and the copy replaces it in its parent.
- Under scriptc `DataOnlyValues` (scope `scriptc`, shapes the wire) means a typed value holds only its data members:
  there are no undeclared keys for mutate to keep.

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

### What the prerequisites will likely change under this plan (re-check here first)

- **Optimisation part 6:** the mutate lookup's `...rest` goes; loose return casts go. Look at: the errors lookups in
  mutate parse.
- **Optimisation part 7:** one Map / Set encoder for clone and compact (mutate's iterable prepare may share it).
- **Part 5 (typed inputs by default):** the fromJson families' `unknown` inputs. The mutate decoders (`rj`, `prm`)
  have no typed-input sibling today; whichever of part 5 and this part lands first gives them a typed wire input, the
  other only checks it. Re-check part 5's todo before stage 2.
- **Visitor contract test:** a new kind switch is labelled and row-tested.
- **Parts 1 to 3f:** gap reasons "mutate signatures and lookups", "Map / Set in a mutate prepare"; the typed clone
  bodies of every kind (scriptc's mutate reuses them).

## Blockers

- **scriptc cannot convert a typed struct in place** (a `Date` field cannot hold a string; that is why the refusal
  exists). Solution (owner decision): under scriptc a mutate family builds the body of its clone twin (a new value of
  the wire type, typed by parts 3a to 3f), behind a capability that replaces the refusal (registry entry rewritten:
  same id or a new one, scope `scriptc`, no bug, "mutate returns a new wire value; the value keeps its type"). What a
  scriptc user sees: the return value is the same JSON-ready value as on Node; the input value is not converted;
  undeclared keys cannot exist (data-only values), so "kept" has nothing to keep. Say it in the docs. Rejected: keeping
  the refusal (owner rule); a dynamic in-place body (the strict goal); converting into a transit type under scriptc
  (assigning a struct to a type with other field layouts copies it in scriptc, so it would not be in place anyway, and
  its union fields run dynamic).
- **The plain typed build keeps in place.** Solution: a transit type per mutated root, printed by the contract (part
  1's one printer): each converted field `T | W` (`{d: Date | string}`), nested objects their own transit types, arrays
  `(T | W)[]`. The encoder binds `const o: X_x = v`, converts field by field, returns `o as W_x`; the decoder the
  reverse (`const o: X_x = w`, `return o as T_x`). One cast at the end, no `unknown`. A new printed type family (`X_`,
  final name chosen with the contract's naming) visible in the generated output: owner-visible. Class getters / setters
  keep today's "copy first" rule. Rejected: casting each write (one cast per field); `any` (the rule).
- **The mutate Map / Set prepare `ml0: any[]`.** Solution: the entry list is typed by the entry's wire type (`W_x`'s
  item); on scriptc it is the clone twin's typed list.
- **The mutate signatures.** `pj`'s result becomes the wire (`W_x`, the clone encoder's result row), `rj` / `prm`
  take the wire (part 5 seam above) and return `T_x`; the `jeMU` / `jdMU` / `jpMU*` loose signatures go typed like
  their clone twins. Each change is a row in the signature table with its row test.
- **The diagnostic goes with no trace.** `marker-scriptc-mutate-strategy`, its catalog entries (generated devtools
  catalog, website catalog), slots fixture, the scan check, the tests expecting it, and the docs rows. The old code
  then fails like any unknown name.

None other found. Checked: no wire change on Node; no marker API change (the strategy is an option value; the marker
call shapes are untouched).

## Design

### End state

- `strategy: 'mutate'` builds under scriptc; its families return a new typed wire value there (clone twin's body), the
  input untouched.
- On the plain typed build mutate converts in place through printed transit types, typed end to end.
- No `marker-scriptc-mutate-strategy`, no `RefusesMutateStrategy`.
- The `mutatePairs` rows run in a strict scriptc suite (the wire types every-node suite, or their own if a bug needs
  it), pins only down.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe; with the pinned scriptc: a mutate family built
   on the clone twin's body (strict, static); the transit type form under `tsc`. Ask the owner the two decisions below
   before stage 3.
2. **Plain typed build.** Transit types, typed mutate bodies and signatures, the iterable prepare list.
3. **scriptc.** The capability, the clone-twin bodies, remove the refusal and its diagnostic with every trace.
4. **Rows and proof.** Move `mutatePairs`; Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and
   `--fixed-tuples`, part 2's gap list shrunk.

## Tests

- Go: mutate bodies typed on the plain typed profile (transit type printed, one cast at the end) for objects, nested
  objects, arrays, Map, Set, Date, bigint, classes with getters; under the scriptc profile the mutate family emits its
  clone twin's body; the signature table rows.
- JS: the JSON strategy suites on Node and in the ts-emit project: the value is still converted in place and undeclared
  keys kept (Node behaviour unchanged).
- scriptc suites: the moved `mutatePairs` rows build strict and round-trip; the return value equals Node's.
- devtools: the scriptc target test no longer expects the mutate code (deleted, not inverted).

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: "Compile Checks", drop the `strategy:
  'mutate'` row; "Compiler Limits", replace the mutate entry with: under `target: 'scriptc'`, `mutate` returns a new
  JSON-ready value and leaves the input as it is.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, the strategy table and its bullets: one note
  that with `target: 'scriptc'` the value is not changed in place.
- The diagnostics catalog page is generated: it loses the entry.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz harness runs the JSON strategies; make sure `mutate` is among them in the ts-emit project. Oracle: the
round trip and the generated code oracle's base vs head comparison (the Node output must not change).

## Out of scope

- The clone bodies of each kind: parts 3a to 3f (this part reuses them).
- The fromJson families' `unknown` inputs in general: part 5 (seam above for the mutate decoders).
- Hoisted function parameters inside mutate bodies: part 4.

## Limits

- Under scriptc, `mutate` does not change the value in place: the input keeps its typed fields. Code that reads the
  input after encoding expecting the wire form must use the return value (it is the same value on Node).

## Done when

- Mutate builds under scriptc and is typed on every typed build; no mutate refusal or diagnostic left anywhere.
- The `mutatePairs` rows run in a strict scriptc suite; no pin raised.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
