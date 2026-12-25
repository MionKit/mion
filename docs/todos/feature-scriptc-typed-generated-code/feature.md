---
type: feature
spec: guidelines
size: feature
status: ready
created: 2026-12-15
---

# scriptc: every node generates every type it needs

## Size

feature: one general typing contract, then per-kind work in parts, each part at most complex, its own PR and agent.

## Intent

The goal of the scriptc work is full support for `scriptc build --strict --tier static-only`. The generator must
emit every type scriptc needs, for every node kind: parameters, inlined functions in the body (`ctxFn*`), locals,
literals, dependency calls and returned values, plus exact wire types. No `any` and no `unknown` in generated code,
so nothing falls back to scriptc's dynamic tier (SC6107, SC6101).

Fix it with a general pattern, not issue by issue. Today every family has a typed path and a "loose" path, and a
node takes the loose path when the generator has no typed form for it. Each loose decision is a missing typed form
for some node kind. Close those per kind, then delete the loose path.

Pins only go down (owner, 2026-12-15): no part may raise a strict scriptc pin, move a suite or row to non-strict, or
skip a strict row. A part that finds new findings types them in the same PR or stops and asks.

The sites `--target scriptc` refuses today, `strategy: 'mutate'` and rest-not-last tuples, are in scope: each gets a
typed form like any other kind. A root the user typed `any` / `unknown` has no static form and stays refused.

The only allowed exception is a real scriptc bug: an entry in the upstream bug reports list with a minimal repro and
the scriptc version. "Parked", "kept dynamic" or "by design" is not an exception.

## Where `any` / `unknown` enter today

Starting points on main (verify and complete in part 1):

- `tssignature.go` signature table: `sigValidate`, `sigErrors`, `sigToJson`, `sigFromJson` type the inner parameter
  `any`; the `loose` variants (`sigFromJson`, `sigEncoderLoose`, `sigDecoderLoose`, `sigJsonSchema`) return `any`
  and cast at the factory.
- `walker.go` `useLooseInner`: picks the loose body per family from node predicates (variadic tuple wires, unions
  without typed arms, `looseIndexSig`, compact object unions, registry-serialized classes, ...). Every predicate is
  a node kind with no typed form yet.
- `typed_wire.go` `emitTypedWireLooseFallbackCode`; wire printers returning `"any"` (`json_wire_type.go`,
  `json_compact_wire_type.go`); `paramType = "any"` in `json_composite.go`; `module.go`;
  `parse_union_group.go`; `tssignature.go`.
- Per-node emitters writing `(v as any).x`, `u0: any` locals, untyped `{}` / `[]` literals and `v?: any` inlined
  functions (object unions, merged props, sub-wrapped props: see the evidence below).

## Parts

Each part: plan, build, PR, merge, before the next starts. A part ticks its line here with its PR number.

1. **Audit and contract.** List every place a type enters generated code, by position: outer parameter, inner
   parameter, inlined function parameter and return, local, literal, dependency call, cast, result. For each node
   kind, write down the types it must provide for every family: value `T`, wire `W` / `C`, and any view an emitter
   needs (for example an object union read as one object with every member's field optional, a Map's entries).
   Follow the existing pattern in `ts-go-runtypes/AGENTS.md`: one printer per output, one `PrintVisitor`
   switch over every kind (`typeprint.Printer`, like the wire type printers). Emitters read every type from it,
   never print `any` themselves. The plan goes to the owner before building.
2. **Coverage test first.** A Go test over every node kind × every family that fails when generated code holds
   `any` or `unknown` (signature, inlined functions, locals, casts), like
   `TestWireTypePrinters_PrintsOrRefusesEachKind`. It starts with a pinned list of today's gaps; each later part
   shrinks the list.
3. **Per-kind parts**, in the node order the wire types work used (atomic, arrays, objects, recursive, unions,
   others). Each part gives its kinds a typed form through the contract and removes their predicates from the loose
   path. Known gaps per kind are listed in the evidence below.
4. **Delete the loose path**: the `loose` signatures, `useLooseInner`, `emitTypedWireLooseFallbackCode` and the `"any"`
   fallbacks. A node that still cannot be typed under `--target scriptc` fails the build with a marker naming the
   scriptc bug, never a silent `any`.

Typed inputs (validators and the restore entry taking `unknown` at the outer parameter) follow the same contract;
the typed-inputs todo settles how untrusted input keeps its structural checks.

## Evidence: known gaps

Measured in the strict `--target scriptc` output of the wire types suites; use as the per-kind checklist.

- Undiscriminated object unions (`{r: number; at: Date} | {side: number; at: Date}`) and compact object unions:
  clone and compact encoders, decoders, member guards and merged-prop restores take `v: any`. A typed form needs no
  per-member validate: the encoder reads the union as one object with every member's fields optional and returns the
  merged wire type; the decoder takes that wire type and returns the union.
- Two object unions that hold each other (`type Shelf = {v: Box} | {v: Date}; type Box = {v: Shelf} | {v: Date} | number`):
  16 SC6107 findings, all from the untyped union code above. The row runs under Node only
  (`wireTypesEveryNodeJs.rows.ts`): move it to `wireTypesUnions.rows.ts` once its functions are typed.
- Sub-wrapped union props and merged props that sub-wrap (`{v: string} | {v: Date}`): `typedObjectArms` excludes
  `NeedsSubWrap`.
- Formatted objects (`TF.FormattedObject`): the decoder through the brand runs dynamic.
- Index signature next to a Date prop, recursive prop holding undefined in a union, recursive index signature and
  recursive array validators, discriminated object union and object-or-null compact forms, Map keyed by a union
  (`e0?: any`), `patternProperties` objects (their `T` and `W` print no index signature), remove unknown keys of a
  mixed index signature object.
- The empty object type `{}`: scriptc 0.5.1 flags a typed `const o: W = {}` where `W` includes `{}`. Confirm with
  scriptc whether it is a bug; if by design, the contract gives `{}` a fixed type.

## Evidence: the union gaps in detail

Measured on the collision-only union work (#808, head 93e41bd, scriptc 0.5.1). Prefixes: `A0Qb` clone encode,
`rpEK` compact encode, `Tkkg` clone decode, `q3Cv` compact decode, `Eq2V` validator, `ctxFnN` hoisted closures.
Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`; line numbers are from that head.

**Shared cause.** `Walker.useLooseInner()` (`walker.go:781`). When it fires, `innerParams` types argument 0
`any`, `innerResultType` returns `any`, `createFnInContext` (`:1066`) types closure parameters
`any` (`v?: any`), and the emitters write `any` on their locals (`const r0: any = {}`). Each gap below is one reason the gate fires: give that node a typed form and the gate goes
typed on its own.

**1. Undiscriminated object unions (clone and compact).**

- Where: `A0Qb` goes loose at `walker.go:788` (`!typedUnionArmsRoot`, `:848`); body
  `unionPrepareForJsonCloneCode` (`json_prepare_clone.go:856`), whose typed branch (`:929`) is skipped
  because `layout.typedObjectArms` (`union_flat_layout.go:704`) is false, so it casts `(v as any)` at `:958`.
  `rpEK` and `q3Cv` go loose through `compactObjectUnion` (`walker.go:839`, `:818`); `typedWireUnionLayout`
  (`typed_wire_union.go:11`) refuses compact with object members. `Tkkg` goes loose at `walker.go:817`, with untyped
  `const rN = {}` from `emitMergedPropsRebuild` / `emitMergedPropsOpenRebuild` (`json_restore_clone.go:536`, `:547`)
  and `let uN: any` from `emitTypedWireLooseFallbackCode` (`typed_wire.go:169`).
- Why: `typedObjectArms` needs one object member per arm, picked by a tag. With no tag the wire is one merged
  record, and no typed form says which member it came from.
- Typed form (probe: 0 findings under strict, correct output):

  ```ts
  type A = {a: string; b?: number};
  type B = {a: Date; c: boolean};
  type U = A | B;
  type W = {a: string; b?: number; c?: boolean}; // the merged record, W_
  function enc(v: U): W {
    const a = v.a;
    const o: W = {a: typeof a === 'string' ? a : a.toISOString()};
    if ('b' in v && v.b !== undefined) o.b = v.b;
    if ('c' in v) o.c = v.c;
    return o;
  }
  function dec(w: W): U {
    if (w.c !== undefined) {
      const r: B = {a: new Date(w.a), c: w.c};
      return r;
    }
    const r: A = {a: w.a};
    if (w.b !== undefined) r.b = w.b;
    return r;
  }
  ```

- Go: the encoder gets a "merged, no tag" branch next to `json_prepare_clone.go:929`: `const _r: W_ = {...}`,
  shared props read off `v`, member-only props behind `'k' in v` (copy `memberArmAccumulator`, `:1091`, and
  `mergedObjectPrepareLiteral`, `:975`, without `as any`). The decoder picks the member with the tests
  `mergedPropRestoreCode` (`union_flat.go:426`) already writes, then builds that member typed (copy
  `emitTypedWireUnionRestoreArms`, `typed_wire_union.go:224`, with `bindBareObjectWire` / `withMergedView` /
  `requiredReadAccessor`). Never cast the merged record to the union: `r as U` gives SC2003 (no unambiguous layout:
  the record fits two members by width). Then `typedObjectArms` (or a sibling) is true for this layout, and
  `compactObjectUnion` leaves `useLooseInner` once compact builds the same record.
- Risks: bug 17 keyed-write-order (write props in declared order), bug 20 typeof-cast-read-several-arms (read into a
  local first), bug 3 recursive-json-union-literal (build recursive rows field by field), and never cast `v` to a
  member before its test (an early member cast throws on a sibling).
- Removes: `{a: R} | {a: Date}` 9 → ~0, `{next: R | null} | {next: Date}` 20 → ~0 (bug 3 may keep a few), most of
  `{} | Date[]`. `scriptc-union-not-discriminated` is no longer reported for these rows.

**2. Merged props that sub-wrap** (`{v: string} | {v: Date}`, `{a: Tock[]} | {a: string[]}`).

- Where: encode `emitUnionAccessorCopy` / `mergedPropPrepareBody` / `emitUnionPrepareForJsonFlat`
  (`union_flat.go:167`, `:205`, `:83`) write `[i, value]` into the merged prop; decode `mergedPropRestoreCode`
  (`union_flat.go:426`, pair branch `:436-457`) reads the pair and rewrites it in place (`x = x[1]`).
- Why: besides the part 1 gate, an in-place rewrite cannot be typed.
- Typed form (probe: 0 findings, the class round trips): `W_` prints the prop as `[0, A] | [1, B]`; the decoder
  reads the pair into a new `const p`, narrows on `p[0] === n`, decodes `p[1]` into a new local, never assigns back.
  Copy `unionPairLengthCheck` (`typed_wire_union.go:337`) and `emitTypedWireUnionParseArms` (`:122`).
- Risks: bug 16 literal-tuple-slot-cast-unchecked (narrow on the const), bug 21 recursive-tuple-through-array,
  bug 7 recursive-union-set-map-arm.
- Removes: the two SC6101 "a for loop over any[]" in `q3Cv` / `Tkkg` of `{a: Tock[]} | {a: string[]}`.

**3. The empty object type `{}`.**

- Where: no JSON emitter. `T_` text from `convert/dataonlyprinter.go:69` → `typeprint/shape.go:177`
  (`ObjectText`) prints `{}`, and every function whose signature uses it is dynamic.
- Probes: `const o: {} = {}` and `function f(v: {} | Date[])` give SC6107; the same with `Record<string, never>` is
  static.
- Typed form: print an empty object member as `Record<string, never>` in `T_` and `W_` (re-check where against
  `Printer` + `PrintVisitor`: `T_` no longer goes through `printtype.go:130`). The run type already means "no keys",
  so it matches the data; user code passing a value typed `{}` may need a cast.
- Risk: bug 15 record-union-literal-as-unknown: probe `Record<string, never> | Date[]` with a literal argument first.

**4. Class members reaching guard and sub-wrap code** (`{a: Tock[]} | {a: string[]}`, `Bag[] | string[]`,
`Bag | Record<string, number>`).

- Where: member guards call the plain validator, `unionMemberValidateCheck` (`json_prepare.go:491`) →
  `Eq2V_<member>?.fn(v)`, typed by `sigValidate` (`tssignature.go`) with an `any` inner. A class with an index
  signature (`Bag`) also fails `typedObjectArms` (`union_flat_layout.go:705`, `hasIndexSignatureMember` `:488`) and
  trips `looseIndexSig` (`walker.go:789`); a class serializer writing `W_` trips `registrySerializedClass`
  (`walker.go:915`).
- Typed form: on a typed walk the guard calls the typed validator variant (`sigValidateTyped`, `tssignature.go`,
  picked by `signatureForVariant`) with the union slot type as input, or inlines `instanceof` for a class
  (copy `tryInlineLeafValidateCheck`). An index-signature member copies declared props by name and the rest with
  `for (const k in v)` into a `Record<string, X>` local (copy `emitMergedObjectOpenClone`,
  `json_prepare_clone.go:1118`).
- Risks: bug 15 (no literal typed as a union holding a Record), bug 11 mixed index, bug 19
  undefined-arm-not-narrowed, bug 20.
- Removes: most of `{a: Tock[]} | {a: string[]}` (11/+2 → ~0-3), 2-4 per `Bag` row.

**Done check for these four:** `pnpm miondevx core scriptc-suites --strict --suite wireTypesUnions` and
`--suite wireTypesClasses`, each row alone against the base, and the JSON text unchanged (no wire change).

## Evidence: body `any`s handed over by the generated code optimisation

The optimisation of the generated code (after the move to a node tree) listed these; the owner gave every one to this
work, so they are typed here through the contract, never one by one. Names are of 2026-12-24 on main: search for them.

Measured on the router corpus, the realistic app corpus of the comparison tool. Re-check:
`pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`, then count in each
file's text after `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`.

- **Most body `any`s are the loose path.** `ts` run: 451 of 1,123 typed factories are loose (inner `(v: any): any`,
  return cast); outside them the only body `any`s are the validator inputs (`v: any`, the signature table), their
  hoisted functions' `v?: any` (66), the errors lookups' `...rest: any[]` (60), the class registration slot
  `let cs_x: any`, and 3 `const r0: any`. `scriptc` run: 47 of 960 loose; outside them the validator inputs, the
  parse union try arm's `let el: any` (14), the loose fallback `let u: any` (10) and one `src: any`.
- **Body locals** (`const r0: any = {}`, `const t0: any[] = []`, `unknown[]` lists): in the loose restore and parse
  bodies (`ts` run: 88 `r0: any`, 49 `t0: any[]`, 124 `unknown[]`; `scriptc` run: 6, 0, 7). Sites: the restored
  object of a keyed walk with an index signature or a loose one (`restoredObject`, `canTypeRestoreShape`), a merged
  union object, a tuple's list (`emitTupleRestoreClone`), the plain array restore's `unknown[]`
  (`emitArrayRestoreClone`), parse's object with an index signature or an optional readonly property, parse's
  `new Array(v.length)` lists. One type per list, the item's own where it has one.
- **The compact restore's object** is `const r0: any = {a:p0}` (`emitObjectCompactFromJson`) where the restore clone's
  is typed (`restoredObject`): one builder for both, typed, once the compact wire has its contract.
- **Parse unions**: the merged union unwrap `const src0: any = {}` or `{...v}` (`emitUnpackPositionalMerged`,
  `emitKeyedSubUnwrap`); the try arm's `let el0: any = v`, declared only so a rebuilt value can be assigned back
  (`emitParseUnionTryArm`: a second local for the rebuilt value, both typed); the grouped union's hoisted
  `function(x0: any){…}` (`hoistBoolPredicateFn`).
- **Hoisted function parameters**: `?: any` even where the caller knows the type (`typeCtxFn`,
  `createFnInContext`); a function hoisted from a tuple's rest item or a Set or Map entry takes `e0?: any` where one
  hoisted from an array item takes `e0: T_x` (only the array arm stores the item type, `setTypeLocal`).
- **The merged union encoder** reads `(v as any)` for every member (`unionPrepareForJsonCloneCode`): read it once into
  a local (the gap 1 typed form above replaces it).
- **The mutate prepare** of a Map or Set builds `const ml0: any[] = []` (`emitNativeIterablePrepareForJson`): the wire
  type of an entry is known; part of the mutate typed form.
- **The keyed-write-order workaround** copies into `const _r: any={a:x as any,…}`, a cast on each value and an `any`
  around them (`buildSafeObjectCloneCode`): one of the two may be enough if scriptc still keeps the key order;
  re-check against bug 17.
- **The flat union restore** casts `(v as unknown)` in each kind test (`untypedKindsGuard`, 20 casts in 4 factories of
  the `ts` run), on loose restore bodies: gone with them, or one `unknown` local.

## Direction

The implementer plans each part. Measure first: build rows alone with `--strict --tier static-only` and list every
SC6107 / SC6101 with its generated function (`scriptc coverage --explain-dynamic`). Typing changes annotations and
casts only: the JS behaviour, the wire and the errors stay the same on Node. Check `scriptc_workarounds.json` before
choosing a typed form and reuse an existing workaround. Strict pins in `scripts/core/scriptc-suites.mjs` go down
with each part to the measured value.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing sections
"Native Fast Path" and "Compiler Limits": remove each limit as its part lands.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The coverage test passes with an empty gap list, or only gaps naming a listed scriptc bug with a repro.
- No `loose` signature, `useLooseInner` or `"any"` fallback left in the generator.
- The strict pins of the wire types suites are back down to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
