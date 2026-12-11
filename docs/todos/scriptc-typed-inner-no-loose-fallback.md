---
type: fix
spec: full-plan
status: blocked
created: 2026-12-11
---

# scriptc: typed bodies for unions, tuples, index signatures and the other `any` fallbacks

## Status

Blocked until, under `target: 'scriptc'`, every type a JSON function handles has a printed wire type `W_<id>`
and the user-class arm decides at compile time between the structural path and a typed call to a registered
handler (read from the `registerClassSerializer` marker site), instead of asking the runtime serializer registry
untyped. Today `StripWireTypeRef` still degrades missing wire types to `unknown` and the class arm still asks the
registry at runtime.

## Problem

Under `mion compile --target scriptc` several generators give up on static types for whole shapes and emit the
body over an `any` value instead. scriptc puts those functions on its dynamic tier (runtime-typed objects, slower),
and a generated `// scriptc-allow SC6101 SC6107` hides it from the strict build.

Two mechanisms do it, both in `ts-go-runtypes/pkg/cachegen/typefunctions/`:

- `Walker.useLooseInner` (`walker.go:729-771`) types the whole inner function `any` for:
  - `pjs` (prepare for JSON, clone): union root, root tuple with fixedTuples, any reachable index signature,
    rest tuple member, or optional / non-enumerable property with an unsafe name (`!IsSafeName`).
  - `ruk` / `ruks` / `rukr` (remove unknown keys): union root, or any reachable index signature, tuple, `Map`,
    `Set`, class, optional or non-enumerable property, or non-data node.
  - typed-input `rjs` / `prs` / `prst` / `pruk` (restore / parse from `W_<id>`): `rjs` union root, a root carrying
    `TypeMeta` (branded primitive), any reachable index signature, rest tuple member or unsafe optional name.
- `emitTypedWireLooseFallback` (`typed_wire.go:63-105`) binds `let u: any = v` and runs the untyped emitter over
  `u`, setting `Walker.usedLooseFallback`. Call sites: restore of tuples (`typed_wire.go:175-178`), unions
  (`:180-183`), plain-class objects (`:190-197`), objects with a live index signature (`:208-211`); parse of
  tuples that are not plain fixed slots (`:556`), unions without scalar guards (`:621`), user classes (`:653`),
  objects with a live index signature (`:674`).
- `Walker.Compile` (`walker.go:523`) also always tags `prst` and `pruk` with the allow comment.
- The `jsonEncoder` composite drops its wire type for a type that reaches an index signature or is a root tuple
  with `fixedTuples` (`hasWire = false` at `json_composite.go:128-130`); its entry then reads `prepareForJsonClone`
  through `(v: any, ...rest: any[]) => unknown` (`:264-268`) and takes `v: any` (`:320-323`). These are the 84
  `jeCL` modules below.

Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`, about 4,100 unique generated modules): loose
inner in 115 `pjs`, 117 `ruk*` and 84 `jeCL` modules; 480 typed-wire `rjs` / `prs` / `prst` / `pruk` modules with
an `any` inner; 99 modules with a `let u: any` fallback local.

### Background the implementer needs

- scriptc 0.5.1 compiles numbers, strings, booleans, arrays, Maps, Sets, functions, classes, records and unions
  of those statically. A function with a parameter or local typed `any` / `unknown` lands on the dynamic tier;
  `scriptc build --strict --tier static-only` makes that a build error (SC6107 / SC6101).
- TS narrowing is static in scriptc: after `typeof x === 'string'`, `Array.isArray(x)` or a discriminant check,
  the narrowed arm is a typed value; `x as W_<arm>` on a union member narrows without boxing.
- `--target scriptc` forces `fixedTuples: true` (`ts-go-runtypes/pkg/cli/buildconfig.go:130-137`): every tuple is
  sent full length, a missing optional item as an absent marker, a rest as one array in the last slot. So the
  wire type of every tuple is a fixed-length typed tuple (`wireFixedTupleText`, `printtype.go:515`).
- Union wire layout is known at compile time (`schemadoc.WireHooks.UnionLayout`, the envelope from
  `wireUnionEnvelopeText` in `printtype.go:541`, flat layouts in `union_flat_compact.go`).
- The "Compiler Limits" table of the scriptc guide says `Record<string, T>` / `[key: string]: T` crashed scriptc
  0.5.1 during value inference, mocking, JSON encode / decode and parse.
- Branded primitives were partly fixed already (`brandValue`, `isBrandedPrimitive` in `typed_wire.go:34-62`).

## Plan

One commit per shape, each with its Go test, removing that shape from `useLooseInner` and from the fallback
call sites as it goes.

1. **Tuples** (restore, parse, `pjs` root tuple, `ruk*`): emit positional typed locals over the fixed-length wire
   tuple: `const t0: W_<a> = v[0]`, absent-marker check per optional slot, the rest slot typed `W_<item>[]`.
   The typed parse path already does this for plain fixed slots (`typed_wire.go:528-555`); extend it to optional
   and rest members and reuse it for restore and `pjs`.
2. **Unions** (restore, parse, `pjs` root, `ruk*` root): one guarded arm per member, using the guards the untyped
   emitters already compute (`emitUnionParse`, `emitUnionRestoreFromJsonClone`, `parse_union.go`); inside each arm
   bind `const a<i> = v as W_<member>` (or `T_<member>` on the T side) and call the member's typed body. Envelope
   unions read the tag then narrow the payload. The untyped `utl.invalid('union')` tail stays.
3. **Unsafe property names** (`__proto__`, `constructor`, ...): bracket access on the typed value
   (`v['__proto__']`), and `Object.defineProperty`-free writes into the typed literal. Check with a strict build
   that the written key lands as data, not as a prototype change. If scriptc compiles it but on the dynamic tier,
   emit the typed form anyway and let the scriptc build report it. A mion compile error for that name under
   `target: 'scriptc'` only if the typed form crashes scriptc or changes the value (a prototype write).
4. **Branded root** (`TypeMeta` on the root of typed-input `rjs` / `prs*`): return `brandValue(...)` of the bare
   wire primitive, so the root keeps `T_<id>`.
5. **`ruk*` on Map, Set, class, optional / non-enumerable property, non-data node**: typed clone bodies
   (`new Map<K, V>()` with typed entries, `new Set<T>()`, typed object literal with conditional optional writes);
   non-data members are dropped as today.
6. **User classes** (see Status): typed object restore / parse as for an object literal, then the class
   construction or typed handler call the wire-type change chose.
7. **Index signatures**: first a strict-build probe of a typed body over `Record<string, W_<v>>`
   (`for (const k in v)` or `Object.keys(v)` into a typed record) on the scriptc version the repo pins. Compiles
   static → emit it for restore, parse, `pjs` and `ruk*`. Goes dynamic → emit the typed form anyway; the scriptc
   build reports it. Crashes scriptc → a compile error at the marker site under `target: 'scriptc'` (index
   signature reachable from a JSON / ruk function; follow the add-diagnostic skill), because a crash gives the user
   no usable error. Either way, report the scriptc limit upstream as a todo in this PR.
8. **Encoder over an index signature or root tuple.** Once steps 1 and 7 give those shapes a typed `pjs`, drop the
   `jsonEncoder` exception from `hasWire` (`json_composite.go:128-130`) so the encoder reads a typed `pjs` and takes
   `v: T_<id>`. The other `hasWire` cases (void roots, throwing primitives, `parseClone` overrides) are not this
   work: leave their branches alone.
9. **Delete** `useLooseInner`, `emitTypedWireLooseFallback`, `emitTypedWireRestoreFallback`,
   `Walker.usedLooseFallback`, and the `prst` / `pruk` special case in `Walker.Compile`. If the allow-comment
   emission still exists, leave it for its other callers; removing it is separate work.
10. **Re-measure** (forced strict run, nothing committed): no `let u: any`, no `any` inner in `pjs`, `ruk*`,
   `jeCL`, typed-input `rjs` / `prs*`. Record the counts here before moving the spec to `docs/done/`.

## Tests

- Go, `typed_wire_test.go`: one test per shape (optional + rest tuple, scalar union, object union, envelope union,
  unsafe name, branded root, index signature or its new diagnostic, user class) for restore and parse: rendered
  body has no `any` / `unknown` and no `scriptc-allow`.
- Go, `walker_test.go`: `pjs` and `ruk*` per shape, same assertion.
- Go, `json_composite_test.go`: the encoder for a type with an index signature and for a root fixed tuple takes
  `v: T_<id>` and a typed `pjs` lookup.
- New diagnostic (if step 3 or 7 needs one): the add-diagnostic skill checklist, both `getRunTypeId` call shapes as
  paired tests (Marker test coverage rule, `ts-go-runtypes/AGENTS.md`).
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts` grows a case per shape (round trip through
  encoder, decoder and parser, plus `createRemoveUnknownKeysFn`). Whether that suite builds strict depends on how
  far the rest of the scriptc work has landed: this change must add no scriptc error to it (compare the
  diagnostics before and after; if the suite pins an expected failure list, it shrinks or stays the same).
- Typed-emit fuzz lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`) clean at a long soak; its
  generator should reach unions, tuples with optional / rest members and unsafe names (extend it if it does not).

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`:

- Existing section "Compiler Limits": drop the rows this lifts ("Index signatures", "variable-size or optional
  tuple elements" under "Built-ins and tuples") or replace them with the new compile error.
- Existing section "Compile Checks": a row for any new diagnostic.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Typed dep lookups and family signatures, the compact strategy, the
  wrong-shape JSON error, and removing the generated `scriptc-allow` comments: separate work.
- Plain unknown-input validators: untyped input by contract.

## Done when

- `useLooseInner`, `emitTypedWireLooseFallback` and `usedLooseFallback` are gone; every former case is typed or a
  compile error, pinned by Go tests.
- `scriptcStrictFastPath` has a case per shape and no new scriptc error; CI green; typed-emit fuzz lane clean at
  a long soak.
- The re-measured counts are recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
