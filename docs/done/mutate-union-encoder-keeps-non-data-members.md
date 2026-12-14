---
type: fix
spec: guidelines
status: done
created: 2026-12-14
---

# `mutate` encoder of an object union writes its non-data members

## Problem

The `mutate` JSON encoder of a union of objects passes each object through as it is (`[-1, v]`), so a member holding
non-data (a `RegExp`, a typed array, a promise, or a tuple with one inside) reaches `JSON.stringify` and lands on the
wire. Every other encoder leaves that member out, as the guide promises ("As a property ... they are left out",
`container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, "Values That Are Not Data"), and `W_<id>` and
`DataOnly<T>` do not declare it.

```ts
type T = {kind: 't0'; f0: [null, number, RegExp, void]; f1?: any} | {kind: 't1'; f0: Uint8Array};
createJsonEncoderFn<T>(undefined, {strategy: 'mutate'})({kind: 't0', f0: [null, 1, /x/, undefined], f1: 0.1});
// '[-1,{"kind":"t0","f0":[null,1,{},null],"f1":0.1}]'   clone and compact leave `f0` out
```

Found by a 20-minute typed-emit soak (`MION_FUZZ_TYPEDEMIT_SOAK_MS=1200000`, 2026-12-14): oracle TE6 type-checks the
mutate wire against `W_<id>` and fails with `'"f0"' does not exist in type ...`. Replay one type:
`MION_FUZZ_TYPEDEMIT_TYPE_SEEDS=1105768676` with `packages/run-types/test/fuzz/type/typedEmitFuzz.integration.test.ts`
(also 1604095596, 2734207712, 2887230587, 2942542754, 3086492268, 648674316). Present on `main` before the typed
compact change.

## Fix

The union arm of the mutate encoder drops a member's non-data properties the way the mutate object encoder already
drops a declared non-data property (`delete v.<name>`, `ts-go-runtypes/pkg/cachegen/typefunctions/json_prepare.go`),
for the member the value matched. No change to the clone or compact encoders, no new option.

## Tests

- Go: the mutate union encoder over the type above deletes `f0` for both members.
- JS: the example round-trips through `mutate` with no `f0` on the wire, beside the existing mutate union tests.
- Add 1105768676 to `REGRESSION_TYPE_SEEDS.plain` in `typedEmitFuzz.integration.test.ts`.

## Plan: as built (approved 2026-12-14)

- `leakedStrippedProps` (`union_flat_layout.go`) lists the names some object member strips, that no member declares
  as data, and whose value `JSON.stringify` would still write (`jsonStringifyLeaks`, so a function-only name is
  skipped; unsafe and symbol-keyed names never reach the output). Only mutate reads it, so it is no layout field.
- The object arm of the mutate union encoder (`emitUnionPrepareForJsonFlat`, `union_flat.go`) writes
  `delete v.<name>` for each, unconditionally: no member has data under that name, so `W_<id>` never has it.
  A name stripped in one member but data in another keeps the existing guarded `else { delete ... }`.
- Tests: Go `union_flat_stripped_prop_test.go` (delete for RegExp / typed array, none for a function or `__proto__`), JS
  `test/features/dataonly-union-drop.test.ts` (mutate wire equals clone, no `f0`), seed 1105768676 pinned. The other
  six seeds replayed clean.
