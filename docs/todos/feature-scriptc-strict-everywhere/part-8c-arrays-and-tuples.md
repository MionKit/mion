---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8c: array and tuple tables strict, the fixed-tuples suites included

## Size

`complex`: about 70 table cases across validation, serialization, cloning and parse, the seven former fixed-tuples
suites, the unique items suites and the tuple feature files, typed with 8b's case form. Mostly tests, but tuple skips
lean on scriptc bugs that may need a generator fix or a new registry entry with a repro, each a decision in the PR.

## Problem

After 8b the array and tuple tables still use the old untyped case form, so their pins are mostly harness boxing:
items arrive as `unknown`, encoders as `JsonEncoderFn<any>`. Several tuple cases are skipped natively for reasons
recorded against scriptc 0.5.1 that parts 3a (rest-not-last tuples, the fixed wire) and 5 (typed inputs) may have
removed. And three unique items suites carry pins whose comments still say "on the dynamic tier by design", which the
owner rule forbids.

Tiny example, a pin comment that cannot stay:

```js
// Index signature items keep the shared uniqueItems helpers, on the dynamic tier by design.
{name: 'features/uniqueItemsFallback', strictDiagnostics: {SC6107: 12}},
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a, 8b merge first. 8d, 8e, 8f1, 8f2, 8g
  follow.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15): no "by design". Only exceptions: a registry-listed
  scriptc bug with a minimal repro and the scriptc version, or a case whose subject is untyped input. Pins only go
  down; no row moved to non-strict or skipped. Rest-not-last tuples are in scope (owner, 2026-12-15; typed by part
  3a). Typing changes annotations and casts only. General causes first. Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; wrong-shaped values judged by 8a's native rule.
- Part 9 relies on part 8 for typed serialization fixtures: this piece types the `Arrays` and `Tuples` groups.

### The suites of this piece (counted 2026-12-30)

- Tables: validation `Array` (18 cases), `Tuple` (13); serialization `Arrays` (10), `Tuples` (7); cloning `Arrays`
  (13), `Tuples` (9); parse `Array`, `Tuple` (per-test files).
- The former fixed-tuples suites (one list since 8a, all built fixed natively, the Node half too):
  `features/tupleFixedLengthWire` (was fixed-only), `jsonShapeWire`, `tupleWireModes`, `jsonSchemaDialectSpec`,
  `jsonDecodeArrayGuard`, `serialization/OptionalUnionEncoding`, `parse/Tuple`. Their tests read the `fixedTuples`
  flag where the wire differs by mode.
- Unique items suites, strict since before part 8: `uniqueItemsDeepCollections` and `uniqueItemsDeepValues`
  (`{SC6107: 5}` each: "the native runner and the shared runtime's error class; every validator is typed"),
  `uniqueItemsFallback` (`{SC6107: 12}`, the "by design" comment above), plus `uniqueItemsKinds`.
  `uniqueItemsDeepCollections` and `uniqueItemsFallback` are also cut whole from the plain pass on main
  (`typed-set-as-unknown`); 8a removes that with the pass.
- Feature files to start from (confirm by reading each file's types): `tupleLabels`, `tupleRestNotLastShortWire`,
  `tupleStructuralId`, `labeledSlots`, `comptimeargs-spread`, plus the fixed-tuples and unique items suites above.
- Lane lists with entries for these suites: `NO_RUN_TESTS` for `parse/Tuple`, `tupleFixedLengthWire`,
  `tupleWireModes`, `jsonDecodeArrayGuard`, `comptimeargs-spread` (8a re-measured them under the target).

### Skips and scriptc facts that touch arrays and tuples

- Per-case `no-compile` skips in serialization and cloning `Tuples`: "optional tuple elements do not lower (SC2009)",
  "scriptc cannot compile optional tuple element in `JsonEncoderFn<T>` (SC2009)", "... rest tuple element in
  `JsonEncoderFn<T>` (SC2009)", "... optional tuple elements (SC2009)", two each. Registry bug 13
  (`optional-rest-tuple-value`): a tuple type with an optional or rest element cannot hold a value (SC2001). Part 3a's
  fixed wire and typed forms may have removed the need: re-check each by building it.
- Registry bugs to keep in mind: 4 (`spread-tuple-parse-unchecked`: a typed `JSON.parse` or cast never checks a
  spread tuple), 16 (`literal-tuple-slot-cast-unchecked`), 8 (`date-method-on-element`), `untyped-list-length`
  (`new Array(v.length)` over an `any` takes the length as the first item), `own-key-test-on-element`. A recursive
  tuple through an array (bug 21) is 8d's (`wireTypesTree`).
- New `no-run` skips in validation `Array` and `Tuple`: an `undefined` item or slot whose type is a RegExp or a
  function ("a program cannot hold it"). The mock is what breaks; `scriptcMockGaps` checks the native answer. Keep the
  skip only for that form, naming the registry entry or owner decision behind it.
- Unique items: the `typed-unique-items` capability (the unique items pure functions take `unknown` items and run
  dynamic; typed validators check uniqueness inline) loses its typed-input half in part 5; parts 1a to 3g type the
  built-in pure function helpers that take `unknown` items. So by this piece no unique items helper should box; a
  finding left is a gap fixed here or a registry bug.
- 8a's native rule covers wrong-kind items (a number in a `string[]`, a short tuple): the guide page already records
  that a typed encoder refuses `null` in a `[bigint]` slot passed through `any`, where Node accepts it.

### What the prerequisites will likely change (re-check here first)

- Part 3a: rest-not-last tuples get a fixed wire and the tuple trim helper goes; spread tuples settled. Until then the
  target refuses them: 60 sites in `tupleRestNotLastShortWire` and `encoderWireAgreement` (8g) alone.
- 8b: the typed case form and its transition shim, its exact names.

## Blockers

**1. Tuple skips may hide a generator gap or a scriptc bug.** Solution: build each skipped case alone, strict.
Builds and runs: the skip goes. Fails in generated code: a gap typed here with its Go test (or stop and ask if it needs
a design choice). Fails in scriptc: the skip names its registry bug and version (bug 13 if it matches, else a new entry
with a minimal repro, delegated upstream).

**2. "By design" pins.** `uniqueItemsFallback`'s 12 and the unique items suites' runner and error class findings.
Solution: re-measure after parts 5 to 7d; type what is left (helpers taking index signature or class items through the
contract part 1b set and part 7c's typed unique items, the error class through 7b1's library work if it was missed, as a
related finding); the pin comment
names only registry bugs. Rejected: keeping "by design" (banned, 2026-12-15).

**3. Typed tuple samples.** Optional and rest slots must be typed `T`; a short or long tuple is a wrong shape and goes
through the helper. Under fixed tuples the wire of an optional slot is a marker (`0`, `null` or `false`): wire-side
expectations read the `fixedTuples` flag, never a second hand-written list.

## Design

### End state

- These tables, parse files, the seven former fixed-tuples suites, the unique items suites and the tuple feature
  files use 8b's typed case form (or typed calls in per-test files); no ad hoc cast left in them (cast budget zero);
  wrong-shaped values only through the helper, set up once.
- Every tuple skip gone or naming a registry bug with its version; no pin comment says "by design".
- Their pins lowered to the measured value, `{}` the goal.

### Stages, each leaving the lane green

1. Re-check against main; build every skipped tuple case alone (Blocker 1); measure the unique items suites.
2. Convert the tables, parse files and feature files; type the unique items leftovers.
3. Skips, `--recheck-flags`, pins, cast budget.

## Tests

The change is the tests: each suite of this piece builds strict at its lowered pin, binary and Node agreeing, the Node
`pnpm test` run (both tuple modes in its projects) stays green. A generator fix gets its own Go test.

## Docs

None, because the guide page changes once, in 8g, from what the strict lanes show (an optional or rest tuple limit
that is gone is removed there).

## Fuzzing

None: no runtime behaviour change.

## Out of scope

- Recursive tuples and arrays (`wireTypesTree`, recursive validators): 8d. Map and Set: 8f1. Unions in tuples: 8e.
- The tuple typed forms in the generator: part 3a. Benchmarks: part 9.

## Limits

- A tuple shape scriptc cannot hold stays out of the native build, naming its registry bug.

## Done when

- Every suite of this piece uses the typed form, with no ad hoc cast; wrong-shaped values only through the helper.
- Every tuple skip removed or naming a registry bug with repro and version; no "by design" pin comment.
- Pins lowered to the measured value, none raised; CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
