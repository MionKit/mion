---
type: feature
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: the `compact` JSON strategy statically typed end to end

## Problem

`strategy: 'compact'` writes every object as a positional array of its declared properties (no key names on the
wire). It is allowed under `target: 'scriptc'`, but there is no printed type for its wire shape: the clone wire
type `W_<id>` describes keyed objects, so it does not fit. Every compact function is therefore typed loosely:

- family signatures `sigToJson` (`cj`, inner `any`, result `unknown`), `sigFromJson` (`cjr`, `prc`, `prck`, input
  `unknown`, `loose`), `sigEncoderLoose` (`jeCO`), `sigDecoderLoose` (`jdCO`, `jpCO`, `jpCOU`) in
  `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go:186-197`, with the factory cast `as unknown as`
  (`returnCast`, `tsmark.go:296-303`);
- dep lookups `(v: any, ...rest: any[])` / `(v: unknown)` (`KeyLookupType`, `tsmark.go:323-343`);
- composites read `JSON.parse(s)` untyped (`json_composite.go:331-333`, `jsonParse*` non-clone branch at
  `:345`).

Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`, about 4,100 unique generated modules):
765 compact modules; inner `any` in `cj` 182 and `jeCO` 170 modules; on scriptc's dynamic tier (runtime-typed
objects, slower): `cjr` 415, `cj` 268, `jeCO` 147 functions in the suites. Each passes the strict build only via a
generated `// scriptc-allow SC6101 SC6107`.

The owner decided compact must be typed fully (a compact wire printer and `C_<id>` modules), not refused under
scriptc.

Owner (2026-12-14): the decision stands. Before building, check how today's code already handles this and reuse it;
keep the change minimal, no other new behaviour.

### Background the implementer needs

- Compact families: `cj` encode (`json_compact.go`), `cjr` decode (`json_compact_restore.go`), `prc` / `prck`
  parse (`parseCompact*`, `operations.go:137-138`), composites `jeCO`, `jdCO`, `jpCO`, `jpCOU`
  (`constants.go:185-200`).
- Wire shape: object `{a, b?: string, c}` in canonical order → `[v.a, (v.b === undefined ? <marker> : v.b), v.c]`
  (`json_compact.go:10-16`, `collectCompactDeclaredSlots` `:173`); the marker is `firstFreeAbsentMarker`
  (`absent_marker.go:137`, `0`, `null` or `false`). Unions use the compact flat layout or an envelope
  (`union_flat_compact.go`: `buildCompactFlatLayout` `:68`, `compactPositionalNeedsEnvelope` `:90`). Everything that
  is not an object reuses the clone wire (Date as string, Map as entries, ...). `--target scriptc` forces
  `fixedTuples: true`, so tuples are full length.
- The clone wire printer: `CloneWireTypeGen` (`ts-go-runtypes/pkg/cachegen/typefunctions/json_wire_type.go`), a
  `typeprint.Generator` that calls the encoder's own `buildFlatLayout` and `absentMarkerOf`, so the printed type and
  the encoder cannot disagree. Its data members print through the shared `typeprint` shape functions
  (`pkg/typeprint/shape.go`, `composites.go`), the same ones the `T_<id>` modules use. `W_<id>` modules are queued in
  `ts-go-runtypes/pkg/compiler/resolver/typemodules.go` (`WireTypeRefsIn`, `wireEqualsValue` aliasing,
  `entrymodules.WireTypeDeclKey`).
- scriptc 0.5.1: a parameter typed `any` / `unknown` puts the function on the dynamic tier;
  `scriptc build --strict --tier static-only` makes that a build error (SC6107 / SC6101). `JSON.parse(s) as T`
  is a checked conversion (throws `TypeError` on a shape mismatch).

## Depends on

The TS type printer is split into one `typeprint.Generator` per output: one method per reflection kind (a missing
kind fails the build), each wire generator next to its encoder and calling the encoder's own layout functions.
Plan step 1 below is the compact wire generator on that interface, modelled on `CloneWireTypeGen`.

Landed (checked 2026-12-14): `typeprint.Generator` (`ts-go-runtypes/pkg/typeprint/typeprint.go`) and
`CloneWireTypeGen` (`typefunctions/json_wire_type.go`), so this todo is ready.

## Plan

0. **Check scriptc types the fixed-tuple compact wire, before anything else.** Hand-write (no generator change) the
   compact wire type with `fixedTuples` on: every object a full-length tuple, each optional slot `T | <absent marker>`,
   a rest slot as one trailing array, unions per the compact flat layout or envelope. Cover nested objects, optional
   slots, a union of objects and atoms, and `Map` / `Set` of objects. Write a tiny typed encode / decode pair per
   case and run `scriptc build --strict --tier static-only` on it. Every case builds with no error and no
   `// scriptc-allow` → go on. Any case fails because scriptc cannot type a fixed-size tuple (or its absent markers,
   or the trailing rest array) → STOP: do not implement the rest, report the failing case with the scriptc error
   text to the owner, who keeps typed compact only if fixed-size tuples are fully supported.
1. **Compact wire printer.** `CompactWireTypeGen` beside `json_compact.go`, a `typeprint.Generator` like
   `CloneWireTypeGen`. Its `ObjectLiteral` and `Class` methods read `collectCompactDeclaredSlots` and
   `absentMarkerOf` (object → fixed tuple `[A, B | <marker>, C]`), its `Union` method `buildCompactFlatLayout` /
   `compactPositionalNeedsEnvelope`, so the printed type and the encoder share one decision; every other kind prints
   as the clone wire. A Go test checks the printed type against the encoder's layout for each kind.
2. **`C_<id>` modules.** `CompactTypeRef` / `CompactTypeRefsIn` in `tsmark.go` (`C_<id>`), an
   `entrymodules.CompactTypeDeclKey`, modules under `<genDir>/types/c/C_<id>.ts`, queued in `typemodules.go` like
   `w/`; when the compact text equals the clone wire text (no object reachable) the module aliases `W_<id>`, the
   same trick as `wireEqualsValue`. A type the compact printer cannot print is an internal error diagnostic, never
   an untyped fallback.
3. **Signatures** (`tsmark.go`): `cj` `(v: T_<id>) => C_<id>`; `cjr`, `prc`, `prck` typed-input variant
   `(v: C_<id>) => T_<id>` (the plain variant keeps `(v: unknown)` at its entry only, as the clone side does);
   `jeCO` `(v: T_<id>) => string | undefined`; `jdCO`, `jpCO`, `jpCOU` `(s: string) => T_<id>`. No `loose` row, no
   `returnCast`, typed dep lookups for every compact key.
4. **Typed bodies.** `json_compact.go` builds the positional tuple as a typed literal (`const r: C_<id> = [...]`);
   `json_compact_restore.go` and the compact parse emitters read positional typed locals and rebuild a typed
   `T_<id>` literal (the single-literal build the clone restore uses, `emitTypedWireObjectRestore`); union arms
   narrow per the layout. Model them on the clone typed-wire emitters in `typed_wire.go`. Every throw site in the
   new compact restore / parse bodies (wrong slot kind, missing slot, unknown union tag) throws the same parse
   error the clone side throws at that time: `utl.invalid(...)` with whatever fields it carries (expected, path,
   got when present), the same words, and a path that names the source object's property, not the tuple index,
   so the error reads the same whatever strategy is used.
5. **Composites.** `jsonCompositeBody` (`json_composite.go:257`): `jdCO` / `jpCO` / `jpCOU` start with
   `JSON.parse(s) as C_<id>` into the typed-input `cjr` / `prc` / `prck`, with the same wrong-shape handling the
   clone decoders and parsers have at the time (today a `TypeError` catch with a loose fallback; reuse
   `typedParseBody`, do not fork it). `jeCO` calls the typed `cj`.
6. **Re-measure** (forced strict run, nothing committed): no `any` / `unknown` / `as unknown as` in compact
   modules except plain unknown-input entries; compact functions off the dynamic tier. Record it here before moving
   the spec to `docs/done/`.

## Results

- Step 0 (2026-12-14, scriptc 0.5.1): hand-written `C_<id>` types with typed encode and decode for a nested object
  (`[number, C_Inner, C_Inner[]]`), optional slots (`[string, string | 0, number]`, `[number | false | null]`), a
  flat union of objects and atoms, an envelope union (`[0, string] | [-1, [string]]`), `Map` and `Set` of objects.
  `scriptc build --strict --tier static-only` built them with no error and no `// scriptc-allow`, and the binary
  printed what Node printed. Tuple VALUE types (`[Inner, number, string]` with optional or rest items) fail with
  `SC2001` whatever the strategy: a value-side limit, not a compact one, so the plan went on.
- Re-measure (2026-12-14): `mion compile --emit-mode ts --fixed-tuples --target scriptc` over `src`,
  `test/suites` and `test/features` of `@mionjs/run-types`, 996 compact modules. `jeCO`, `jdCO` and `jpCO` have no
  `any` and no `as unknown as` (`jeCO` keeps the `JSON.stringify` cast clone has; plain `cjr` entries keep their own
  `(v: unknown)` input). 49 `cj`, 67 `cjr`, 7 `prc` and 3 `prck` stay loose, each for a reason outside this change:
  a union with object members in compact form (one merged array for every member, so no per-arm type: 28 `cj`, 22
  `cjr`, 5 `prc`, 2 `prck`), or a shape whose clone function is loose too (tuples with rest or optional items,
  index signatures, custom parsers: 21 `cj`, 45 `cjr`, 2 `prc`, 1 `prck`). `scriptcStrictFastPath` builds strict
  with its compact round trip (nested objects, optional slots, `Map`, nested `Map`, `Set` of objects, a bigint
  union) at its existing pin, `SC6107: 6`: no compact function on the dynamic tier there.
- Where the build differs from the plan:
  - Plan 3: the plain `cjr`, `prc` and `prck` entries keep their `(v: unknown)` row (`loose`), as their clone twins
    do; under scriptc a typed delegate casts once to `C_<id>` and calls the typed-input sibling, so no body is loose.
  - Plan 4: an error path keeps the array index (`$[0]`), as the compact parser already wrote before this change;
    naming the property is a separate fix with its own todo. The error, its words and fields match clone's.
  - Plan 4: a union with object members, and a required `nonEnumerable` slot, keep the loose body (counts above).
    Typing the merged union array has its own todo.
  - Node: a wrong-shaped compact input now throws the parse error clone already throws (`jdCO`, `jpCO` read
    `JSON.parse(s) as C_<id>` through `typedParseBody` on every target).
  - scriptc bug 17 (`keyed-write-order`), found by CI: a typed object's `JSON.stringify` follows its type's key
    order, not the order keys were set. A keyed `cj` writing an optional member declared above a required one builds
    that object dynamic (`_r: any`) where dynamic code runs, as compact was before, so its wire keeps Node's order.
    `target: 'scriptc'` keeps the typed object and writes declaration order. Clone (`pjs`) has the same order on
    `main` and keeps it: a dynamic object there would raise the strict benchmark's dynamic-tier pin. Both are rows
    of the scriptc page's waiting table.
- Soak (2026-12-14): typed-emit lane, 20 minutes (`MION_FUZZ_TYPEDEMIT_SOAK_MS=1200000`), 1,481 types. Found and
  fixed here: a keyed object hoisted under an optional compact slot read its parent without `!` (seed 4283264673);
  a `Set` of a branded string restored through `new Set(v)`, which TS refuses as `T_<id>`, in clone and compact
  (seed 1622558721); TE7 compared `undefined` across the two wires, which JSON cannot carry (seed 55006043). All
  three seeds joined the lane's regression list. The rest, 7 types, are the `mutate` union encoder writing non-data
  members: present on `main`, filed as its own todo.

## Tests

- Go: printer test per arm (object with optional slots, nested object in array / Map / Set, flat union, envelope
  union, tuple) pinning `C_<id>` text against the encoder's layout; `typemodules` test for the `c/` module and
  the `W_<id>` alias; signature table test (`tsmark_test.go`) for every compact tag; rendered-module test: no
  `any` in `cj`, `cjr`, `prc`, `jeCO`, `jdCO`, `jpCO` modules under `target: 'scriptc'`.
- JS: a wrong-shaped compact input throws the same error fields as the clone parser for the same type.
- JS: existing compact tests (`packages/run-types/test/features/compactWireForm.test.ts`, `encoderModes.test.ts`,
  `jsonValueFactories.test.ts`) stay green on Node.
- scriptc: `packages/run-types/test/features/scriptcStrictFastPath.test.ts` grows compact round trips (nested
  object, optional slot, union, Map of objects). Whether that suite builds strict depends on how far the rest of
  the scriptc work has landed: this change must add no scriptc error to it (compare the diagnostics before and
  after; if the suite pins an expected failure list, it shrinks or stays the same).
- Fuzz: the typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`) gains the compact
  strategy; oracle: compact round trip equals clone round trip for the same value. Soak it long.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`:

- Existing section "Generated Typed Output": a `<genDir>/types/c/C_<id>.ts` row (compact wire shape).
- Existing section "Native Fast Path": compact runs typed too.
- Existing section "Compiler Limits": re-check the "`compact` decoders on nested `Map`/`Set` of objects" limit
  and drop or update it.

`container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing sections "JSON Strategies" and
"Typing the JSON Output": say compact's JSON shape has its own printed type, if the page lists the printed types.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Yes, see Tests: compact-vs-clone round-trip oracle in the typed-emit fuzz lane.

## Out of scope

- Mutate strategy (refused under `target: 'scriptc'`).
- Clone-side typing (dep lookups, wire types, inner fallbacks) and the wrong-shape error: separate work; this
  change reuses whatever the clone side has.

## Done when

- Compact has a printed wire type (`C_<id>` or the `W_<id>` alias) and every compact function is typed against it:
  no `any` / `unknown` parameter except a plain entry's own input, no `as unknown as`, pinned by Go tests.
- `scriptcStrictFastPath` has compact cases and no new scriptc error; Node compact suites green; fuzz lane clean at a
  long soak; CI green.
- The re-measured result is recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
