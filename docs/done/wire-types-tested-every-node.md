---
type: fix
spec: guidelines
status: done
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

## Approved plan

- Leaf fix: clone, compact and mutate write `null` for an `undefined` / `void` value; the wire types print `null`.
- A property only holding `undefined` (`roleAbsent`) carries no data: clone leaves it out, mutate deletes it, restore
  never reads it, and `W_` / `C_` leave it out. A compact positional slot keeps `null`: dropping it would change the
  JSON. A record of `undefined` prints `{}`.
- A root `undefined` / `void` prepare writes `null`; the string encoder keeps its `[null]` envelope.
- Mutate leaves a Date (URL, Temporal) to its own `toJSON`: its round trip compares JSON text, clone and compact
  compare the value.
- Bug 19 keeps its repro and entry, with no capability: nothing works around it.
- Tests: `wireTypesEveryNode.rows.ts` (one row per kind, scriptc-safe) run by `wireTypesEveryNode.test.ts` on Node,
  typed emit and strict scriptc; `wireTypesEveryNodeJs.*` holds what scriptc refuses (`any`, `unknown`, mutate);
  `wireTypesEveryNode.integration.test.ts` type checks every JSON text as its `W_` / `C_` and walks every row's
  nodes, failing on a kind with no row. Go pins the printed text per kind in `TestWireTypeGens_PrintsOrRefusesEachKind`.
- Mutate keeps the value's own key order: it rewrites in place, so its JSON text follows the sample, not `W_`.
- `number` stays `number` in `W_` / `C_` / `JSONShape`: NaN and Infinity encode to `null`, which every parse mode
  refuses, so they never round trip. A test pins that.
- `JSONShape<T>` follows the Go wire model and is checked against `W_` on every row.

## What shipped

- Six suites, one row per node kind, each row with its clone and compact JSON text written out:
  `wireTypesEveryNode` (atomics, arrays, objects), `wireTypesTree` (recursive), `wireTypesUnions`, `wireTypesOthers`
  (tuples, records, Map / Set, built-ins, intersections), `wireTypesClasses` (a class with its own `serialize`), and
  `wireTypesEveryNodeJs` (what the scriptc target refuses or can not compile, plus every row's mutate pair). The first
  five run on Node and under strict scriptc, each with its own pin. `wireTypesEveryNode.integration.test.ts` type checks
  every row's texts as its `W_` / `C_`, checks `JSONShape<T>` against `W_`, and fails on a node kind with no row.
  Its exemption lists (`NO_ROW`, `NO_SHAPE_CHECK`, `SHAPE_WIDER`) each give the reason per entry. The rows and the
  Go per-kind pins replace the audit table.
- Leaf fix as planned: an `undefined` / `void` value writes `null` and `W_` / `C_` print `null`. Bug 19's `void v`
  and the root undefined special body are gone. A root undefined decoder still gets no typed delegate
  (`typed_delegate.go`): it ignores its input, and the string decoder hands it the `[null]` envelope, not its wire.
- Breaking, JSON text changed: a required `any` / `unknown` prop keeps the compact wire keyed (a positional slot
  wrote its `undefined` as `null`, which decoded back as `null`). A root `undefined` / `void` prepare returns `null`.
- Every restore (clone, compact, mutate) writes a dropped required `any` / `unknown` key back as `undefined`; the
  clone keeps its key order by writing the key in the literal and deleting it when it holds `undefined`.
- A compact `createPrepareForJsonFn` returns `unknown`; `JSONShape<T>` follows the Go wire model.
- A class with its own `serialize` prints `W_` / `C_` as what `serialize` returns on every target (was: the declared
  props off scriptc). An unprintable return prints `any` (was `unknown`), with `marker-scriptc-class-wire-any` under
  scriptc. Emitted JS is unchanged.
- scriptc: `typed-entry-copy` (a typed `getRT()` result is a copy, so a cycle placeholder forwards to the real fn)
  and bug 21 (`recursive-tuple-through-array`, no workaround, pins `wireTypesTree`) are new registry entries.
- A union's decoders pass a member's parsed object through, so a dropped required `unknown` key stays gone there
  (pinned by a row). The untyped generator fallbacks the suites found are listed in the strict tests todo.
- Not done here, in their own todo: the rows the scriptc compiler can not build, the tree's strict build (bug 21),
  and the class's native round trip.

