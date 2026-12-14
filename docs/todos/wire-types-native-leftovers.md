---
type: fix
spec: guidelines
status: blocked
created: 2026-12-14
---

# Wire types: the rows still Node-only or loose under scriptc

## Why

Every node kind's wire type is checked by a row, on Node and under strict scriptc. Three groups still skip the native
check, each blocked by the scriptc compiler or a type limit, not by a wrong wire type. Each one must run natively once
its blocker is gone.

## Leftovers

1. Rows scriptc can not compile, kept in `packages/run-types/test/features/wireTypesEveryNodeJs.rows.ts`:
   `tuple with optional slots` and `tuple with a rest` (`SC2001` / `SC2009` on a tuple type with an optional or rest
   element), `Set of undefined` (`Set<void>`), `URL` (`globalThis.URL`) and `Temporal instant` (`Temporal`).
   Pointer: the scriptc guide's Compiler Limits rows (`06.native-scriptc.md`). Fix: move each row to its suite in
   `wireTypesOthers.rows.ts` once scriptc builds it, and lower that suite's pin.
2. The tree's strict build: `features/wireTypesTree` passes only on a plain build, pinned `SC2009: 4, SC2004: 2`.
   Cause: scriptc bug 21 (`recursive-tuple-through-array` in `ts-go-runtypes/pkg/target/scriptc_workarounds.json`,
   repro `ts-go-runtypes/pkg/target/testdata/scriptc-bugs/21-recursive-tuple-through-array.ts`). Fix: once scriptc
   fixes it, drop the pin.
3. The class's native round trip: the `class with its own serialize handler` row runs on Node only. Under scriptc
   `PrepareForJsonFn<Money>` returns `JSONShape<Money>`, the declared props, while the value is what `serialize`
   returns, so the binary throws a `TypeError`. The JSON string functions hold it natively today
   (`wireTypesClasses.test.ts`). Fix: once `serialize`'s wire type reaches the factory's return type, run the row in
   `features/wireTypesClasses`.

## Done when

- Each row above runs in its native suite, its JSON texts checked there, and every touched pin went down.
