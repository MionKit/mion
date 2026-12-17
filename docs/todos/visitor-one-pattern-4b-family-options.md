---
type: chore
spec: full-plan
size: medium
status: ready
created: 2026-12-17
---

# Visitor one pattern, part 4b: family modes become plain options, no type tests on the emitter

Part 4b of the `feature-visitor-one-pattern` umbrella.

## Size

`medium`: one package (`cachegen/typefunctions`) plus one resolver test, no new layer. It adds an options struct
next to the existing family registry and widens the `Emitter` interface with methods every emitter already has or
answers trivially. It is a pure refactor: generated output must stay byte-identical.

## Problem

A "code family" is one generated function kind (validate, parse, removeUnknownKeys, ...). Each family is a row in
`Families` (`tf/families.go`) holding an `Emitter`; the `Walker` compiles a type with that emitter. The umbrella's
rule for walks: a variant of the same output (strict, union keys, ...) is a plain option read inside a `case`,
never a type test on the emitter.

Today modes are picked by type-testing the emitter:

- The strict and union-keys families are separate Go types (`ValidateStrictEmitter`, `ParseUnionKeysEmitter`, ...)
  that embed the plain emitter and add an empty marker method. They exist only so `ctx.ChecksUnknownKeys()` and
  `ctx.ChecksUnionMemberKeys()` can type-test `walker.Emitter`.
- `keepsNestedNonData`, `refusesAllSkipped` and the alwaysThrow label test for `RemoveUnknownKeysEmitter` by type.
- Marker interfaces (`depCallPather`, `usesWireCircularSkeleton`) and optional capability interfaces
  (`NoopTypePredicate`, `DiagCodeProvider`, `LeafDiagCodeProvider`, `CircularGuardReactor`) are type-tested in the
  walker and the renderer.

That is 14 type assertions on the emitter. This todo replaces them: modes become a `FamilyOptions` value set on
each `Families` row, and capabilities become ordinary `Emitter` methods. Same output byte for byte.

## Plan

Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from `1272c62`:
confirm each before editing. This PR does not depend on the one that renames `Emit` to `EmitVisitor`; if that
merged first, the per-kind method is `EmitVisitor` and lines have moved. Each numbered step is its own commit; run
the gate (below) after each one.

### 1. Modes become `FamilyOptions` on the family row

- New in `tf/families.go`:

  ```go
  // FamilyOptions are the switches a family row sets; visitors and the walker read them, never the emitter's type.
  type FamilyOptions struct {
  	ChecksUnknownKeys     bool                 // validateStrict, validationErrorsStrict, parse*Strict
  	ChecksUnionMemberKeys bool                 // validateUnionKeys, validationErrorsUnionKeys, parse*UnionKeys
  	KeepsNestedNonData    bool                 // removeUnknownKeys, ...Shared, ...Refuse
  	PrefixesDepPath       bool                 // parse*, restoreFromJsonMutate, restoreFromJsonClone, compactFromJson
  	CircularSkeleton      circularSkeletonForm // parse*: wire keyed; parseCompact*: wire compact; else live
  }
  ```

- `FamilySpec` (`tf/families.go:11`) gains `Options FamilyOptions`; `family(key, emitter, opts...)` sets it. Rows
  (`:25-68`): `validateStrict` becomes `family("validateStrict", ValidateEmitter{}, FamilyOptions{ChecksUnknownKeys:
true})`, and the same for the other strict and union-keys rows.
- Delete `StrictUnknownKeys`, `ValidateStrictEmitter`, `ValidationErrorsStrictEmitter` (`tf/validate_strict.go:19-32`),
  `UnionMemberKeys`, `ValidateUnionKeysEmitter`, `ValidationErrorsUnionKeysEmitter`
  (`tf/validate_union_keys.go:18-31`), `ParseStrictEmitter`, `ParseUnionKeysEmitter` (`tf/parse.go:26-34`). Rewrite
  those files' header comments: "embeds its plain twin" becomes "the row sets the option".
- `Walker` (`tf/walker.go:167`) gains `FamilyOptions FamilyOptions`. `FamilySpec.Collect` (`tf/families.go:93`)
  passes `spec.Options` through `CollectFamilyEntries` (`tf/module.go:152`) and `renderEntryWithDeps` (`:588`, call
  at `:239`) next to the emitter; `:604` sets it on the walker. `NewWalker` keeps its signature.
- The three accessors read the option, nil-walker safe as today: `ChecksUnknownKeys` (`tf/emitter.go:184`),
  `keepsNestedNonData` (`:194`), `ChecksUnionMemberKeys` (`:205`). Their 13 read sites do not change:
  `tf/validate_strict.go:39`, `tf/validationerrors.go:884,886`, `tf/parse.go:387`, `tf/parse_union.go:27,329,331`,
  `tf/typed_wire.go:921`, `tf/typed_wire_union.go:12`, `tf/validate.go:692`, `tf/union_strip.go:35,72`,
  `tf/wire_model.go:763`.
- The probe walkers at `tf/walker.go:853,862` carry no emitter today, so every mode reads false there. They keep
  zero `FamilyOptions`: copying the options would change output.
- `NoopPredicateAgreement` (`tf/noop_types.go:840`) takes the emitter only; it gains a `FamilyOptions` argument and
  sets it on both walkers. Its one caller, `compiler/resolver/noop_predicate_test.go:215-229`, keeps the spec
  instead of `spec.Emitter`.

### 2. The other identity tests become options or plain functions

- `RemoveUnknownKeysEmitter` type tests: `tf/emitter.go:198`, `tf/walker.go:632` (`refusesAllSkipped`) and
  `tf/module.go:662` read `KeepsNestedNonData`. `DiagLabelForLeaf` (`tf/diag_codes.go:231`, called at
  `tf/module.go:663`) ignores its receiver: it becomes a free function, `removeUnknownKeysLeafLabel(leaf)`.
- `depCallPather` (`tf/parse_path.go:627-636`, tested at `tf/walker.go:695`): delete the interface and its four
  marker methods; read `PrefixesDepPath`.
- `usesWireCircularSkeleton` (`tf/parse.go:64`, tested at `tf/module.go:627`): delete; read `CircularSkeleton`
  (wire keyed for every parse row, wire compact for `parseCompact*`, live otherwise, as the method answers today).

### 3. Capabilities every emitter answers become `Emitter` methods

These are type tests too. Each becomes an interface method, implemented explicitly by every emitter:

- `IsNoopType` (`NoopTypePredicate`, `tf/noop_types.go:37`): all 13 emitters already implement it. Drop the
  tests at `tf/walker.go:676`, `tf/module.go:683`, `tf/noop_types.go:841`.
- `DiagCodeFor`, `DiagCodeForLeaf` (`DiagCodeProvider`, `LeafDiagCodeProvider`, `tf/emitter.go:441-449`): 10
  emitters implement them (`tf/diag_codes.go`). formatTransform, jsonSchema and classSerializerReg add `return ""`.
  Same output: `""` already means "no code" at every site (`tf/emitter.go:456`, `tf/walker.go:628`,
  `tf/module.go:656`). `ctx.DiagCodeFor` keeps a nil-emitter guard for the probe walkers above.
- `EmitCircularGuard` (`CircularGuardReactor`, `tf/walker.go:552`, tested at `:562`): parse, validate and
  validationErrors implement it. The other 10 panic: their ops are not `CircularGuarded`, so
  `cachegen/operations/demand.go:33` never arms them and `emitCircularGuard` (`tf/walker.go:531`) never runs.

### The gate (every step)

- Build base and branch: `go build -buildvcs=false -o <bin> ./cmd/mion` in `ts-go-runtypes`.
- In `packages/run-types`, run each with `<bin> compile --tsconfig tsconfig.json --emit-mode ts
--pattern-sample-count 0 --gen-dir <dir>`, then again with `tsconfig.fixedTuples.json`. `diff -r` must be empty.
  `--pattern-sample-count 0` stops unseeded pattern `mockSamples` re-rolling per build.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green, golden fixtures included.

## Tests

No new tests: the gate is the test, and new row tests come with the visitor contract test todo. Existing tests
change only in how they build an emitter; no row is dropped:

- Strict / union-keys emitters built in tests (15 sites): `tf/parse_union_test.go:270,284,376,624,632`,
  `tf/parse_object_test.go:145,579,580`, `tf/parse_strategies_test.go:63,168,275`,
  `tf/parse_recursive_test.go:207,208`, `tf/fixed_flip_test.go:61`. Build them from the row
  (`FamilyByKey("parseMutateStrict")`; every combination used has a row) or pass `FamilyOptions` to the helpers
  `compileParseWithEmitter` (`tf/parse_union_test.go:11`) and `compileParseStrategy`
  (`tf/parse_strategies_test.go:10`), which set it on the walker.
- `ownNonDataRule` (`tf/nondata_agreement_test.go:120-130`) type-switches on the deleted strict types: drop them.
- `tf/nondata_agreement_test.go:155` skips families that are not a `LeafDiagCodeProvider`. After step 3 every
  emitter is one: skip `formatTransform`, `jsonSchema`, `classSerializerReg` by key so the checked set is unchanged.
- `compiler/resolver/noop_predicate_test.go:215-229` passes each row's options to `NoopPredicateAgreement`.

## Docs

None, because no site page or example changes. The comments in `tf/validate_strict.go`, `tf/validate_union_keys.go`
and on the deleted interfaces are rewritten in the step that changes them.

## Out of scope

- Renaming `Emit` to `EmitVisitor`, defaulted kinds, second dispatch before the switch: a separate PR.
- The typed-wire walks and their `TypedWire` option: a separate PR, built after this one.
- `FamilyTag` string compares (`tf/walker.go:787,794,811,814,835,1101`, `tf/json_prepare_clone.go:303,321,542`,
  `tf/typed_wire.go:62,84,92`, `tf/json_restore_clone.go:123`, `tf/parse_union_group.go:14`). They pick TS
  annotations and signatures by family identity, like the signature tables keyed by tag; they are not emitter
  type tests. Moving them to options is its own cleanup.
- Type tests on format emitters (`formats.ParamValidator` at `tf/validate.go:127`, `tf/parse.go:97`;
  `formats.FormatTransformer` at `tf/formattransform.go:104`): a different interface, the `formats` package.
- Plain fields already on an emitter (`ParseEmitter.strategy`, `RemoveUnknownKeysEmitter.shared`) stay there.

## Done when

- No `.(...)` type assertion on `Walker.Emitter` or a family emitter remains in `tf/` source (format emitters
  excepted).
- The strict and union-keys emitter types and the `StrictUnknownKeys`, `UnionMemberKeys`, `depCallPather`
  interfaces are gone; modes are `FamilyOptions` set on the `Families` rows.
- `IsNoopType`, `DiagCodeFor`, `DiagCodeForLeaf`, `EmitCircularGuard` are `Emitter` methods.
- Generated output byte-identical to the base for both tsconfigs at every commit; Go tests green.
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched).
