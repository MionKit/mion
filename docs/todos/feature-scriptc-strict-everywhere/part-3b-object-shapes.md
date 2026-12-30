---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 3b: object shapes typed (formatted, empty, readonly, inherited names, key order)

## Size

`complex`: one Go PR in the type function emitters and the value / wire printers (`T_`, `W_`, `C_`). It changes how
`T_` and `W_` print the empty object type `{}`, which user code can see (a value typed `{}` may need a cast), and may
add or retire a scriptc capability (bug 17): decisions the owner sees in the plan. Index signatures and pattern keys
are part 3c, a separate PR.

## Problem

After parts 1a and 1b (printers, contract), 2 (coverage test) and 3a (atomic, arrays, tuples), plain object shapes still
leave `any` in generated bodies or put the whole walk on scriptc's dynamic tier:

- **Formatted objects decode untyped.** `TF.FormattedObject<{a: Date; b: number}, {minProperties: 1}>`: the clone,
  compact and parse decoders build `const r0: any = {…}`. Recorded three times before: the umbrella's known gaps ("the
  decoder through the brand runs dynamic"), the strict tests work's PR 1 progress ("a formatted object decodes untyped:
  a typed result through its brand runs dynamic", pinned meanwhile) and its PR (#798, kept limit
  "`TF.FormattedObject` decoders: a typed result through the brand still runs dynamic").
- **The empty object type `{}`** makes every function whose signature uses it dynamic under scriptc.
- **Readonly optional properties** (`{readonly a: Date; readonly b?: string}`): the decoders build `const r0: any`,
  removeUnknownKeys `const _r: any`, because the optional member is written after the literal and TypeScript refuses a
  write to a readonly member. The format transform of a readonly property goes loose for the same reason.
- **An optional member named like an `Object.prototype` member** (`{a: Date; constructor?: string}`): the encoders and
  removeUnknownKeys copy into `{…} as unknown as W_x` / `T_x` (an `unknown` in generated code).
- **The keyed-write-order copy** (bug 17) builds `const _r: any = {a: x as any, …}` on the plain typed build.
- **The plain compact restore's object** is `const r0: any = {a: p0}` on the plain typed build, where the clone
  restore's is typed. (Under scriptc the plain one calls the typed one, whose object is typed.)
- **A mock of `object` or `{}` with key rules** fills a `Record<string, unknown>`.
- **On the plain typed build (`emitMode: 'ts'`)**, removeUnknownKeys is loose for any object with an optional or
  non-enumerable property, though its body is the same as under scriptc.

Tiny example, the formatted object's clone decoder today (`target: 'scriptc'`, probe):

```ts
function Tkkg_x(v: W_x): T_x { …; const r0: any = {a: ctxFn0(v), b: v.b}; …; return r0; }
// T_x is `{a: Date; b: number}`: the brand is not printed, so `const r0: T_x` would do.
```

## Context

### Owner rules this part follows (umbrella, 2026-12-15 unless dated)

- Goal: `scriptc build --strict --tier static-only` everywhere; no `any` and no `unknown` in generated code, inputs
  included. Nothing stays on the dynamic tier by choice; no limit is "parked", "kept dynamic" or "by design".
- The only allowed exception is a real scriptc bug: a registry entry (`scriptc_workarounds.json` + repro) with a
  minimal repro and the scriptc version.
- Pins only go down; a part that finds new findings types them in the same PR or stops and asks.
- Typing changes annotations and casts only: the JS behaviour, the wire and the errors stay the same on Node.
- Fix with a general pattern (original part 3 text): each per-kind part gives its kinds a typed form through the
  contract (part 1b) and removes their predicates from the loose path; part 4 deletes the loose path.
- scriptc workarounds read a `Profile` capability, never the target or the emit mode.
- Umbrella known gaps: "The empty object type `{}`: scriptc 0.5.1 flags a typed `const o: W = {}` where `W` includes
  `{}`. Confirm with scriptc whether it is a bug; if by design, the contract gives `{}` a fixed type."

### Decided: every typed build (owner, 2026-12-25)

Part 4 deletes the loose gate on every typed build, so this part types its kinds on the plain typed build too. Cost
here: the optional / non-enumerable predicate of the removeUnknownKeys gate and the keyed-write-order copy exist only
on the plain typed build. Superseded by the decision: "if the owner says no, both drop out".

### How it works today (main `ce9995ede`, 2026-12-30)

- Each type function is a code node tree printed as JS and as TypeScript; the walker's loose gate picks typed or loose
  per walk (part 3a's Context has the family list). Objects are built in "one literal, then optional writes": the
  decoder validates required fields, builds `const r0: T_x = {…}`, then sets optional fields (`if (el0 !== undefined)
  r0.b = el0`). The encoders do the same into `const _r: W_x` / `C_x`.
- **The restored object** (`restoredObject`, clone restore and parse) is typed only when `canTypeRestoreShape`
  agrees. It refuses: no type id; a format annotation or brand meta on the node (`FormatAnnotation`, `TypeMeta`); a
  spread wire without `fixedTuples` (part 3a, bug 4); an index signature member outside record mode (part 3c); a
  readonly member that is optional or non-enumerable; a non-public member (part 3f). Any refusal annotates `any`.
- **The plain compact restore** builds its object separately (`emitObjectCompactFromJson`) and always annotates `any`.
- **An optional inherited name.** A literal typed `T_x` where `T_x` has `constructor?: string` does not type check (the
  literal inherits `Object.prototype.constructor`, a function), so the copies cast `{…} as unknown as W_x` / `T_x`
  (`inheritedCast`, `hasOptionalInheritedProp`). The annotation beside that cast stays: scriptc refuses the later member
  write without it (SC1090). The restores name the member in the literal (`restoresInheritedName`), so one cast is
  enough there (`restoredCast`).
- **The keyed-write-order copy** (`keyedWriteReorders`): bug 17 `keyed-write-order` (scope typed, capability
  `LooseReorderedKeyedWrites`): scriptc's `JSON.stringify` writes a typed object's keys in the order of the first type
  with those keys, not in the order they were set. A compact encoder writing an optional member after a required one
  declared below it would lose Node's key order, so it builds the object dynamic (`const _r: any = {a: x as any, …}`).
  The rule is off when the profile refuses dynamic roots, so **under `target: 'scriptc'` the compact encoder keeps its
  typed object and writes declaration order** (the registry's guide: "with `target: 'scriptc'` a compact one writes an
  optional property declared above a required one in declaration order. Node writes it after the required ones"), and
  the dynamic copy only appears on the plain typed build, for an object whose compact wire keeps its keys (a merged
  union, an optional member of any type): a plain object's compact wire is an array of values. Clone keeps its typed
  object everywhere.
- **The empty object `{}`** has no JSON emitter of its own. `T_` text comes from the data-only printer through
  `typeprint.ObjectText` (`typeprint/shape.go`), which prints `{}`.
- **The removeUnknownKeys gate on the plain typed build**: without `DataOnlyValues` (scriptc-scope, shapes the wire)
  the value copy is loose on any optional or non-enumerable property (and on index signatures, part 3c; Map, Set,
  class, non-data, part 3f).
- **The format transform gate**: the in-place body is loose when any reachable node is readonly. Part 3a types
  readonly arrays and tuples through a mutable view (a contract answer); this part uses the same view for readonly
  properties.

### Facts found (probes run again on 2026-12-30)

Probe recipe: as in part 3a (scratch project, `mion-bin/mion compile --target scriptc --gen-dir gen`, and
`--emit-mode ts --fixed-tuples` for the plain typed build; read after `createRTFn:`). scriptc could not run on the
planning host, so every scriptc answer is a stage-1 gate.

- `TF.FormattedObject<{a: Date; b: number}, {minProperties: 1}>`: `T_` prints `{a: Date; b: number}`, no brand (the
  scriptc emitted types work strips brands). Its clone, compact and parse decoders still annotate `const r0: any`. So
  the "through its brand" cause of the earlier notes is likely gone and only the `canTypeRestoreShape` refusal is left:
  re-check under scriptc.
- `{readonly a: Date; readonly b?: string}`: removeUnknownKeys `const _r: any={a:new Date(v.a.getTime())};if (v.b !==
  undefined) _r.b=v.b!;`, decoders `const r0: any = {a:ctxFn0(v)}` then `r0.b = el0`.
- `{a: Date; constructor?: string}`: encoder `const _r: W_x={a:v.a.toISOString()} as unknown as W_x;`, removeUnknownKeys
  the same with `T_x`; decoders `{a:…,constructor:…} as T_x`. `{readonly constructor?: string}` takes the readonly gap
  too.
- `{}` alone: no `any` in its bodies; `T_ = {}`. Its empty copy is a hoisted `function(){return{}}` with no result type,
  so its inferred type is `{}` too. `{} | Date[]` decoders are loose (part 3d's union).
- Plain typed build, removeUnknownKeys of `{a: string; d: Date; o?: bigint}`: body byte for byte the scriptc one (`const
  _r: T_x={a:v.a,d:new Date(v.d.getTime())};if (v.o !== undefined) _r.o=v.o!;return _r;`), only the inner signature is
  `(v: any): any`. Same for `{o?: string; r: Date}` and quoted keys.
- `tsc --strict` accepts: `const r = {a: v.a.toISOString()} as W` for `W = {a: string; constructor?: string}` (one
  cast, no `unknown`); a readonly object built through `{-readonly [K in keyof T]: T[K]}` then its optional assigned;
  `const e: Record<string, never> = {}` (probe, TypeScript 5).
- Gap 3 probes (umbrella, #808 head 93e41bd, scriptc 0.5.1): `const o: {} = {}` and `function f(v: {} | Date[])` give
  SC6107; the same with `Record<string, never>` is static.

### Evidence: the empty object (umbrella gap 3, kept whole)

- Where: no JSON emitter. `T_` text from the data-only printer through `typeprint.ObjectText` prints `{}`, and every
  function whose signature uses it is dynamic.
- Probes: `const o: {} = {}` and `function f(v: {} | Date[])` give SC6107; the same with `Record<string, never>` is
  static.
- Typed form: print an empty object member as `Record<string, never>` in `T_` and `W_` (in the printers'
  `PrintVisitor`). The run type already means "no keys", so it matches the data; user code passing a value typed `{}`
  may need a cast.
- Risk: bug 15 `record-union-literal-as-unknown`, now known to be wider: once a call uses a union of a `Record<string,
  T>` and an object, `typeof` on any such record seen as `unknown`, or a spread of one, segfaults. So probe
  `Record<string, never> | Date[]` with a literal argument first, and `{} | {a: string}` in the same program.
- Part of the done check of the umbrella's four union gaps (below).

### Evidence: handed over by the generated code optimisation (kept whole for this part's sites)

- **The plain compact restore's object** is `const r0: any = {a:p0}` (`emitObjectCompactFromJson`) where the restore
  clone's is typed (`restoredObject`): one builder for both, typed, once the compact wire has its contract.
- **The keyed-write-order workaround** copies into `const _r: any={a:x as any,…}`, a cast on each value and an `any`
  around them (`buildSafeObjectCloneCode`): one of the two may be enough if scriptc still keeps the key order;
  re-check against bug 17.
- From the body-locals bullet (kept whole in part 3a): parse's object with an optional readonly property, and the
  restored object of a keyed walk that is loose for a non-index reason, are this part's.
- `ts` run, outside the loose factories: 3 `const r0: any` (likely these readonly / formatted shapes: re-count).

### What landed under this plan (2026-12-30, main `ce9995ede`)

- A restored object nothing writes to after it is built is returned as `return {…}`, no local. The format helpers type
  their parameter (`okObj0(o: object)`). No factory header type, no return cast.
- **The decoders' inherited-name cast is done.** They write the member with its value or `undefined` and cast once:
  `return {a: …, constructor: el0} as T_x`. Only the encoders' and remove unknown keys' copy still goes through
  `unknown`.
- The compact restore and parse read a typed wire under scriptc and build a typed object there. The `any` object is left
  in the plain compact restore of the plain typed build.
- **Mocks.** A mock of `object` or `{}` with key rules fills a `Record<string, unknown>` (`mockBoundedAnyKeys`). This
  part owns it, see the `{}` blocker. Mocks write into a readonly record through the run-types type `MockMutable<T_x>`,
  the precedent for part 3a's mutable view.
- New kind switches carry a `//mion:visitor`, `//mion:every-kind` or `//mion:kind-subset` label and a row test.
- **Parts 1a, 1b, 2, 3a, still to come:** the contract's mutable view (3a, printed by part 1a's printers), the gap
  reasons (1b) "optional / non-enumerable member in a value copy, optional inherited member cast in the copies, empty
  object `{}`, formatted object decoder, readonly property written in place, keyed-write-order copy (bug 17), a mock of
  `object` or `{}` with key rules".

## Blockers

- **Is `{}` a scriptc bug or by design?** Owner direction: confirm with scriptc; if a bug, a registry entry with repro;
  if by design, `{}` gets a fixed type. Solution: stage 1 asks (an upstream report through the delegate-finding flow if
  it is a bug). Either way the typed form is the same while scriptc ships 0.5.1: `T_` and `W_` print an empty object
  member as `Record<string, never>`, through the printers' `PrintVisitor` (part 1a's one printer per output, answering
  type nodes), never by text replacement. Bug 15 risk: probe `Record<string, never> | Date[]` with a literal argument
  first; if it segfaults, the union rows keep their own binary as `features/compactWireForm` does, never a dynamic
  fallback. User-visible: code passing a value typed `{}` to a typed function may need a cast; say it in the docs. The
  hoisted empty copy gets the same result type. Mocks: `{}` with key rules (`minProperties: 2`) draws an object with
  keys, which `Record<string, never>` does not describe, and scriptc checks the cast to `T_x`. So the printer answers
  the empty type only for a `{}` with no key rule, and the mock's record holds the types it draws (the filler `number`,
  the rules' own types) instead of `unknown`. If a rule's value has no nameable type, say so and ask. Rejected: printing
  `object` (admits any object, and `object` is not a struct scriptc lays out).
- **The formatted object refusal may be stale.** `T_` no longer prints brands. Solution: drop the format / brand-meta
  refusal of `canTypeRestoreShape` and annotate `T_x` (the brand-free print), then build the formatted object rows under
  strict scriptc. This also unblocks a key count rule beside an inherited name, which does not build under scriptc today
  (`docs/todos/scriptc-inherited-name-objects-build.md`, case 1). If scriptc still runs it dynamic, find the real cause
  with `scriptc coverage --explain-dynamic` and type it; a scriptc bug gets its registry entry. Rejected: a cast to the
  branded type (brands are stripped from every typed output on purpose).
- **A readonly member written after the literal.** Solution: the object is built in a local of the mutable view (part
  3a's contract answer, `{-readonly [K in keyof T_x]: T_x[K]}`), assigned, then returned as `T_x` (a view is assignable
  back with no cast). Where nothing is written after the literal, main already returns the literal. The format transform
  writes a readonly property through the same view; check bug 30 there (a write into an object scriptc did not see built
  in the same function can make every class method call dynamic) and `value-of-another-object-type` (a value of one
  object type does not compile where another is expected unless each member fits, SC2002 / SC1090) when the view goes
  back to `T_x`. Rejected: a conditional spread in the literal (`...(b !== undefined ? {b} : {})`): more allocations and
  a spread scriptc may run dynamic; a cast per write.
- **The inherited-name copy needs a cast.** TypeScript refuses `const r: W = {a: …}` when `W` has `constructor?:
  string`. Solution: one cast `{…} as W_x`, no `unknown`, in the encoders and removeUnknownKeys, as the decoders already
  do. TypeScript accepts it when the literal leaves the member out (probe). scriptc checks casts at run time: stage 1
  builds it under strict to confirm the cast is static. If scriptc refuses it, the cast stays a listed scriptc bug with
  repro. Rejected: `as unknown as` (the owner rule); naming the member with `undefined` as the decoders do (the wire and
  the copy would gain a key the value does not have).
- **Bug 17 under the plain typed build.** The dynamic copy keeps Node's key order when emitted TypeScript is built by
  scriptc. Solution, in order: (1) re-check bug 17 with the pinned scriptc: fixed → mark the entry fixed, the
  capability and the dynamic copy go; (2) not fixed → probe a compact wire type `C_` whose keyed object lists
  required members before optional ones (the order the encoder writes on Node): if scriptc's stringify follows the
  declared order of the object's own type, the typed object writes Node's order; (3) neither → the copy stays under
  bug 17 as the allowed exception, typed as far as scriptc allows (one of the two casts may be enough), and part 4
  turns it into its marker. Part 4 names this site too ("Part 3b may already have done it"): whatever this part
  leaves, it says so in the PR. Rejected: changing the Node wire's key order (a wire change).
- **The plain compact restore's object.** Solution: one builder with the clone restore (`restoredObject`): the same
  refusals (now shrunk) and the same typed answer, `T_x`. The compact positional read stays its own; only the object
  declaration is shared.
- **Optional / non-enumerable members in the plain typed removeUnknownKeys gate.** The body is the same as under
  scriptc (probe). Solution: the predicate goes for optional and non-enumerable properties; the build checks the
  JS-identical claim with the ts-emit project (typed factories on Node) and the typecheck of the typed output.
  Rejected: `DataOnlyValues` on the plain typed build (wire change).

None other found. Checked: no wire change (the `{}` print is a type, the JSON is the same); no marker API change.

## Design

### End state

- `T_`, `W_`, `C_` print an empty object as `Record<string, never>`.
- `canTypeRestoreShape` refuses only what part 3c and part 3f own (index signatures outside record mode until 3c,
  non-public members until 3f) and bug 4 (part 3a). Formatted and branded objects, readonly optional and
  non-enumerable members are typed: the object is a `T_x` local, or a local of its mutable view when a readonly member
  is written after the literal.
- One object declaration builder for the clone restore, the compact restore and parse.
- The inherited-name copies use one `as T_x` / `as W_x` cast, no `unknown`, like the restores.
- A mock of `object` or `{}` with key rules fills a record of the types it draws, no `unknown`.
- The keyed-write-order copy is gone (bug 17 fixed or the `C_` order form) or is the only bug-17 gap left, named.
- The format transform writes readonly properties through the mutable view.
- The removeUnknownKeys gate no longer matches optional or non-enumerable properties on the plain typed build.

### Stages (each leaves the tree working)

1. **Re-check and measure.** This todo against main; the probe recipe on the shapes above, both builds; with the pinned
   scriptc: `Record<string, never>` alone and in a union with a literal argument (bug 15), the formatted object's
   decoder typed, the mutable view, the inherited-name single cast, bug 17's repro and the `C_` order probe. Ask
   scriptc about `{}` (upstream, through delegate-finding). Record each answer.
2. **`{}` print.** The printers' empty-object answer, its row tests, the docs note.
3. **Restored objects.** The shrunk refusal list, the mutable view local, one builder for clone, compact and parse.
4. **Inherited-name cast, keyed-write-order, removeUnknownKeys gate, readonly format transform, the mock's key-ruled
   `{}`.** One commit each.
5. **Proof.** Go and JS suites (node, fixed-tuples, ts-emit), scriptc suites full and `--fixed-tuples`, pins down to
   the measured value, part 2's gap list shrunk; the union rows' done check below for gap 3.

## Tests

- Go, printers: `{}` prints `Record<string, never>` in `T_`, `W_`, `C_`, alone, as a member and in a union.
- Go, typed bodies (both builds): the formatted object's decoders typed `T_x`; readonly optional members built in the
  mutable view and returned as `T_x`; the inherited-name copy with one `as` cast; the compact restore's object typed;
  removeUnknownKeys of an object with optional and non-enumerable members typed on the plain typed build; the readonly
  property format transform typed; the keyed-write-order copy per the stage 1 answer; a mock of `{}` with
  `minProperties` holds no `unknown`.
- JS: the existing suites (validation, JSON, parse, format transform) on Node and in the ts-emit project; the
  formatted object rows round-trip unchanged.
- scriptc suites: formatted object, readonly, inherited-name and `{}` rows build strict; pins down.
- Done check of the umbrella's union gaps, for gap 3: `pnpm miondevx core scriptc-suites --strict --suite
  wireTypesUnions` and `--suite wireTypesClasses`, each row alone against the base, and the JSON text unchanged (no
  wire change).

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop "an
optional property named like an `Object` method (`constructor?: string`)" from the dynamic-path bullet when it passes
strict (formatted objects have no row); add one line that a value typed `{}` passed to a typed function may need a cast
(the empty object is `Record<string, never>` in typed output). Section "Native Fast Path": nothing.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: the type fuzz harness already generates objects with optional, readonly and formatted members, and the
generated code oracle compares base and head results; the round trip is the oracle.

## Out of scope

- Index signatures, records, `patternProperties`, mixed index signatures (bug 11), the raw key copy, the sibling
  patterns predicate, the format transform's rebuilt record: part 3c.
- `{} | Date[]` and every object union: part 3d.
- Non-public members, classes: part 3f.

## Limits

- If scriptc declares `{}` by design, `Record<string, never>` is the permanent spelling; user code holding a `{}`
  value may need a cast to pass it.
- If bug 17 is open and the `C_` order probe fails, the compact encoder of an object with an optional member declared
  above a required one stays the bug-17 gap on the plain typed build until scriptc fixes it.

## Done when

- No `any` / `unknown` left in object-shape bodies (formatted, readonly optional, inherited names, compact restore,
  `{}`), on both builds, except a bug-17 gap naming its registry entry if stage 1 found no typed form.
- The removeUnknownKeys gate has no optional / non-enumerable predicate; the format transform has no readonly-property
  reason.
- Part 2's gap list lost this part's rows; Go and JS suites pass; scriptc suites pass with no pin raised, each pin this
  part moved lowered to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
