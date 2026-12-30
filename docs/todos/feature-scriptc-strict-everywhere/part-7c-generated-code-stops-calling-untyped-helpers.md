---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 7c: generated code stops calling the untyped built-in helpers

## Size

`complex`: one PR, Go and TS. Go: a typed cycle walk generated per type from the skeleton the circular guard already
bakes (`cachegen/typefunctions`), a typed unknown-key check, typed unique item keys for every item kind that reaches
target scriptc. TS: the built-in pure functions those replace (`pure-fns-utils.ts`, `circular-pure-fns.ts`) left out
of the scriptc build through scriptc variant modules, their 12 marks gone or naming a bug, and the AST lock-in test
over every mark in run-types `src`. Plus the scriptc bug registry (probes, two unnumbered entries). It stays `complex`:
the walk reuses the skeleton builder and the unique key generator that exist; no new family, no new public API. It
carries two owner-decided Node behaviour changes for unique items (compared by the type's declared fields, Blocker 7;
not reported while an item is wrong, Blocker 10) and one new build error (Blocker 9).

## Problem

Generated code calls built-in pure functions that take `unknown`: the cycle finder `findCycle(value, skeleton)`, the
`checkUnknowns` key scans (`HasUnknownKeysFromArray`, `GetUnknownKeysFromArray`, `CountEnumKeys`), and the uniqueItems
helpers with `canonicalJson`. A typed generated value passed to an `unknown` parameter is boxed, and the helper runs on
scriptc's dynamic tier. Every armed or `checkUnknowns` or `uniqueItems` function in a strict build therefore has a
dynamic call inside, and part 8a's strict build of every suite fails on them.

Tiny example, an armed validator today:

```ts
const cyP: any = {c: [1], e: [[{p: [['k', 'next']], t: 0}]]}; // skeleton baked per type, hoisted
// inside the validator:
const cyR = findCycleFn(v, cyP); // `v: Node` meets `value: unknown`: boxed, dynamic walk
```

After this part the walk is generated per type, so `v` stays a `Node` all the way down.

## Status

Blocked by the order of the feature: parts 1a to 7b2 merge first. The feature's prerequisites (optimised generated
code, visitor contract test, generated mocks) are merged; checked against main on 2026-12-30. Order: 7 → 7b1 → 7b2 → 7c
→ 7d → 8a. This part waits for part 4 (the guard encoder's typed root and the skeleton constant's type, with its
identity probe), part 5 (typed inputs; the extra key fact), part 7b1 (the mark format, the variant module pattern and
the per-pass lane rule). The build session re-checks what those parts moved (see "What landed on main").

## Context

### Owner rules and decisions that bind this part

- Umbrella (2026-12-15): nothing stays on the dynamic tier by choice; the only exception is a registered scriptc bug
  with a minimal repro and the scriptc version. Pins only go down. Same JS behaviour on Node. Public type changes
  listed with a reason; prefer none.
- Overall note (owner, 2026-12-25): "the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions".
- Split (owner, 2026-12-25): "7c generated code stops calling untyped built-ins (typed loop finder per type, typed
  unknown-key check, typed uniqueItems)".
- Never-run code (owner, 2026-12-25): left out of the scriptc build via the scriptc import condition, "Not an
  exception". This part applies it to the built-in helpers that no longer run under target scriptc once generated
  code stops calling them.
- Gap closed here: part 5's out of scope said the helpers were "typed by parts 3a to 3g", but no part 3 todo took
  them; owner split 2026-12-25 gives them to this part.
- **Uniqueness is defined by the type** (owner, 2026-12-25). Asked whether object items under scriptc should compare
  by declared fields or keep the slow untyped helper, the owner answered: "Should is unique not be working already
  based on type and not runtime values?". Decided: items are compared by their declared fields through the typed
  unique key generator; the typed key covers every item kind (index signature items, classes, unions, …) so no
  runtime `canonicalJson` fallback is used under scriptc; the same rule on every target, never a target-dependent
  answer. Node effect: extra undeclared keys no longer make two items different (a behaviour change, listed in the PR
  and on the format page). This is an owner-decided exception to the umbrella's "typing changes annotations and casts
  only" rule, for unique items only.

### The cycle finder today

- `findCycle(value, skeleton)` is a pure function factory in `runtypes/circular-pure-fns.ts`. The skeleton is
  `{c: [1 | 0, …], e: [[{p: [segment, …], t: nodeIndex}, …], …]}`: per node whether it can close a cycle, and its
  edges; segment kinds `k` (property, and a tuple slot, whose name is its number), `a` (array items), `s` (Set
  values), `mk` / `mv` (Map keys / values), `i` (every own value of an index signature). A large repeated type is one
  shared node with no tracking of its own.
- It reads children through `(val as any)[seg[1] as any]`. State is per call: one descent stack (`unknown[]`) shared by
  all node types, and a per-node `Set<unknown>` memo of nodes already proven safe. Defensive kind checks at each step (`typeof === 'object'`, `Array.isArray`, `instanceof
  Set` / `Map`) skip a value whose shape does not match the edge, so a wrong value on Node never throws there.
- Correction to the earlier report: it said Node keeps "one global stack". The stack is per call, not module state,
  and it is shared across node types (re-check: read `findCycle`'s factory body).
- Go: `circular_skeleton.go` builds the skeleton (`BuildCircularSkeleton`; `wireMode` / `compactWireMode` variants for
  wire encoders); `walker.go` hoists it as `const cyP` typed `any` (`circularSkeletonConst = "cyP"`,
  `circularSkeletonLine`). Generated code fetches the finder typed (`utl.getPureFn<binding>(id as PureFnId)!`) and
  calls it inline: `const cyR = <alias>(v, cyP)`.
- Armed families: validate, validation errors (`er.push({path: …, expected: 'circular'})`), parse, the JSON encoder
  composite (`const cyR=…;if(cyR)throw utl.circularError(cyR)`, root typed `any`: "Loose root: a typed root is
  copied, breaking the identity cycle guard (guard: serialization/CircularGuard)").
- Part 4 owns the `cyP: any` constant and the guard encoder's `any` root, with a probe of whether a typed root passed
  to the guard keeps identity. If part 4 finds a copy, that registered bug governs this part's walk too (an armed
  function under target scriptc gets part 4's refusal).
- `cyR` is a node; build the walk through nodes.

### The key scan today

- Go `unknownkeys_shared.go` (`callCheckUnknownPropertiesForHas`) writes calls to `HasUnknownKeysFromArray` /
  `GetUnknownKeysFromArray` (aliases `hUKFA` / `gUKFA`; the second takes a `max`): a `for … in` over an `object`,
  "dynamic tier by design". The `CountEnumKeys` (`cntEK`) fast path is skipped under the `SkipsKeyCountFastPath`
  capability (entry `slow-constructor-compare`), so it never runs under target scriptc, but it is still compiled in:
  `index.ts` and `builders/index.ts` import `pure-fns-utils.ts` eagerly.
- The `features/scriptcStrictFastPath` strict pin (SC6107: 7) blames "the shared checkUnknowns key scan (for-in over
  `object`) and the native runner".
- Fact from part 5: a typed-input `checkUnknowns` validator rejects an extra key on `JSON.parse(text) as T` under the
  strict build, so the dynamic scan sees keys outside `T` there. An `any` built in code keeps its extra keys too (part
  5's probe, 2026-12-30).

### Unique items today

- Go `unique_key.go` `TypedUniqueItemsCheck` (gated on `TypedUniqueItems` && `TypedInput` && a format node) writes a
  per-item key for arrays, Sets and Maps. It refuses, keeping the pure function, for: recursion on the path, large
  repeats, unions with non-primitive members, optional or rest tuple slots, index signatures, `symbol`, `RegExp`,
  intersections, promises, functions, classes other than Date / Set / Map, `any` / `unknown`.
- Its comment claims "a typed value holds its declared keys only". Part 5's fact above contradicts it under strict
  (extras survive `JSON.parse(text) as T` and the `object` key scan sees them).
- `UniqueItemsHelperArg` copies a typed Set or Map before the helper call: bug 14 (`typed-set-as-unknown`, capability
  `CopiesTypedCollectionsToUnknown`); part 3f keeps that copy until this part removes the helper call it feeds. Bug 9
  (`typed-set-recursive-union-from-untyped`, site `pure-fns-utils.ts`) is registered too. Marks naming bug 9 or 14
  were allowed; Blocker 6 re-checks each against the type-defined rule.
- Registry entry `typed-unique-items`: "The uniqueItems pure fns take unknown items and run dynamic: typed-input
  validators check uniqueness inline, typed per item."
- Strict pins: `features/uniqueItemsFallback` (SC6107: 12) "Index signature items keep the shared uniqueItems
  helpers"; `uniqueItemsDeepCollections` / `uniqueItemsDeepValues` (SC6107: 5 each) the native runner and the shared
  runtime's error class (part 7b1).
- `marker-scriptc-any-or-unknown` (error, graph scope) refuses `any` / `unknown` at any position under target scriptc,
  so uniqueItems over `any` / `unknown` items never reaches target scriptc. **`object` items do**: the check reads
  only the two flags. They have no declared fields to compare, so this part refuses them there (Blocker 9).
- `canonicalJson(value, refs)` compares data by value and everything else by reference: `refs` is a `Map` per check that
  numbers each non-data value (function, symbol, RegExp, promise, binary), and such a value on an object field is
  skipped. A field holding `undefined` equals a missing one.
- **Generated mocks use it too.** Pure function `mockIsNew` (`pure-fns-utils.ts`, 2 marks) tells a mock whether a drawn
  entry is new; five sites write it: three in `mock_bounds.go`, one in `mock_natives.go` (a Map's entry is the pair) and
  one in `mock_rules.go`. The old copy in the mock library is gone, as is the unique items text fallback in Go.

### Marks in `pure-fns-utils.ts` (12 on 2026-12-30)

Four on the key scans (`_getUnknownKeysFromArray`, `_hasUnknownKeysFromArray`, `_countEnumKeys` twice), `isOpaque`,
`canonical`, `_canonicalJson`, `_mock_is_new` twice, and the three unique helpers.

### Unnumbered generated-code workaround entries

`own-key-test-on-element` ("`Object.prototype.propertyIsEnumerable.call(v[i], key)` has no lowering while the
element may be undefined (SC2020)", sites `validate.go`, `validationerrors.go`) and `untyped-list-length` ("`new
Array(v.length)` over an `any` takes the length as the first item", site `typed_wire.go`) have no bug number and no
repro. Under the owner rule each needs both, or goes.

## Blockers

1. **The cycle finder takes `unknown`.** Solution: Go generates one typed walk function per skeleton node type, from
   the same edges `BuildCircularSkeleton` computes (plain, wire and compact wire variants): `function cy_<n>(v: T_n,
   stack: …, safe: Set<T_n>): CircularPath | null`. Same algorithm as `findCycle`: identity test against the descent
   stack, the per-node safe memo, one edge per segment kind read through the typed accessor, the same defensive kind
   checks (a wrong value on Node is skipped, never thrown on), one stack shared across node types (Node parity: in JS
   one value can sit at two structurally equal node types, so per-type stacks could miss a cycle there). The walk is written by a one-switch visitor over segment kinds,
   following the visitor rule (Go: no `default`, `panic("unreachable")` after). The `cyP` constant goes. Rejected:
   typing `findCycle`'s parameters (the value type differs per call site; a typed value still boxes into one shared
   signature); a mark (no bug refuses the typed form).
2. **Identity through a typed stack.** Probed 2026-12-30 (`scriptc build --strict --tier static-only`), a two-type walk
   with a real cycle:

   | Stack | Finds the cycle | Static |
   | --- | --- | --- |
   | `object[]` shared by all node types | yes | no: every walk function dynamic |
   | `T_n[]` per node type, with a `Set<T_n>` memo | yes | yes, 0 findings |

   Solution: the target scriptc typed text uses one stack per node type, enough there because a typed value of node
   type `n` can only be reached as `n`; Node's code string keeps the shared stack, and the gap (a JS value at two
   structurally equal node types) is listed in Limits. Stage 1 repeats the probe on an array, a Set, a Map and a
   union node, and reads part 4's probe of the guard encoder's root first. A node type whose identity is lost is a
   registered bug, and part 4's refusal of armed functions applies to it.
3. **Every emit mode or target scriptc only.** Emit mode `ts`'s code string stays byte-identical to emit mode `both`'s
   (`constants.go`), and mode `ts` already prints its JS body and TS factory separately. Solution: the generated walk in
   every emit mode, so Node and native run one algorithm; then `findCycle` has no caller and is deleted with its
   built-in id (a removed thing leaves no trace), unless stage 1 finds an installed package's precompiled output still
   calling it, in which case it stays registered for those and is left out of the scriptc build. Measure the client
   size; if it grows past its budget, stop and ask the owner. Rejected: target scriptc only (two algorithms to keep
   equal, typed text and code string disagreeing).
4. **The key scan reads keys outside `T`.** Probed 2026-12-30 on a typed `V` made by `JSON.parse(text) as V` with an
   extra key: `for (const k in v)` and `Object.keys(v)` on the typed value both see it, as on Node. With `for … in`
   the scanning function itself is static and one finding stays: scriptc's own key listing helper (`obj.keys.<hash>`,
   SC6107). `Object.keys` makes the scanning function dynamic too. Solution: Go writes the `for … in` scan inline per
   type (the known key list is already baked), so the value is never boxed. The one finding left is a scriptc bug
   (listing a typed object's keys is dynamic): registry entry with this repro, a mark naming it. Stage 1 checks
   whether one mark can cover it, as the helper is reported at its first use. Rejected: `Object.keys`; dropping
   `checkUnknowns` under scriptc.
5. **`countEnumKeys` never runs under target scriptc but is compiled in.** Solution: split it into its own module with
   a scriptc variant that registers nothing (never-run rule); the plain lane passes keep the Node module through part
   7b1's per-pass rule until part 8a, and full benchmark runs until part 9.
6. **Unique items refuse many item kinds.** Solution: `TypedUniqueItemsCheck` covers every item kind that can reach
   it, on every target and emit mode (Blocker 7: one rule): recursion and large repeats by a hoisted per-type key
   function in place of inline keys; unions with non-primitive members by an arm tag plus the arm's key (the arm
   chosen by part 3e's typed member guard); index signatures by sorted own keys read through the typed record (the
   type declares every string key, so its entries are its declared fields); `symbol`, `RegExp`, functions, promises and
   binary by the rule `canonicalJson` applies today: such an item is its own key, such a value nested in an item takes
   its number from a `Map` kept per check, and on an object field it is skipped; a field holding `undefined` keys like a
   missing one; intersections by their resolved shape; classes by their declared
   properties. Optional or rest tuple slots use bug 13's workaround (`optional-rest-tuple-value`) in the typed key,
   its mark naming bug 13. Its gates on the `TypedUniqueItems` capability and the typed-input flag go (part 5 made
   every input typed; one rule on every target needs no capability). Then no generated code calls the unique helpers
   or `canonicalJson` for an item with a declared type. Items typed `any`, `unknown` or `object` have no declared
   fields, and plain builds accept them, so **the helpers stay registered for those positions and are left out of the
   scriptc build** (all three are refused there; `object` by Blocker 9). The `typed-unique-items` registry
   entry goes with its capability. Measure the client size; if it grows past its budget, stop and ask the owner. Bugs 9
   and 14, re-checked against this: bug 14's copy (`UniqueItemsHelperArg`, a typed Set or Map copied to `unknown` for
   the helper) exists only to feed the helper, so it goes with the last helper call; the registry entry stays as a
   record of the scriptc bug while any other site uses its capability, else the capability goes and the entry stays
   only for the upstream report. Bug 9 (`typed-set-recursive-union-from-untyped`, site the helper module) leaves the
   native build with the helpers; stage 1 probes whether the typed key over a recursive union with a Set arm hits it;
   if it does, that key's mark names bug 9, else no mark names it. A kind the typed key still cannot express statically
   is a new registered bug with a repro, never a helper fallback. Mocks: the five `mockIsNew` sites keep a
   `Set<string>` of typed keys and write the same key function, so a mock and its check use one rule; `mockIsNew` stays
   only where the item has no declared type, like the helpers. The errors function needs a
   rule of its own (Blocker 10).
7. **Object items with extra keys.** Under target scriptc a typed item keeps extras (part 5 fact). A declared-key key
   and `canonicalJson` then disagree: `[{id: 1, x: 1}, {id: 1, x: 2}]` against `{id: number}[]` is unique by
   `canonicalJson` and a duplicate by declared keys. Owner question 1, decided (owner, 2026-12-25): uniqueness is
   defined by the type. The example is a duplicate on every target, Node included; before this part Node called it
   unique. Extras still fail a `checkUnknowns` validator separately when that option is set. The comment claiming
   typed values hold declared keys only is fixed: it says uniqueness reads declared fields by rule, not that extras
   are absent. Rejected: declared fields under scriptc and `canonicalJson` on Node (the recommendation the owner did
   not take: a target-dependent answer); keeping the dynamic helper for object items under scriptc (a slow path).
8. **Two unnumbered workaround entries.** Solution: write each repro; if scriptc still fails, give the entry a bug
   number; if not, remove the entry and the workaround (`!` on the element, the `number` cast), with the suites that
   pinned it green.
9. **`object` items declare no fields**, so the type cannot say when two are equal:

   ```ts
   type Tags = TF.FormattedArray<object[], {uniqueItems: true}>; // target scriptc: build error at the item
   ```

   Solution (owner, 2026-12-30): `uniqueItems` over `object` items is refused at build, under target scriptc only. The
   error names the position. A plain build keeps comparing the values. A field typed `object` inside an item (`{tag:
   object}[]`) has the same cause and gets the same error: a typed key cannot read it either. The error has its own
   code, following the add-diagnostic checklist: `object` alone is a fine type under scriptc, so the fix is to write the
   fields of the item or drop `uniqueItems`, not the fix of `marker-scriptc-any-or-unknown`. Rejected: a listed
   exception that keeps the untyped helper.
10. **The errors function runs the unique check on wrong items too.** For `{a: {b: number}}[]` and `[{}, {}]` it lists
    both wrong items and also `uniqueItems`; a typed key would read `a.b` on `{}` and throw. Validate and parse check
    the items first. Solution (owner, 2026-12-30): the errors function runs the unique check after the items, and only
    when no item added an error. The same on Node and native. So the list above loses its extra `uniqueItems` line until
    its items are right, a behaviour change on Node. Rejected: a key that guards every read, more code in every check
    for a list that already fails.

## Design

### End state

- Under target scriptc, generated code calls no built-in pure function that takes `unknown`, except a call whose mark
  names a registered bug.
- The cycle walk is generated per type in every emit mode; `cyP` and (if nothing else calls it) `findCycle` are gone.
- The key scan is an inline `for … in` per type; its one mark names the new key listing bug.
- Unique items are keyed per item kind from the type, on every target: two items are equal when their declared
  fields are equal. The unique helpers, `canonicalJson` and `mockIsNew` stay only for items typed `any`, `unknown` or
  `object` on plain builds, and are left out of the scriptc build, which refuses all three.
- The errors function checks unique items only when no item has an error, on every target.
- `countEnumKeys` is left out of the scriptc build.
- An AST lock-in test (TypeScript parser, leading comment ranges, never a regex over source) over every `.ts` file in
  run-types `src`: every `scriptc-allow` mark names a registry id that exists, in part 7b1's format.

### Stages (each leaves the tree working)

1. **Probes.** The rest of Blocker 2's table (array, Set, Map, union nodes); how a mark covers the key listing finding
   (Blocker 4); the two unnumbered entries; whether any installed precompiled output still calls `findCycle`.
2. **Cycle walk.** Go generator from the skeleton edges, every armed family, every skeleton variant; delete `cyP`; Node
   parity tests against `findCycle` before it goes.
3. **Key scan and `countEnumKeys`.** The inline scan, its registry entry; the variant module.
4. **Unique items.** New key kinds on every target, checks and mocks; the capability gate goes; the errors function's
   order (Blocker 10); the `object` item error (Blocker 9); the helpers left out of the scriptc build; bug 9 and 14
   marks re-checked; the two Node behaviour changes pinned by tests.
5. **Lock-in test and registry cleanup.** The AST test; the two unnumbered entries resolved.

## What landed on main

- `cyR` is a node, `const cyP:any={…}` is still text; pure fn aliases stay spelled out in the module.
- Hoisting goes through `Hoist(prefix, key, build)` / `HoistCall`; `UniqueItemsHelperArg` hoists its copy function. The
  new key and walk functions use the same calls.
- **Visitor contract test:** a RunType kind walk is a visitor with a label, no `default`, and a row test. The ones this
  part changes keep theirs: `uniqueKeyVisitor` (`TestUniqueKeyGen_KeysOrRefusesEachKind`), `TypedUniqueItemsCheck`
  (`TestKindHelpers_EveryKindHasARow`), `childPositionVisitor` (`TestCircularSkeleton_EveryKindHasARow`). The new walk
  switches over segment kinds, not RunType kinds: no label, the same one-switch form.
- **Parts 4, 5, 7b1, still to come**: the guard root and `cyP` type (4), typed inputs (5), the mark format, the variant
  pattern and the lane's per-pass rule (7b1, unless part 6 or 7 added it first).

## Tests

- Go: emitter tests for the walk per segment kind and skeleton variant; unique key tests for each new kind, the same
  key text in every emit mode; the visitor row tests extended.
- Node behaviour change: `[{id: 1, x: 1}, {id: 1, x: 2}]` typed `{id: number}[]` fails `uniqueItems` (a duplicate),
  with a comment naming the owner decision; mock lists for `uniqueItems` pass the typed check, for each new key kind.
- Errors function, Node and native: `[{}, {}]` typed `{a: {b: number}}[]` with `uniqueItems` lists the two wrong items
  only; one wrong item beside two equal right ones lists the wrong item only; two equal right items list `uniqueItems`.
- The `object` item error: corpus rows and nested grid per the add-diagnostic checklist, paired marker tests covering
  both `getRunTypeId` call shapes, an `object` field inside an item, and a plain build that raises nothing.
- Node parity: for each armed family, the generated walk returns the same path as `findCycle` on the circular guard
  suites' values and on wrong-shaped values (no throw where `findCycle` skips). Kept as a fuzz property (below).
- Where `findCycle` called from generated code is pinned in tests (generated code audits, the circular suites' text
  checks), those pins move to the walk.
- Node: every circular, checkUnknowns and array format suite unchanged; uniqueItems suites unchanged except rows whose
  items carry undeclared keys, each updated to the new answer and listed in the PR.
- The AST lock-in test fails on a mark with no registry id and on an id the registry does not hold.
- scriptc: probes' repros in the registry test; `pnpm miondevx core scriptc-suites --strict` with no pin raised; pins
  that drop lowered (`scriptcStrictFastPath`, `uniqueItemsFallback`, `uniqueItemsDeep*` likely); a new strict suite
  for armed validators, validation errors, parse and JSON encoders over a recursive type, pinned at its measured value.

## Docs

- Native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), "Compiler Limits":
  the line "Helpers that read any value stay on the slower dynamic path by design: the checkUnknowns key checks (JSON
  input with extra keys is still rejected) and uniqueItems on unknown, any, index signature or class items." goes or
  narrows to what stays marked, with its bug. "Waiting on scriptc Fixes": the line "uniqueItems on a Set or Map does
  not build with the Node target" is written from bug 14's registry `guide`; re-check it against the new keys.
- The collections format page (`container/website/content/02.runtypes/03.type-formats/06.collections.md`), existing
  section "Comparing Entries": `uniqueItems` compares entries by the fields their type declares, on every target;
  undeclared keys never make two entries different. Today's intro ("compares data by value, the way it travels as
  JSON, and non-data by reference") and its table per kind change with it. The PR lists it as a behaviour change (Node
  included). Same section: the errors function reports `uniqueItems` once every item is right.
- Native scriptc page, "Compiler Limits": `uniqueItems` over `object` items is a build error there.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

New property test (fuzzy-testing skill rules first): for random recursive types and random values, some with cycles
and some wrong-shaped, the generated walk and today's `findCycle` algorithm give the same answer on Node. If blocker 3
deletes `findCycle`, the oracle is a plain reference walk in the test utilities (same algorithm, no registration). The
existing fuzz lanes cover unique items and `checkUnknowns` through every family and must stay green.

## Out of scope

- The runtime library's other untyped signatures, the variant module pattern itself and the lane rule: part 7b1.
- Pure function modules writing `any` for an author's type: part 7d.
- The guard encoder's root type and `cyP`'s type before it is deleted: part 4. The bug 14 copy until this part removes
  its last caller: part 3f.
- Mocking's own walkers: part 7. Every suite strict: part 8.

## Limits

- Under target scriptc a typed value keeps keys outside its type (part 5 fact); unique items ignore them by rule on
  every target (owner, 2026-12-25); `checkUnknowns` is the option that rejects them.
- Under target scriptc `uniqueItems` over `object` items does not build (Blocker 9).
- A list with a wrong item does not say yet that two of its items are equal (Blocker 10).
- Byte size: the generated walk adds code per armed type, measured in the PR.
- What stays marked names bug 9 or 13 (only where stage 1 shows the typed key needs it) or a bug this part registers;
  nothing else. Bug 14's copy is gone with the helper calls.

## Done when

- Under target scriptc no generated code calls `findCycle`, the key scan helpers or `countEnumKeys`, except calls whose
  marks name a registered bug; the list of those in the PR. On every target no generated code calls the unique
  helpers, `canonicalJson` or `mockIsNew` for an item with a declared type; unique items compare declared fields.
- The errors function runs the unique check only when no item has an error, the same on Node and native. Both Node
  behaviour changes are in the PR and on the collections format page.
- `uniqueItems` over `object` items stops the build under target scriptc, naming the position; plain builds accept it.
- The AST lock-in test passes over all of run-types `src`.
- `own-key-test-on-element` and `untyped-list-length` each have a bug number and repro, or are gone.
- No strict pin rises; pins that drop are lowered; Node suites, parity tests and fuzz lanes pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions (decided 2026-12-30)

2. **`object` items under target scriptc.** `TF.FormattedArray<object[], {uniqueItems: true}>` builds there today, on
   the untyped helper. `object` declares no fields, so the type cannot say when two items are equal. Recommendation:
   refuse it at build under target scriptc with an error naming the position, as `any` and `unknown` are; plain builds
   keep comparing the values. Alternative: a listed exception that keeps the untyped helper for it. Decided as
   recommended (owner, 2026-12-30): refused under target scriptc only (Blocker 9).
3. **Unique items on a list that already has a wrong item (validation errors).** Type `{a: {b: number}}[]`, value
   `[{}, {}]`: today the errors function lists both wrong items and also `uniqueItems`. A typed key would read `a.b` on
   `{}` and throw. Recommendation: run the unique check only when no item added an error, so the list loses the extra
   `uniqueItems` line until its items are right. Alternative: a key that guards every read (more code in every
   check, for a list that already fails). Decided as recommended (owner, 2026-12-30): the same on Node and native
   (Blocker 10).

## Owner questions (decided 2026-12-25)

1. **Unique object items under target scriptc.** Recommendation was: compare by declared properties (the type says the
   item is `T`; extras are not part of `T`, and `checkUnknowns` rejects them separately when set). Node keeps
   `canonicalJson`, so the same list can answer differently on Node and native when items carry extra keys; the
   native page says so. Alternative: keep the dynamic helper for object items under target scriptc (same answer
   everywhere, but a slow path the owner's rule rules out). Decided (owner, 2026-12-25: "Should is unique not be
   working already based on type and not runtime values?"): declared fields, and on every target, Node included; no
   target-dependent answer (Blockers 6 and 7).
