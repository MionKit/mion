---
type: chore
spec: guidelines
status: ready
created: 2026-12-09
---

# Deduplicate shared-shape format arms in `parse` union codegen

## Intent

When an undiscriminated union contains multiple arms that share the exact same base shape and wire types and differ
only by `TF.*` format constraints (for example `{ age: TF.Number<{ gt: 18 }> } | { age: TF.Number<{ gt: 21 }> }` or
`TF.Email | TF.UUID`), `parse_union.go` currently emits a separate `try { ... } catch` arm for each member,
re-checking the object/primitive type, re-running wire transforms (`new Date`, `BigInt`), and cloning the object
repeatedly. Group arms that share the same structural/wire shape so base validation, wire decoding, and object
cloning run once, followed by a single disjunction over the format checks (`if (!(fmt1 || fmt2)) throw ...`).

## Why

- **Smaller, faster generated code (especially in `scriptc`):** removes `try/catch` blocks, duplicate `typeof` /
  object guards, duplicate `Date`/`BigInt` conversions, and wasted object allocations when an earlier arm fails a
  format check.
- **Exact oracle parity:** when grouping is restricted to arms with identical keys, optionality, base wire types,
  and no custom `overrideParse`, valid outputs, `rt-parse-validation-error` throws, and decode throws (`Invalid URL`,
  unsafe keys) remain 100% identical to `restoreFromJson + validate`.

## Direction

- Inspect `ts-go-runtypes/pkg/cachegen/typefunctions/parse_union.go` (and `parse.go` / `formats/`).
- Define a canonical **base-shape key** (stripping `FormatAnnotation` / `Contains` / `PatternProps` / `PropNames`
  post-constraints while preserving exact structural shape, property names, optionality, base wire types, and
  exclusions for `overrideParse` or class serializers).
- When two or more arms in an undiscriminated union share the same base-shape key:
  1. Emit the base-type validation, wire transforms, and single-pass clone (preserving `T_<id>` typing in
     `emitMode: 'ts'`) once.
  2. Emit a single combined post-constraint check (`if (!(arm1Checks || arm2Checks)) throw utl.invalid('union');`)
     with no `try/catch` around the grouped arms.
- Arms that do not share a base shape (or carry `overrideParse`, different key sets/optionality, or different base
  wire types) stay on the existing per-arm union path.
- Preserve byte-identical stripped JS parity (`JsText` vs `emitMode: 'both'`), `checkUnknowns`, and
  `checkUnionUnknowns` behavior.

## Tests

- Go unit tests in `ts-go-runtypes/pkg/cachegen/typefunctions/parse_union_test.go`:
  - Shared-shape scalar format unions (`TF.Email | TF.UUID`, `TF.Number<{gt: 18}> | TF.Number<{gt: 21}>`) emit one
    base check + combined format check with no `try/catch`.
  - Shared-shape object format unions (`{ age: TF.Number<{gt: 18}> } | { age: TF.Number<{gt: 21}> }`) emit one
    object check/clone + combined format check.
  - Mixed unions (some shared-shape arms + distinct arms, or arms with `overrideParse` / different optionality) fall
    back cleanly without mis-grouping.
  - Strip parity (`JsText` matches `both`) and `emitMode: 'ts'` type-check cleanly.
- JS tests: run `packages/run-types/test/suites/parse/Union.test.ts`, `parseFuzz.integration.test.ts`,
  `compile-cli-ts.test.ts`, and `pnpm miondevx core scriptc-suites --suite parse/Union`.

## Out of scope

- Changing wire formats (`[-1, merged]` vs `[idx, value]`) or `validate` / `getValidationErrors` union emitters.
- Public API or documentation changes (internal codegen optimization).

## Done when

- Shared-shape format arms in `parse` unions emit one base validate/decode/clone pass + combined format predicate
  with no duplicate `try/catch`.
- `parseFuzz`, `parse/Union`, `compile-cli-ts`, `scriptc-suites`, Go tests, `pnpm run lint`, and
  `pnpm run check-format` are green.
- `comments-simplifier` pass committed on touched source files.
