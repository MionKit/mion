---
name: add-diagnostic
description: Checklist for a new or changed diagnostic or emit arm. Use before editing diagnostics/ or typefunctions/.
---

# add-diagnostic

Use [the tool mapping](../TOOLS.md) for assistant-specific calls and fallbacks.

Goal: the diagnostic reaches every nested position and the right call site.
Every bug here built clean, then failed: a runtime throw with no build error, a member dropped with no note,
a note on a call site whose function never runs that code. Cause: a rule written for a type's root, or one emit path,
never tried one level deeper.

Work in order: each step names the check that fails when skipped. New rule no check covers → add the check.

## 1. Pick the name, Scope and Level

- **Name**: the code IS a readable kebab-case name: area prefix of its page section
  (`areas` in `pkg/diagnostics/catalog.go`), then what went wrong: `validate-symbol-root`,
  `rpc-handler-throws`. Never a short code like `ABC123`. A shipped name never changes.
  `Register` panics on a name that is not kebab-case or has no known area.
- **Row**: one `Definition` passed to `Register` in a `codes_*.go` file, its text inline. A code mion has already
  panics unless the row sets `Replace` (and `Replace` on an absent code panics). `Owner` stays `""` for mion's own
  codes: only those reach the generated catalog, an extension's ride its binary's `capabilities` op.
- **Scope** (`pkg/diagnostics/catalog.go`): `ScopeRoot` only when the SAME trigger one level deeper is a different
  code (a root code vs its child-position drop). Anything else is `ScopeGraph`. `Register` panics without one.
- **Level**: ask the two questions in [diagnostics/AGENTS.md](../../../ts-go-runtypes/pkg/diagnostics/AGENTS.md)
  (is code produced? is the fix a change at the reported site?). A function that always throws is never a warning:
  `LevelDevError` when the user's code at the site causes it, `LevelRuntimeError` when setup or a dependency does.
- A new prefix goes in the `areas` list (`RegisterArea` for an extension) and needs a subsystem row in
  `scripts/core/gen-diagnostics-catalog.mjs`, then `pnpm miondevx core codegen all`.
  A new family goes in `familyLabels` (`RegisterFamily` for an extension).

## 2. Write the prose with both examples

In the code's row: `Headline` (`Register` derives `Slots` from it), `Summary`, `Fix`, `Example`, + for
`ScopeGraph` a `NestedExample` (same trigger one object deeper). `Register` panics without `Headline` or `Summary`.
`TestDiagExamples_TriggerTheirCode` + `TestDiagExamples_TriggerAtDepth` run both in a real scan.

## 3. Decide "is it data?" in one place

- What counts as data is `reflection.NonDataOf` (`pkg/reflection/nondata.go`), the Go mirror of `DataOnly<T>`.
  Never test kinds by hand (`Kind == KindFunction`, a symbol flag, a call-signature scan) in an emitter or a shortcut:
  call `isStrippedUnionMember` / `isCallableValue` / `nonDataOf`.
- Two questions, two helpers. Is this MEMBER entry a method or call signature (an object's own member shape)?
  `isMethodMember(kind)`. Is this VALUE (a property's child, an index-signature value, a union member) data?
  The `NonDataOf` helpers above, since only they see a callable interface or a Promise.
- A new non-data shape goes into `NonDataOf` AND `dataOnly.ts`, together. Then run `pnpm miondevx core fuzz nondata`:
  its D4 rule (`packages/run-types/test/fuzz/type/dataOnlyOracle.ts`) fails when the two disagree on a random type.
- `TestFamilyEmitters_EveryKindHasARow` (`cachegen/typefunctions/family_grid_test.go`) fails when a kind has no root
  or row; `TestNonDataAgreement_*` when a family's root disagrees with `NonDataOf`.

## 4. Emit through the walker, and only there

- Report with `ctx.EmitDiagnosticSlot` / `walker.EmitDiagnostic`. A walk reports at the sites that NAMED its type;
  `ReportReachedFindings` (`cachegen/typefunctions/module.go`) carries the finding to every site whose function calls
  the entry, across families. Never append to the sink with sites from `ProvenanceSites`: the type graph reaches
  entries a function never runs.
- A family that takes its verdict from another family's entry (validationErrors from validate) names it in its
  `VerdictFrom` field (`cachegen/operations/operations.go`); `adoptsFindingsOf` is built from it, and
  `TestVerdictFrom_MatchesTheUnionDelegate` fails when the emitter calls a different entry.

## 5. No silent fallback

- An arm that cannot compile returns `CodeNS` → the entry renders an alwaysThrow with a root code. Never return empty
  code for a value you did not handle: that ships an identity (for `validate`, "accept everything").
- A property drops a value ONLY through `strippedPropertyDrop` / `indexSignatureValueDrop`, which emit the note.
- No "absorb and carry on" path. Failing kind, no code → throws `internal-kind-not-compilable` (internal bug, file it).

## 6. Keep every shortcut in step with the emitter

The noop, JSON-compat and safe-to-share predicates (`noop_types.go`, `json_compat.go`, `extraProofVisitor`) decide
"no work needed" WITHOUT walking. When one says yes, the child is never compiled.

- A kind the emitter refuses must answer "no" there too (for non-data, the walk's front door `CheckWalk` does this).
- A child the noop gate skips is still rendered for its findings (`elided` list in `module.go`): keep new gates there.
- The runtime tripwire `noop-predicate mismatch` on stderr means a predicate and an emitter disagree: fix the arm.
- A new or changed arm gets its row: `TestNoopPredicates_EveryKindHasARow` (noop, key guard) or
  `TestJsonChecks_EveryKindHasARow` (JSON-compat, extra-proof, accepts-null), both in `cachegen/typefunctions`.

## 7. Add it to the grid

`TestNestedDiagCorpus` (`compiler/resolver/nested_diag_corpus_test.go`) puts every trigger at every position, inline
and named, under every family and both inline modes (the value call shape only with `MION_DIAG_GRID_FULL=1`, which
main pushes and the release gate set), and checks: a throw is reported, a reported throw exists, inline
and named agree, non-data is never dropped silently, the build pass equals the dev scan.

- A new non-data shape gets a row in `corpusTriggers`; a new family, a row in `corpusFamilies`. The two
  `TestNestedDiagCorpus_Covers*` gates fail until you do.
- A test that maps a call site to its diagnostics' line reads `Site.pos` as a UTF-8 BYTE offset and breaks lines where
  TypeScript does (`\r\n`, `\r`, `\n`, U+2028, U+2029); `typeFuzzHarness.ts` is the one that does today.
- Pin the specific case with a paired test too (static `createX<T>()` and value `createX(value)`), per the Marker test
  coverage rule.

## 8. Before you finish

- `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, then `pnpm run check:builds` and `pnpm test`.
- A changed disk-cache payload bumps `diskcache.FormatVersion` and the version `cache-disk.test.ts` pins.
