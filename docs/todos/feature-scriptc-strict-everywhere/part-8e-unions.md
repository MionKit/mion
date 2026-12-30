---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8e: union tables strict

## Size

`complex`: about 70 union table cases across validation, serialization, cloning and parse, the union wire suite
(today's biggest strict pin) and about fifteen union feature files, typed with 8b's case form. Unions sit on several
open scriptc bugs, so leftovers may need a generator fix or a registry entry, each a decision in the PR.

## Problem

After 8d the union tables still use the old untyped case form, and the union wire suite carries a large pin built row
by row from untyped emitter code. Parts 3d and 3e typed object unions and union arms, and part 5 typed the restore
entry, so most of that pin should be gone; what is left must be typed or named against a registered scriptc bug.

The pin and its cause comment today (`features/wireTypesUnions`, `{SC6101: 2, SC6107: 117}`):

```text
8 native runner + round trip over unknown values; +2 per row holding a colliding union (restore entry's
(v: unknown) cast into the union wire, 11 rows); 34 untyped object union code (tagged 6, untagged 6, sub-wrapped 8,
next to null 4, colliding union inside 4, tuple beside a string 6); +1 per tuple member type (the validator the
encoder picks it by reads `v: any`, 3 + 3 + 3 + 4). Raised from 77 with the owner's approval.
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a to 8d merge first. 8f1, 8f2 and 8g follow.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, or a case whose subject is untyped input. Pins only go down (the earlier
  raise of this suite's pin, from 77, predates the rule); no row moved to non-strict or skipped. Typing changes
  annotations and casts only. General causes first. Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; a value of no member's type is a wrong shape, judged by 8a's native rule.
- Part 9 relies on part 8 for typed serialization fixtures: this piece types the `Unions` group.

### The suites of this piece (counted 2026-12-30)

- validation `Union` (21 cases); serialization `Unions` (27), `RecordUnionEncoding`; cloning `Unions` (22); parse
  `Union` (per-test file).
- Feature files to start from (confirm by reading each file's types): `linkedUnions`, `dataonly-union-drop`,
  `indexSigUnionDispatch`, `jsonSchemaUnionWire`, `recordUnionUnknownKeys`, `unionDecodeAgree` (5 ad hoc casts),
  `unionEncodeMemberPick`, `unionEnvelopeIndex`, `unionNeedsDiscriminator`, `unionParseKeepsKeys`,
  `unionRestoreDroppedKey`, `unionUnknownKeys`, `compactWireForm`, `decoderSafeMode`, `wireTypesUnions`.
- Lane lists (8a re-measured under the target): `NO_RUN_TESTS` for `parse/Union`,
  `serialization/RecordUnionEncoding`, `indexSigUnionDispatch`, `recordUnionUnknownKeys`, `compactWireForm`, and for
  `unionParseKeepsKeys` / `unionRestoreDroppedKey` with the cause "the binary types a JSON value as the first union
  member that fits; a missing `any` field fits, so it adds the key".
- Those two files, and `unionEncodeMemberPick`, are mostly about types with an `any` member (24, 123 and 48 refused
  sites on main). The target refuses such types, so 8a cuts those tests with the `dynamic-roots` reason, and the two
  `NO_RUN_TESTS` entries go with them. What is left to type here is their tests without `any`.
- `unionNeedsDiscriminator` picks mutate in 53 calls: 8a cuts them too.

### scriptc facts that touch unions (registry, scriptc 0.5.1)

- 3 `recursive-json-union-literal` (build recursive rows field by field), 7 `recursive-union-set-map-arm`, 15
  `record-union-literal-as-unknown` (no literal typed as a union holding a Record), 16
  `literal-tuple-slot-cast-unchecked` (a JSON union index no member owns passes the cast), 17 `keyed-write-order`,
  18 `date-from-narrowed-union`, 19 `undefined-arm-not-narrowed` (typed encoders write `void v`, #798), 20
  `typeof-cast-read-several-arms` (the operand cast to `object | null`, #798).
- The union sample rule from part 3d: never cast a value to a member before its test (an early member cast throws
  on a sibling).
- The two object unions that hold each other (Shelf / Box) moved from the Node-only wire rows to this suite in part
  3d; this piece only measures it.

### What the prerequisites will likely change (re-check here first)

- Parts 3d (object unions: merged record, pairs, compact object unions), 3e (typed union arms and member guards on
  every typed build), 5 (the restore entry takes the wire type: the "+2 per colliding union row" goes).
- 8b: the typed case form. Union samples typed `T` need no cast: a member value is a `T`.

## Blockers

**1. The union wire pin must reach `{}` or name bugs only.** Solution: measure each row alone (as the pin comment was
built), group what is left by cause; a generator cause is typed here with its Go test, or the session stops and asks
if it needs a design choice; a scriptc cause names its registry entry. The pin comment lists only what is left.

**2. Union samples and the first-member fill.** A JSON value typed as the first member that fits gains a key under
scriptc. Solution: samples typed `T` built as the member they are (no cross-member literal), wrong shapes through the
helper; the two `NO_RUN_TESTS` entries go with 8a's cuts (Context).

## Design

### End state

- Every suite and feature file of this piece uses 8b's typed case form (or typed calls); no ad hoc cast (cast budget
  zero for them); wrong-shaped values only through the helper, set up once.
- `wireTypesUnions` at `{}` or naming registry bugs only; every skip and list entry gone or naming a bug and version.
- Pins lowered to the measured value.

### Stages, each leaving the lane green

1. Re-check against main; measure each union wire row alone and each skipped case.
2. Convert the tables, the parse file and the feature files; type leftovers (Blocker 1).
3. Skips, `--recheck-flags`, pins, cast budget.

## Tests

The change is the tests: each suite builds strict at its lowered pin, binary and Node agreeing; Node `pnpm test`
stays green; the JSON text of the union wire suites unchanged (no wire change). A generator fix gets its Go test.

## Docs

None, because the guide page changes once, in 8g (the union rows of its limits are updated there).

## Fuzzing

None: no runtime behaviour change.

## Out of scope

- Union typed forms in the generator: parts 3d, 3e. Class members of unions (registered class serializers): 8f1.
- Benchmarks: part 9.

## Limits

- A union shape scriptc refuses stays out of the native build, naming its registry bug.

## Done when

- Every suite of this piece uses the typed form, with no ad hoc cast; wrong-shaped values only through the helper.
- `wireTypesUnions` and every other pin lowered to the measured value, none raised; every remaining finding or skip
  names a registry bug with repro and version.
- CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
