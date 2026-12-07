---
type: fix
spec: full-plan
status: ready
created: 2026-11-07
---

# Overlapping index signatures with different value types

## Problem

When one object carries two index signatures that match the same key and have different value types, families disagree
and valid data fails or corrupts:

- `{[k: string]: string | bigint; [k: number]: bigint}`:
  - `validate` / `getErrors` run two loops and check every key against BOTH signatures, rejecting `{a: 'x'}`.
  - Mutate encoder/decoder sweeps twice, applying both transforms to `5n`.
  - Clone encoder picks the last signature while clone decoder picks the first, so encode and decode disagree.
- `{[k: string]: string | bigint; [k: \`n${number}\`]: bigint}`:
  - `validate` rejects `{a: 'x'}` because the pattern signature rejects keys it does not match even with `[k: string]`
    beside it; mutate applies both transforms to `n1`.

Same-value signatures (`Record<string | number, T>`) already collapse into one sweep and must stay that way.

## Rule (decided)

Match TypeScript in **one single `for-in` loop**, narrowest matching signature wins:

1. Pattern index signatures (`[k: \`n${number}\`]`) match only keys matching their pattern.
2. Number index signatures (`[k: number]`) match only numeric keys (e.g. canonical non-negative / numeric string keys
   as in JS/TS).
3. String index signatures (`[k: string]`) catch any remaining key.
4. When a key matches a narrower signature, only that signature validates/transforms it (TypeScript already guarantees
   the narrower value type is assignable to the broader one).
5. **Performance invariant**: keep single-signature and same-value-signature objects (`Record<string, T>`,
   `Record<string | number, T>`) collapsing into one flat loop with zero extra branching (`RECORDS` benchmark
   unchanged).

Keep changes minimal: touch only the index-signature emitters and their tests.

## Plan

1. **Shared ordering / matching helper** in `ts-go-runtypes/pkg/cachegen/typefunctions/`:
   - Order live index signatures from narrowest to broadest: template/pattern signatures first, then `[k: number]`,
     then `[k: string]`.
   - Keep the existing same-value deduplication (`TestRepeatedIndexSignatureSweepsOnce`) so `Record<string | number, T>`
     still emits one simple loop with no key-type guard.
2. **Unified single-loop emit across all families**:
   - `validate` and `validationErrors`: emit one `for (const k in v)` with an `if / else if / else` chain per signature
     arm (skipping declared sibling keys as today). For a standalone pattern or `[k: number]` with no `[k: string]`
     fallback, reject keys that match no signature.
   - `removeUnknownKeys` (clone/mutate): match keys against the same narrowest-first chain.
   - `prepareForJson` (clone, mutate, compact) and `restoreFromJson` (clone, mutate, compact): emit the same
     narrowest-first `if / else if / else` chain inside one loop so every key gets at most one transform and encoder
     + decoder agree on the wire.
   - `parse` (if it shares `liveIndexSignatures` in `parse.go`): keep consistent with the same helper.
3. **Update existing test**:
   - Update `packages/run-types/test/suites/validation/Object.ts` (`{[k: number]: string}` case around line 2866) so its
     note and invalid samples reflect that `[k: number]` matches numeric keys.
   - Update `ts-go-runtypes/pkg/cachegen/typefunctions/index_sig_repeat_test.go`: `TestIndexSignaturesWithDifferentValuesBothSweep`
     should now assert **one** `for (const ` loop with narrowest-first branching, while `TestRepeatedIndexSignatureSweepsOnce`
     continues to assert one flat loop.
4. **Add targeted tests**:
   - Go unit tests in `ts-go-runtypes/pkg/cachegen/typefunctions/` for both overlapping types above across validate,
     validationErrors, unknown-keys, prepareForJson, and restoreFromJson.
   - JS integration tests verifying both `{[k: string]: string | bigint; [k: number]: bigint}` and
     `{[k: string]: string | bigint; [k: \`n${number}\`]: bigint}` validate and round-trip in every strategy (`clone`,
     `mutate`, `compact`).
5. **Docs**:
   - Update only the existing index-signature / record note on validation/serialization docs pages if they state the
     old `[k: number]` rule. Run `docs-simplifier` and `comments-simplifier` on touched files.

## Done when

- Both overlapping types validate and round-trip in every strategy with tests per family.
- Single-signature and same-value records keep one flat loop (no perf regression).
- `Object.ts` and Go tests updated; `pnpm test`, `pnpm run lint`, and CI green.
