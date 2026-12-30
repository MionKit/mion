---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3d: object unions typed (merged records, sub-wrapped props, compact object unions)

## Size

`complex`: one Go PR in the union emitters (clone and compact encoders, clone and compact decoders, parse) and the
`W_` / `C_` printers. Two new emitted forms (a typed merged-record encoder and decoder, and a typed candidate pair
read), the compact wire getting the same typed forms, and a strict suite row moved from Node-only to the strict union
suite. No wire change: the JSON text stays byte for byte.

## Problem

After parts 1a to 3c, a union with object members still sends whole walks to the loose path (inner `v: any`, result
`any`, `const r0: any = {}`, `let u0: any`):

- **Undiscriminated object unions** (`{r: number; at: Date} | {side: number; at: Date}`, `{a: string} | {b: Date}`):
  clone and compact encoders, decoders, member guards and merged-prop restores take `v: any`. The wire is one merged
  record and no typed form says which member it came from.
- **Merged props whose candidates need a pair** (`{v: string} | {v: Date}`, `{a: Tock[]} | {a: string[]}`): the prop
  is written `[i, value]` and decoded by rewriting it in place (`x = x[1]`), which cannot be typed. The strict tests
  work recorded it as "union props whose values carry a member index decode untyped", and its PR (#798) kept the limit
  "Sub-wrapped discriminated union decoders (parse/Union): typing them needs new emitted code".
- **Compact object unions** (tagged `{kind: 'circle'; r: number} | {kind: 'square'; side: bigint}`, object or null
  `{a: bigint} | null`, object or undefined, the recursive prop holding undefined
  `{n: number; next: MaybeNode | undefined}`): the compact wire merges object members, so the compact typed layout
  refuses any union with object members and the compact families go loose.
- **Parse of a merged union** unwraps into `const src0: any = {}` or `{...v}`.
- **The merged union encoder** reads `(v as any).a` for every member.
- **Two object unions that hold each other** (`type Shelf = {v: Box} | {v: Date}; type Box = {v: Shelf} | {v: Date} |
  number`): 16 SC6107 findings, all from the untyped union code above. The row runs under Node only
  (`wireTypesEveryNodeJs.rows.ts`, "Node only to keep its 16 untyped findings out of the strict scriptc pin").

Tiny example, the typed form of an undiscriminated pair (umbrella probe: 0 findings under strict, correct output):

```ts
type A = {a: string; b?: number};
type B = {a: Date; c: boolean};
type W = {a: string; b?: number; c?: boolean}; // the merged record, W_
function enc(v: A | B): W {
  const a = v.a;
  const o: W = {a: typeof a === 'string' ? a : a.toISOString()};
  if ('b' in v && v.b !== undefined) o.b = v.b;
  if ('c' in v) o.c = v.c;
  return o;
}
function dec(w: W): A | B {
  if (w.c !== undefined) {
    const r: B = {a: new Date(w.a), c: w.c};
    return r;
  }
  const r: A = {a: w.a};
  if (w.b !== undefined) r.b = w.b;
  return r;
}
```

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version.
- Pins only go down; no suite or row moves to non-strict; new findings are typed in the same PR or the part stops and
  asks.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- Fix with a general pattern (original part 3 text): each per-kind part types its kinds through the contract and
  removes their predicates from the loose path.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the loose gate on every typed build. This part's typed forms sit behind the typed union arms capability
(`TypedUnionArms`, scope `scriptc` today), so they reach the plain typed build (`emitMode: 'ts'`) only once part 3e
widens that capability to scope `typed`. This part builds and tests them under scriptc and in the Go tests of both
profiles; part 3e turns them on for the plain typed build. Cost of the assumption here: none of its own beyond the
part 3e widening; the plain typed build's root union encoders are all loose today (even `string | number | boolean`),
which part 3e fixes.

### How it works today (main `ce9995ede`, 2026-12-30)

- **The shared cause** (umbrella's union gaps, measured on #808 head 93e41bd, scriptc 0.5.1): `Walker.useLooseInner()`.
  When it fires, `innerParams` types argument 0 `any`, `innerResultType` returns `any`, `createFnInContext` types
  closure parameters `v?: any`, and the emitters write `any` on their locals. Each gap below is one reason the gate
  fires: give that node a typed form and the gate goes typed on its own.
- A union's members are laid out once (`FlatLayout`, `wireUnionOf`): atomic members, object members, merged props
  (one prop name shared by several object members, with its candidates), a discriminant if one exists.
- **Typed object arms** (`typedObjectArms`, `union_flat_layout.go`): the encoder and decoder go member by member when
  there is at most one object member or a discriminant, an atomic exclusion test exists, no member has an index
  signature (part 3e, gap 4), the layout is not positional-merged, and no merged prop has `NeedsDiscriminator` or
  `HasStrippedCandidate`. The root gate asks for it through `typedUnionArmsRoot` (needs `TypedUnionArms`).
- **Merged props that need a pair** are flagged `NeedsDiscriminator` (every candidate written `[candidateIndex, value]`,
  as two candidates decode one JSON kind differently) or `HasStrippedCandidate` (a member declared the name with a type
  data-only strips). **Stale name:** the umbrella's evidence says "`typedObjectArms` excludes `NeedsSubWrap`";
  `NeedsSubWrap` no longer exists (checked again on 2026-12-30): `typedObjectArms` now excludes merged props with
  `NeedsDiscriminator` or `HasStrippedCandidate`, the same family of cases.
- **Compact**: `compactObjectUnion` (`walker.go`) marks any compact walk reaching a union with object members loose;
  `typedWireUnionLayout` (`typed_wire_union.go`) refuses the compact form with object members ("the compact wire merges
  object members into one record or array, so no member arm reads its own shape"). A refusal reaches
  `emitTypedWireLooseFallbackCode` (`typed_wire.go`), which writes `let u0: any`. A typed parse of a root union goes
  through it inside a typed signature: the root gate is for the restores only.
- **scriptc warnings**: `scriptc-union-not-discriminated` is reported for undiscriminated object unions;
  `unknown-keys-object-union` refuses removeUnknownKeys of object unions on every target (out of scope).

### Facts found (probes run again on 2026-12-30)

Probe recipe: as in part 3a (`mion-bin/mion compile --target scriptc --gen-dir gen`; `--emit-mode ts --fixed-tuples`
for the plain typed build; read after `createRTFn:`). scriptc could not run on the planning host.

- Under scriptc: the merged pair `{a: string; b?: number} | {a: Date; c: boolean}`, the untagged `{a: string} | {b:
  Date}` and the sub-wrapped `{v: string} | {v: Date}` clone and compact encoders are loose with `(v as any).a` reads,
  `ctxFn0(v: any): any` and `const _r: any`; their clone and compact decoders write `let u0: any = v` and
  `const r0: any`. The compact families are loose for the tagged union, the object-or-null, `{n: number} | undefined`
  (also non-recursive) and a tuple beside a string (`const t0: any[] = []`, part 3e for the tuple).
- The typed wire parse of these unions writes `let u0: any`, `const src0: any`, `let el0: any`, `let kept0: any` and
  `const r0: unknown[] = new Array(el0.length)` (the `src0` unwrap is this part's; the try arm `el0`, kept list and
  grouped predicate are part 3e's).
- `{} | Date[]` decoders are loose (`let u0: any`, `const r0: any`, `const a0: unknown[] = new Array(u0.length)`).
- The recursive union arm loose (`MaybeNode`) comes from the compact object union gate, not from recursion.
- Seed table "Generator fallbacks still untyped" (strict `--target scriptc`, `features/wireTypes*`, untyped functions
  per type): recursive prop holding undefined `{n: number; next: MaybeNode | undefined}`: compact encoder and restore
  of the type and its inner union, 6; untagged object union `{a: string} | {b: Date}`: clone and compact encoders and
  restores, 5; merged prop that sub-wraps `{v: string} | {v: Date}`: 6; discriminated object union compact encoder and
  restore, 2; object or null compact, 2.
- wireTypesUnions pin `{SC6101: 2, SC6107: 117}`: "34 for the untyped code the emitters still write for an object
  union (tagged 6, untagged 6, sub-wrapped 8, next to null 4, a colliding union inside 4, a tuple beside a string 6)".
  This part's share: tagged 6, untagged 6, sub-wrapped 8, next to null 4 (24). The colliding-inside 4 and the tuple
  beside a string 6 are part 3e's. "Raised from 77 with the owner's approval": the typing work brings it back down.
- wireTypesEveryNode pin `{SC6101: 5, SC6107: 64}` names the union holding undefined among its untyped emitter code:
  this part's share comes off it.

### Evidence: gap 1, undiscriminated object unions, clone and compact (umbrella, kept whole)

Measured on #808 head 93e41bd; every function named here is still on main (2026-12-30).

- Where: `A0Qb` goes loose in `useLooseInner` (`!typedUnionArmsRoot`); body `unionPrepareForJsonCloneCode`
  (`json_prepare_clone.go`), whose typed branch is skipped because `layout.typedObjectArms` (`union_flat_layout.go`) is
  false, so it casts `(v as any)`. `rpEK` and `q3Cv` go loose through `compactObjectUnion`; `typedWireUnionLayout`
  (`typed_wire_union.go`) refuses compact with object members. `Tkkg` goes loose in the same gate's typed-input group,
  with untyped `const rN = {}` from `emitMergedPropsRebuild` (`json_restore_clone.go`) and `let uN: any` from
  `emitTypedWireLooseFallbackCode` (`typed_wire.go`).
- Why: `typedObjectArms` needs one object member per arm, picked by a tag. With no tag the wire is one merged record,
  and no typed form says which member it came from.
- Typed form: the probe in Problem (0 findings under strict, correct output). A typed form needs no per-member
  validate: the encoder reads the union as one object with every member's fields optional and returns the merged wire
  type; the decoder takes that wire type and returns the union.
- Go: the encoder gets a "merged, no tag" branch next to the typed branch of `unionPrepareForJsonCloneCode`: `const _r:
  W_ = {...}`, shared props read off `v`, member-only props behind `'k' in v` (copy `memberArmAccumulator`
  (`json_prepare_clone.go`) and `mergedObjectPrepareLiteral`, without `as any`). The decoder picks the member with the
  tests `mergedPropRestoreCode` (`union_flat.go`) already writes, then builds that member typed (copy
  `emitTypedWireUnionRestoreArms` (`typed_wire_union.go`), with `bindBareObjectWire` / `withMergedView` /
  `requiredReadAccessor`). Never cast the merged record to the union: `r as U` gives SC2003 (no unambiguous layout: the
  record fits two members by width). Then `typedObjectArms` (or a sibling) is true for this layout, and
  `compactObjectUnion` leaves `useLooseInner` once compact builds the same record.
- Risks: bug 17 keyed-write-order (write props in declared order), bug 38 narrowed-union-keeps-its-type, bug 20
  typeof-cast-read-several-arms (read into a local first), bug 3 recursive-json-union-literal (build recursive rows
  field by field), and never cast `v` to a member before its test (an early member cast throws on a sibling).
- Removes: `{a: R} | {a: Date}` 9 → ~0, `{next: R | null} | {next: Date}` 20 → ~0 (bug 3 may keep a few), most of
  `{} | Date[]`. `scriptc-union-not-discriminated` is no longer reported for these rows.

### Evidence: gap 2, merged props that sub-wrap (umbrella, kept whole)

`{v: string} | {v: Date}`, `{a: Tock[]} | {a: string[]}`.

- Where: encode `emitUnionAccessorCopy` / `mergedPropPrepareBody` / `emitUnionPrepareForJsonFlat` (`union_flat.go`)
  write `[i, value]` into the merged prop; decode `mergedPropRestoreCode` (its pair branch) reads the pair and rewrites
  it in place (`x = x[1]`).
- Why: besides the gap 1 gate, an in-place rewrite cannot be typed.
- Typed form (probe: 0 findings, the class round trips): `W_` prints the prop as `[0, A] | [1, B]`; the decoder reads
  the pair into a new `const p`, narrows on `p[0] === n`, decodes `p[1]` into a new local, never assigns back. Copy
  `unionPairLengthCheck` (`typed_wire_union.go`) and `emitTypedWireUnionParseArms` (same file).
- Risks: bug 16 literal-tuple-slot-cast-unchecked (narrow on the const), bug 21 recursive-tuple-through-array, bug 7
  recursive-union-set-map-arm.
- Removes: the two SC6101 "a for loop over any[]" in `q3Cv` / `Tkkg` of `{a: Tock[]} | {a: string[]}`.
- Part 1b also lists the object pair's `unknown` read (`Extract<W, [-1, unknown]>[1]`) under this gap: the new `const p`
  with the printed pair type removes it.

### Evidence: handed over by the generated code optimisation (this part's sites)

Router corpus. Re-check: `pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc
--keep`, then count after `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`.

- **The merged union encoder** reads `(v as any)` for every member (`unionPrepareForJsonCloneCode`): read it once into
  a local (the gap 1 typed form replaces it).
- **Parse unions**, the merged union unwrap `const src0: any = {}` or `{...v}` (`emitUnpackPositionalMerged`,
  `emitKeyedSubUnwrap`): typed by the merged record `W_` (the same record gap 1 prints). The try arm's `let el0` and
  the grouped union's hoisted predicate are part 3e's.
- From the body-locals bullet (kept whole in part 3a): the merged union object's `const r0: any = {}` is this part's.

### What landed under this plan (2026-12-30, main `ce9995ede`)

- A cast accessor is one node; batch `null` slots have one shape; a restored object returned at once is `return {…}`;
  arrows are function nodes. No factory header type, no return cast.
- **scriptc facts found since, that this part's forms meet:**
  - bug 38 `narrowed-union-keeps-its-type`: after a `typeof` test scriptc still sees the whole union, and an optional
    chain on it (`v?.['b-c']`) crashes. So the encoder reads a shared prop into a local and tests that, no `?.` on `v`;
  - `value-of-another-object-type`: a value of one object type does not compile where another is expected (SC2002,
    SC1090) unless each member fits, not even after a type guard. So the decoder builds the member, as planned, and
    never passes the merged record on as a member;
  - bug 15 is wider: a union of a `Record<string, T>` and an object used by a call makes `typeof` on such a record seen
    as `unknown`, or a spread of one, segfault. It rules out `{...v}` for the merged record.
- New kind switches carry a `//mion:visitor`, `//mion:every-kind` or `//mion:kind-subset` label and a row test.
- **Mocks are not a site here.** A mock draws one member and builds it typed; it has no merged record.
- **Parts 1a to 3c, still to come:** the gap reasons "compact object union", "undiscriminated or sub-wrapped merged
  props", "merged record `any`", "object pair `unknown`"; part 3b's `Record<string, never>` for `{}` (gap 3, needed by
  `{} | Date[]`).

## Blockers

- **No tag to pick the member on decode.** Solution: gap 1's typed form: pick by the tests `mergedPropRestoreCode`
  already writes, build that member in a local of its own type, return it. Never cast the merged record to the union
  (SC2003). Rejected: a per-member validate (needless work: the tests exist); a cast `r as U`.
- **Member-only props on encode.** Solution: `'k' in v` narrows; shared props read off `v` once into a local (bug 20:
  never `typeof` a cast read matching several arms). Props written in declared order (bug 17). Rejected: casting `v`
  to a member before its test (an early member cast throws on a sibling under scriptc).
- **The in-place pair rewrite.** Solution: gap 2's typed form: `W_` / `C_` print the pair union `[0, A] | [1, B]`
  through the printers' visitor; the decoder reads into a new local and narrows on the literal slot (bug 16: narrow on
  the const, never trust a cast of the slot). Rejected: keeping the rewrite (cannot be typed).
- **Compact merges object members.** Solution: the compact wire's merged record or array is the same record gap 1
  builds, printed in `C_`; the compact encoder and decoder use gap 1's forms over it, so `typedWireUnionLayout`
  accepts compact with object members and `compactObjectUnion` leaves the gate. Object or null and object or
  undefined are a one-member merge plus the nullish test. Bug 19 `undefined-arm-not-narrowed`: a union's undefined
  member writes the `null` JSON holds, so mion never converts it; typed encoders write `void v` for it (the strict
  tests work's PR, #798). Keep that. Rejected: a member-by-member compact wire (a wire change).
- **Recursive rows** (the recursive prop holding undefined, `{next: R | null} | {next: Date}`, Shelf / Box): bug 3
  `recursive-json-union-literal` (an object literal typed as a recursive JSON union throws at run time, capability
  `LooseJsonSchemaBuilder`). Solution: build recursive rows field by field (a local, then assignments), never one
  literal typed as the recursive union. Bug 21 (a tuple holding itself through an array) and bug 7 (a recursive union
  with a Set or Map arm) stay listed exceptions where a row hits them. Rejected: keeping the rows loose.
- **The Shelf / Box row moves to the strict union suite** (`wireTypesUnions.rows.ts`) once its functions are typed;
  its findings must come in at or under what it adds, so the wireTypesUnions pin only goes down overall. If it cannot
  (a scriptc bug), the row stays Node-only with the bug named, and the part says so.

None other found. Checked: no wire change (`W_` / `C_` print what the wire already is); no marker API change.

## Design

### End state

- Undiscriminated object unions encode into a typed merged record and decode by picking the member with the existing
  tests, in clone and compact, on every profile where typed union arms are on (part 3e makes that every typed build).
- Merged props needing a pair print the pair union and decode through a new local, no rewrite.
- Compact object unions (tagged, object or null, object or undefined, recursive) are typed; `compactObjectUnion` is
  gone from the gate; `typedWireUnionLayout` accepts compact with object members.
- Parse's merged union unwrap is typed by the merged record.
- `typedObjectArms` (or its sibling) accepts these layouts; `scriptc-union-not-discriminated` is no longer reported
  for them (decide with stage 1 whether the warning still has a case; if none, it goes with every trace).
- The Shelf / Box row runs in the strict union suite.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the rows above; each wireTypesUnions and
   wireTypesClasses row alone under strict scriptc against the base (the done check). Record each finding count.
2. **Gap 1, clone.** Merged-record encoder and decoder, typed; `typedObjectArms` accepts the layout.
3. **Gap 2.** Pair printing and the pair decoder.
4. **Compact.** The compact record, `typedWireUnionLayout` and the gate predicate.
5. **Parse unwrap, recursive rows, Shelf / Box move.**
6. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, the
   wireTypesUnions and wireTypesEveryNode pins lowered by this part's share to the measured value, part 2's gap list
   shrunk.

## Tests

- Go: typed bodies of each gap's shapes (`{a: string; b?: number} | {a: Date; c: boolean}`, `{a: string} | {b: Date}`,
  `{v: string} | {v: Date}`, `{a: Tock[]} | {a: string[]}`, the tagged, object-or-null, object-or-undefined and
  recursive compact unions, `{} | Date[]`) in clone, compact and parse: no `any` / `unknown`.
- Go, printers: the merged record and the pair union in `W_` and `C_`.
- JS: the existing union suites on Node and in the ts-emit project, JSON text unchanged.
- Done check (umbrella, for gaps 1 to 4): `pnpm miondevx core scriptc-suites --strict --suite wireTypesUnions` and
  `--suite wireTypesClasses`, each row alone against the base, and the JSON text unchanged (no wire change).
- Fuzzing below.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": the
union-of-objects line ("runs dynamic" for undiscriminated object unions) and the sub-wrapped union limit go when the
rows pass strict; any limit left names its scriptc bug. Section "Native Fast Path": nothing.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz harness generates unions of objects; make sure its union generator covers undiscriminated members with
shared and member-only props, a shared prop of two kinds (the pair case) and an object beside `null` / `undefined`.
Oracle: the round trip and the generated code oracle's base vs head comparison (the JSON text must not change).

## Out of scope

- Typed union arms on the plain typed build, the atomic-member layouts, recursive union arms read by JSON kind, the
  parse try arm and grouped predicate, the flat union restore `(v as unknown)`, the typed-input validator union casts,
  the proven tag cast, the dropped key probe, gap 4 (class members in guards, the typed member guard), the tuple
  beside a string and the colliding union inside: part 3e.
- removeUnknownKeys of object unions (`unknown-keys-object-union`, refused on every target): not a scriptc typing
  site.
- Classes inside unions beyond the guard: part 3f.

## Limits

- Bug 3, bug 7 or bug 21 may keep a few findings on recursive rows; each named with its registry entry.

## Done when

- No `any` / `unknown` in object union bodies (clone, compact, parse) except findings naming bug 3, 7 or 21.
- `compactObjectUnion` is gone; the Shelf / Box row runs in the strict union suite.
- The done check above passes; the JSON text is unchanged.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
