---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8d: object, record and recursive tables strict, every circular guard suite

## Size

`complex`: the largest kind group, about 230 table cases (objects, records and index signatures, utility and mapped
types, large objects, unknown keys, circular and recursive types, every family's circular guard suite) plus their
parse and feature files, typed with 8b's case form. Index signature crashes recorded against scriptc 0.5.1 may need
new registry entries with repros. If the plan review finds it too big, split it in two PRs in order (allowed by the
owner, 2026-12-25): 8d1 objects, records and utility types; 8d2 circular, recursive and circular guard suites.

## Problem

After 8c the object and recursive tables still use the old untyped case form, so their pins are mostly harness boxing.
They also hold the most native skips: index signature types crash the binary (segfaults recorded on scriptc 0.5.1, in
skips that name no registry entry), `Object.create(proto)` values are refused as class instances, and several recursive
shapes are pinned on scriptc bugs. Under the owner rule each skip must be gone or name a registered bug.

Tiny example, a skip that names no registry entry:

```ts
scriptc: {skip: 'no-run', reason: 'scriptc 0.5.1 segfaults on encoder/decoder calls for index-signature types', version: '0.5.1'},
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a to 8c merge first. 8e, 8f1, 8f2, 8g follow.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, or a case whose subject is untyped input. Pins only go down; no row moved to
  non-strict or skipped. Typing changes annotations and casts only. General causes first. Findings fixed here, or stop
  and ask.
- One cast helper, once per value at setup; wrong-shaped values (missing member, wrong member kind, extra key) judged
  by 8a's native rule.
- Part 9 relies on part 8 for typed serialization fixtures: this piece types `Objects`, `Records`, `UtilityTypes`,
  `LargeObjects` (the large class union group the bench times), `CircularRefs` and `CircularGuard`.
- The cycle walker (`nav`, the circular reference check's value walk) is part 7c's, not this piece's: the circular
  suites here only verify it.

### The suites of this piece (counted 2026-12-30)

- validation `Object` (34 cases), `Utility` (20), `TypeMappings` (3), `Circular` (8), `CircularGuard` (16),
  `CircularGuardModes`; serialization `Objects` (21), `Records` (8), `UtilityTypes` (10), `LargeObjects` (5),
  `CircularRefs` (7), `CircularGuard` (17); cloning `Objects` (24), `Records` (11), `UtilityTypes` (11),
  `LargeObjects` (5), `CircularRefs` (7); format-validation `CircularGuard` (2) and format-serialization
  `CircularGuard` (2) (owner, 2026-12-25: "circular guard suites of every family"); parse `Object`, `Records`,
  `Recursive`, `CircularGuard` (per-test files).
- Feature files to start from (confirm by reading each file's types): `checkUnknowns`, `unknownKeys`,
  `removeUnknownKeysMembers`, `unknownKeyFamiliesAgree`, `unknownAbsorption`, `indexSigNamedSibling`,
  `overlappingIndexSignatures`, `repeatedIndexSignature`, `mixedRecord`, `patternPropsCodecs`,
  `templateKeyedRecordWire`, `dataOnlyOptionalMember`, `quotedKeyLoopName`, `symbol-keyed-member-drop`,
  `nonEnumerableGuard`, `prototypeKeys`, `cloneRestoreShapes`, `jsonRestoreNoMutation`, `deepErrorLists`,
  `repeatedTypes`, `modelTypes`, `circular`, `wireTypesTree`, `objectRuleValues`, `nonDataRuleValues`,
  `restoreInheritedNames`.
- `objectRuleValues` holds `any` / `unknown` in most types (102 refused sites) and `restoreInheritedNames` picks mutate
  in 42 calls. 8a cuts those, so check what is still left to run natively.
- Lane lists with entries for these suites (8a re-measured them under the target): `NO_RUN_TESTS` for
  `parse/CircularGuard` (a wire `Set<SetNode>` cycle), `parse/Object`, `parse/Records`, `features/circular`,
  `indexSigNamedSibling`, `overlappingIndexSignatures`, `prototypeKeys`, `cloneRestoreShapes`, `modelTypes`;
  `NO_COMPILE_TESTS` for `features/circular` ("URL/Temporal inside circular type", SC2020), `features/prototypeKeys`
  ("class-to-record layout conversion", SC2002), `features/unknownKeys` ("generated function `.toString()`
  inspection", SC1090: a test of code text, JS-only by nature).

### Skips and scriptc facts in this group

- Per-case `no-run`: "scriptc 0.5.1 segfaults on encoder/decoder calls for index-signature types" (7), "... segfaults on
  a value-first call or a mock for an index-signature type" (5, one also "its static mock holds a number key the binary
  union cannot represent"), "scriptc crashes (SIGSEGV) on `Record<string, T>` encoder/decoder calls" (1),
  "`Object.create(proto)` is refused as a class instance" (5: four in cloning `Objects`, one in cloning `LargeObjects`).
  `no-compile`: "template-literal index signature in `JsonEncoderFn<T>` (SC2009)" (2), "Date inside recursive
  `string | object` union in `JsonEncoderFn<T>` (SC2009)" (1). The guide page's limits table says index signatures
  "crash during value inference, mocking, JSON encode/decode and `parse`". Bug 15 (`record-union-literal-as-unknown`)
  now likely covers it: once a call in the program uses a union of a record and an object, `typeof` on any record seen
  as `unknown` crashes.

  ```ts
  make(v?: Record<string, number> | Box) {return kind(v)} // this call in the program
  kind({a: 1} as Record<string, number>);                 // crashes this one, when `kind` takes `unknown`
  ```

  In favour: all 16 record mock cases run natively without a crash.
- Strict pins today: `templateKeyedRecordWire` `{SC2004: 9, SC2006: 2, SC2009: 9}` ("only the test's own
  template-keyed records, which scriptc refuses; every generated fn is typed": bug 10, `template-keyed-record`);
  `wireTypesTree` `{SC2009: 4, SC2004: 2}` (the compact wire of a tree, a tuple holding itself through an array: bug
  21, `recursive-tuple-through-array`). Both are registered bugs, allowed, as long as the pin names the entry.
- Other registry bugs in this group: 3 (`recursive-json-union-literal`), 7 (`recursive-union-set-map-arm`), 9
  (`typed-set-recursive-union-from-untyped`), 11 (`mixed-index-signature-write`), 15
  (`record-union-literal-as-unknown`), 17 (`keyed-write-order`), 30 (`computed-write-class-dispatch`).
- Objects tables declare some classes at module scope on purpose ("scriptc does not build a generic class declared
  inside a function"); fixture class names stay unique across `test/` (batched builds share one program).
- The `checkUnknowns` key scan (a for-in over `object`) was one cause of the strict fast path suite's pin; parts 1a to
  3g type the built-in helpers that take `unknown` items. The recursive index signature and recursive array
  validators are typed by parts 4 and 5; mixed index signatures and `patternProperties` by part 3c; formatted objects by
  part 3b. This piece's suites are where a leftover would show.

### What the prerequisites will likely change (re-check here first)

- Parts 3b, 3c, 3d: object shapes, index signatures and object unions typed (the known `v: any` emitters gone). Part
  7c: the cycle walker static (a typed walk generated per type).
- Part 3f: test-local classes. Until then the target refuses 12 sites in serialization `Objects`, two in parse
  `Object`, and `prototypeKeys` and `cloneRestoreShapes` (`marker-scriptc-class-not-importable`).
- 8b: the typed case form; 8a: the native rule, batch groups (class rows add branches to shared code).

## Blockers

**1. Index signature crashes.** A segfault aborts the binary, the worst outcome for the lane. Solution: build each
crashing case alone, in its own binary, on the current scriptc. Runs: the crash came from another suite in the same
binary or from an untyped reader that is gone, and the skip goes. Still crashes: check bug 15's shape first and name it
if it fits. Else reduce it to a minimal repro, add a registry entry (scriptc version, repro), delegate the upstream
report (delegate-finding), and the skip names the entry. If the crash comes from a shape mion generates and can avoid (a
typed form part 3c did not cover), type it here with a Go test.

**2. `Object.create(proto)` values.** Five cloning cases build values with a prototype; scriptc refuses them as class
instances. Solution: decide per case whether the subject is the prototype (then the value is untyped input by nature:
built through the helper, and the case is cut or pinned with that reason) or just a convenient way to build the
object (then build it as a literal of the type). Never a silent drop.

**3. Recursive values typed.** A recursive sample (`{n: number; next: MaybeNode | undefined}`, a self-holding object)
must be typed `T`. Bug 3 forbids an object literal typed as a recursive JSON union: build such samples field by field.

**4. Circular guard suites over four families.** They share `util/circularGuardAsserts.ts` (its own `scriptc` skip
field). Solution: its assert set gets the typed case form like the others, once, used by every family's guard suite.

## Design

### End state

- Every suite and feature file of this piece uses 8b's typed case form (or typed calls in per-test files); no ad hoc
  cast left (cast budget zero for them); wrong-shaped values only through the helper, set up once.
- Every skip gone or naming a registry bug with repro and version; the index signature crash either fixed or
  registered; the two pinned feature suites name bugs 10 and 21.
- Pins lowered to the measured value, `{}` the goal.

### Stages, each leaving the lane green

1. Re-check against main; build every skipped case alone (Blockers 1, 2); measure.
2. Objects, records, utility and large objects tables; then circular, recursive and guard suites; parse and feature
   files.
3. Skips, registry entries, `--recheck-flags`, pins, cast budget.

## Tests

The change is the tests: each suite builds strict at its lowered pin, binary and Node agreeing; Node `pnpm test` stays
green. A generator fix gets its own Go test; a new registry entry gets its repro in the registry's repro folder.

## Docs

None, because the guide page changes once, in 8g (the index signature limit is updated there from what the lanes
show).

## Fuzzing

None: no runtime behaviour change.

## Out of scope

- The cycle walker itself: part 7c. Object union typing: parts 3d, 3e; union tables: 8e.
- Class feature files and class serializer suites: 8f1. Benchmarks: part 9.

## Limits

- A shape scriptc crashes on or refuses stays out of the native build, naming its registry bug, until a scriptc
  release fixes it.

## Done when

- Every suite of this piece uses the typed form, with no ad hoc cast; wrong-shaped values only through the helper.
- Every skip removed or naming a registry bug with repro and version; no index signature crash without an entry.
- Pins lowered to the measured value, none raised; CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
