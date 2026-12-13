---
type: feature
spec: guidelines
status: done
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

## Plan: template keys print as string (approved 2026-12-13)

Mode: automatic.

Repro (scriptc 0.5.1, `--strict --tier static-only`): `` Record<`id_${string}`, V> `` is refused as a type (SC2006)
wherever it appears: an unused parameter, a keyed read, `for...in`, the interface form. User code holding such a value
never builds strict, whatever mion emits (SC2009 on `JsonEncoderFn<Ids>` and the like). A template literal as a value
type compiles. `Record<string, V>` compiles with keyed reads, writes and `for...in`. In tsc the two record types are
assignable both ways; only indexing the template one with a string key fails (TS7053).

1. W_ and T_ (one `typeprint.Shape` helper, used by `CloneWireTypeGen` and `dataOnlyGen`): a template-literal index key
   prints as `string`, in every typed target. Keys sharing `string` print one signature, its value the union of the
   index values and the declared fields' values (TS checks each field against it).
2. Remove `LooseTemplateKeyedRecords` and its callers (kinds.go, walker.go, json_composite.go, json_prepare_clone.go,
   json_restore_clone.go).
3. Registry entry `template-keyed-record`: no capability, scope `scriptc`, for the user-code limit only. Its repro stays.
   Guide row split from the mixed-index row.
4. Plain JS byte-identical in all 4 modes (js, ts, ts+fixedTuples, scriptc; `--pattern-sample-count 0`).
5. Tests: Go W_/T_ text, typed bodies; Vitest round trip with a rejected key; strict scriptc suite whose pin holds
   only the user-side findings.

## What shipped

- As planned, with two differences from the Direction above:
  - T_ widens in every typed target, not only under scriptc. tsc cannot index the template type by a `for...in` key
    either, and the two record types are assignable both ways, so no cast at the boundary is needed and no target
    capability stays. W_ and T_ then print the same text.
  - An object with declared fields and a template key (`{id: string; [k: `d_${string}`]: Date}`) widens to
    `{id: string; [key: string]: Date | string}`: TS checks each field against the string signature, so an optional
    field adds `undefined` to the union too. The widened
    type is looser than the user's; validation still checks the key pattern and the value types at run time.
- The registry entry stays for the user-code limit only (scope `scriptc`, no capability, pinned by the
  `features/templateKeyedRecordWire` strict suite, whose findings are all in its own test code).
- Done when, as met: every generated fn of a template-keyed record is typed under `--strict --tier static-only`, with
  no `any` and no scriptc-allow; validators keep their usual `unknown` input. A user program holding such a record still
  fails `--strict` (SC2006 / SC2009), the upstream limit.
- Upstream filing: scriptc's tracker is out of this session's reach, so the limit is listed in the PR's Upstream
  section with its repro (`testdata/scriptc-bugs/10-template-keyed-record.ts`) for the owner to file; the registry's
  `issue` field gets the link once filed.
