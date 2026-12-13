---
type: fix
spec: guidelines
status: ready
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
