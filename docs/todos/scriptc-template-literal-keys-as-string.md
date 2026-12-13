---
type: feature
spec: guidelines
status: ready
created: 2026-12-13
---

# Template-literal record keys print as `string` in typed output

## Intent

scriptc does not compile a record keyed by a template literal under `--strict` (SC2006, registry entry
`template-keyed-record`), so mion keeps the JSON and unknown-keys fns of such types untyped under scriptc
(`LooseTemplateKeyedRecords`: `json_composite.go`, `kinds.go` `hasTemplateKeyedIndexSig`).

A JSON key is always a string: the template pattern is a validation rule, not part of the wire shape. Print
template-literal keys as `string` so these fns become typed and static, and the loose workaround goes away.

Example: ``Record<`user_${number}`, V>`` gets the wire type `Record<string, V>`.

## Direction

- First, a repro in a scratch dir with the pinned scriptc: find out whether SC2006 rejects the type wherever it
  appears or only some operations on it (keyed read, write, `for...in`).
  - If the type itself is refused, user code declaring it can't build strict whatever mion emits. Say so in the PR,
    and file the scriptc-side limit for upstream.
- W_ (every typed target, same text): a template-literal index signature key prints as `string`. This is
  target-independent and follows wire-shape-model (types follow the produced wire).
- T_ under scriptc: widen the key to `string` the same way. User type → widened is a widening; after
  validation, the way back is one checked cast at the boundary.
- Validation keeps checking the key pattern at run time, unchanged.
- Remove `LooseTemplateKeyedRecords` and the `template-keyed-record` registry entry if the repro allows it.
  Otherwise narrow it to what still fails, with the repro under the registry's testdata.
- Template literals as value types (not keys) are out of scope unless the repro shows they fail too.
- Plain JS output stays byte-identical.

## Done when

- Template-keyed records build with `scriptc build --strict --tier static-only`: no untyped fn, no any/unknown.
- Go tests for the W_/T_ text; a Vitest round trip that includes a key the pattern rejects.
- Strict pins only go down.
- Simplify-docs and simplify-comments passes, each its own commit.
