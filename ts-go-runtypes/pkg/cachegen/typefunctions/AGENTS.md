# typefunctions: decoder guards, wire types, format error keys

Read before adding or changing a JSON arm, a format or a format param.

## ⚠️ MustValidateJson: a JSON decoder checks the wire shape before it converts

- Validation runs on the RESTORED value, after decode → decoder = only check between attacker JSON and a constructor.
- Why: `new Date(true)` is epoch 1, `BigInt('')` is `0n`, `new Set(null)` is an empty set.
- Restore arm converts only the exact form the encoder writes. Anything else stays untouched for validate to refuse.
- Guard = `typeof`, `Array.isArray`, `Number.isInteger` or bigint-regex check on the SAME variable it converts.
- Kinds that convert: `MustValidateJson` in [reflection/must_validate_json.go](../../reflection/must_validate_json.go).
- New kind whose decoder calls a constructor on a wire value → add it there AND guard its arm on every JSON road:
  `json_restore.go`, `json_compact_restore.go`, `json_restore_clone.go`.
- Else `must_validate_json_test.go` fails (per kind, and the inverse: a transform under an unflagged kind).
- Else the JS `GC-GUARD` generated-code oracle fails: `packages/run-types/test/fuzz/security/generatedCodeOracle.ts`.
  Runs over the nasty corpus in `pnpm test` and in the `secgen` fuzz lane.

## ⚠️ A JSON arm change also changes the wire type printer

- [wire_type.go](wire_type.go) prints what the clone + mutate encoders write (`W_<id>`) + its parse form (`WP_<id>`).
- New JSON arm, or a change to what an arm writes or how a union lays out → change `wire_type.go` in the same PR.
- Add or fix its row in `wire_type_test.go` (one row per kind, the `TestWireType_IndexesMatchEncoder` guard).
- Else the paired JS test (`packages/devtools/test/wire-types.test.ts`) or fuzz rule WT2 fails on a real document.

## ⚠️ A new format or param needs error-key samples, or CI fails

- `FormatErrorKeys` come from each format's own validation-errors code. Never a hand list.
  Reader: `formats.ErrorKeysFor` ([formats/errorkeys.go](formats/errorkeys.go)).
- Editor's per-format key list = union over sample params in
  [formats/errorkeys_samples.go](formats/errorkeys_samples.go).
- New format → samples reaching every branch of its error code (else `TestErrorKeySamples_EveryFormat` fails).
- New format → also a row in `ParamsByFormat` in `packages/run-types/test/types/formatErrorKeysCoverage.test.ts`
  (else typecheck fails).
- New param → a sample, or an `excludedParams` entry with a written reason.
  Until then `formatErrorKeysCoverage.test.ts` fails typecheck.
- Then run `pnpm miondevx core codegen errorkeys`.
  CI's `codegen all --check` fails on a stale `formatErrorKeys.generated.ts`.

## ⚠️ Every emit arm also runs in emitMode static

- `w.Static` = one plain typed function per module ([static_module.go](static_module.go)): no `any` / `unknown`,
  no cast but `as never` and `JSON.parse(v) as WP_`, no registry read, strictest tsconfig. One exception: the
  `AnyRpcError` catch-all's `errorData` is `unknown` at a thrown errors slot root, encoder side only (`slotRoot`).
- New or changed arm → its static output must pass `TestStaticEmit_Rules` (`pkg/compiler/resolver`),
  `packages/devtools/test/static-emit.test.ts` and the SE rules of the `typedemit` fuzz lane.
- An arm static code cannot type → refuse it with a `codes_static.go` diagnostic (add-diagnostic skill), never `any`.
