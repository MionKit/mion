---
type: chore
spec: guidelines
status: done
created: 2026-12-15
---

# scriptc: the mock walker takes a typed options bag

## Problem

Under `scriptc build --strict --tier static-only`, mocking was the largest source of dynamic functions in the atomic
validation suite. The walker read an open `RunTypeMockOptions` bag whose `mock` slot could be partial at every step.

## What shipped

- `createMockDataFn` merges the options over the defaults once per call into `ResolvedMockOptions` (internal, not
  exported), and every walker step reads that full, typed bag. `mockRunType` and `mockRunTypeInvalid` take it.
- Typed helpers: `injectedIdOf`, `runTypeIdOf` (`isRunTypeValue` uses it), `hasFlag`, `emptyRecord`,
  `mergeMockOptions`, `shortArrays`; `ItemBoundsParams` picks its fields from `FormattedCollectionParams`.
- No new copy warnings from the code that turned static: `CARD_NETWORKS` read as `readonly CardNetwork[]`,
  `domainPartSamples` takes `DomainPartParams`, `temporalBoundsFromAnnotation` takes `FormatAnnotation`.
- `MockOptions.parentObj` is typed by string and number keys, as scriptc compiles no symbol-keyed record. A symbol
  index key is written with `Reflect.set`.
- `DeepPartial` keeps a `MockNodeHook` whole, as it already did arrays, functions, `Date` and `MockRandom`. Public
  break: a call-time hook now needs `root`, like a factory-time hook; a call-time hook without one did nothing.
- No `scriptc-allow` mark added.

## Counts

Atomic validation suite, strict build, `scriptc coverage --explain-dynamic`: dynamic mocking functions 83 → 77,
statements on the dynamic tier 664 → 610. Strict pin `features/inlineFactoryCalls`: SC6001 6 → 5, SC6107 167 → 159.

## Left

The remaining dynamic mocking functions stay in a todo of their own.
