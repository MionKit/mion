---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# Parse error: typed path / expected / got fields instead of a message string

## Intent

The parse error for wrong-shaped JSON (`packages/run-types/src/runtypes/parseError.ts`) carries its detail only as
message text: `rt-parse-validation-error: expected <type> at <path>, got <kind>`. Code reads it back with regexes
(`OWN_MESSAGE`, `SCRIPTC_SHAPE_ERROR`), tests match strings, and the path is a `$.a[0]` string. The detail should be
typed data, shaped like a validation error item (`RTValidationError`: `path: RTValidationErrorPathSegment[]`,
`expected`), so callers read fields, not text.

## Direction

- Still the one parse error, no new error class (owner's earlier decision). It gains typed fields, e.g.
  `{path?: RTValidationErrorPathSegment[]; expected?: string; got?: JsonKind}`, or one `RTValidationError`-like item.
  Each field stays optional: a failure without a path or kind leaves it out. Message text is built from the fields,
  for logs only.
- `atPath` builds the path as segments, prepending the parent's, with no message re-parsing and no module-level
  `last*` state if avoidable.
- Native: map scriptc's TypeError into the same fields once, at the typed `JSON.parse` boundary; that regex is the
  only text parsing left. Keep the raw error as `cause`.
- Must type statically under scriptc strict: no `any` / `unknown` fields, and strict pins must not rise.
- Router: decide whether the fail-fast `parse-error` should carry the typed detail in `errorData`, so rpc-client can
  build a `ValidationError` from it directly in `resolveServerParseError` (today it re-runs local validation to get
  `typeErrors`). The implementer weighs this, including what is safe to expose publicly.
- Update tests that match the message to assert fields; update the parse-errors guide page and example.

## Done when

Fields typed and populated on Node and native, with the same values for the same input; no message parsing outside
the scriptc boundary; strict pins do not rise; docs and examples updated; CI green.
