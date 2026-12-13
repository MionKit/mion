---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# `uniqueItems`: review the spec and document one rule

## Intent

Review how `uniqueItems` decides that two entries of an array, `Set` or `Map` are the same, write that down as one
rule, make the code follow it, and update the documentation. Owner's rule: anything that is data only compares by
value.

## Where things stand

- `uniqueItems` is a collection keyword of `TF.FormattedArray`, `TF.FormattedSet` and `TF.FormattedMap`. The shared
  pure fns (`uniqueArrayItems`, `uniqueSetMembers`, `uniqueMapEntries`) key each entry with `canonicalJson`.
- Until recently `canonicalJson` keyed every `Date`, `Map` and `Set` as `{}`, so `[new Date(1), new Date(2)]` failed
  `uniqueItems`. They now compare by JSON value.
- There is no spec saying which kinds compare by value and which by reference, nor whether `isUnique` is its own
  generated function or part of the collection format checks.

## Direction

- Review the current behaviour kind by kind (atoms, objects, arrays, tuples, `Date`, `Set`, `Map`, classes,
  functions, `unknown`). Present the table to the owner and agree on the expected behaviour BEFORE changing code.
  Owner decisions (2026-12-13):
  - Map: today's rule stays. Entries are the `[key, value]` pairs (the wire form), compared by value; primitive keys
    are skipped (a `Map` already makes them unique). `[{a:1},'x']` and `[{a:1},'y']` pass; two identical pairs fail.
  - Class instances follow the non-data rules: compared by their data fields like any object. Pure non-data items
    (functions, symbols) are compared by reference. Nothing is refused.
  - `isUnique` stays part of the collection format checks: no new function family.
- Then make validators and the mock generator agree with the written rule, with tests per kind.
- Update the documentation: the collections format page states the rule with examples, and any other page that
  describes `uniqueItems`.

## Done when

- The owner-approved rule is written in the spec and on the collections format page.
- Validators and mocks follow it, tested per kind.
- simplify-docs and simplify-comments passes, each its own commit.

## Plan: one equality rule (approved 2026-12-13)

Rule: two entries are the same when their data is equal by JSON value. Non-data (functions, symbols, `RegExp`,
binary buffers and views, promises) is never compared by content: as an entry or a value nested in one it compares
by reference; as an object property it is skipped, like the encoders skip it.

| Kind | Before | After |
| --- | --- | --- |
| string, number, boolean, bigint, null, undefined | by value, `typeof` kept apart, `0` = `-0`, `NaN` = `NaN` | same |
| plain object | key order ignored; `{a: undefined}` and `{}` differ (scriptc typed check: same) | `undefined` field = missing, as JSON |
| array, tuple | by items in order | same |
| `Date` | by time | same |
| `Set` nested in an entry | by members in insertion order (the wire array) | same (owner, 2026-12-13) |
| `Map` | `[key, value]` pairs by value, primitive keys skipped | same |
| class instance | own enumerable fields; an arrow-function field compared by its source text | function field skipped |
| function, symbol | array entry by reference; nested by source text / description; mock always by text | by reference |
| `RegExp`, `Promise`, buffers, views | no own keys, so all equal (`[/a/, /b/]` failed) / views by index keys | by reference |

- `canonicalJson` takes a per-check `Map` that numbers each non-data value it meets, so reference identity fits in
  the string key. Each `unique*` pure fn creates it per call. No new function family.
- The runtime non-data test is an explicit list in the walk, one place. Typed positions are decided at compile time
  (`reflection.NonDataOf`); `unknown` / `any` values use this list. Other platform classes (`WeakMap`, `Error`,
  `Blob`, ...) are not on it and compare by their own fields, as JSON writes them (owner, 2026-12-13: the wire wins;
  no sniffing for native constructors).
- The scriptc typed check (`unique_key.go`) already refuses non-data kinds and already treats `undefined` as missing:
  unchanged. The Go nil-context IIFE and the mock twin follow the pure fn.
- Plain JS output changes only in the inlined `canonicalJson` / `unique*` bodies.

## Shipped

- As planned. `SharedArrayBuffer` is spotted by `Object.prototype.toString`: pure fns may not read that global.
- The array arm of `canonicalJson` walks with a `for…of` loop instead of `map` with a closure, which drops one
  dynamic-tier finding: the `features/uniqueItemsFallback` strict pin goes from 13 to 12 `SC6107`.
- The native-scriptc page no longer lists `undefined` fields as a scriptc-only difference: Node now agrees.
- Tests: `features/uniqueItemsKinds.test.ts` (one case per row, Array / Set / Map, both call shapes, also a scriptc
  suite), the mock twin checked against the validator in `mocking/respectCollectionKeywords.test.ts`, the Go inline
  check run under node in `arrayformat_test.go`.
