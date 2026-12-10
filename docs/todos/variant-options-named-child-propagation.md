---
type: fix
spec: guidelines
status: ready
created: 2026-12-10
---

# Propagate `ValidateOptions` (`numberMode`) into named child entries

## Problem

When a type compiled with a `ValidateOptions` variant (such as `numberMode: 'typeof'` or `'notNaN'`) contains a
named child type (or an unnamed object literal whose structural ID was previously interned with a `TypeName` from
another file in the same `mion compile` session), `DefaultIsRTInlined` (`ts-go-runtypes/pkg/cachegen/typefunctions/inlining.go`)
keeps the named child external and dispatches to the PLAIN child factory (`isFinite`) instead of honoring the parent's
`numberMode`.

## Reproduction

Compile two files in the same `mion compile` session:
- File A defines `interface Item { n: number }` (interning `{n: number}` with `TypeName: "Item"`).
- File B defines `type NumberUnion = {n: number} | {s: string}` and calls
  `createValidateFn<NumberUnion>(undefined, {numberMode: 'typeof'})`.

Because `{n: number}` carries `TypeName: "Item"`, `WOvb_<NumberUnion>` dispatches to `Eq2V_<Item>` (plain `isFinite`)
instead of inlining `typeof v.n === 'number'`, so `validate({n: NaN})` returns `false` instead of `true`.

## Direction

- Propagate `ValidateOptions` (`numberMode`) to child entries when a variant walker compiles external (named or
  circular) children, or inline non-circular named children under `VariantOptions` and emit variant child entries for
  circular children.
- Add paired static + reflection Go and JS tests covering `numberMode: 'typeof'` and `'notNaN'` over named child
  objects, named union members, and circular named types.

## Done when

- `createValidateFn` and `createGetValidationErrorsFn` with `numberMode: 'typeof'` / `'notNaN'` honor `numberMode`
  through named children, named union members, and circular types regardless of which other files are in the same
  `mion compile` session.
- Paired static + reflection Go and JS tests pass.
