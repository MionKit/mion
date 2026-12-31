---
type: fix
spec: guidelines
status: closed
created: 2026-12-14
---

# Compact parse errors name the property, not the array index

**Closed, not built (owner, 2026-12-31).** The behaviour stays: `$[0]` is the place in the data the caller sent, and a
test pins it.

**Parked: keep current behaviour.** The compact wire is an array, so `$[0]` points at the slot in the input the
caller actually sent. Both the loose and typed compact paths already report it that way, and the test pins it.
Renaming the path is a behaviour change that scriptc does not need, so it is out of the scriptc work's scope
(owner rule: adapt to scriptc with minimal change, no new error behaviour). Reopen only on an owner request.

## Problem

A `compact` JSON decode or parse reports a wrong-shaped value at the array index of the compact wire, while `clone`
reports the property path of the same value:

```ts
createJsonDecoderFn<{when: Date}>(undefined, {strategy: 'clone'})('{"when":5}');
// rt-parse-validation-error: expected string at $.when, got number
createJsonDecoderFn<{when: Date}>(undefined, {strategy: 'compact'})('[5]');
// rt-parse-validation-error: expected string at $[0], got number
```

The same error should read the same whatever strategy decoded it: a user sees `$[0]` for data they never wrote as
an array. Both the loose compact parser (`emitCompactObjectParse`, `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`)
and the typed compact restore and parse (`typed_wire_compact.go`) build the path from the slot index. Pinned today by
`packages/run-types/test/features/jsonDecodeWireForm.test.ts` ("the compact decoder throws the clone parse error, at
the array index").

## Fix

Each compact object slot's error path segment is the declared property name, the same segment the clone parse
writes for that property (`.when`, `['a-b']`), in every compact path: loose and typed, restore and parse. Tuple items
keep their index (a tuple is an array on both wires). The thrown error, its words and fields stay as they are; only
the path text changes.

## Tests

- Go: the compact object parse and restore emitters write the property segment (`'$.when'`), loose and typed.
- JS: the `jsonDecodeWireForm.test.ts` case expects `$.when` for both strategies; `compactWireForm.test.ts` paths
  updated to match.
