# Serialization case-suite authoring

Governs this dir AND [`../format-serialization/`](../format-serialization/).

- Both express each case as a `SerializationCase<T>` record wrapped in `defineSerializationCase<T>({...})`.
  It binds the shared round-trip adapters of
  [`../../util/serializationAsserts.ts`](../../util/serializationAsserts.ts) while `T` is known,
  so a scriptc build keeps them typed.
- Type lives in [`types.ts`](./types.ts); format-serialization re-exports it.
- Each `*.ts` file exports a group: `Readonly<Record<string, SerializationCaseRun>>`.
- Sibling `*.test.ts` loops the run objects (`c.mutateMutate()`, `c.cloneClone()`, ...):
  mutate / clone on both sides, compact × compact, plus the value-first `schema` variants.
- A case whose factories all throw (decoded type `never`) uses `defineThrowingSerializationCase`.

## ⚠️ Every thunk is self-contained: define types INLINE, classes at module scope

- `SerializationCase` = bag of THUNKS: `mutateEncoder` / `cloneEncoder` / `compactEncoder` / `cloneDecoder` /
  `mutateDecoder` / `compactDecoder` / the `schema*` variants / `getTestData`.
- Every type a thunk needs (interfaces, `TF.*` format types, type aliases) MUST be declared INSIDE that thunk.
  Duplication across thunks is deliberate and required.
- Why: each thunk is lifted out as a STANDALONE code sample (website doc pipeline, benchmark harness, code extraction).
- Exception: a `class`, `enum` or `unique symbol` used as `T`. scriptc types each declaration as its own type, so
  per-thunk copies never match. It lives at module scope, once, with its `registerClassSerializer` call right after
  (see [`Objects.ts`](./Objects.ts), [`Atomic.ts`](./Atomic.ts)).
- See the `schemaEncoder` note in [`types.ts`](./types.ts).

```ts
// RIGHT: the class and its register call at module scope, the thunk names it
class Ledger { constructor(public owner: string, public balance: bigint) {} }
registerClassSerializer(Ledger, {deserialize: (d) => new Ledger(d.owner, d.balance)});
// ...
mutateEncoder: () => createJsonEncoderFn<Ledger>(undefined, {strategy: 'mutate'}),
// WRONG: `class Ledger {}` declared again inside each thunk.
```

## Class-serializer cases

- Register a class once, next to its module-scope declaration (rule above).
- Registry keyed by the class's TYPE ID.
- Round-trip comparison strips prototypes (`normalizeForComparison`).
  Reconstructed instance compares structurally to the `getTestData` instance.
- Class is not expressible as a value-first `RT.*` model → set `schemaEncoder` / `schemaDecoder` to `'not-supported'`.
  The id-integrity driver then skips the schema-vs-type comparison for that case.
- Worked example: `Objects.ts`.

## Prefer an EXISTING group over a new one

- Add a case to the group it fits.
  Class is object-like → `Objects.ts`. Formatted DTO → `format-serialization/Realworld.ts`.
- Why: every group name is a surface several consumers must know:
  - round-trip runner (`*.test.ts`) and [`../id-integrity/serializers.test.ts`](../id-integrity/serializers.test.ts).
  - benchmark data generator + the `BenchTable` component that renders it:
    [gen-serialization.mjs](../../../../../scripts/website/bench-data/gen-serialization.mjs).
- Existing group already flows through ALL of them: a case added there is covered everywhere for free.
- New group = new key every consumer must pick up (plus `groupToFile` name mapping, aggregation counts, table layout).
  Easy to under-wire → partial coverage.
- New group only for a genuinely new category. Then verify each consumer above.
- To add one: register it in its `index.ts` (`SERIALIZATION_SPEC` in [`index.ts`](./index.ts),
  or `FORMAT_SERIALIZATION_SUITE` in format-serialization).
  Add a sibling `*.test.ts` iterating it through the `serializationAsserts` helpers.
