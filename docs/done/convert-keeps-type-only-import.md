---
type: fix
spec: guidelines
status: done
created: 2026-12-13
---

# `mion convert` leaves an `import type` its output now uses as a value

## Intent

`pnpm miondevx core converted-suites` fails 8 parse files with `ReferenceError: TF is not defined`. The source suite
(`packages/run-types/test/suites/parse/Array.test.ts`) writes `import type * as TF from '@mionjs/run-types/formats'`
and uses `TF.FormattedArray<number[], {...}>` as a type. `mion convert --to builders` turns that type into the value
`TF.number()` but keeps the import `type`-only, so the converted file reads an undefined name at run time.

Decision: convert drops `type` from an import whose names its output now uses as values. A named import drops it on
that specifier only (`import {type A}` to `import {A}`), a namespace or whole-clause `import type` on the clause.

## Direction

- In `ts-go-runtypes/pkg/convert`, after rewriting a file, find each import binding the emitted code reads as a value
  and remove its `type` modifier.
- Test both forms: a type-only namespace import and a type-only named import, each used as a value after conversion.
- Done when `pnpm miondevx core converted-suites` passes with no `TF is not defined`.

## Plan: as built (approved 2026-12-14)

- Cause: the failing suites open with `import '@mionjs/run-types/formats';` before `import type * as TF`. The first
  statement per module is the scan's primary; a side-effect or default import is unmanaged, so the type-only namespace
  after it stayed read-only and kept its `type`.
- `planImportEdits` (`ts-go-runtypes/pkg/convert/imports.go`) now folds a managed foldable statement into the
  canonical block even behind such a first statement, which stays as written. The block renders `import * as TF`.
- A value role the output needs (`getRunType`) present through a `type` specifier loses `type` on that specifier.
- A managed binding folded in behind such a first statement is dropped when the output no longer uses it.
- Drizzle dialect modules had the same bug (`import type * as PG` with `PG.pgTable(...)` in the output). The drizzle
  spelling records the existing locals it reads as values. The planner turns such a type-only namespace into a value
  import in place, and drops `type` on such a specifier of the module's first named statement.
- Tests: `pkg/convert/typeonlyimport_test.go`, one per form (managed and drizzle, namespace and named).
