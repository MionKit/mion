---
type: docs
spec: guidelines
status: ready
created: 2026-12-12
---

# List every scriptc gotcha found while typing the output

## Intent

The scriptc guide page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, Compiler Limits and
the related sections) is the one place a user reads what behaves differently under `--target scriptc`. Every gotcha
found or created by the scriptc typing work must be listed there, so a user never meets one undocumented.

## Direction

- Go through the done specs of the scriptc typing work (the `scriptc-*` specs in `docs/done/`, the typed pure fn,
  typed `uniqueItems`, class serializer registration, wrong-shape JSON and typed-inner specs, and the ones that land
  after this todo is filed) and the scriptc upstream bug list. Collect every behaviour difference, limit and
  workaround a user can meet.
- Check each against the page; add what is missing, drop what no longer holds.
- The page's "Waiting on scriptc Fixes" table lists one row per user-visible limit waiting on an upstream fix:
  what fails today, the workaround. Check it against every entry of the scriptc upstream bug list, add what is
  missing, drop rows a scriptc release fixed.
- Node-side behaviour changes found on the way (like `uniqueItems` comparing `Date` / `Map` / `Set` by value) go on
  the matching format page, not the scriptc page.
- List object unions with no discriminant as a dynamic-tier case with the `scriptc-union-not-discriminated` warning
  (`scriptc-typed-undiscriminated-object-unions.md`, parked).
- List a discriminated object union whose shared property has a different type per member (`{kind: 'a'; data: bigint}
  | {kind: 'b'; data: Date}`) as a dynamic-tier case: its JSON decoders stay untyped (typedObjectArms excludes
  NeedsSubWrap, typing it needs new emitted code).
- List a formatted object (`TF.FormattedObject`) as a dynamic-tier case: its JSON decoders build an untyped result,
  since a typed result through its brand runs dynamic.
- Run this after the typing todos in flight have merged, so it catches theirs too.

## Done when

- Every gotcha from those specs is on the page or recorded as no longer true.
- simplify-docs pass, its own commit.
