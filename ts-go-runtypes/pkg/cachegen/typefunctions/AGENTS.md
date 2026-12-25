# typefunctions: decoder guards, format error keys

Read before writing a code template, or adding a JSON decoder arm, a format, a format param or a scriptc workaround.

## ⚠️ A template holds no space the parser does not need

- Nothing minifies a body string, so a template's spaces ship: `"if("`, `"==="`, `"){"`, `","`, `"=>"`.
- Inside one string a space stays only between two word characters, or in `+ +`, `- -`, `/ /`, `< !--`, `5 .x`.
- At the edge beside a child it also stays after a word taking an expression (`"return "`, `"typeof "`)
  and around a word operator (`" in "`, `" as "`): the child may start or end with a word character.
- No `;` before a `}` in one string. Between pieces the printer drops it.
- Quoted text, a regex or a template literal is not code: every character stays.
- Else the tree check (`spacing_check_test.go`) or the JS `GC-TERSE` oracle fails.

## ⚠️ MustValidateJson: a JSON decoder checks the wire shape before it converts

- Validation runs on the RESTORED value, after decode → decoder = only check between attacker JSON and a constructor.
- Why: `new Date(true)` is epoch 1, `BigInt('')` is `0n`, `new Set(null)` is an empty set.
- Restore arm converts only the exact form the encoder writes. Anything else stays untouched for validate to refuse.
- Guard = `typeof`, `Array.isArray` or bigint-regex check on the SAME variable it converts.
- Kinds that convert: `MustValidateJson` in [reflection/must_validate_json.go](../../reflection/must_validate_json.go).
- New kind whose decoder calls a constructor on a wire value → add it there AND guard its arm on every JSON road:
  `json_restore.go`, `json_compact_restore.go`, `json_restore_clone.go`, `parse.go` and the `typed_wire.go` visitors.
- Else `must_validate_json_test.go` fails (per kind, and the inverse: a transform under an unflagged kind).
- Else the JS `GC-GUARD` generated-code oracle fails: `packages/run-types/test/fuzz/security/generatedCodeOracle.ts`.
  Runs over the nasty corpus in `pnpm test` and in the `secgen` fuzz lane.

## ⚠️ A new format or param needs declared error keys and samples, or CI fails

- Each format declares its `FormatErrorKeys` in `ErrorKeys()` on the `formats.Emitter` interface.
- `TestErrorKeys_MatchPushes` ([formats/errorkeys_test.go](formats/errorkeys_test.go)) runs each format's
  validation-errors check over its samples in [formats/errorkeys_samples.go](formats/errorkeys_samples.go):
  every pushed key must be declared, every declared key pushed by some sample.
- New format → `ErrorKeys()` + samples reaching every branch of its error code
  (else `TestErrorKeySamples_EveryFormat` or the match test fails).
- New format → also a row in `ParamsByFormat` in `packages/run-types/test/types/formatErrorKeysCoverage.test.ts`
  (else typecheck fails).
- New param → a sample, or an `excludedParams` entry with a written reason.
  Until then `formatErrorKeysCoverage.test.ts` fails typecheck.
- Then run `pnpm miondevx core codegen errorkeys`.
  CI's `codegen all --check` fails on a stale `formatErrorKeys.generated.ts`.

## ⚠️ A scriptc workaround reads a Profile capability, never the target

- Emit code asks `ctx.Profile()` / `opts.Profile` one capability (`DataOnlyValues()`, `CastsStringify()`, …).
  Never the emit mode for a workaround. Never the target: `TestProfile_OnlyTargetReadersReadTheTarget` fails.
- New workaround → an entry in [target/scriptc_workarounds.json](../../target/scriptc_workarounds.json) (id, scope,
  `why`, `shapesWire` if it changes the wire), its method in `target/capabilities.go`, a comment naming the id at
  each site. A scriptc bug also gets `bug` + its repro in `target/testdata/scriptc-bugs/`.
- Fixed upstream → `fixed: true`: the capability turns off; the registry tests name what to drop.
