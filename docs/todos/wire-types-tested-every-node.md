---
type: fix
spec: guidelines
status: ready
created: 2026-12-14
---

# Wire types match the wire for every node, tested on Node and strict scriptc

## Why

Owner direction: the wire types are the base the scriptc work builds on. If they are wrong, everything on top is
wrong ("you can't build a sand castle on a broken base").

A wire type (`W_<id>` from `CloneWireTypeGen`, `C_<id>` from `CompactWireTypeGen`, the wire model in
`ts-go-runtypes/pkg/cachegen/typefunctions/wire_model.go` and the slot helpers in `json_wire_type.go`) must say
exactly what the JSON wire holds. Each node kind must emit its own wire type correctly.

That is not the case today, and nothing catches it. A union `string | undefined` encodes its undefined arm as
`[0, undefined]`, types the slot `undefined | null`, and leaves `JSON.stringify` to write `null`. Under scriptc that
showed up as a "narrowing" bug and got a workaround (`void v`), and a root `undefined` decode threw on `null`.
Both were type errors in our wire types, reported as scriptc symptoms. Tests pin the printed text of some wire
types, but no test checks a wire type against the value the encoder actually writes.

## Rule

- The wire type of every node describes exactly the JSON value written. The encoder's output (the value handed to
  `JSON.stringify`) is exactly that value: no slot depends on `JSON.stringify` converting it (`undefined` -> `null`
  in arrays, tuples, union arms, Map/Set entries, compact positional slots and the root).
- `undefined` never appears in a wire type where the JSON holds `null`. An absent object property stays optional
  (`?:`), because JSON drops it.
- The decoder's input type is the same wire type (what `JSON.parse` returns).
- The wire never depends on the target. The JSON text of every encoder stays byte-identical to today on every
  target; only the in-memory encoded value and the types change.

## Direction

1. Audit every node kind and position, for clone and compact, encode and decode: atomics (incl. `undefined`, `void`,
   `null`, `bigint`, `Date`, non-data), literals, enums, template literals, arrays, tuples (optional, rest, undefined
   items), objects (optional props, `T | undefined` props, index signatures), records, Map/Set, classes, unions
   (atomic arms, object arms, discriminated and not, merged props, sub-wrap), compact positional slots, recursive
   types, intersections, and the root. Table: encoded value, JSON text, printed wire type, decoder input type,
   match or not.
2. Fix every mismatch in the printer and the encoder together, following the existing emitters. When a slot can hold
   `undefined` and JSON writes `null`, the encoder writes `null` (a literal where the slot is known, a per-item map
   only for types whose items can be undefined) and the type says `null`.
3. Remove the scriptc workarounds that existed only because of a wrong wire type (bug 19's `void v`, the root
   undefined special body). A real scriptc bug keeps its repro and upstream entry, marked as no longer worked
   around.
4. Tests for every node kind, the main deliverable:
   - Go: the printed `W_` and `C_` text per node kind (golden or unit), in the existing wire type test files.
   - Type check: for every node kind, compiled output where the encoder's return is assigned to its `W_` / `C_`
     type and the decoder takes it, passes `tsc` with no cast. A wrong wire type then fails the type check.
   - scriptc strict: the same samples build with `mion compile --target scriptc` and
     `scriptc build --strict --tier static-only`, and the binary's encode/decode round trip matches Node,
     JSON text byte for byte.
   - Run time: the encoded value deep-equals what `JSON.parse(JSON.stringify(encoded))` gives back (no hidden
     conversion), on Node and native.
   - Make it a table-driven suite over a node-kind list, so a new node kind without a row fails a contract test.

## Order

One PR. Node kinds go one group at a time, in the usual order: atomic, arrays, interfaces (objects), recursive
types, unions, then the others (tuples, records, Map/Set, classes, intersections, compact positional slots, the root).
Each group gets its audit rows, fixes and test rows, and goes green before the next, with its own commits.

## Done when

- Every node kind and position in the audit has a row in the table-driven suite, passing on Node (tsc + run) and
  strict scriptc (build + run).
- No wire type holds `undefined` where JSON writes `null`, and the workarounds above are gone.
- JSON text unchanged on every target. Strict pins only go down.
- The scriptc guide's wire section matches (only if it describes the in-memory value).
- simplify-docs and simplify-comments passes, each its own commit. CI green.
