---
type: feature
spec: full-plan
status: done
created: 2026-12-06
---

# Parse phase 4: unions (`clone`)

## Problem

Implement `KindUnion` in `ParseEmitter` under `clone` mode, handling both non-enveloped JSON-identity unions and flat-union enveloped wire shapes (`[memberIndex, value]` and `[-1, mergedObject]`), including `checkUnionUnknowns`, with zero error/path array allocations.

## Plan

### 1. Reuse flat-union layout (`union_flat_layout.go`)
- Call `buildFlatLayout(rt, ctx)` (storing `DiscValues` on `FlatLayout`) so `parse` uses the exact same wire layout, member indices, merged-prop table, and discriminant detection (`detectFlatDiscriminant`) as `prepareForJson` and `restoreFromJson`.

### 2. Non-enveloped unions (`!layout.AtomicNeedsTuple`)
- Dispatch by wire `typeof` / literal / enum / discriminant across union members (with direct no-try guards for plain JSON-identity leaves and `looseCheckGate` for weak all-optional object members).
- Parse with the matching member's arm.
- If no member matches the wire shape or literal/enum discriminant, `throw utl.serializationError('union')`.
- If a member matches the wire shape but fails a format/value rule (and no other member accepts it), `throw utl.validationError('union')`.

### 3. Enveloped unions (`[idx, val]` and `[-1, mergedObj]`)
Mirror `union_flat.go` and `json_restore_clone.go`:
- Guard envelope: check `Array.isArray(v) && v.length === 2 && typeof v[0] === 'number'` -> else `throw utl.serializationError('union')`.
- `idx >= 0` (atomic member): `switch (v[0])` directly to member `idx`'s parser on `v[1]` (no trial-and-error guessing). Out-of-range `idx` throws `utl.serializationError('union')`.
- `idx === -1` (merged object/class members):
  - Guard `v[1]` is a plain object -> else `throw utl.serializationError('object')`.
  - Unwrap any merged-prop nested `[subIdx, val]` slots into a shallow copy `{...v[1]}` so `clone` mode preserves input immutability, failing fast with `SerializationError('union')` on malformed sub-envelopes, out-of-range `subIdx`, or a `subIdx` that disagrees with the matched member's candidate.
  - Dispatch by detected literal discriminant when available, else try object members in order.
  - Wire `ParseUnionKeysEmitter` (implementing `UnionMemberKeys`) to `parseCloneUnionKeys` (`checkUnionUnknowns: true`), rejecting keys undeclared by the matched member with `ValidationError('union')` when the union has at least two key-bearing members.

## Tests

- Go emitter unit tests in `parse_union_test.go` pinning envelope guards, out-of-range index throws, discriminant dispatch, and `checkUnionUnknowns`.
- JS suite `packages/run-types/test/suites/parse/Union.test.ts`:
  - Paired static `createParseFn<T>()` and reflection `createParseFn(val)` tests.
  - Verified against `referenceParse` oracle: atomic unions (`string | number`), nullable/optional unions, discriminated object unions, mixed atomic + object unions (`Date | User | bigint`), nested unions, invalid envelopes/indices, `checkUnionUnknowns: true`.

## Docs

Docs: none, because `parse` is not yet complete across recursive types and strategies.

## Fuzzing

Deferred to Phase 7 once all type kinds and strategies are implemented.

## Out of scope

- Recursive / circular types and external dependency calls.
- `mutate` and `compact` strategies.

## Done when

- All union shapes (non-enveloped, enveloped, discriminated, mixed, nested, `checkUnionUnknowns`) pass oracle comparison tests in both static and reflection call shapes.
- `pnpm run lint`, `pnpm run check-format`, Go tests, and JS tests are green.
- The `simplify-comments` pass ran on every touched source file, committed on its own.
