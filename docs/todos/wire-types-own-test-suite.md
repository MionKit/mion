---
type: chore
spec: guidelines
status: ready
created: 2026-12-14
---

# Wire types: move the every-node wire tests into their own suite under test/suites/

## Order

Before the scriptc strict feature starts, which adds rows to these tests (owner, 2026-12-31).

## Intent

`packages/run-types/test/features/` holds one test per feature. The wire type tests are not a feature test: they are a
row table that must cover every node kind, the same shape as the family suites in `packages/run-types/test/suites/`
(`serialization/`, `cloning/`, `validation/`, `parse/`, ...). Today they sit in `features/` as 14 `wire*` files
(1920 lines), with five copies of one runner body and a 300-line mutate table kept apart from its rows.
Move them into a `suites/wire-types/` suite that follows the family suite conventions, drop the copies, and keep the
every-node-kind check as the suite's own contract.

Evidence it is a suite, not a feature:

- `features/wireRow.ts` is a shared row harness (`row<T>()`, `WireRow`, `expectRoundTrip`), the same role
  `suites/serialization/types.ts` + `test/util/serializationAsserts.ts` play for serialization.
- The rows are split by node family (atomic, arrays, objects, recursive, unions, tuples / records / Map / Set / Date,
  classes), like the family suites' `Atomic.ts`, `Arrays.ts`, `Unions.ts`, ... files.
- `features/wireTypesEveryNode.integration.test.ts` checks every `RunTypeKind` holding data has a row
  (`NO_ROW` lists the rest with a reason). That is a suite-level coverage contract.
- Five strict scriptc entries in `scripts/core/scriptc-suites.mjs` (`features/wireTypes*`) plus two `JS_ONLY_FILES`
  entries exist only for these files.

Why not merge the rows into `suites/serialization/`: its `SerializationCase` checks value round trips through
`createJsonEncoderFn` / `createJsonDecoderFn`, requires every type inline per thunk (doc and benchmark extraction),
and feeds the benchmark generator and `id-integrity/serializers.test.ts`. A wire row checks something else: the exact
clone and compact JSON text, both `getRunTypeId` call shapes, the `W_` / `C_` wire types and `JSONShape<T>`. Different
contract, so a sibling suite, not new cases in that one. The overlap (same types round-tripped in both) is expected and
stays.

## Direction

The implementer plans the details. Constraints and pointers:

### Target layout, following the family suites

```
test/suites/wire-types/
  types.ts         # WireRow, WireTexts, WireValue, row<T>(), the shared Color enum (today wireRow.ts)
  index.ts         # WIRE_TYPES_SPEC: every group, the one list the coverage check and the integration test read
  Atomic.ts  Atomic.test.ts      # one group file + one tiny runner each, like serialization/Unions.test.ts
  Arrays.ts  Objects.ts  Recursive.ts  Unions.ts  Tuples.ts  Records.ts  Iterables.ts  DateTime.ts  Classes.ts ...
  Loose.ts   Loose.test.ts       # any / unknown / method rows scriptc refuses (JS-only)
  Mutate.ts  Mutate.test.ts      # mutate strategy pairs (JS-only: scriptc refuses mutate)
  Coverage.test.ts               # every node kind holding data has a row (NO_ROW list)
  WireTypes.integration.test.ts  # JSON text type checks as W_ / C_, JSONShape agrees
test/util/wireTypesAsserts.ts    # assertWireRow(row): the one runner body (ids equal, texts pinned, both round trips)
```

Group names: reuse the family suites' names where the content matches. Group count is bounded by the scriptc pins
below, so merge groups when a split would raise the summed pin.

### Move and merge plan, every current file

| Current file (`test/features/`) | Destination | Dedupe |
| --- | --- | --- |
| `wireRow.ts` | `suites/wire-types/types.ts`; `expectRoundTrip` → `test/util/wireTypesAsserts.ts` | Add `assertWireRow(row)` there |
| `wireTypesEveryNode.rows.ts` | Split by its own sections: `atomicRows` → `Atomic.ts`, `arrayRows` → `Arrays.ts`, `objectRows` → `Objects.ts`, `recursiveRows` → `Recursive.ts` | Drop the `wireRows` aggregate: `index.ts` lists groups |
| `wireTypesEveryNode.test.ts` | Row loop → each group's `*.test.ts` via `assertWireRow`; the "number that is not finite" block → `Atomic.test.ts` | Runner body written once |
| `wireTypesEveryNodeJs.rows.ts` | `looseWireRows` (any / unknown / method / template-key rows) → `Loose.ts`; scriptc-blocked rows (`tuple with optional slots`, `tuple with a rest`, `Set of undefined`, `URL`, `Temporal instant`) → their natural group (`Tuples.ts`, `Iterables.ts`, `DateTime.ts`) marked per row with the suite skip marker (`scriptc: {skip: 'no-compile', reason, version}`, `ScriptcSkip` in `suites/validation/types.ts`) if the scriptc lane can drop a row that way, else `Loose.ts`; `mutatePairs` → `Mutate.ts`; `symbolsOnlyFactories` → `Loose.ts`; `allWireRows` → `index.ts` | One aggregate, in `index.ts` |
| `wireTypesEveryNodeJs.test.ts` | Loose loop → `Loose.test.ts`; mutate loop → `Mutate.test.ts`; "root with no data" → `Loose.test.ts` | Loose loop uses `assertWireRow` |
| `wireTypesEveryNode.integration.test.ts` | Kind contract (`NO_ROW`, `collectKinds`) → `Coverage.test.ts` (needs no binary, runs in every `pnpm test`); wire type check (`NO_SHAPE_CHECK`, `SHAPE_WIDER`, tsc spawn) → `WireTypes.integration.test.ts` | Both read `index.ts` |
| `wireTypesUnions.rows.ts` | `Unions.ts` | |
| `wireTypesUnions.test.ts` | `Unions.test.ts`; the `maybeColorValueIds` block stays there | Runner via `assertWireRow` |
| `wireTypesOthers.rows.ts` | Split: tuples → `Tuples.ts`, records → `Records.ts`, Map / Set → `Iterables.ts`, `Date` → `DateTime.ts`, keyed-undefined and intersection → `Objects.ts` (or keep one `Others.ts` if the pins say so) | |
| `wireTypesOthers.test.ts` | The matching groups' `*.test.ts` | Runner via `assertWireRow` |
| `wireTypesTree.rows.ts` | `Recursive` family, but its own group (`RecursiveTuple.ts`): its strict build fails on a scriptc bug, and sharing a binary would push the whole group to a plain build | |
| `wireTypesTree.test.ts` | `RecursiveTuple.test.ts` | Runner via `assertWireRow` |
| `wireTypesClasses.rows.ts` | `Classes.ts` | |
| `wireTypesClasses.test.ts` | `Classes.test.ts` (JSON string functions on `Price`); the class row's round trip stays JS-only (`Loose.test.ts` or a `Classes` JS-only runner) | |

- Mutate pairs: today keyed by row name in a separate 300-line table. Keep them JS-only (scriptc refuses the mutate
  strategy), but add a check that every row in `index.ts` has a pair and no pair names a missing row, so a new row can
  not skip mutate silently.
- Rows stay arrays built by `row<T>()` unless the scriptc skip marker needs keyed records (like `UNIONS = {...}` in
  `suites/serialization/Unions.ts`); then switch to keyed records.

### Node coverage

- `Coverage.test.ts` keeps today's contract: walk every row's run type, collect kinds, fail on a `RunTypeKind` that no
  row reaches and `NO_ROW` does not list, and on a `NO_ROW` entry some row does reach. It reads `WIRE_TYPES_SPEC`
  from `index.ts`, so a new group is covered with no extra wiring.
- Optional: also fail when a group file exists on disk but `index.ts` does not list it.

### scriptc suites and pins

- Replace the five `features/wireTypes*` entries in `STRICT_SCRIPTC_SUITES` with `wire-types/<Group>` entries
  (non-`features/` names resolve to `suites/<name>.test.ts`). Move the two `JS_ONLY_FILES` entries to the new
  JS-only files (`Loose`, `Mutate`, the integration test) with their reasons. `Coverage.test.ts` runs in the scriptc
  lane or goes to `JS_ONLY_FILES` with a reason.
- Pins only go down. Today's strict pins: `wireTypesEveryNode {SC6101: 5, SC6107: 66}`,
  `wireTypesTree {SC2009: 4, SC2004: 2}`, `wireTypesClasses {SC6107: 5}`, `wireTypesUnions {SC6107: 41}`,
  `wireTypesOthers {SC6107: 28}`. Each binary pays about 5 `SC6107` for the native runner, so more groups can raise
  the total. Bar: the summed pin per code across the new entries is at most today's sum, no new code appears, and
  the tree's `SC2009` / `SC2004` stay confined to its own group.
- Fixture types: identical class (and type) shapes share a type id in the shared strict build, so a second identical
  shape collides. When rows move into new files beside each other, give every fixture class a unique name and shape
  across the whole suite (see the `Price` fixture fix in commit `ea11f55`).
- Run `pnpm miondevx core scriptc-suites --suite wire-types/` and the full run (it fails on any uncovered file).

### References to update in the same PR

- `packages/run-types/src/runtypes/jsonShape.ts:20` names `wireTypesEveryNode.integration.test.ts`.
- Open `docs/todos/` specs that name the old `features/wireTypes*` paths: update their paths to the new suite.
  `docs/done/` stays as history.
- Coordinate with in-flight work on union encoding and class-serializer wire types that edits these files: rebase
  over it, keep their rows and pins.

## Docs

None, because this moves test files only: no website page or example changes.

## Done when

- No `wire*` file is left in `packages/run-types/test/features/`; every row lives in `test/suites/wire-types/`,
  listed once in `index.ts`.
- One runner body (`assertWireRow`), used by every group test.
- `Coverage.test.ts` fails on an uncovered data-holding node kind, and every row has a mutate pair (checked).
- `pnpm test` and the scriptc lane pass; the summed strict pins per code are at most today's.
- `pnpm run lint` and `pnpm run format` are clean.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own (no pages touched → simplify-docs has nothing to run on).
