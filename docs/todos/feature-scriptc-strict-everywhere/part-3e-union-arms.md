---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3e: union arms typed on every typed build, typed member guards

## Size

`complex`: one Go PR in the union layout, the union arms of every JSON family, parse, the validator's union arm and
the scriptc capability registry. It widens the typed union arms capability from scope `scriptc` to scope `typed` (the
plain typed build then emits member-by-member union code: same JS behaviour and wire, different generated text), and
adds one new emitted piece, the typed member guard. Owner-visible: the scope change (decided by the owner,
2026-12-25, with the every-typed-build rule below).

## Problem

After parts 1a to 3d, unions still leave these gaps:

- **On the plain typed build (`emitMode: 'ts'`) every root union walk is loose**, even `string | number | boolean`:
  typed union arms (`TypedUnionArms`) are a scriptc-only capability. The router corpus measure: the plain typed build
  has 451 loose factories of 1,123 typed ones, scriptc 47 of 960, mostly because typed union arms, data-only values
  and static class handlers are scriptc-only. Part 4 deletes the one loose gate everywhere, so it needs union arms
  typed on every typed build.
- **Union layouts the typed arms refuse**, which fall back to `let u0: any` (`emitTypedWireLooseFallbackCode`): an
  atomic member read by its JSON kind next to an array or object member (`number | Date[]`, `(number | string[])[]`,
  `{[k: string]: {a: string} | string}`), and the same for recursive union arms (`(number | NestedList)[]` items,
  `Dict | string` values: `let u0: any = el0 … u0 = q3Cv(u0)`), atomic members sharing one JSON kind, a Map keyed by
  a union on the plain typed build (`let u0: any = mk0`).
- **Union member guards call the plain validator** (`Eq2V_<member>?.fn(v)`, input `unknown`, inner `any`), and class
  members reaching guard code (umbrella gap 4).
- **Validators with typed input cast a union value `(v as any)`** whenever the union has more than one non-nullish
  member and one is complex (`unionNeedsAnyCast`, `castUnionAccessor`): `{a: string} | {b: Date}`, `Date[] |
  string[]`, the tagged union, `Date | string`, a tuple beside a string, an optional union prop `(v.p as any)`.
- **Parse union locals**: the try arm's `let el0: any = v`, declared only so a rebuilt value can be assigned back
  (`emitParseUnionTryArm`); the kept list `let kept0: any`; the grouped union's hoisted `function(x0: any){…}`
  (`hoistBoolPredicateFn`).
- **The flat union restore** casts `(v as unknown)` in each kind test (`untypedKindsGuard`, 20 casts in 4 factories of
  the router corpus's plain typed run), on loose restore bodies.
- **The proven tag cast** (`'a' as any`) and **the union dropped key probe** (`((w: any) => {try …})`).
- **The tuple member pick**: the encoder picks a tuple member by its validator, which reads `v: any` (+1 finding per
  tuple member type in the strict union suite).

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` / `unknown` in generated code. Nothing stays
  dynamic by choice.
- The only allowed exception is a real scriptc bug with a registry entry, minimal repro and scriptc version.
- Pins only go down; new findings are typed in the same PR or the part stops and asks.
- Typing changes annotations and casts only: JS behaviour, wire and errors stay the same on Node.
- Fix with a general pattern (original part 3 text); scriptc workarounds read a `Profile` capability, never the target
  or the emit mode.

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the loose gate on every typed build, so it assumes the per-kind parts type their kinds on the plain
typed build too. This part carries most of that cost: widening `TypedUnionArms` to scope `typed` is the single change
that moves most of the 451 loose factories of the plain typed build. The owner said yes (2026-12-25), as recommended
(one code path for every typed build, the loose path deleted). Superseded by the decision: the fallback "this part
keeps the scope at `scriptc`, the plain typed build keeps its union walks loose, and part 4 must keep a gate for
it".

### How it works today (main `ce9995ede`, 2026-12-30)

- The capability registry (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`) holds `typed-union-arms`
  (capability `TypedUnionArms`, scope `scriptc`, no bug): "An any view of a union runs on the dynamic tier: unions
  encode and decode member by member, each through its own type, and an undiscriminated object union is reported."
  Scope decides on which profiles it is active (`scriptc` only, `typed` every typed build, `all`).
- **Root gate**: a wire walk (clone and compact encoders) of a root union is loose unless `typedUnionArmsRoot` (needs
  the capability and a layout with typed object arms); the value copy (removeUnknownKeys) of a root union is loose
  unless the capability is on; a typed-input restore of a root union is loose unless `typedUnionArmsDecodeRoot`; a typed
  parse of one keeps its typed signature and falls back inside (`let u0: any`).
- **`typedWireUnionLayout`** (`typed_wire_union.go`) refuses: no capability or the union-member-keys families
  (`ChecksUnionMemberKeys`); compact with object members (part 3d); no typed object arms; a merged prop with more than
  one candidate (unless it is the discriminant); and any atomic member without a direct value test that is read by its
  JSON kind when that kind is array or object, or when another bare member shares the kind (`bareKindShared`). A refusal
  reaches `emitTypedWireLooseFallbackCode` (`typed_wire.go`), which writes `let u0: any`.
- **Member guards**: an encoder picks the member a value belongs to with `unionMemberValidateCheck` (`json_prepare.go`):
  a leaf member inlines its own check (`tryInlineLeafValidateCheck`); any other calls the plain validator through the
  cache, `Eq2V_<member>?.fn(v)`, typed by the plain validate signature (input `unknown`, inner `any`). The typed
  validate signature exists (`sigValidateTyped`, `tssignature.go`: input the value, result `boolean`), picked today by
  `signatureForVariant(tag, typedInput)` only for the typed-input validator variant.
- **Typed-input validators' union arm** (`validate.go`) casts `v` to `any` for the whole union when `unionNeedsAnyCast`:
  more than one non-nullish member and one object-like, array, tuple, class or named member. TypeScript cannot narrow
  the arms' property reads without it.
- Related scriptc bugs (registry): bug 15 `record-union-literal-as-unknown` (once a call uses a union of a
  `Record<string, T>` and an object, `typeof` on such a record seen as `unknown` segfaults; no workaround, the suite
  holding it runs its own binary); bug 11 (part 3c); bug 16 `literal-tuple-slot-cast-unchecked`; bug 18
  `date-from-narrowed-union` (`new Date(s)` dynamic when `s` was narrowed out of `string | 0`, capability
  `CastsDateConstructorArg`); bug 19 `undefined-arm-not-narrowed` (a union value checked by `typeof v === 'undefined'`
  still converts as the whole union into a tuple slot typed `undefined | null`, SC2003; no workaround: a union's
  undefined member writes the `null` JSON holds, so mion never converts it); bug 20 `typeof-cast-read-several-arms`
  (`typeof` over a cast property read matching several union arms does not compile, SC1090, capability
  `CastsTypeofOperand`, so a typed union encoder casts that operand to `object | null`).
- From the strict tests work (its PR, #798): "Typed union encoders: a cast property read casts its `typeof` operand to
  `object | null` and asserts its tag read (`!`), both TS-only" and "Nullable discriminated union arms read through a
  cast accessor: the tag read gets a TS-only `!`"; "Undefined union arm: typed encoders write `void v` (new scriptc bug
  19)". These stay as they are unless stage 1 finds bug 19 or 20 fixed.

### Facts found (probes run again on 2026-12-30)

Probe recipe: as in part 3a (`mion-bin/mion compile --target scriptc --gen-dir gen`; `--emit-mode ts --fixed-tuples`
for the plain typed build; read after `createRTFn:`). scriptc could not run on the planning host.

- The recursive union arm loose (`number | NestedList` items, `Dict | string` values) is the **union layout**, not
  recursion: non-recursive `number | Date[]`, `(number | string[])[]` and `{[k: string]: {a: string} | string}` write
  the same `let u0: any` fallback. So the umbrella's "recursive" group has no cause of its own: its union arms land
  here, its validators in parts 4 and 5, its circular skeleton in part 4.
- Under scriptc, typed-input validators (`mjzh`) cast `(v as any)` throughout for `{a: string; b?: number} | {a: Date;
  c: boolean}`, `{a: string} | {b: Date}`, `Date[] | string[]`, the tagged union, `Date | string`, a tuple beside a
  string, `{p?: Date | string}` (`(v.p as any)`) and the sub-wrapped union; a self call reads `mjzh((v[i0] as any))`.
- On the plain typed build every root union encoder is loose, the recursive clone encoder of a union is loose, and the
  Map keyed by a union's parse uses the fallback `let u0: any = mk0`.
- Router corpus (handed over by the generated code optimisation; re-measure at the start, the counts are of 2026-12-24:
  `pnpm miondevx core output-compare --variant rpc-router/ts --variant rpc-router/scriptc --keep`, count after
  `createRTFn:` under `node_modules/.cache/mion-compare/results/head/rpc-router/<run>/gen`): **most body `any`s are the
  loose path**. Plain typed run: 451 of 1,123 typed factories are loose (inner `(v: any): any`); outside them the only
  body `any`s are the validator inputs (`v: any`, the signature table), their hoisted functions' `v?: any` (66), the
  errors lookups' `...rest: any[]` (60), the class registration slot `let cs_x: any`, and 3 `const r0: any`. scriptc
  run: 47 of 960 loose; outside them the validator inputs, the parse union try arm's `let el: any` (14), the loose
  fallback `let u: any` (10) and one `src: any`. (Owners: validator inputs and errors lookups part 5, hoisted functions
  part 4, class slot part 3f, `const r0` part 3b, `src` part 3d, try arm and loose fallback here.)
- wireTypesUnions pin `{SC6101: 2, SC6107: 117}`: "34 for the untyped code the emitters still write for an object
  union (… a colliding union inside 4, a tuple beside a string 6); +1 per tuple member type, the validator the encoder
  picks it by reads `v: any` (3 + 3 + 3 + 4 with their collisions)". This part's share: colliding inside 4, tuple
  beside a string 6, the tuple member picks 13. The "+2 per row holding a colliding union (`Date | string`, `bigint |
  string`), the generated restore entry's `(v: unknown)` cast into the union wire, 11 rows" is the typed entry input:
  part 5.

### Evidence: gap 4, class members reaching guard and sub-wrap code (umbrella, kept whole)

`{a: Tock[]} | {a: string[]}`, `Bag[] | string[]`, `Bag | Record<string, number>`. Measured on #808 head 93e41bd; every
function named here is still on main (2026-12-30).

- Where: member guards call the plain validator, `unionMemberValidateCheck` (`json_prepare.go`) →
  `Eq2V_<member>?.fn(v)`, typed by `sigValidate` (`tssignature.go`) with an `any` inner. A class with an index signature
  (`Bag`) also fails `typedObjectArms` (`union_flat_layout.go`, `hasIndexSignatureMember`) and trips `looseIndexSig`
  (`walker.go`); a class serializer writing `W_` trips `registrySerializedClass` (`walker.go`, part 3f).
- Typed form: on a typed walk the guard calls a typed validator with the union slot type as input (`sigValidateTyped`,
  `tssignature.go`, picked by `signatureForVariant`), or inlines `instanceof` for a class (copy
  `tryInlineLeafValidateCheck`). An index-signature member copies declared props by name and the rest with `for (const k
  in v)` into a `Record<string, X>` local (copy `emitMergedObjectOpenClone`, `json_prepare_clone.go`).
- Risks: bug 15 (no literal typed as a union holding a Record), bug 11 mixed index, bug 19 undefined-arm-not-narrowed,
  bug 20.
- Removes: most of `{a: Tock[]} | {a: string[]}` (11/+2 → ~0-3), 2-4 per `Bag` row.
- Done check (for gaps 1 to 4): `pnpm miondevx core scriptc-suites --strict --suite wireTypesUnions` and
  `--suite wireTypesClasses`, each row alone against the base, and the JSON text unchanged (no wire change).

### What landed under this plan (2026-12-30, main `ce9995ede`)

- A cast accessor is one node, a proven tag cast is still `'a' as any`; arrows are function nodes (the dropped key probe
  and the grouped predicate still take `any`). No factory header type, no return cast.
- **scriptc facts found since, that the guards meet:**
  - bug 38 `narrowed-union-keeps-its-type` (capability `SettlesAnswersFirst`): after a `typeof` test scriptc still sees
    the whole union, and an optional chain on it (`v?.[0]`, `v?.['b-c']`) crashes. A guard reads with no `?.` on the
    narrowed value;
  - `value-of-another-object-type`: a value of one object type does not compile where another is expected (SC2002,
    SC1090), even after a type guard, unless each member fits. So `v is T_member` alone may not let the arm hand `v` to
    a function taking `T_member`. It compiles when narrowed from `unknown`, which is not an option here: stage 1 checks
    the guard with the arm's next call;
  - bug 15 is wider: the crash also needs only a call over a union of a `Record<string, T>` and an object, and a spread
    of the record crashes too.
- New kind switches carry a `//mion:visitor`, `//mion:every-kind` or `//mion:kind-subset` label and a row test.
- **Mocks** call validators only for the type's rules (part 5's typed inputs) and pick a union arm by number, so they
  use no member guard.
- **Part 5 (typed inputs by default), after this part,** removes the `typedInput` option and its variant axis entirely;
  its union validator arms reuse this part's typed member guard. So the guard is described below without the variant
  name, and must not depend on `ctx.TypedInput()` or `signatureForVariant`'s `typedInput` flag.
- **Parts 1a to 3d, still to come:** gap reasons "root union without typed arms", "`(v as any)` reads", "flat union
  restore `(v as unknown)`", "parse union locals", "grouped union predicate", "union dropped key probe", "proven tag
  cast", "typed-input union child read"; part 3d's typed object arms for undiscriminated and compact object unions.

## Blockers

- **Widening `TypedUnionArms` to every typed build.** On Node the member-by-member code must do the same thing as the
  flat code: same wire, same errors (the capability carries no `shapesWire`). Solution: change the registry scope to
  `typed`; run every JS suite in the ts-emit project and the generated code oracle (base vs head) over the router corpus
  to prove the output and errors identical. Bug 20's capability (`CastsTypeofOperand`) is scope `scriptc`, and the cast
  it adds sits in the typed arms: check whether the plain typed build, compiled by scriptc, now needs it, and widen its
  scope with this one if so. The undiscriminated-union warning the capability reports must not reach plain typed builds
  for shapes part 3d typed (if no case is left, the warning goes with every trace). Rejected: a second, plain-build-only
  typed union path (two paths to keep, against the one-contract rule).
- **Atomic members read by JSON kind next to an array or object member.** The typed arm needs a test that tells the
  members apart on the wire. Solution: each bare member's arm narrows by its JSON kind with a typed guard on the wire
  slot type (`Array.isArray(u)` for the array member, `typeof u === 'object' && u !== null` for the object member,
  `typeof u === 'number'` for the number), and an atomic sharing a kind with another bare member is decided by the
  member's own value test, in declared order, as the loose code does today. The local is typed by the wire slot union,
  never `any`. Recursive arms use the same form (the arm calls the member's typed decoder). Rejected: keeping the
  fallback (the rule); a per-member try (cost on every value).
- **The typed member guard** (the supervisor's seam with part 5). Solution: a guard per (member, slot): input the union
  slot type (the union's value type, or the type of the prop holding it), result `v is T_member`. Leaf members inline
  their check (as today); class members inline `instanceof` (copy `tryInlineLeafValidateCheck`); compound members call
  a typed validator whose input is the slot type and whose body narrows before it reads (object test plus `'k' in v`
  for the member's required props, `Array.isArray` plus length for arrays and tuples). The union emitter picks this
  signature itself; it never goes through the `typedInput` option or `signatureForVariant`'s typed-input flag, so it
  survives part 5 removing them, and part 5's union validator arms call the same guard. An index-signature member
  copies declared props by name and the rest with `for (const k in v)` into a `Record<string, X>` local (copy
  `emitMergedObjectOpenClone`). Risks: bug 15 (never a literal typed as a union holding a Record), bug 11, bug 19,
  bug 20 (read the operand into a local first). Rejected: calling the plain validator (input `unknown`, inner `any`);
  casting the value to the member before the test (an early member cast throws on a sibling under scriptc).
- **The validator's union cast `(v as any)`.** Solution: the union arm of the validator tests each member through the
  typed member guard above, so no cast of the whole union is needed; `unionNeedsAnyCast` goes with its one use. Self
  calls of a recursive validator pass the narrowed value. Rejected: a cast per read.
- **Parse union locals.** Solution: the try arm declares one local for the input (the slot type) and a second for the
  rebuilt value (the member's type), both typed, instead of one `any` assigned back; the kept list is typed by the
  member's list type; the grouped predicate's parameter takes the slot type. Rejected: a cast at the assignment.
- **The flat union restore `(v as unknown)`.** It sits only on loose restore bodies. Solution: gone with them; if one
  survives, one `unknown`-free local of the wire slot union read once.
- **The proven tag cast `'a' as any`** and **the dropped key probe `((w: any) => {try …})`.** Solution: the tag is a
  literal of the discriminant's type, written as such (`'a' as const` or the literal in a typed slot); the probe takes
  the wire slot type.
- **The tuple member pick.** Solution: the encoder picks a tuple member through the typed member guard (input the slot
  type, `Array.isArray` plus length first), so no `v: any` validator.
- **Bug 19 and bug 20.** Solution: keep `void v` for the undefined member and the `object | null` operand cast with the
  tag `!` (TS-only, both under their registry entries); re-check with the pinned scriptc in stage 1 and drop each if
  fixed.

None other found. Checked: no wire change; no marker API change.

## Design

### End state

- `typed-union-arms` has scope `typed`: every typed build encodes and decodes unions member by member.
- `typedWireUnionLayout` refuses nothing for a reason this part owns; no `let u0: any` fallback is reachable.
- Union member guards are typed member guards (input the slot type, result a type predicate), shared with part 5's
  validator arms. No `Eq2V_<member>?.fn(v)` from a typed walk.
- No `(v as any)` union cast in validators; no `any` parse locals, grouped predicate, proven tag cast or dropped key
  probe.
- Bug 19 (`void v`) and bug 20 (operand cast, tag `!`) stay as named exceptions unless fixed.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the shapes above, both builds; the router
   corpus count; with the pinned scriptc: the typed member guard on `{a: string} | {b: Date}`, `Date[] | string[]` and
   a class member; the atomic-next-to-array arm; bug 19 and bug 20 repros. Record each answer.
2. **Typed member guard.** The guard signature and its emitter; member guards on typed walks use it.
3. **Validator union arm.** Drop the cast through the guard.
4. **Layout refusals.** Atomic read by JSON kind, shared kinds, recursive arms, Map union keys; the fallback becomes
   unreachable for these reasons.
5. **Parse locals, flat restore, tag cast, dropped key probe.**
6. **Widen the scope.** Registry `typed`; the ts-emit project and the generated code oracle prove the same output.
7. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, the
   wireTypesUnions pin lowered by this part's share, part 2's gap list shrunk.

## Tests

- Go: typed member guards for leaf, class, object, array and tuple members (the signature, the narrowing before reads,
  no `any`); the validator union arm without a cast; each former layout refusal (`number | Date[]`,
  `(number | string[])[]`, `{[k: string]: {a: string} | string}`, `(number | NestedList)[]`, `Map<string | undefined,
  number>`) typed in clone, compact and parse; the parse try arm's two locals; the guard is chosen with no typed-input
  flag set.
- Go, profile: the registry scope change; the plain typed profile reports typed union arms on.
- JS: every union suite in the ts-emit project and on Node, JSON text and error lists unchanged.
- The umbrella's done check above.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop the
union lines this part types; keep bug 19 / 20 lines if still open. The plain typed build has no user page listing
union limits (re-check with a search for "union" under `container/website/content/02.runtypes/`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The type fuzz harness generates unions; make sure it mixes atomic members with array and object members and atomic
members sharing a JSON kind. Oracle: the round trip and the generated code oracle's base vs head comparison, run in
the ts-emit project too (the scope widening).

## Out of scope

- Object union forms (merged records, pairs, compact object unions, parse unwrap): part 3d.
- The recursive index signature validator (val 2) and the recursive array validator (val 1) of the seed table, and
  their hoisted `ctxFn0(v: any): any`: part 4 (unsigned hoisted functions) and part 5 (validator inputs).
- The circular guard encoder and the circular skeleton constant `const cyP: any`: part 4 (planned there; part 1b's
  table listed the skeleton under recursive kinds).
- The generated restore entry's `(v: unknown)` cast (+2 per colliding union row): part 5 (typed entry input).
- The Map keyed by a union's hoisted key entry `e0?: any` (clone and compact encoders, 2 in the seed table; the
  wireTypesOthers pin's "untyped entry the encoders still take for a Map keyed by a union"): part 4 (hoisted function
  parameters). Its parse fallback `let u0: any = mk0` is this part's.
- Static class handlers on the plain typed build: part 3f.

## Limits

- Bug 19 and bug 20 keep their TS-only workarounds while open; bug 15 keeps the suite holding a Record union literal
  in its own binary.

## Done when

- `typed-union-arms` is scope `typed`; no loose fallback reachable for a union reason; typed member guards replace the
  plain validator calls on typed walks and are shared with part 5; no `(v as any)` union cast.
- The done check passes; JSON text and errors unchanged on Node and in the ts-emit project.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin
  this part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
