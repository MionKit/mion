---
type: fix
spec: guidelines
size: small
status: blocked
created: 2026-12-14
---

# Wire types: the rows still Node-only or loose under scriptc

## Size

small: move rows into their native suites and lower pins as each blocker goes; tests only.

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
3. The class's native round trip (the `class with its own serialize handler` row, Node only) moved into the scriptc
   strict feature's collections-and-classes part, which brings `serialize`'s wire type into the factory's return type
   and runs the row natively. Not this todo's work any more.
4. A record that mixes a declared key with others, `{id: TF.Uppercase; [k: string]: TF.Lowercase | TF.Uppercase}`, is left
   out of the native `format-transform/Containers` parse. Parse builds it as an untyped object, which scriptc cannot
   write to. Node is right. Fix: put the case back once scriptc builds it.
5. A native `clone` decoder refuses its own JSON for an optional key that is one of two Maps (reported 2027-01-02 while
   building #1026, cause not known, run it first):
   `{k?: Map<string, {id: string; a?: string}> | Map<string, {n: number}>}` throws `expected union at $.k, got array`.
   With a required key it works.

## Done when

- Each row above runs in its native suite, its JSON texts checked there, and every touched pin went down.
