---
type: feature
spec: guidelines
status: ready
created: 2026-12-10
---

# Integrate Format Transforms into RunTypes `parse`

## Intent

`createParseFn` / `parse*` decodes wire JSON and validates the value in a single pass, but never applies declared format transforms (`trim`, `lowercase`, `uppercase`, `capitalize`, `replace`, `replaceAll`, `stripSeparators` under a format's `transform` key).

In mion RPC, `sanitizeParams` runs `formatTransform` after decode and before validation so inputs like `"  Alice@Example.COM  "` are normalized before checking constraints such as `Email` or `minLength`. Because `parse` validates before returning, routes and standalone callers that use format transforms cannot use single-pass `parse` and must fall back to separate `decode` -> `formatTransform` -> `validate` walks.

## Direction

The implementer will design the exact option/family shape and plan the details. Verified pointers:

- `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go` (`ParseEmitter`, `emitFormatValidateCheck` at line 83): fused decode + validate emitter; string format transforms would run on each string leaf after the wire `typeof v === 'string'` check and before the format constraint check.
- `ts-go-runtypes/pkg/cachegen/typefunctions/formattransform.go` (`nodeFormatTransform` at line 94) and `ts-go-runtypes/pkg/cachegen/typefunctions/formats/transform.go`: shared `FormatTransformer.EmitFormatTransform` helpers already emit the inline JS rewrite expressions.
- `ts-go-runtypes/pkg/cachegen/operations/operations.go` and `packages/run-types/src/createRTFunctions.ts:185-196, 334-340, 383-389`: `ParseOptions`, `createParseFn`, and `createJsonParseFn` (decide whether transform support is a `ParseOptions` flag, e.g. `transform?: boolean` / `sanitize?: boolean`, and whether it uses a variant axis or dedicated family keys).
- `packages/rpc-router/src/dispatch.ts:286-310`: once `parse` supports transforms, remove the separate `decode` -> `formatTransform` -> `validate` fallback for `sanitizeParams: true` routes so they run single-pass `parse` too.
- Watch out for:
  - Non-string inputs must fail with `utl.invalid(...)` (never crash calling `.trim()` on a number).
  - `clone` vs `mutate` vs `compact` semantics (including union arms: a failed union probe must not mutate the input before trying the next arm).
  - Both `getRunTypeId` / marker call shapes (static `createParseFn<T>()` and reflection `createParseFn(val)`) must have paired Go and JS tests, plus reference-oracle fuzz parity against `restoreFromJson` -> `formatTransform` -> `validate`.

## Docs

- `container/website/content/02.runtypes/02.guide/05.parse.md`, existing section "Parse Options": document the new transform option and its default (`false`).
- `container/website/content/01.rpc/02.server/06.validation.md`, existing section "Sanitizing Params": update if the router pipeline description changes once `sanitizeParams` runs inside `parse`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `createParseFn` and `createJsonParseFn` support applying declared format transforms before validation (opt-in, off by default) across `clone`, `mutate`, and `compact` (including unions and `scriptc` native mode if applicable).
- mion RPC routes with `sanitizeParams: true` use single-pass `parse` instead of falling back to `decode` -> `formatTransform` -> `validate`.
- Paired static + reflection Go and JS tests, fuzz parity tests against `restoreFromJson` -> `formatTransform` -> `validate`, `pnpm run lint`, and `pnpm run check-format` pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each committed on its own.
