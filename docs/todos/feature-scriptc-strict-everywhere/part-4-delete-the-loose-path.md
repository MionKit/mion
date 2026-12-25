---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 4: delete the loose path

## Size

`complex`: one PR in the Go resolver's type function generator (the walker, the signature table, the typed wire
decoders, the JSON composite), the scriptc workaround registry and its capabilities, the class wire refusal under
scriptc (owner, 2026-12-25) and possibly one new diagnostic, the scriptc suite pins and the native scriptc docs page.
Mostly deletion: by the time it starts, parts 3a to 3g gave every node kind its typed form, so what is left is the
mechanism that chose the untyped body and the few `any` sites no node kind owns. A new diagnostic or a level change is
an owner decision, so it is `complex`, not `medium`.

## Problem

Every type function family has a typed body and a "loose" body. A walk takes the loose body when some node it reaches
has no typed form yet: argument 0 becomes `any`, the result becomes `any` and is cast back at the factory, every
hoisted function takes `v?: any`, and the emitters write `any` on their own locals. Under `--target scriptc` that code
runs on scriptc's dynamic tier (SC6107, SC6101), and the strict build fails or the strict pins stay up. Under a plain
typed build (`emitMode: 'ts'`) it prints `any` where TypeScript could have checked the code.

Parts 3a to 3g close the per-kind reasons. This part removes the mechanism itself, so a node with no typed form can no
longer fall back to `any` silently: it either has a typed form or the build stops with a clear reason.

Tiny example, a compact encoder of an undiscriminated object union today (part 3d types its body):

```ts
function rpEK_x(v: any): any {          // loose: inner typed any, result any
  const r0: any = {};                   // loose locals
  ...
}
return rpEK_x as unknown as (v: T_x) => C_x; // cast back at the factory
```

After this part there is no way to print that shape: the walker has no loose branch, the signature table has no loose
rows, and the emitters have no `any` word to write.

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Nothing stays on the dynamic tier by choice. No limit is "parked", "kept dynamic" or "by design".
- The only allowed exception is a real scriptc bug: an entry in the scriptc workaround registry
  (`scriptc_workarounds.json`, with `bug` and its repro under the target package's `testdata/scriptc-bugs/`) with a
  minimal repro and the scriptc version. Or a test suite whose subject is untyped input, pinned with its reason.
- Pins only go down: no strict scriptc pin raised, no suite or row moved to non-strict, no strict row skipped. New
  findings are typed in the same PR, or the part stops and asks.
- Only a root the user typed `any` / `unknown` has no static form and stays refused (`marker-scriptc-any-or-unknown`).
  `strategy: 'mutate'` also stays refused under scriptc, an exception the owner listed (2026-12-25): every mutate pick
  fails the build (part 3g).
- Overall note (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed).
- Generated code has no `any` or `unknown`, inputs included. Untrusted input still gets full structural checks.
- Typing changes annotations and casts only: the JS behaviour, the wire and the errors stay the same on Node.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode. Node types follow the same rule.
- Original part line (umbrella, 2026-12-15): "delete the `loose` signatures, `useLooseInner`,
  `emitTypedWireLooseFallbackCode` and the `"any"` fallbacks. A node that still cannot be typed under
  `--target scriptc` fails the build with a marker naming the scriptc bug, never a silent `any`."
- Blocked (owner, 2026-12-25): no part starts before the generated code optimisation feature and the visitor contract
  test feature are fully merged. This plan was written before them; see "What the prerequisites will change" below.

### How the loose path works today (main, 2026-12-25)

Names are search keys in `ts-go-runtypes/pkg/cachegen/typefunctions/`; verify them, they move.

- **The gate.** One walker predicate (`useLooseInner`) answers "does this walk take the loose body?". It is read in
  four places: the inner function's parameters (argument 0 becomes `any`), the inner result type (`any`), the
  factory's closure types (a return cast `as unknown as <fn type>`), and hoisted function typing (`typeCtxFn`: a walk
  that is not "signed" types every hoisted parameter and result `any`). Emitters ask it too, through "typed encode"
  checks, and then write `const r0: any = {}` and the like. Each reason the gate fires is a node kind with no typed
  form yet (umbrella, "Shared cause": give that node a typed form and the gate goes typed on its own).
- **The gate's reasons, per typed body** (as read on main):
  - Wire bodies (clone and compact encoders): a spread tuple wire under the `spread-tuple-parse-unchecked` workaround
    (not under fixed tuples); a root union that does not encode member by member (`typed-union-arms` is a scriptc-only
    capability, so on a plain typed build every union root goes loose); a reachable object with `patternProperties`
    or, under `mixed-index-signature-write`, a mixed index signature (`looseIndexSig`); a compact walk over a union
    with object members (`compactObjectUnion`); off static class handlers, a class whose `serialize` writes `W_`
    (`registrySerializedClass`).
  - Value bodies (remove unknown keys, format): a root union without `typed-union-arms`; under `data-only-values` the
    index signature reason above; without it (every plain typed build) any reachable index signature, Map, Set,
    class, optional or non-enumerable property, or non-data member.
  - In-place bodies (mutate): any reachable readonly node.
  - Typed-input decoders: the spread tuple reason, a root union that `typed-union-arms` cannot decode, the index
    signature and compact union reasons, and under `optional-rest-tuple-value` a tuple with an optional or rest item.
- **The loose fallback inside typed decoders.** A typed-input parse or restore that meets a node with no typed form
  renders that subtree as the plain variant over a fresh `let u: any = v` local (`emitTypedWireLooseFallbackCode`
  through the walker's loose frame, which turns the typed-input option off for the subtree). Callers today: unions with
  no typed layout and registry classes with a structural fallback.
- **Loose signatures.** The signature table has a `loose` flag: the body cannot meet a precise result, so it returns
  `any` and the factory casts. Rows with it: the plain JSON restore / parse families (`sigFromJson`), the mutate
  encoder and decoder variants (`sigEncoderLoose`, `sigDecoderLoose`, used by `jeMU`, `jdMU`, `jpMU*`), and the JSON
  schema builder when the `recursive-json-union-literal` workaround is active (typed scope, so every typed build).
  Not flagged but just as untyped: the mutate prepare (`sigToJson`, family `pj`) takes an `any` inner argument and
  returns `unknown`, and the validator and errors rows take an `any` inner argument (the input row, see Blockers).
- **Loose bodies need explicit `any`** (umbrella): when the gate fires, argument 0 is typed `any` and the nodes say
  `any` themselves (`v?: any`, `const r0: any = {}`).
- **Lookup types are not the plain signature** (umbrella): dependency lookups are loosened for the mutate families
  (their in-place wire has no type to look a dependency up by: `(v: any, ...rest: any[])`) and for the error
  collectors under a scriptc workaround (`typed-array-copied-into-untyped-call`, a typed-scope bug: a typed array
  passed to a function scriptc runs untyped is silently copied, so the callee's writes never reach the caller; the
  lookup passes `pth` / `er` as `...rest: any[]`; guarded by the overrides suite, the validation error paths suite and
  the nested order benchmark). Under `fixedTuples` an encoder's input and wires differ from `T_` / `W_` / `C_`. Each
  stays a typed choice made when the node is built. Two more loosened lookups exist: the JSON composite's prepare
  lookup of a root with no wire type (`any` input, `any` rest, `unknown` result) and the lookup of a child no value
  is ever written to (`neverWire`: `unknown` input, so the caller is not dropped off the static tier by `any`).
- **The JSON composite** (encoder / decoder / parse entry around the families) has its own loose roots: a mutate
  strategy root, a root with no wire type (it returns the raw `JSON.parse` result through a `try` that maps scriptc's
  checked-cast `TypeError` to the parse error), and an encoder armed with the circular guard, whose input is `any`
  because "a typed root is copied, breaking the identity cycle guard" (the guard's skeleton constant `cyP` is also
  typed `any`).
- **`any` sites outside the gate** (about 30 in the type function emitters, outside the signature table, 2026-12-25;
  re-check by reading every use of the `any` word type and of the context's "any type" helper): parse union locals
  (`let el0: any`, `const src0: any = {...v}`), the grouped union's hoisted predicate `(x0: any)`, the unknown keys
  predicate `(k: any)`, the compact restore's `const r0: any`, the restore clone's and prepare clone's loose index
  signature copies, the keyed-write-order copy (`const _r: any = {a: x as any}`), the merged union encoder's
  `(v as any)`, the class serializer slot `let cs_x: any` and the class deserialize instance, the override redirect
  `((v: any, pth?: any, er?: any): any => f(v, pth, er))`, the proven literal tag cast (`as any`: "a string enum
  member's type takes no plain literal"), the validator's weak-type gate cast, the union dropped-key try predicate,
  the tuple trim helper's `(tuple: any, length: any)`, and the format helpers' `any` annotations.
- **Not part of the loose path, keep them:** the weak-type check named `looseCheckGate` (TypeScript's rule for an
  all-optional shape: a declared prop is present or the value is `{}`); the wire printers' `"any"` arm, which prints
  a node the user typed `any` (never reached under scriptc: `dynamic-roots` refuses such a site); the entry's
  `typeName` for an anonymous `any` kind (`rtTypeName`, a kind name, not a TypeScript type); the union group's base
  shape key `"any"` (an internal grouping key). The umbrella listed the last two as `"any"` fallbacks: checked on
  2026-12-25 by reading them, they print no type.
- **Capabilities that answer "go loose"** (registry entries with `bug`): `LooseJsonSchemaBuilder`
  (`recursive-json-union-literal`), `LooseMixedIndexSignatures` (`mixed-index-signature-write`, scope all),
  `LooseReorderedKeyedWrites` (`keyed-write-order`), `UntypedOptionalRestTuples` (`optional-rest-tuple-value`),
  `UntypedSpreadTupleDecode` (`spread-tuple-parse-unchecked`, scope all), `UntypedErrorCollectors`
  (`typed-array-copied-into-untyped-call`). And two refusals the owner keeps, both staying:
  `RefusesMutateStrategy` (owner, 2026-12-25: mutate stays refused under scriptc, wherever it is picked; part 3g
  widens the check and types mutate on the plain typed build) and `RefusesDynamicRoots`. Superseded: "part 3g gives
  mutate a typed form" under scriptc and deletes the refusal (the first part 3g plan).
- **Diagnostics tied to the loose path:** `scriptc-union-not-discriminated` (warning: an undiscriminated object union's
  JSON functions stay untyped; part 3d types them) and `marker-scriptc-class-wire-any` (warning: a class whose
  registration states a `W` that is `any`, `unknown` or unreadable gets the wire type `any` under scriptc).

### Measured facts (2026-12-24 / 2026-12-25; re-check, parts 1a to 3g and the prerequisites move them)

Router corpus (the realistic app corpus of the comparison tool), measured by the generated code optimisation work on
2026-12-24 and handed to this feature. Re-check:
`pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`, then count in each
file's text after `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen` (the JS
`code` string sits before it).

- Most body `any`s are the loose path. `ts` run: 451 of 1,123 typed factories are loose (inner `(v: any): any`, return
  cast, about 15.3 KB or 2.0% of the typed text). Outside them the only body `any`s are the validator inputs (`v: any`,
  the signature table), their hoisted functions' `v?: any` (66), the errors lookups' `...rest: any[]` (60), the class
  registration slot `let cs_x: any`, and 3 `const r0: any`. `scriptc` run: 47 of 960 loose (about 1.6 KB); outside
  them the validator inputs, the parse union try arm's `let el: any` (14), the loose fallback `let u: any` (10) and one
  `src: any`. Mutate lookups with `...rest: any[]`: 3 in the `ts` run, 0 in the `scriptc` run.
- The gap between the runs (451 vs 47) is mostly the scriptc-only capabilities: on a plain typed build
  `typed-union-arms`, `data-only-values` and `static-class-handlers` are off, so every union root and every value body
  reaching an index signature, Map, Set, class or optional property goes loose (read from the gate's reasons above, not
  counted per reason).
- Not re-measured on 2026-12-25: this host had no compare output cached, and the run is long. The build session
  re-measures at its start, and counts per reason by reading the coverage test of part 2, which lists every remaining
  gap by node kind and family.
- Strict scriptc pins on main (`scripts/core/scriptc-suites.mjs`, 2026-12-25), the ones the loose path feeds:
  `wireTypesUnions` SC6101 2 / SC6107 117, `wireTypesClasses` SC6101 4 / SC6107 41, `wireTypesOthers` SC6107 28,
  `wireTypesEveryNode` SC6101 5 / SC6107 64, `inlineFactoryCalls` SC6001 5 / SC6101 3 / SC6107 159,
  `scriptcStrictFastPath` SC6107 7. Parts 3a to 3g lower them first; this part lowers them to the measured value.

### What the prerequisites will change under this plan (re-check here first)

- **Generated code optimisation, part 6 (types said once):** removes the factory header's result type, the `utl`
  annotation, the loose return cast and the override redirect's cast, so the closure types' "return cast" may already
  be gone (skip it, say so in the PR). It turns the mutate lookup into `(v: any) => …` with no rest. It takes `any` out
  of the format helpers (they get known word types). It keeps the tuple trim helper's `any` tuple parameter on purpose
  ("`any` stays in the emitters' own vocabulary for that and for the scriptc work's sites"): part 3a
  removes it. A value cast becomes one node carrying its form.
- **Generated code optimisation, part 7 (nodes for text):** the override redirect becomes an arrow function node (its
  `any` parameters stay text-free but still `any`); the class slot becomes one `let` with its type on the slot ("`any`
  today, part 6 may set a better one"); the class handler module is rebuilt as nodes and its register function's unread
  id parameter becomes `_id?: unknown` if scriptc accepts it (an `unknown` part 3f takes); the errors path and
  list become parameter leaves; every format helper gets a context, so the `any` annotation helpers lose their nil
  branch.
- **Generated code optimisation, parts 3, 3b, 4, 5:** names, bytes and hoisting move, so every count above moves; part
  5 (never compile dropped work) may drop the probe walkers the gate builds and calls to never-written children.
- **Visitor contract test:** every switch on a kind in the type functions carries a visitor or kind-subset label and a
  row test. Deleting a predicate deletes its label; a switch this part adds needs both, or the contract test fails.
- **Parts 1a to 3g:** part 1b's contract is what every position reads its type from; part 2's coverage test lists the
  gaps; 3a to 3g remove each gate reason. This part assumes all of that merged.

## Blockers

- **The gate still fires at the start.** If a gate reason still fires for some node kind, deleting the gate breaks
  that kind. Solution: the first stage reads part 2's coverage test and the gate's reasons on both typed profiles
  (scriptc and plain typed). A reason left by a per-kind part is that part's unfinished work: if it is one small typed
  form, it is fixed here in its own commit with its own test (the repo rule: issues found are fixed in the same PR);
  if it would push this part past `complex`, stop and ask for a part to be reopened. Rejected: keeping the gate for the
  leftover kinds (the done-when forbids any gate left).
- **The plain typed build has many more loose walks than scriptc.** 451 vs 47 factories, mostly because
  `typed-union-arms`, `data-only-values` and `static-class-handlers` are scriptc-only. Deleting one gate for every
  build needs a typed form on the plain typed build too. Solution: parts 3a to 3g give their kinds a typed form on every
  typed build; where a scriptc-only capability shapes the form and keeps the JS behaviour and the wire the same on Node
  (typed union arms), the form becomes the typed one for every typed build; where it changes the wire
  (`data-only-values` has `shapesWire`), the plain typed build needs its own typed form. Decided (owner, 2026-12-25):
  the plain typed build is in scope for 3a to 3g (every typed build). Mutate is typed only there: scriptc refuses it.
  Rejected: a gate kept for the plain typed build only (a capability would then answer "go loose", which is what this
  part removes).
- **Input positions are part 5's.** Validators, validation errors, plain JSON restore and parse families take
  untrusted input typed `unknown` outside and `any` inside, and their hoisted functions inherit `any` (the 66
  `v?: any`). Typing them is part 5's subject (typed inputs by default, untrusted input keeps structural checks).
  Solution: this part leaves exactly that input row and its propagation, as one named row in the signature table, and
  nothing else may spell `any`. The coverage test's gap list after this part holds only input gaps, each marked for part
  5. The `loose` flag goes anyway: once the return cast is gone (optimise part 6) a plain restore's `any` body returns
  into `T_x` with no cast (TypeScript accepts an `any` result where `T_x` is expected, probed by optimise part 6), and
  under scriptc the plain wire decoders already delegate to their typed sibling through one checked cast
  (`typed-decode-delegates`), so their result is typed. Rejected: running part 5 first (the umbrella order is fixed);
  deleting the input `any` here (it is part 5's design: what a caller holding an untyped value passes).
- **Error collector lookups work around a real scriptc bug.** The `...rest: any[]` keeps a typed list from being
  copied into a callee scriptc runs untyped. A callee runs untyped because its input is `any`, which part 5 removes.
  Solution: re-run the bug's repro and its guard suites (overrides, validation error paths, the nested order bench)
  with the lookup fully typed for typed-input callees (their bodies are typed); if the lists are no longer copied,
  those lookups lose the loosening here. The plain callees keep it until part 5 types their input, and part 5 deletes
  the capability. If the repro still copies with a typed callee, the entry stays the allowed exception, with its scriptc
  version re-checked.
- **The JSON schema builder is loose under a scriptc bug.** `recursive-json-union-literal`: an object literal typed as
  a recursive JSON union throws at run time. Solution: build the schema document field by field into typed locals (the
  workaround the union gap work found for the same bug: build recursive rows field by field, no literal typed as the
  union), probed first with the bug's repro. If scriptc still throws, the builder under target scriptc gets the refusal
  below, naming the bug. Rejected: a typed result over an `any` body (a silent `any`).
- **The keyed-write-order copy.** On plain typed builds a compact encoder whose optional member sits above a required
  one copies into `const _r: any = {a: x as any, …}` (both an `any` around and an `any` on each value), so typed output
  fed to scriptc keeps Node's key order; under target scriptc it is skipped already. The `any` is TypeScript-only: the
  stripped JS is byte for byte the same, so Node is unaffected. Solution: re-check bug 17 (`keyed-write-order`) with the
  pinned scriptc; fixed → mark it fixed, the capability goes; not fixed → write the members in declared order into the
  typed object (required and optional assigned one by one in that order), the typed form the union gap work names for
  this bug, and the capability becomes that form. The evidence note "one of the two may be enough" is moot once neither
  is needed. Part 3b may already have done it.
- **The circular guard encoder takes `any`.** Its comment says a typed root passed to the cycle finder is copied,
  breaking identity. Solution: probe with the pinned scriptc a typed root passed to the guard; if identity holds, type
  the input and the skeleton constant (the cycle finder's skeleton parameter type). If it is copied, that is a scriptc
  bug: add a registry entry with a minimal repro and the version, and under target scriptc an armed encoder gets the
  refusal below. Rejected: keeping the `any` input (a silent `any`). Part 7c later deletes `cyP` (it generates the
  cycle walk per type), so the skeleton constant's type here only has to hold until then: type it, never widen the
  plan around it.
- **"Fails the build with a marker" needs a real trigger.** A new diagnostic needs an `Example` and a `NestedExample`
  that trigger it in a real scan (the add-diagnostic checklist). If no position is left whose only typed form hits a
  listed scriptc bug, there is nothing to report and no example to write. Solution: at the start, after the measures,
  list every remaining gap that names a listed bug. None → no new diagnostic: the contract has no "no static form"
  answer, and a node with no typed form is a generator bug the coverage test fails on in Go (never a user-facing
  state). Some → one new error-level diagnostic under the `scriptc-` area, raised through the walker so it reaches every
  call site that runs the function, naming the bug id, the scriptc version and the repro, and the function is not
  built under target scriptc (other typed builds print the typed form, which TypeScript accepts: the bug is scriptc's).
  Decided (owner, 2026-12-25, 4a): the new scriptc refusal error is added only if a gap tied to a listed scriptc bug is
  still left at this part; none left, no new diagnostic. Rejected: refusing on every typed build (breaks
  TypeScript-only users for a scriptc bug); a warning (the strict build fails anyway, later and less clearly).
- **A class wire stated `any`.** `marker-scriptc-class-wire-any` warns and prints the wire as `any`. A `W` stated
  `any` / `unknown` is the user's own dynamic type, like a root the user typed `any`; an unreadable `W` is a generator
  gap (part 3f's class serializer wire types). Decided (owner, 2026-12-25, 4b): a class whose registration states a
  user-written `any` / `unknown` wire is refused under target scriptc like a user `any` root (an error, its text
  saying the site is refused, nothing built for it); plain builds keep the warning. Today the scan raises the warning
  only on profiles with static class handlers (scriptc), so re-check at stage 1 where a plain build could raise it and
  keep it a warning there; under scriptc the level becomes an error (same code if the catalog allows one code at two
  levels by profile, else a refusal code of its own: decide with the add-diagnostic checklist). An unreadable `W` has
  a typed form from part 3f or is a bug this part fixes.
- **A removed thing leaves no trace.** The removed capabilities, the signature rows, the gate and possibly
  `scriptc-union-not-discriminated` (if part 3d typed every undiscriminated union, it can no longer fire) disappear from
  code, tests, docs, the diagnostic catalog and the registry's capability field, with no shim. Registry entries with
  `bug` and their repros stay as records of the scriptc bug (capability none) unless the bug is fixed upstream.

None other found. Checked: no wire change (typing changes annotations and casts only; the JSON text stays the same,
checked by the wire suites); no cache format change beyond the generated text; no marker API change; no public
run-types type change.

## Design

### End state

1. **No gate.** The walker has no "take the loose body" predicate and no loose frame. The inner function's parameters,
   its result and its hoisted functions read their types from part 1b's contract, always. A hoisted function parameter
   or result with no type from the contract is a Go error in tests, never an `any` default.
2. **No loose fallback.** Typed-input decoders have a typed form for every node; there is no plain-variant subtree over
   an `any` local, and the walker never turns the typed-input option off mid-walk.
3. **No loose signatures.** The signature table has no `loose` flag and no loose variants; the mutate families use the
   typed signature part 3g gave them; closure types have no return cast field (if optimise part 6 left one).
4. **Lookups typed.** A dependency lookup carries the callee's own signature. The only differences left are typed
   choices made when the node is built (the fixed tuples input and wires, a typed-throw root's `never`, a void root's
   `undefined`). The mutate loosening, the no-wire prepare loosening and the never-written child's `unknown` input are
   gone; the error collectors' loosening stays only for plain callees until part 5.
5. **No `any` vocabulary in the type functions**, except the one input row part 5 removes. Every site listed in Context
   either has its typed form from parts 3a to 3g or gets it here (override redirect: the family's own parameter types;
   proven tag: the member's value type; trim helper: part 3a takes it; class slot: part 3f takes it; circular
   guard: see Blockers).
6. **Capabilities answer typed forms or refusals, never "go loose".** Each "go loose" capability is deleted (bug
   fixed or avoided by the typed form everywhere) or becomes the typed workaround form, with a new name if its meaning
   changed.
7. **A node with no typed form under target scriptc** is either a Go test failure (a generator gap) or, only for a
   listed scriptc bug, the refusal diagnostic of the Blockers (owner, 2026-12-25: only if such a gap is left).
8. **Pins** of the strict scriptc suites are at the measured value, lower or equal to before, never raised.

### Stages (each leaves the tree working)

1. **Re-check and measure.** Check this todo against main (the prerequisites and parts 1a to 3g landed). Run part 2's
   coverage test, list every gap with its reason; read the gate's reasons on both typed profiles; re-measure the router
   corpus counts above; run the strict suites row by row where a count moved. Re-run the repros of the bugs this part
   touches (`recursive-json-union-literal`, `keyed-write-order`, `typed-array-copied-into-untyped-call`,
   `optional-rest-tuple-value`, `spread-tuple-parse-unchecked`, `mixed-index-signature-write`) with the pinned scriptc.
   Stop and ask if a per-kind reason is too big to fix here, or a finding raises a pin.
2. **Leftover per-kind sites**, if any, each its own commit and test.
3. **The non-kind sites**: JSON schema builder, keyed-write-order copy, circular guard encoder, override redirect,
   proven tag, never-written child lookup, no-wire JSON composite roots (gone once every kind
   has a wire type; delete the `hasWire` false branches after checking the coverage test proves it).
4. **Delete the mechanism**: the gate and its probes, the loose frame, the loose fallback, the loose signature flag and
   rows, the return cast field, the mutate lookup table (part 3g typed the lookups on the plain typed build; scriptc
   never builds mutate), the `any` defaults in hoisted function typing, and the `any`
   word type from the emitters (only the input row stays). Delete or rename the capabilities, update the registry and
   its test, and remove `scriptc-union-not-discriminated` if nothing can raise it.
5. **The refusal**, only if stage 1 found a bug-named gap (owner, 2026-12-25): the diagnostic, its examples, the
   catalog regeneration. The class wire refusal under target scriptc (owner, 2026-12-25).
6. **Pins and proof**: the strict suites full and fixed tuples, every pin lowered to the measured value; the Go
   suite; the JS suites; the same-behaviour check of the optimisation feature (base and head generated functions give
   the same results); output-compare diff explained (TypeScript-only changes, plus the JS of removed fallback locals).

## Tests

- Go: part 2's coverage test passes with a gap list holding only input gaps (marked for part 5) or bug-named gaps
  with a repro. The signature table's row test (every family has a row) has no loose row. The registry test (every
  bug has its repro and back) passes with the changed capabilities. A test that a typed walk over every kind and
  family prints no `any` type node outside the input row (on nodes, never on printed text), unless the coverage test
  already asserts exactly that.
- Go, each non-kind site: its typed form prints the expected type, one row per site, on both typed profiles.
- Refusal (if added): the diagnostic examples tests trigger it at the root and one level deeper, and a call site test
  shows it reaches every call that runs the function. Class wire refusal (decided): its examples updated, a scan test
  per profile (an error under scriptc, the warning or nothing on a plain build).
- JS: the run-types suites pass on Node unchanged (JS behaviour identical); the same-behaviour check passes.
- scriptc: `pnpm miondevx core scriptc-suites --strict` full and `--fixed-tuples`, no pin raised, the loose-fed pins
  lowered. Marker API untouched, so no `getRunTypeId` pair is needed.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing sections:

- "Compiler Limits": remove each untyped limit this part removes (the "depending on the type" list of functions that
  take untyped values keeps only the input ones part 5 handles; the slower dynamic path for undiscriminated or compact
  object unions and for an optional property named like an `Object` method, if gone).
- "Waiting on scriptc Fixes": rewrite each row whose effect was "runs untyped" (error lists passed untyped, mixed index
  signatures, optional or rest tuples, keyed write order) to its typed workaround or remove it when the bug is fixed.
- "Compile Checks": remove the `scriptc-union-not-discriminated` paragraph if the code goes; add the refusal row if
  it is added.
- "Generated Typed Output": the `W_<id>` row's class wire `any` sentence: under target scriptc such a class is
  refused (owner, 2026-12-25); "Compile Checks" gains its row.
- "Native Fast Path": nothing falls back to `any` any more, say so in one line if the section still implies it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Candidate, cheap oracle: random types from the existing type fuzzer, built typed on both profiles, hold no `any` type
node outside the input row (read on the node tree). The build session decides with the fuzzy-testing rules; the
coverage test may already cover every kind × family, in which case the fuzz adds only nesting depth.
Part 2 hands this lane here on purpose: its oracle is cheap only once the gap list holds just input and bug
reasons.

## Out of scope

- Input positions (validators, validation errors, plain restore and parse taking untrusted input, their hoisted
  functions, the plain error collector lookups, the remaining `unknown` outer parameters): part 5.
- The class handler module's register id `unknown` and the entry walker and native test runner: part 6; the rest of
  the run-types library (runtime utilities, class registry beyond its entry slot, schema helpers): part 7b1; the
  built-in helpers generated code calls (the cycle walker that the guard encoder's skeleton feeds, unique items,
  canonical JSON, the key scan): part 7c. The generated `_id` parameter is taken by part 3f.
- Mocking walkers: part 7. Test suites and harness casts: part 8. Benchmarks: part 9. The guide page's gotchas list:
  part 10.
- scriptc bugs that refuse a type outright, not an `any` (`recursive-union-set-map-arm`,
  `recursive-tuple-through-array`, `template-keyed-record`): they surface as scriptc's own errors, not a loose path.
  Filing them upstream is a flat follow-up of the umbrella.
- Pure function typed modules write `any` where an author's type names something mion cannot copy: user-authored
  bodies, not the type functions' loose path. Part 7d (owner, 2026-12-25: copy what the checker prints structurally,
  else refuse under scriptc with an error naming the type).

## Limits

- Until part 5 merges, generated functions that take untrusted input still have an `any` inner argument and `v?: any`
  hoisted functions; on scriptc they run on the dynamic tier as today.
- A listed scriptc bug with no typed workaround leaves its function refused under target scriptc (if the refusal is
  added): the user sees an error naming the bug instead of a slow function.
- A class whose registration states an `any` / `unknown` wire cannot be built under target scriptc (owner, 2026-12-25);
  plain builds keep printing `any` with the warning.
- A plain typed build's output fed straight to scriptc (no `target: 'scriptc'`) gets scriptc's own error at a bug
  position instead of mion's refusal.

## Done when

- No `loose` signature, loose gate (`useLooseInner` or any successor) or `"any"` fallback left in the generator; the
  only `any` a type function can print is the input row part 5 removes, and a user-typed `any` node printed as itself.
- Part 2's coverage test passes with only input gaps (marked for part 5) or gaps naming a listed scriptc bug with a
  repro.
- No capability answers "go loose"; the registry and its test agree.
- A node that cannot be typed under target scriptc fails in Go tests (a generator gap) or fails the build with the
  refusal naming the scriptc bug (only if such a gap is left, owner 2026-12-25); never a silent `any`.
- Under target scriptc a class registration stating an `any` / `unknown` wire is refused; plain builds keep the
  warning.
- The strict scriptc suites (full and fixed tuples) pass with every pin at the measured value, none raised; Go and JS
  suites and the same-behaviour check pass; the PR shows the router corpus counts before and after.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
