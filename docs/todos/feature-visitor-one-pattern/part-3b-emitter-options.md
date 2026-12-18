---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Visitor (giant switch), part 3b: emitter type tests become family options

Part 3b of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder: the pattern, the "Every part"
rules and the order live there).

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, about 20 files), but it changes the shared `Emitter`
interface (six new required methods) and adds one abstraction, `FamilyOptions`, with generated output byte-identical.

Final: `complex`, as planned: 22 files, the interface change and `FamilyOptions` as described.

## Problem

A family's walk picks a variant of its output by asking which Go type its emitter is, not by reading an option.
The umbrella rule: "A variant of the same output (strict, bare, fixed tuples) is an option field read inside a
`case`. ... Never a type test on the emitter."

- Yes/no modes ride marker types. `ValidateStrictEmitter{ValidateEmitter}` exists only so
  `ctx.walker.Emitter.(StrictUnknownKeys)` answers true; six such wrapper types, two marker interfaces.
  `keepsNestedNonData` asks `Emitter.(RemoveUnknownKeysEmitter)`; the parse dep-call path and the wire circular
  skeleton ask for unexported marker methods.
- Family behaviours are optional interfaces probed at run time (`Emitter.(NoopTypePredicate)`,
  `(DiagCodeProvider)`, `(LeafDiagCodeProvider)`, `(CircularGuardReactor)`) and one concrete-type test reaches a
  method only `RemoveUnknownKeysEmitter` has (`DiagLabelForLeaf`). A new family that forgets one gets a silent
  "no" instead of a compile error: the same hole a `default` branch leaves in a switch.

27 production sites, 2 test sites (umbrella count).

Preconditions: parts 1, 2 and 3a have merged. Part 1 put the rule line in `ts-go-runtypes/AGENTS.md`; part 2 left
`ctx.keepsNestedNonData()` inside `isStrippedUnionMember` for this part; part 3a renamed every `Emit` to
`EmitVisitor` and added `EmitConstraints` to the same interface this part extends.

## Context

- Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from `ab2f061`
  (no code change since `481433e`). Part 3a edits the same files first: confirm every line before editing.
- No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions" section.

### Todo check (against `cbad5f8`, after parts 2 and 3a)

Commits `7485aa2..cbad5f8` on `cachegen/`, `compiler/`, `docs/parse.md` are parts 2 and 3a. Every site below still
exists with the same shape; only lines moved. Current lines: `emitter.go` accessors `:180,190,201` (type tests
`:184,194,205`), `ctx.DiagCodeFor` `:451`; `walker.go` `CircularGuardReactor` `:565`, `emitCircularGuard` `:575`,
`refusesAllSkipped` `:637,641`, `dispatch` `:685,704`, `NewWalker` `:411`; `noop_types.go` `NoopTypePredicate` `:37`,
`NoopPredicateAgreement` `:909`; `parse.go` wrappers `:30-38`, `usesWireCircularSkeleton` `:68`; the 13 accessor
reads `parse.go:404`, `parse_union.go:27,335,337`, `typed_wire.go:921`, `typed_wire_union.go:12`,
`union_strip.go:36,73`, `validate.go:698`, `validate_strict.go:39`, `validationerrors.go:896,898`,
`wire_model.go:790`. `module.go` lines unchanged.

- Part 3a added in-place emitters `ParseEmitter{strategy: strategy, baseOnly: true}` (`parse_union_group.go:318`)
  and `RestoreFromJsonEmitter{}` (`json_restore_clone.go:74,93`): zero options, as today; case code reads modes
  through `ctx`, so nothing changes. `ParseEmitter.baseOnly` is a per-call field, not a family option.
- Nothing this part plans was done by an earlier part; parts 2 and 3a hand exactly this work here.
- Supervisor review added: one shared panic message for `EmitCircularGuard`; `lyingNoopEmitter` embeds a real
  emitter and overrides only what it lies about; `refusesAllSkipped` keeps the cheap `DiagCodeForLeaf` check before
  `ValueNonData`; `_RootThrowsWithItsOwnCode` skips only the `code == ""` assertion for the 3 families without
  root codes.

### The 27 sites today

Mode markers (13 reads through 3 accessors, plus the accessors' own type tests):

| Accessor (`tf/emitter.go`) | Type test | Read at |
| --- | --- | --- |
| `ChecksUnknownKeys` `:184` | `Emitter.(StrictUnknownKeys)` `:188` | `parse.go:387`, `parse_union.go:329`, `typed_wire.go:921`, `validate_strict.go:39`, `validationerrors.go:884` |
| `ChecksUnionMemberKeys` `:205` | `Emitter.(UnionMemberKeys)` `:209` | `parse_union.go:27,331`, `typed_wire_union.go:12`, `validate.go:692`, `validationerrors.go:886` |
| `keepsNestedNonData` `:194` | `Emitter.(RemoveUnknownKeysEmitter)` `:198` | `union_strip.go:35,72`, `wire_model.go:763` |

Markers: `StrictUnknownKeys` (`validate_strict.go:19`) on `ValidateStrictEmitter` `:24`,
`ValidationErrorsStrictEmitter` `:30`, `ParseStrictEmitter` (`parse.go:27`); `UnionMemberKeys`
(`validate_union_keys.go:18`) on `ValidateUnionKeysEmitter` `:23`, `ValidationErrorsUnionKeysEmitter` `:29`,
`ParseUnionKeysEmitter` (`parse.go:32`). No family has both. Each wrapper embeds its plain twin and adds nothing
but the marker method.

Direct type tests:

| Site | Test | Who passes it today |
| --- | --- | --- |
| `emitter.go:456` (`ctx.DiagCodeFor`) | `(DiagCodeProvider)` | all but formatTransform, jsonSchema, classSerializerReg |
| `walker.go:562` (`emitCircularGuard`) | `(CircularGuardReactor)` | validate, validationErrors, parse (+ their strict / unionKeys) |
| `walker.go:628` (`refusesAllSkipped`) | `(LeafDiagCodeProvider)` | as `DiagCodeProvider` |
| `walker.go:632` (`refusesAllSkipped`) | `(RemoveUnknownKeysEmitter)` | the 3 removeUnknownKeys families |
| `walker.go:676` (`dispatch`) | `(NoopTypePredicate)` | every family |
| `walker.go:695` (`dispatch`) | `(depCallPather)` (`parse_path.go:627`) | parse, restoreFromJsonMutate, restoreFromJsonClone, compactFromJson |
| `module.go:627` | `interface{ usesWireCircularSkeleton() bool }` (`parse.go:64`) | parse (compact strategy answers true) |
| `module.go:656` | `(LeafDiagCodeProvider)` | as above |
| `module.go:662` | `(RemoveUnknownKeysEmitter)` → `DiagLabelForLeaf` (`diag_codes.go:231`) | removeUnknownKeys |
| `module.go:683` | `(NoopTypePredicate)` | every family |
| `noop_types.go:841` (`NoopPredicateAgreement`) | `(NoopTypePredicate)` | every family |

Tests: `noop_types_test.go:543` (`TestNoopType_EveryFamilyHasPredicate`), `nondata_agreement_test.go:155`
(`TestNonDataAgreement_RootThrowsWithItsOwnCode` skips a family without `LeafDiagCodeProvider`).

### Facts the plan relies on (verified)

- Every walker that has an `Emitter` is built by `NewWalker` (`walker.go:397`), and nothing reassigns
  `Walker.Emitter` after. So options copied once in `NewWalker` are exactly what the type test read.
- Bare walkers have NO `Emitter`: the three probes in `walker.go:843,853,862`, `json_wire_type.go:34`, and test
  walkers (`wire_model_test.go`, `unique_key_test.go`, ...). Today every type test on a nil `Emitter` answers false,
  so they read "no mode, no diag code". Zero `FamilyOptions` gives the same answers. The probes only run for
  pjs / cj / rjs / cjr, whose options are zero or irrelevant to what they read (`ChecksUnionMemberKeys`,
  `keepsNestedNonData`). Probes stay bare: copying options into them is not this part's move.
- `ctx.DiagCodeFor` is reachable from bare walkers (`union_strip.go:135` through `wireUnionOf` on a probe). Calling
  a method on a nil `Emitter` panics, so it keeps a bare-walker guard (Plan, step 3).
- `RejectCircular` reaches only `CircularGuarded` operations: `operations/demand.go:33` normalizes the armed flag
  off every other op, `compiler/resolver/scan.go:1129` likewise, and JSON composites carry their own guard
  (`json_composite.go:113`). So `emitCircularGuard` only ever runs for validate, validationErrors and parse.
- `RemoveUnknownKeysEmitter.DiagLabelForLeaf` never returns `""` for a non-nil leaf (`diag_codes.go:231-245`), and
  `module.go:662` only asks it when its own `DiagCodeForLeaf` gave a code, which needs a non-nil leaf (`:213`).
- No emitter value is compared, used as a map key or printed with `%T` in production code; only `Emit` and
  `usesWireCircularSkeleton` use a named receiver on the folded types, and neither passes it on as an `Emitter`.
  Outside `tf/`, no Go file names a wrapper type or marker interface. Other families build `ValidateEmitter{}` in
  place (`parse.go:160`, `json_prepare.go:521`): zero options, as the plain type today.

### Decisions (each with its reason)

- **One `FamilyOptions` struct, carried by the emitter, copied once by the walker.** New required method
  `Emitter.FamilyOptions() FamilyOptions`; `NewWalker` stores it in an unexported `Walker.options`; the accessors
  read it. The emitter value stays the whole family, as today (`ParseEmitter{strategy: ...}`,
  `RemoveUnknownKeysEmitter{shared: ...}` already work this way), so a test walker built from an emitter gets the
  family's options with no extra argument.
  Rejected: an `Options` column on `FamilySpec` passed down through `CollectFamilyEntries` → `renderEntryWithDeps`
  → `NewWalker`. It splits one family across two values, needs plumbing through 8 `module.go` walker sites,
  `NoopPredicateAgreement` and about 15 test constructors, and a walker built from the emitter alone would silently
  lose its mode.
- **The six wrapper types fold into a field.** `ValidateEmitter`, `ValidationErrorsEmitter` and `ParseEmitter` gain
  `keyCheck keyCheckMode`; the rows in `families.go` say `ValidateEmitter{keyCheck: keyCheckAll}`. The two
  markers are exclusive, so one 3-value mode: `keyCheckNone`, `keyCheckAll` (`checkUnknowns`, fused key check at
  every object-ish node), `keyCheckUnionMembers` (`checkUnionUnknowns`, key check on union arms only).
  Rejected: keep the wrappers with an overriding `FamilyOptions()`: the type would still be the mode.
- **Accessors keep their names and call sites.** `ctx.ChecksUnknownKeys()`, `ctx.ChecksUnionMemberKeys()`,
  `ctx.keepsNestedNonData()` now read `ctx.walker.options`. The 13 reads above do not move, so part 3a's and part
  3c's case bodies are untouched.
- **Case code reads the mode through `ctx`, never `emitter.keyCheck`.** Emitters built in place inside another
  walk carry a zero `keyCheck` while the walk's family is strict: `ValidateEmitter{}` (`parse.go:160`,
  `json_prepare.go:521`) and part 3a's `ParseEmitter{strategy: strategy, baseOnly: true}` in `emitParseBase`. Only
  `FamilyOptions()` reads the field. A one-line comment on the field says so.
- **Fixed per-family facts are options too**, each set in that family's `FamilyOptions()`:
  `keepsNestedNonData` (removeUnknownKeys), `prefixesDepPath` (parse and the three restore decoders),
  `circularSkeleton skeletonForm` (`skeletonValue` zero, `skeletonWire`, `skeletonWireCompact`; parse only).
  `walker.go:632` reads `keepsNestedNonData`: it is the same rule (removeUnknownKeys keeps a value that holds
  non-data inside, so it never refuses an all-skipped node) and true for exactly the same 3 families.
- **Behaviours become required `Emitter` methods, every family answers explicitly.** `IsNoopType`, `DiagCodeFor`,
  `DiagCodeForLeaf`, `DiagLabelForLeaf`, `EmitCircularGuard`. The interfaces `NoopTypePredicate`,
  `DiagCodeProvider`, `LeafDiagCodeProvider`, `CircularGuardReactor`, `depCallPather` and the
  `usesWireCircularSkeleton` / `prefixesDepPath` / `ChecksUnknownKeys` / `ChecksUnionMemberKeys` marker methods are
  deleted. A family with nothing to say answers with today's "absent" value: `""` for the diag methods; for
  `EmitCircularGuard` a panic naming the reason, as the root-only families already panic in an unreachable
  `EmitDependencyCall` (`class_serializer_reg.go:43`, `json_schema_doc.go:78`).
  Rejected: an embedded `familyDefaults` struct supplying the "absent" answers. Shorter, but a new family that
  forgets a method silently gets the default: the `default`-branch hole the umbrella removes.
- **`DiagLabelForLeaf(leaf) string`, `""` = use the shared label.** Same convention as `DiagCodeForLeaf` (`""` keeps
  the silent skip). Safe by the fact above. Rejected: returning `(code, args)` from `DiagCodeForLeaf` (rewrites all
  13 signatures and makes `nil` args mean "default").

### What stays (not a family type test)

- `formats.LookupForRunType(rt)` results type-tested for `formats.ParamValidator` (`parse.go:97`, `validate.go:127`)
  and `formats.FormatTransformer` (`formattransform.go:104`): a format plugin's optional capability, not the walk's
  family and not a mode.
- `ownNonDataRule`'s type switch in `nondata_agreement_test.go:122`: a test oracle naming families by type; after
  the fold it lists `RemoveUnknownKeysEmitter` and `ValidateEmitter, ValidationErrorsEmitter`, which still match
  all 9 families it matches today.
- `ctx.TypedInput()` and the other `VariantOptions` reads: root-scoped variant options already (typed choice is
  part 3c's).

## Plan

Branch from `origin/main` with parts 1, 2 and 3a merged. No walk is renamed in this part, so there is no rename
commit. Each commit is green on `go -C ts-go-runtypes test ./pkg/cachegen/... ./pkg/compiler/...`; the
byte-identical gate runs after commits 1, 2 and 3.

### 1. `FamilyOptions` and the key-check mode (`refactor(typefunctions): key checks are a family option`)

- `tf/families.go`, below `FamilySpec`:

  ```go
  // FamilyOptions is what a family's walk reads to pick a variant of its output. The walker copies it once from
  // Emitter.FamilyOptions, so the root and every child entry of one family agree (unlike root-scoped VariantOptions).
  type FamilyOptions struct {
  	keyCheck           keyCheckMode
  	keepsNestedNonData bool
  	prefixesDepPath    bool
  	circularSkeleton   skeletonForm
  }

  type keyCheckMode int

  const (
  	keyCheckNone         keyCheckMode = iota
  	keyCheckAll                       // checkUnknowns: the fused key check at every object-ish node
  	keyCheckUnionMembers              // checkUnionUnknowns: a key check on union member arms only
  )

  type skeletonForm int

  const (
  	skeletonValue       skeletonForm = iota // the value's own shape
  	skeletonWire                            // the JSON wire shape (parse)
  	skeletonWireCompact                     // the compact positional wire (parse, compact strategy)
  )
  ```

  This commit fills `keyCheck` only; the other fields arrive in commit 2 (declare them there, not here, so no
  field is unused).
- `tf/emitter.go` `Emitter` (`:25`): add `FamilyOptions() FamilyOptions`. `tf/walker.go`: field
  `options FamilyOptions` on `Walker` (`:130`), set in `NewWalker` (`:397`) as `options: emitter.FamilyOptions()`.
- `FamilyOptions()` for all 13 emitters, grouped in `tf/families.go` under the table so one file shows every
  family's options: `ValidateEmitter`, `ValidationErrorsEmitter`, `ParseEmitter` return
  `FamilyOptions{keyCheck: e.keyCheck}`; the other 10 return `FamilyOptions{}`.
  `lyingNoopEmitter` (`noop_types_test.go:550`) returns `FamilyOptions{}`.
- Fold the wrappers: add `keyCheck keyCheckMode` to `ValidateEmitter` (`validate.go:30`), `ValidationErrorsEmitter`
  (`validationerrors.go:16`) and `ParseEmitter` (`parse.go:24`). Delete `StrictUnknownKeys`, `ValidateStrictEmitter`,
  `ValidationErrorsStrictEmitter` (`validate_strict.go:17-32`), `UnionMemberKeys`, `ValidateUnionKeysEmitter`,
  `ValidationErrorsUnionKeysEmitter` (`validate_union_keys.go:16-31`), `ParseStrictEmitter`,
  `ParseUnionKeysEmitter` (`parse.go:26-34`). The helpers in both files stay.
- `tf/families.go:55-68` rows: `validateStrict` → `ValidateEmitter{keyCheck: keyCheckAll}`,
  `validationErrorsStrict` → `ValidationErrorsEmitter{keyCheck: keyCheckAll}`, `validateUnionKeys` /
  `validationErrorsUnionKeys` → `keyCheckUnionMembers`; `parseCloneStrict` → `ParseEmitter{keyCheck: keyCheckAll}`,
  `parseCloneUnionKeys` → `ParseEmitter{keyCheck: keyCheckUnionMembers}`, `parseMutateStrict` →
  `ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckAll}`, and the same for `parseMutateUnionKeys`,
  `parseCompactUnionKeys`.
- Accessors (`emitter.go:184,205`): `return ctx.walker != nil && ctx.walker.options.keyCheck == keyCheckAll`
  (resp. `keyCheckUnionMembers`). Rewrite their comments: the verdict rides the family's options, which every child
  entry shares, so root and subtree agree. Drop the "That is why ... families rather than variants" pointer only if
  it names a deleted type; keep the reason.
- Tests, same commit: `fixed_flip_test.go:61`, `parse_object_test.go:145,579,580`, `parse_recursive_test.go:207,208`,
  `parse_strategies_test.go:63,168,275`, `parse_union_test.go:270,284,376,624,632` use the folded literals;
  `nondata_agreement_test.go:126` drops the four deleted names.

### 2. The fixed per-family facts (`refactor(typefunctions): family facts are options, not marker methods`)

- Add `keepsNestedNonData`, `prefixesDepPath`, `circularSkeleton` to `FamilyOptions`, and in `families.go`:
  removeUnknownKeys → `{keepsNestedNonData: true}`; `RestoreFromJsonEmitter`, `RestoreFromJsonCloneEmitter`,
  `CompactFromJsonEmitter` → `{prefixesDepPath: true}`; `ParseEmitter` →
  `{keyCheck: e.keyCheck, prefixesDepPath: true, circularSkeleton: skeletonWire}`, `skeletonWireCompact` when
  `e.strategy == parseStrategyCompact` (today's `parse.go:64-66`).
- `ctx.keepsNestedNonData()` (`emitter.go:194`): keep the nil guards, read `ctx.walker.options.keepsNestedNonData`.
- `walker.go:632`: `if w.options.keepsNestedNonData { return false }`; its comment says why (removeUnknownKeys
  keeps what holds non-data inside, so it never refuses an all-skipped node).
- `walker.go:695`: `if w.options.prefixesDepPath {`. Delete `depCallPather` and the four `prefixesDepPath()` methods
  (`parse_path.go:626-636`); keep their reasons as the comment on the `families.go` lines that set the option.
- `module.go:624-628`: `wireShape := walker.options.circularSkeleton != skeletonValue`,
  `compactWire := walker.options.circularSkeleton == skeletonWireCompact`. Delete `usesWireCircularSkeleton`
  (`parse.go:64`). `buildCircularSkeleton`'s signature is unchanged.

### 3. Behaviours become required methods (`refactor(typefunctions): every family answers each emitter hook`)

- `Emitter` gains `IsNoopType`, `DiagCodeFor`, `DiagCodeForLeaf`, `DiagLabelForLeaf(leaf *reflection.RunType)
  string`, `EmitCircularGuard`, each with the doc comment its deleted interface carried (`noop_types.go:25-36`
  moves onto `IsNoopType`). Delete `NoopTypePredicate` (`noop_types.go:37`), `DiagCodeProvider`,
  `LeafDiagCodeProvider` (`emitter.go:441-449`), `CircularGuardReactor` (`walker.go:552`).
- New answers, one line each, no behaviour change:
  - `DiagCodeFor` / `DiagCodeForLeaf` → `""` for `FormatTransformEmitter`, `JsonSchemaDocEmitter`,
    `ClassSerializerRegEmitter`, in `diag_codes.go` beside the others (that file's rule: one edit per emitter).
  - `DiagLabelForLeaf` → `""` for the 12 families other than removeUnknownKeys, also in `diag_codes.go`; the
    removeUnknownKeys one (`:231`) keeps its body and documents `""` as "use the shared label".
  - `EmitCircularGuard` for the 10 unguarded families (prepareForJson, restoreFromJson, prepareForJsonClone,
    restoreFromJsonClone, compactForJson, compactFromJson, removeUnknownKeys, formatTransform, jsonSchema,
    classSerializerReg) → `panic("typefns: <family> has no circular guard: rejectCircularRefs arms only
    CircularGuarded operations")`, next to each family's `EmitDependencyCall`.
  - `lyingNoopEmitter`: `""` for the three diag methods, the panic for `EmitCircularGuard`.
- Call sites:
  - `emitter.go:456` `ctx.DiagCodeFor`: `if ctx.walker.Emitter == nil { return "" }` with the comment "a bare probe
    walker belongs to no family and reports nothing", then `return ctx.walker.Emitter.DiagCodeFor(slot)`.
  - `walker.go:562` `emitCircularGuard`: drop the test, call `w.Emitter.EmitCircularGuard` (reached only when
    `RejectCircular`, see Context).
  - `walker.go:627-635` `refusesAllSkipped`: keep the kind gate, then `keepsNestedNonData` (step 2), then the
    `ValueNonData` check, then `w.Emitter.DiagCodeForLeaf(rt, w.resolveRef) != ""`. Same order of pure checks.
  - `walker.go:676` and `module.go:683`: call `IsNoopType` directly (`else if` becomes `else`).
  - `module.go:656`: `if code := emitter.DiagCodeForLeaf(diagLeaf, walker.resolveRef); code != "" {`.
  - `module.go:662`: compute `label := ""`, set `label = emitter.DiagLabelForLeaf(diagLeaf)` only when
    `diagCode != diagnostics.CodeUnsupportedLeafNoCode`; `if label != "" { diagArgs = []string{label} } else if`
    the all-skipped branch as today.
  - `noop_types.go:841` `NoopPredicateAgreement`: drop `hasPredicate`; `comparable` is false only for a nil `rt` or
    `!emitter.Supports(rt)`. Update its comment ("when the emitter has no predicate" goes).
- Tests, same commit:
  - Delete `TestNoopType_EveryFamilyHasPredicate` (`noop_types_test.go:540-547`): the compiler now proves it.
  - `nondata_agreement_test.go:155`: replace the type test with a skip set
    `noRootCodes := map[string]bool{"formatTransform": true, "jsonSchema": true, "classSerializerReg": true}`
    (comment: their `DiagCodeForLeaf` answers `""`), and call `spec.Emitter.DiagCodeForLeaf` at `:176`. The same
    families run as today.

### 4. Comments and docs (`docs(typefunctions): families read options, never their emitter's type`)

- `emitter.go:23-25` `Emitter` doc: a new family is one file with one Emitter struct, its `EmitVisitor` switch,
  one row in `Families` and its `FamilyOptions`; every hook is required, so a missing one fails to compile.
- File headers `validate_strict.go:5-14` and `validate_union_keys.go:5-14`: the fused / union-scoped families are a
  `keyCheck` option on the plain emitters (`families.go`), read through `ctx.ChecksUnknownKeys()` /
  `ctx.ChecksUnionMemberKeys()`. Keep every reason (FAMILY not variant, root-scoped variants, guard order, the
  array-at-object-node note); drop "embeds its plain twin" and the marker names.
- `parse.go:23` `ParseEmitter` doc gains the `keyCheck` field.
- Sweep: finds nothing outside this feature's todo folder once `docs/parse.md:79` is fixed (Docs). `\b` keeps
  the accessors `ChecksUnknownKeys` / `ChecksUnionMemberKeys` out of it: they stay.

  ```sh
  rg -n '\b(StrictUnknownKeys|UnionMemberKeys|ValidateStrictEmitter|ValidationErrorsStrictEmitter|ValidateUnionKeysEmitter|ValidationErrorsUnionKeysEmitter|ParseStrictEmitter|ParseUnionKeysEmitter|NoopTypePredicate|DiagCodeProvider|LeafDiagCodeProvider|CircularGuardReactor|depCallPather|usesWireCircularSkeleton)\b' \
    ts-go-runtypes docs .agents --glob '!docs/done/**' --glob '!**/third_party/**'
  ```
- Then the simplify-docs commit and the simplify-comments commit (`implement-todo` runs both).

## What shipped

As planned, with these differences:

- `EmitCircularGuard` for the 10 unguarded families: one-line methods grouped just above `emitCircularGuard` in
  `tf/walker.go`, all panicking with one shared `noCircularGuard` message, not one copy beside each
  `EmitDependencyCall`.
- The `""` answers for `DiagCodeFor`, `DiagCodeForLeaf`, `DiagLabelForLeaf` are one-liners at the end of
  `tf/diag_codes.go`.
- `refusesAllSkipped` keeps the base order: `keepsNestedNonData`, then `ValueNonData`, then `DiagCodeForLeaf`. Asking
  `DiagCodeForLeaf` first was tried: for the code-bearing families it runs `ValueNonData` itself, so every object,
  union and class node paid two graph walks instead of one.
- The circular skeleton is two flags, `wireSkeleton` and `compactWireSkeleton` (the two bools `buildCircularSkeleton`
  takes), not a 3-value `skeletonForm`: it is set in one place and read in one, and the enum cost about 10 lines.
- `module.go` asks `DiagLabelForLeaf` in the same `if` as the code check: it is pure and `""` for every family but
  removeUnknownKeys.
- New `TestParsePaths_RestoreDepCallsPrefixThePath` pins `prefixesDepPath` for restoreFromJsonMutate and
  compactFromJson, which no test pinned (it fails with the option dropped).
- `lyingNoopEmitter` embeds `FormatTransformEmitter` and overrides only `EmitVisitor`, `IsNoopType`, `Finalize`.
- `_RootThrowsWithItsOwnCode` runs every family; the `noRootCodes` set skips only the root-code assertions for
  formatTransform, jsonSchema, classSerializerReg (the "falls to the no-code fallback" check now covers them too).
- The deleted wrapper types' doc facts (validationErrorsStrict's per-key `never` errors, union-keys' single `union`
  error) moved into the `validate_strict.go` / `validate_union_keys.go` headers in commit 1.
- `prefixesDepPath` is now the option field's name, so the sweep drops it.
- The bare-walker guard in `ctx.DiagCodeFor` is pinned by `TestWireTypeGens_PrintsOrRefusesEachKind` and
  `resolver.TestNestedDiagCorpus/symbol` (both panic without it).
- Break-on-purpose results: `validateStrict` at `keyCheckNone` fails `TestCheckUnknowns_*`; removeUnknownKeys without
  `keepsNestedNonData` fails `TestNestedThrow_RemoveUnknownKeysUnionThroughValidate_*`; parse without
  `prefixesDepPath` fails `TestParsePaths_TypedThrowSitesCarryPathAndGot` and
  `TestParseEmitter_DirectDependencyCall_SelfRecursive`.

## Tests

No new row tests (umbrella). Every existing row keeps running.

- Must stay green unchanged: `compiler/resolver/check_unknowns_test.go`, `check_union_unknowns_test.go`,
  `remove_unknown_keys_rules_test.go`, `nested_throw_report_test.go` (removeUnknownKeys refusal labels from
  `DiagLabelForLeaf`), `noop_predicate_test.go:193` `TestNoopPredicate_SoundAgainstEmitters`,
  `tf/noop_types_test.go` `TestNoopVerdict_TripwireDemotesLyingPredicate`, `tf/parse_recursive_test.go` (wire
  skeleton), `tf/parse_strategies_test.go:293` (compact skeleton), `tf/module_disk_strict_test.go`,
  `tf/nondata_agreement_test.go:133` `TestNonDataAgreement_EveryKindHasARow` and `_RootThrowsWithItsOwnCode`, and
  the umbrella's whole row-test list.
- Break on purpose once each, watch a test fail, restore: set the `validateStrict` row to `keyCheckNone`
  (`TestCheckUnknowns_*` fails); set removeUnknownKeys' `keepsNestedNonData` to false
  (`remove_unknown_keys_rules_test.go` fails); drop `prefixesDepPath` from `ParseEmitter` (`tf/parse_path_test.go` or
  `tf/parse_recursive_test.go` fails on the missing `utl.atPath` wrap).
- Full gate: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` (golden fixtures included), `pnpm run lint`, then
  `pnpm test` on a bootstrapped host (the JS `checkUnknowns` / `checkUnionUnknowns` / `rejectCircularRefs` suites
  run the folded families).
- Byte-identical gate, as the umbrella's "Every part" bullet: build base (`origin/main` at the branch point) and
  branch with `go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`; in `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` of each pair is empty. The gen dir holds the alwaysThrow diag args, so it
  also pins the `DiagLabelForLeaf` change.

## Docs

No website page, no CHANGELOG entry, no agent-doc change: the rule line "Never a type test on the emitter" is
already in `ts-go-runtypes/AGENTS.md` (part 1), and no agent doc names a deleted type.

- `docs/parse.md:79`: "register each `parse*` family backed by `ParseEmitter` / `ParseStrictEmitter` /
  `ParseUnionKeysEmitter`" → "backed by `ParseEmitter` (`strategy` and `keyCheck` fields)".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor with no new behaviour; the byte-identical gate is the oracle.

## Out of scope

- `Emit` → `EmitVisitor`, the `EmitConstraints` step, the second dispatches folded into cases
  (`sharedValueSlot` in removeUnknownKeys, `tryInlineLeafValidateCheck`, `emitParseBase`): part 3a.
- The typed-wire parse and restore visitors, the `if ctx.TypedInput()` choice before the switch, the walker-stack
  pokes in `compileTypedWireParseChild` / `emitTypedWireLooseFallback`: part 3c. The accessor reads at
  `typed_wire.go:921` and `typed_wire_union.go:12` stay as they are here and move with their walks there.
- The check walks and `reflection.CheckWalk`: part 2 (merged before this part). They keep calling
  `isStrippedUnionMember`, which now reads the option.
- `convert`, `schemadoc`, `jsonsize`, drizzle walks: part 4. TS walks: parts 5a, 5b. `typeprint`: part 6.
- New row tests, `//mion:visitor` labels: the visitor contract test todo named in the umbrella's `## Problem`.
- The nine family-tag string checks (`w.FamilyTag == "pjs"` and the like) that pick how loosely the TS output is
  typed: `walker.go:787,794,811,815,835` (`useLooseInner`, `typedEncode`), `json_prepare_clone.go:542`,
  `typed_wire.go:62`. Not type tests and not this feature's 3b work (owner decision): they get their own
  guidelines todo.

## Done when

- `Emitter` has `FamilyOptions`, `IsNoopType`, `DiagCodeFor`, `DiagCodeForLeaf`, `DiagLabelForLeaf`,
  `EmitCircularGuard`, and every family implements each; the six wrapper types, the two marker interfaces,
  `NoopTypePredicate`, `DiagCodeProvider`, `LeafDiagCodeProvider`, `CircularGuardReactor`, `depCallPather` and
  `usesWireCircularSkeleton` are gone, with no trace in comments or docs (sweep in Plan, step 4).
- No production code type-tests a family `Emitter`: in `tf/`, the only `.(` assertions on an emitter value are the
  three `formats` plugin lookups (`parse.go:97`, `validate.go:127`, `formattransform.go:104`).
- `families.go` shows each family's options: the `keyCheck` field in the table, the fixed facts in its
  `FamilyOptions()`.
- The three break-on-purpose checks failed and were restored; byte-identical gate empty on both tsconfigs;
  `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint` and `pnpm test` green on a bootstrapped host.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
