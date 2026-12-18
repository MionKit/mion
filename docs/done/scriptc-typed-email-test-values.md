---
type: fix
spec: guidelines
size: small
status: done
created: 2026-12-16
---

# scriptc: typed `TF.Email` test values build and run on the strict lane

## Outcome

Done without waiting on scriptc: `mion compile` now strips format brands from user code before scriptc reads it.
The strict-lane case, the dropped pins and the guide rows shipped with that change. Bug 2 stays open upstream.

## Size

Small: one strict-lane test plus the test fixtures typed with a tuple-param brand; the blocker is upstream.

## Intent

Generated `T_<id>` modules print plain types on every target (no format brand, no user metadata), a mion rule
with no link to the scriptc registry, so generated code never holds a brand scriptc 0.5.1 cannot compile, and
marking bug 2 fixed changes no generated type. Test code still holds brands. A typed `TF.Email` value in a
test's own code fails the strict build: `const email: TF.Email = ...` gives SC2006 on `Email<{}>`,
`TF.Email[]` gives SC2009, and so does every factory type over it (`JsonEncoderFn<Email<{}>>`,
`TypedValidateFn<Email<{}>>`, `JsonParseFn<Email<{}>[], ...>`). This is scriptc bug 2
`tuple-branded-string-members`: `TF.Email` carries a `mockSamples` tuple parameter.

Brand and metadata types stay as they are (owner, 2026-12-16): no scriptc-only brand spelling, no `#brands` import.

## Direction

- Blocked until a scriptc release fixes bug 2. Then bump the scriptc pin and mark the registry entry fixed.
- Add a strict-lane case in `packages/run-types/test/features/scriptcStrictFastPath.test.ts`: `TF.Email` and
  `TF.Email[]` round-trip (encode, decode, parse) and validate typed, on the static `<T>()` and reflection (val) forms.
  Drop the bug-2 note on its `Member` interface and give `Member.handle` a real format such as `TF.Lowercase`.
- Remove every skip and pin that cites bug 2 or a branded tuple format: the `scriptc` skips in
  `packages/run-types/test/suites/format-serialization/Realworld.ts`, and the whole-suite `noCompileReason` of
  `features/jsonSchemaDocSuite` and `features/standardSchemaSuite` in `scripts/core/scriptc-suites.mjs` where the
  build now passes. Lower each count to what still holds.
- The implementer plans the details.

## Docs

The scriptc guide page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`): drop the bug-2 row of
"Waiting on scriptc Fixes" and the `TypeFormat` brands line of the strict-build limits.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `TF.Email` and `TF.Email[]` build and run under `--target scriptc --strict --tier static-only` on both forms.
- No case is skipped or pinned for bug 2; no count is above what it was before.
- No behaviour or wire change on Node.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
