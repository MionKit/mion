---
type: feature
spec: full-plan
status: done
created: 2026-12-02
---

# Print the JSON wire type of every type

Part 1 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 1 and
blocker 3. Paths below are from the repo root. `typefunctions/` means `ts-go-runtypes/pkg/cachegen/typefunctions/`.

## Problem

A native build (scriptc, a TypeScript to native compiler with no JS engine) parses a request with
`JSON.parse(x) as SomeType` and needs a real type for what it stringifies. The JSON on the wire is not `T`:

- Dates, bigint, URL are strings. Map and Set are arrays.
- A union can travel inside an envelope: `[index, value]`.
- Optional tuple slots become `null`.

Today nothing prints that shape:

- `--emit-mode ts` prints the data type of each type id, `t/<id>.ts` exporting `T_<id>`
  (`ts-go-runtypes/pkg/compiler/resolver/typemodules.go:12`), not the wire type.
- The JSON functions are typed `(v: T_<id>) => unknown` and `(v: unknown) => T_<id>` (`typefunctions/tsmark.go:102-103`).
- `JSONShape<T>` (`packages/run-types/src/runtypes/jsonShape.ts`) is a mapped type. It cannot follow the union
  rules, says so in its own header (`jsonShape.ts:24-27`), and is wrong for one common case (see finding F1).

So the resolver, which already decides the wire shape, must print it. One printer, read from the same code the
encoders use, so the two cannot drift.

**Strict rule** (user decision, general plan blocker 6): a static (native) build is fully typed across the whole
program. No `any` and no `unknown`: not in user types that reach a route or a run-type function, not in generated
code, not in mion's runtime on the static path. For this work that means:

- The parse form `WP_<id>` never holds `any` or `unknown`. It is fully typed or it does not exist.
- A type with no fully typed parse form is refused by a static build with a build error. No escape hatch.
- The other emit modes keep today's rule: a written `any` / `unknown` is data and prints as `unknown` in `W_<id>`.

## What the wire really is (read from the emitters)

One wire for the `clone` and `mutate` strategies: `mutate` writes the same shape and only keeps extra keys
(`typefunctions/json_prepare_clone.go:12-13`). The `compact` strategy is a different wire and is out of scope.

`W(X)` = wire type of `X`. Pointers are to the clone encoder unless noted. Every row was also checked by running the
emitted encoders on sample values.

### Per kind

| Run type | Wire type `W` | Where |
| --- | --- | --- |
| `string`, `number`, `boolean`, `null` | the same | `json_prepare_clone.go:73-78` |
| string, number, boolean literal | the same literal | `json_prepare_clone.go:162-170` |
| `bigint` | `string` (decimal digits) | `json_prepare_clone.go:83-84` |
| bigint literal `1n` | `'1'` | `json_prepare_clone.go:163-165` |
| enum | union of its member values, `0 \| 1` or `'a' \| 'b'` | noop arm, `json_prepare_clone.go:73-78` |
| template literal | the same template literal type | `json_prepare_clone.go:140-141` |
| `any`, `unknown` | `unknown` in `W`. No parse form: a static build refuses the type | `json_prepare_clone.go:73-78` |
| `object` | `object` in `W`. No parse form: scriptc reads it as a runtime-typed value (`rv2/k4`) | same |
| `Date` | `string` (ISO) | `json_prepare_clone.go:104-105` |
| `URL` | `string` (href) | `json_prepare_clone.go:106-107` |
| Temporal types | `string` (`toJSON()`) | `json_prepare_clone.go:99-101` |
| `Map<K, V>` | `[W(K), W(V)][]` | `json_prepare_clone.go:850-889` |
| `Set<T>` | `W(T)[]` | same |
| `T[]` | `W(T)[]` | `json_prepare_clone.go:533-548` |
| tuple, fixed | `[W(A), W(B)]` | `json_prepare_clone.go:550-611` |
| tuple, optional slot `[A, B?]` | `[W(A), (W(B) \| null)?]` | `json_prepare_clone.go:592-596`, `:606-609` |
| tuple, rest `[A, ...B[]]` | `[W(A), ...W(B)[]]` | `json_prepare_clone.go:576-585` |
| object, interface | `{k: W(v); k2?: W(v2)}`, declared keys only | `json_prepare_clone.go:225-298` |
| index signature | `{[key: string]: W(V) \| W(each named value)}` beside the named keys (JSON keys are strings) | `json_prepare_clone.go:301-341`, `:624-651` |
| class (user class) | same as an object over its data properties | `json_prepare_clone.go:108-110` |
| `undefined` as array item, tuple slot or union payload | `null` | JSON writes `null`; decoder sets it back, `json_restore.go:61-63` |
| required property typed `undefined` or `void` | key left out: print `k?: null` | `json_prepare_clone.go:95-96`, `json_restore.go:61-64` |
| root `undefined` / `void` | `[null]`, the encoder's root wrap (Found while building) | `json_composite.go:218-229`, `:250-255` |
| union | see the union rules | `union_flat_layout.go:118` |
| intersection | never reaches the emitters (the checker resolves it first) | `json_shared.go:11-12`, `:42-43` |
| formats (`TF.*`) | wire of the base kind, brand gone | the JSON emitters have no format arm |

Things that are dropped or have no wire:

| Case | Result | Where |
| --- | --- | --- |
| property whose value is a function, symbol, `RegExp`, `Promise`, non-serialisable native, `never` | key not printed | `union_strip.go:35-59`, `json_prepare_clone.go:262-266` |
| method, static member, symbol key, unsafe name (`__proto__` ...) | key not printed | `json_prepare_clone.go:237-244`, `union_strip.go:35-46` |
| index signature with a symbol key or a function value | signature not printed | `union_strip.go:61-77` |
| union member that is not data | member removed before indexes are given | `union_strip.go:123-152` |
| root, array item or tuple slot that is not data | no wire, the encoder always throws: print `never` | `json_prepare_clone.go:80-93`, `:113-119`, `:130-132` |
| property the encoder guards by "is it enumerable" | printed optional | `json_prepare_clone.go:279-283` |

Optional members:

- `a?: T` prints `a?: W(T)`. A missing key stays missing (`json_prepare_clone.go:369-376`).
- The resolver removes `undefined` from an optional member's type, so `a?: T | undefined` is the same as `a?: T`
  (`ts-go-runtypes/pkg/cachegen/runtype/serialize.go:247-255`, `:1216-1219`). Same for optional tuple slots (`:882-887`).
- `a: T | undefined` (required) is a real union and takes the envelope. See U6.

Decoder is looser than the encoder in one place. The wire type describes what the ENCODER writes:

- an optional tuple slot accepts a missing slot or `null` (`json_restore.go:276-282`).

Today the decoder is also looser for bigint: it accepts a whole JSON number
(`typefunctions/bigint_wire.go:40-42`). DECIDED by the user: encoder and decoder use ONLY strings. This work
removes that branch, in every build (Plan step 6).

### Union rules

Example type and what the encoder really wrote:

```ts
type A = Date | number | string[];          // [0, number] | [1, string[]] | [2, string]
type B = string | undefined;                // [0, null] | [1, string]
type C = boolean | Date;                    // [0, false] | [1, true] | [2, string]
type D = {a: string; b: number} | {a: string} | Date; // [2, string] | [-1, {a: string; b?: number}]
type E = {kind: 'c'; v: Date} | {kind: 's'; v: bigint} | string;
// [0, string] | [-1, {kind: 'c' | 's'; v: [0, string] | [1, string]}]
```

- **U1. Member order, so the index.** Not the source order.
  1. The checker's own member order (`serialize.go:702`). `boolean` is two members, `false` and `true`. An enum is
     one member per value.
  2. Reordered once: simple members first, then object literals and classes (Date, Map, Set count as classes here),
     wider object shapes before narrower ones, `any` / `unknown` last
     (`ts-go-runtypes/pkg/cachegen/runtype/union_safeorder.go:13-31`, `:35-56`, `:60-121`).
  3. Members that are not data are removed (`union_strip.go:123-152`).
  4. Index = position in that final list (`union_flat_layout.go:120-124`, `OriginalIndex`).
- **U2. No envelope** when every member is "JSON compatible": the value travels as it is and the decoder does
  nothing (`union_flat_layout.go:174-177`, `:333-345`, `union_flat.go:281-284`).
  Compatible: string, number, boolean, null, any, unknown, object, enum, template literal, non-bigint literals, and
  arrays, tuples, objects, records built only from those (`json_compat.go:53-124`).
  So `'a' | 'b'`, `string | number`, `string | null`, `{a: string} | string`, tagged object unions without Dates,
  and `Record<string, number> | {ok: true}` all stay raw.
- **U3. Envelope** as soon as one member is not compatible: bigint, `undefined`, `void`, bigint literal
  (`json_compat.go:73-74`, `:64-71`), Date, URL, Temporal, Map, Set (`json_compat.go:145-160`), or anything holding one.
  A named user class member always forces it, even when its fields are plain (`union_flat_layout.go:178-182`).
- **U4. All or nothing.** In an enveloped union every value is wrapped, the plain members too (`union_flat.go:88-91`).
- **U5. Two kinds of arm.**
  - Atomic members get `[index, W(member)]` (`json_prepare_clone.go:682-686`). Atomic = primitives, literals,
    arrays, tuples, Date / Map / Set / URL / Temporal, an object with an index signature, a named user class
    (`union_flat_layout.go:129-153`).
  - Object literals and anonymous classes are merged into ONE arm `[-1, merged]` (`json_prepare_clone.go:755-758`),
    even when there is only one. Their positions still use up indexes, so atomic indexes can have gaps (type `D`).
- **U6. `T | undefined` is not special.** `undefined` is a member like any other, it sorts first, payload `null`.
  `string | undefined` is `[0, null] | [1, string]`. `string | null` stays raw. Only the optional `?` skips this.
- **U7. The merged object** (`union_flat_layout.go:355-460`):
  - keys = every property name of the object members, in first seen order.
  - a key is required only when every member declares it, none as optional, none dropped (`:457`).
  - one type for a key: `W(type)`.
  - several types for one key, all compatible: raw union of them (`:184-198`, `json_prepare_clone.go:810-812`).
  - several types, one not compatible: every value of that key is `[candidateIndex, W(candidate)]`, where
    candidateIndex is the first seen order of distinct child type ids (`:429-441`, `json_prepare_clone.go:817-836`).
- **U8. Decode.** An enveloped union must arrive as a 2 item array, else the decoder throws. Unknown index throws too
  (`union_flat.go:321-358`).
- **U9. Nested unions** are flattened by TypeScript. A union inside a property, array or tuple is its own union with
  its own decision.

### Findings and unclear spots

- **F1. `JSONShape<T>` is wrong for a required `T | undefined`.** It keeps it raw (`jsonShape.ts:60`, `:63`, pinned by
  `packages/run-types/test/types/jsonShape.test.ts:91` and `:104`). The encoder writes `[0, null] | [1, string]`.
  Fix it in this change (Plan step 7).
- **F2. The docs say less than the code.** `container/website/content/02.runtypes/02.guide/04.json-round-trip.md:35-37`
  does not mention `undefined` members, the `[-1, object]` arm or named classes. Fix in this change (Docs).
- **F3. Index order is not sorted.** It follows the checker's order (U1), which for non-primitive members depends on
  the program. The type id sorts members, so it does not see the order
  (`ts-go-runtypes/pkg/cachegen/runtype/typeid/typeid.go:392-398`). Inside one build encoder, decoder and printer read
  the same list, so they agree. Two builds can number the arms differently. That is accepted: the build version is
  part of every type id and the client has a middleware that checks client and server run the same version, so both
  sides are always assumed to be the same build. Nothing to fix.
- **F4. A nested object union forces the outer envelope but rides raw itself.**
  `{x: {a: string} | {b: number}} | string` is `[0, string] | [-1, {x: {a: string} | {b: number}}]`: the inner
  union stays a raw union of its members' wires (`json_compat.go:135-141`). The printer gets this right for free
  because it reads the layout, never its own rule.
- **F5. Sub wrap without a tag.** When the object members share no literal tag property, the candidate is the first
  one whose validator accepts the value (`json_prepare_clone.go:826-834`), and a value matching none drops the key.
  So such a key prints as the union over ALL candidates and optional. With a tag (`union_flat_layout.go:469-527`)
  each member has a fixed candidate, but the merged object is still printed as one object.
- **F6. A registered class serializer can change the wire at run time.** `serialize` may return anything
  (`typefunctions/class_serializer.go:95-116`, `packages/run-types/src/runtypes/classSerializerRegistry.ts:39-41`).
  The printed type is the structural one. See Decided.
- **F7. A type with a `jsonEncoder` or `jsonDecoder` override** has a user written wire
  (`typefunctions/json_composite.go:128`). No wire type can be printed for it. Applied, pending the user's OK:
  - emit mode `ts` (an existing mode): NOT a new build error. The wire module of that type is simply not
    written, and neither is the wire module of a type that names it. No `unknown`, no error, the build passes
    as it does today.
  - emit mode `static`: a build error, reported ONCE, by the code that refuses every override there
    (`override-static-unsupported`, owned by the work that adds the static emit mode). This work raises nothing
    for it, so the same site is never reported under two codes.

## scriptc experiments (0.4.17, Linux x64)

Scratch only, the files may be gone. Folder `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/`,
subfolders `wire/` (first round), `rv/` and `rv2/` (strict round). Each file was built and run.

**The gate used in the strict round, and from now on:** `scriptc coverage <file> --tier static-only --fail-on
blockers` exits 0 AND the report has no `in dynamic tier` line (count 0). `--tier static-only` turns anything that
would fall to the runtime-typed tier into a blocker. The `in dynamic tier` count still has to be read: a statement
on a runtime-typed value is counted there even when static-only passes (`rv/e1`). `--fail-on dynamic` and
`--fail-on dynamic-slots` do not prove the rule: the first only catches likely-hot functions, the second only
SC6104. Each strict file also passed `tsc` with `strict`, `noUncheckedIndexedAccess` and
`exactOptionalPropertyTypes`, and holds no `any` / `unknown` word.

### First round (`wire/`), default tier

| # | File | Shape | Result |
| --- | --- | --- | --- |
| 1 | `w1` | `JSON.parse(x) as [0, number] \| [1, string[]] \| [2, string]`, then `if (w[0] === 0)` | scriptc drops the literal index: it reads `[number, string] \| [number, string[]] \| [number, number]`. `[0,"x"]` is accepted, then the narrowing **aborts the process** ("a narrowed value does not have the type its narrowing proved"). Not catchable. **Blocker: the exact type is never a parse target.** |
| 2 | `x1`, `q1` | `[number, A \| B \| C]`, **cast** the payload per index | A wrong payload throws a catchable error. Valid data is refused when two arms have different layouts for the same value: `[0,[]]` for `string[] \| number[]`, `[0,{"a":"x"}]` between `{a}` and `{a; b?}`. scriptc picks one layout at parse, the cast to the other arm fails. **Casting per index is rejected.** |
| 3 | `x2`, `q2`, `r1` | `[number, unknown]`, cast per index; recursive type with `unknown[]` tuples | Works, but the payload is a runtime-typed value: 1 statement in the dynamic tier per read (`rv/e1`). **Rejected by the strict rule.** |
| 4 | `w2`, `w3` | `[-1, {...}]` arm, merged object as one object type with optional keys | Static, parses, optional keys read as `undefined`. |
| 5 | `y3`, `x5` | recursive wire type with EXACT envelopes | Parse and stringify static. Reading `a[0]` on the recursive exact union is refused (SC1090). The parse form does not have that problem (row S5). |
| 6 | `w5` | `{[k: string]: string}`, `Record<string, number>`, named keys plus index signature | Static. Values checked, error has the path. |
| 7 | `w6` | `a?: string`, `u?: null`, `e: number \| null` | Static. `null` for an optional string is refused. A missing required key is refused. |
| 8 | `w8` | `[string, string][]` (Map), `string[]` (Set), literal unions, `'1'`, `0 \| 1` | Static. Pair length checked. Literals accepted but not checked. |
| 9 | `k1` | `object`, `{}`, `null`, template literal, `true`, `readonly string[]` | `object` and `{}` read as a runtime-typed value. `null` reads as `null \| undefined`. The rest static. |
| 10 | `x8`, `z3` | stringify side: functions returning the exact type, `JSON.stringify` | 100% static, right output. Building an exact envelope is safe, only narrowing a parsed one is not. |

### Strict round (`rv/`, `rv2/`), `--tier static-only`, dynamic tier 0 unless noted

| # | File | Shape | Result |
| --- | --- | --- | --- |
| S1 | `rv/e2` | `[number, number \| string \| string[]]`, payload narrowed with `typeof` / `Array.isArray` beside the index check | 100% static, 0 dynamic, no cast. |
| S2 | `rv2/n1` | what a reached `x as never` does natively | Throws a catchable `TypeError` ("not representable in the target union"). Under Node it passes the value on. So `as never` is the typed way to say "the type says this cannot happen". |
| S3 | `rv2/u1` | `string[] \| number[] \| Date \| bigint \| undefined`: payload `null \| string \| (string \| number)[]`, array arms rebuilt item by item | 0 dynamic. `[2,[]]` and `[3,[]]` both accepted. A wrong item, a payload that does not fit its index, a wrong index, a wrong length: catchable errors. |
| S4 | `rv2/u2` | `Map<string, Date> \| Set<string> \| number`: payload `number \| (string \| string[])[]` | 0 dynamic. Empty arrays accepted for both arms. Pair length checked in code. |
| S5 | `rv2/e3` | `string \| undefined` as `[number, string \| null]`; the `[-1, merged]` arm with a sub wrapped key `v: [number, string]`; a recursive type whose member is an enveloped union naming itself | 0 dynamic, all three. Recursive read works. Bad documents: catchable `TypeError`. |
| S6 | `rv2/t1` | RAW unions as parse targets, then real narrowing: tagged objects with the same layout, tagged with different layouts, untagged (`'k' in v`), a wider and a narrower object, `string \| {a} \| null \| number[]` | 0 dynamic, right arm every time, no abort. Literal tags are not checked by the parse (a wrong tag falls to the last arm). |
| S7 | `rv2/k2` | optional member, literal union, enum values, bigint string, Set and Map wires, record, `string \| null`, full restore + validate + prepare | 0 dynamic. `for in` over a record with an index signature is static. Wrong kinds refused with a path. |
| S8 | `rv2/k4`, `rv2/k3`, `rv2/k5` | a member typed `object`; `for in` and `Object.keys` over an object with declared keys | Each counts 1 statement in the dynamic tier. Static-only still passes, so only the count catches it. |
| S9 | `rv2/x1`, `rv2/x2`, `rv2/o6` | a VALUE whose type holds a tuple with an optional or a rest slot | **Hard blocker** (SC2001, SC2009), also as an object member. Such a type cannot exist as a value in a static build at all. |
| S10 | `rv2/x3` | `[string, ...string[]]` | Compiles: scriptc reads it as `string[]`. |
| S11 | `rv/o5`, `rv2/o7` | `[U] \| [U, V \| null] \| [U, V \| null, string[] \| null]` as the parse target for optional slots | Parses, every slot checked. `.length` on the union is refused (SC1090, `rv/o5`). Reading the length through `const all: readonly (…)[] = p` and then `p as [U, V \| null]` works: 0 dynamic (`rv2/o7`). |
| S12 | `rv/o2`, `rv/o3`, `rv/r5`, `rv2/p1` | optional and rest slots parsed as an array of the item types, each item narrowed | 0 dynamic. `rv2/p1`: `(WP_Order \| string \| null)[]` for `[order, note?, ...tags]`. |

What this decides:

- The exact type is right for TypeScript and for the stringify side. It is NOT a safe `JSON.parse` target (row 1).
- So each type gets a second spelling, the **parse form**. It is fully typed. The decoder never casts a payload to
  an arm (row 2): it narrows with `typeof`, `Array.isArray`, a tag or `in`, and rebuilds where two arms share a
  layout class (S1, S3, S4).
- Two arms with different object shapes in one payload have no proven typed form. Such a type has no parse form.
- A raw union (no envelope) keeps its members in both forms. scriptc picks the right arm and narrowing works (S6).
- A tuple with an optional or rest slot cannot be a value natively (S9). The printer still prints both forms for
  it: the params list of a route handler is such a tuple, and the static function emit decodes it into a fixed
  length form. As plain data a static build refuses it; that error is not part of this work.
- Where untrusted JSON gets its type: once, at `JSON.parse(x) as WP_<id>`. This is named exception **E1** of
  the general plan, accepted by the user: TypeScript types that one call result `any`, the word is never
  written, and scriptc reports a checked conversion with 0 dynamic statements. scriptc checks kinds, members and
  lengths there and throws a `TypeError` with a path. After that every step reads a typed value. What the parse
  does not check (literal values, formats, ranges, which arm an index means) is checked by typed code: the
  decoder's narrowing and the validators.

## Plan

### 1. Names and where the modules live

- A sibling of the type modules: `<genDir>/types/w/<typeId>.ts`. Written by every emit mode that writes type
  modules: `ts` now, and the `static` mode when it exists. Never by `code`, `functions` or `both`.
- Each exports two types:

```ts [.mion/types/w/Egk9N5A.ts]
import type {W_AGmxwJE, WP_AGmxwJE} from './AGmxwJE.ts';
/** wire of T_Egk9N5A */
export type W_Egk9N5A = [0, number] | [1, W_AGmxwJE] | [2, string];
export type WP_Egk9N5A = [number, number | WP_AGmxwJE | string];
```

- `WP_<id> = W_<id>` when both texts are the same.
- `WP_<id>` is left out when the type has no parse form (step 5). The `import type` of a parent then names only
  `W_`. A static build never gets that far: it refuses the type.
- Add beside `TypeRefPrefix` / `TypeModuleDir` (`ts-go-runtypes/pkg/constants/constants.go:348-351`):
  `WireRefPrefix = "W_"`, `WireParseRefPrefix = "WP_"`, `WireModuleDir = "w"`.
- Why not inside `t/<id>.ts`:
  - `t/` modules exist for every typed entry, wire modules only for types on a JSON road.
  - `T_` output stays byte for byte the same, so the strip parity checks do not move.
  - a wire module imports only other `w/` modules. It never imports `t/`.
- Which ids get their own module: the same rule as type modules (`typeModuleWorthy`,
  `ts-go-runtypes/pkg/convert/printdecl.go:504-509`; export it as `TypeModuleWorthy`). Other children print inline.
- Circular types: a recursive type always passes through a module worthy node (object, array, tuple, union, class),
  so the cycle closes through a `W_<id>` reference, the same way `T_` does
  (`TestTypeModulePrinter_RecursionClosesThroughAReference`, `convert/printdecl_typemodule_test.go:105`). Type only
  imports may cycle (`typemodules.go:10-11`).

### 2. The printer: `typefunctions/wire_type.go` (new)

It lives in `typefunctions` because every rule it prints is decided there.

- One visitor, one switch, one arm per kind, each arm its own function with TS style names: `wireUnion`,
  `wireObjectLiteral`, `wireClass`, `wireTuple`, `wireArray`, `wireLiteral`, `wireEnum`, `wireTemplateLiteral`,
  `wireIterable` (the visitor rule in `ts-go-runtypes/AGENTS.md`).
- The form (exact or parse) is a flag checked INSIDE the union and tuple arms. No second switch.
- API:

```go
type WireForm int // WireExact, WireParse
type WirePrinter struct { /* refTable, facts, worthy */ }
func NewWirePrinter(refTable map[string]*reflection.RunType, facts *FactsTable, worthy func(*reflection.RunType) bool) *WirePrinter
// Text prints node in form. refs = type ids of the wire modules the text names.
// ok false = no text in this form; why says which rule and names the member or arm.
func (p *WirePrinter) Text(node *reflection.RunType, form WireForm) (text string, refs []string, why *NoWire, ok bool)
type NoWire struct { Reason NoWireReason; Path string } // NoWireNotData, NoWireOverride, NoWireUntyped, NoWireOverlap
```

- `Text` must work on ANY node, not only module roots. The later static function emit uses it to spell the type
  of each union arm, merged payload and tuple slot.
- A second exported helper gives that work the merge facts, so it never copies the merge rule:
  `func (p *WirePrinter) Payload(node) (arms []PayloadArm, merged string, ok bool)` for an enveloped union, and
  `KeyPayload(union, key)` with the same results for a sub wrapped key. Each arm has its index, its own parse text,
  its layout class (primitive, array, object, or mixed for a payload holding more than one class) and whether
  its class was merged with another arm. `ok` is false when the node has no envelope or no parse form.
- It must read the emitters' own decisions, never copy them:
  - unions: `buildFlatLayout` (`union_flat_layout.go:118`). `AtomicNeedsTuple` picks raw or envelope,
    `AtomicMembers[i].OriginalIndex` is the index, `MergedProps` with `Required`, `Candidates`, `NeedsSubWrap`,
    `HasStrippedCandidate` is the `-1` arm. Print arms in index order, the `-1` arm last.
  - raw union with object members: print the union of the member wires, in layout order.
  - sub wrapped key: union of `[i, W(candidate i)]` over all candidates. Optional when `!Required`, when
    `HasStrippedCandidate`, or when `!mp.hasDiscDispatch()` (F5).
  - object members: `objectMembers` (`typefunctions/kinds.go:88`), `strippedPropertyDrop` rules
    (`union_strip.go:35`), `isMethodMember`, `IsStatic`, `isEnumerabilityGuarded` (`typefunctions/accessors.go:60`),
    `repeatsIndexSignature` (`kinds.go:131`), `symbolKeyedIndexSignatureDrop`, `indexSignatureValueDrop`.
  - tuples: `isRestTupleMember` (`kinds.go:31`), `Optional`.
  - literals: `literalFlavour` (`json_compat.go:219`). Classes: `userClassName` is NOT needed, both class kinds
    print structurally.
  - overrides: `runType.Overrides` holding `jsonEncoder` or `jsonDecoder`: `ok false` with `NoWireOverride`. Not
    an error of this work (F7).
- It needs an `EmitContext` only for `ResolveRef` and the facts memo. Build one the way `NoopPredicateAgreement`
  does (`typefunctions/noop_types.go:846-856`): `NewWalker(node, "wire", PrepareForJsonCloneEmitter{})`, set
  `RefTable` and `facts`. With no `DiagSink` the walker records no diagnostic (`typefunctions/walker.go:344-347`), so
  printing never adds or repeats a warning.
- Cycle guard: a module worthy child below the root prints as a reference and is not entered. For a non worthy
  re-entry (should not happen) return `ok false`.
- Property names: quote with the existing helper when not a safe identifier (`jsonObjectKeyLiteral`,
  `json_prepare_clone.go:441-446`). Sort members by name like the type modules do, so output is stable.
- No wire (`never` root, unsupported slot): `ok false` in both forms with `NoWireNotData`. STRICT, decided by
  the user: the printer never falls back to `unknown`. Such a type is not data: its encoder always throws, and
  its own per-site error (`json-prepare-clone-function-root` and the like) already fails the build. The `w/`
  module is simply not written; this work adds no second error (decided during the build: a second code broke
  every site whose author silenced the first). A static build must still refuse a type with no `w/` module
  even when that error is silenced; the code for that belongs to the static emit work. An override's reason is
  `NoWireOverride`: the module is left out and nothing is reported here (F7).
- `unknown` in a printed text, exactly:
  - exact form `W_`: only where the author wrote `any` or `unknown` (per kind table). That is data, not a fallback.
  - parse form `WP_`: never. A written `any`, `unknown`, `object` or `{}` gives `ok false` with `NoWireUntyped`.
  - the word `any` is never printed in either form.
- The parse form reasons `NoWireUntyped` and `NoWireOverlap` are NOT errors of this work: the emit mode `ts` just
  leaves `WP_` out. The work that adds the static emit mode turns each into its own build error, using `why`.
- Who reports what, one owner each:

| Reason | Emit mode `ts` | Emit mode `static` |
| --- | --- | --- |
| `NoWireNotData` | the encoder's own per-site error, the module is not written | refused even when that error is silenced (the static emit work) |
| `NoWireOverride` | nothing, the module is not written | `override-static-unsupported` (the static emit work) |
| `NoWireUntyped` | nothing, `WP_` is left out | `data-static-untyped` (the static emit work) |
| `NoWireOverlap` | nothing, `WP_` is left out | `data-static-union-overlap` (the static emit work) |

### 3. Wire modules in the graph

- `ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go`:
  - new kind `KindWireDecl` beside `KindTypeDecl` (`:52-53`), field `ParseText` beside `TypeText` (`:96-99`).
  - `WireDeclKey(typeID)` beside `TypeDeclKey` (`:103-105`), `ExportName` arm (`:267-269`).
  - `renderWireDecl` beside `renderTypeDecl` (`:761-777`), called from `renderModule` (`:497-499`). It writes the
    type only imports of both names, the doc line, then the exports. `WP_` is written only when `ParseText` is set.
- `ts-go-runtypes/pkg/compiler/resolver/typemodules.go`: new `addWireModules(graph, opts)` next to
  `addTypeModules` (`:12`), on the final graph.
  - Seeds: the root type id of every `KindTypeFn` entry whose family tag is `pj`, `pjs`, `rj`, `rjs`, `jeCL`,
    `jeMU`, `jdCL`, `jdMU` (read with `keyFamily`, `tsmark.go:181`). Not the compact tags.
  - Then close over the `refs` each printed module names, like the queue in `addTypeModules` (`:27-54`).
  - A type with no wire (not data, or a json override) gets no module. Then `dropUnresolvedWireModules` drops,
    until nothing changes, every module naming a missing one, and leaves out a `WP_` naming a type with no parse
    form. So no written import is missing.
- Call it right after `addTypeModules` (`ts-go-runtypes/pkg/compiler/resolver/dispatch.go:136-138`).
- `ts-go-runtypes/pkg/compiler/batchcompile/tstree.go` writes whatever modules the session returns. Check that the
  `w/` subdirectory is created like `t/` is. No other change expected there.

### 4. It must not feed any id or hash

- Modules are added after the graph is final: after pruning, before render (`dispatch.go:133-138`).
- They have no entry key in the `<fnHash>_<typeId>` form, no `ArgsText`, no deps, no disk cache file, no
  fingerprint input. `diskcache.FormatVersion` does not move.
- The printer only reads `RunType` nodes. It never writes to them or to the facts table in a way an emitter could
  see differently: it may only store the same top level facts the emitters store (`json_compat.go:14-33`).
- No function signature changes here (`tsmark.go:102-103` stay). Typing the JSON functions with `W_` is the next
  part's job.

### 5. Parse form rules in the printer

Fully typed, as decided by the strict round. `P(X)` = parse form of `X`.

- **P1 everything not listed below**: the exact text with children in parse form. Raw unions included (S6).
- **P2 enveloped union**: `[number, M]`. `M` = the merge (below) of `P(arm payload)` over every arm, the `-1` arm's
  merged object included.
- **P3 sub wrapped key** in a merged object: `[number, M]` over its candidates.
- **P4 tuple with optional slots and no rest slot**: a union of fixed length tuples, one per allowed length. An
  optional slot is `P(slot) | null`. `[A, B?, C?]` gives `[P(A)] | [P(A), P(B) | null] | [P(A), P(B) | null,
  P(C) | null]` (S11).
- **P5 tuple with a rest slot**: `M[]` over every slot type and the rest item type, plus `null` when a slot is
  optional (S12). When that is one text, `X[]` (S10).
- **The merge `M`** of a set of parse texts:
  1. drop duplicates by text. `Date | URL | string` is just `string`.
  2. primitives, literals and `null`: kept as they are.
  3. array class (arrays, tuples, Map and Set wires): one text stays as it is. Several become ONE array,
     `M(all their item and slot types)[]` (S3, S4). The decoder checks lengths itself.
  4. object class (objects, records, structural classes): one text stays as it is. Several different texts:
     **no parse form**, `NoWireOverlap`, naming the two arms. See Open question 6.
  5. the result is the union of what is left, at most one array and one object, so scriptc can always tell the
     arms apart.
- A type has a parse form only when every type under it has one. `ok false` travels up to the root.
- Never printed in the parse form: `any`, `unknown`, `object`, `{}` (S8, first round row 9).

Examples:

| Type | `W` | `WP` |
| --- | --- | --- |
| `Date \| number \| string[]` | `[0, number] \| [1, string[]] \| [2, string]` | `[number, number \| string[] \| string]` |
| `string \| undefined` | `[0, null] \| [1, string]` | `[number, null \| string]` |
| `string[] \| number[] \| Date` | `[0, string[]] \| [1, number[]] \| [2, string]` | `[number, (string \| number)[] \| string]` |
| `Map<string, Date> \| Set<string> \| number` | `[0, number] \| [1, [string, string][]] \| [2, string[]]` | `[number, number \| ([string, string] \| string)[]]` (the merge keeps the pair) |
| `{kind: 'c'; v: Date} \| {kind: 's'; v: bigint} \| string` | `[0, string] \| [-1, {kind: 'c' \| 's'; v: [0, string] \| [1, string]}]` | `[number, string \| {kind: 'c' \| 's'; v: [number, string]}]` |
| `[User, Address?]` | `[W_User, (W_Address \| null)?]` | `[WP_User] \| [WP_User, WP_Address \| null]` |
| `[Order, string?, ...string[]]` | `[W_Order, (string \| null)?, ...string[]]` | `(WP_Order \| string \| null)[]` |
| `UserClass \| {a: string} \| Date` (two object arms) | printed | none: `NoWireOverlap` |
| `{meta: unknown}` | `{meta: unknown}` | none: `NoWireUntyped` |

### 6. bigint: the decoder takes only the string form, in every build

DECIDED by the user, final: a bigint is ALWAYS a string on the wire, in every build. `W(bigint)` and
`P(bigint)` are `string`, so `W_` and `WP_` agree.

- The encoder does not change: it already writes `v.toString()` (`typefunctions/json_prepare.go:65`,
  `json_prepare_clone.go:84`).
- Only the decoder changes. `bigintRestoreCode` (`typefunctions/bigint_wire.go:40-42`): remove the
  `Number.isInteger(v) ? BigInt(v)` branch. A JSON number in a bigint slot is then left in place by the decoder
  and refused by validate, like any other wrong wire value (the decode guard rule in `typefunctions/AGENTS.md`).
- This also fixes a real bug in today's JS builds. That branch has no safe-integer check, so a number above
  2^53 arrives already rounded by `JSON.parse` and is converted to a wrong bigint with no error.
- This changes the JS decoder for everyone: a client that sent a bigint as a number now gets a validation error.
  Mark the commit `fix(run-types)!`. mion's own encoders always wrote a string, so mion to mion traffic does not
  change.
- Rejected: a `string | number` wire slot. Tested under scriptc (`try/dec/g1.ts`): it compiles static, but a
  JSON number above 2^53 has already lost digits when `JSON.parse` returns, in every runtime
  (`12345678901234567890` decodes as `12345678901234567168`, natively and under Node, with no error). A wire that silently changes a value is worse than
  one that refuses it. So `W(bigint)` and `P(bigint)` are `string`, nothing else.
- Tests, paired (both call shapes), in `clone` and `mutate`:
  - the refusal: a JSON number in a bigint slot, in a bigint map key and in a bigint literal slot is not
    decoded and fails validation, for a small number (`42`) and for one above 2^53;
  - the exact string form: the encoder document holds the digit string (`"12345678901234567890"`, no `n`, no
    exponent), it decodes to the same bigint, and a string that is not plain digits is refused.
  Update the existing bigint decode cases that feed a number.

### 7. Fix `JSONShape<T>` (finding F1)

- `packages/run-types/src/runtypes/jsonShape.ts:60`: `undefined` and `void` are not raw members. A required
  `T | undefined` takes the envelope.
- Optional keys keep today's result: strip `undefined` from the value of an optional key before the union check
  (the object map at `jsonShape.ts:133-139`), and from an optional tuple slot (`:67-69`).
- Update `packages/run-types/test/types/jsonShape.test.ts:91` and `:104`, and add a run time case to
  `packages/run-types/test/features/jsonShapeWire.test.ts` for `{a: string | undefined}` and `{a?: string}`.
- Reword the header at `jsonShape.ts:18-27`: the printed wire modules are the exact answer, this type is the best
  effort one for users.

### 8. Rule for the next person

Add to `typefunctions/AGENTS.md`: a new JSON arm, or a change to what an arm writes, also changes
`wire_type.go` and its coverage test. Keep the file under its size limit (compact-agent-docs skill).

## Tests

### a. One test per run type, paired (JS)

New `packages/devtools/test/wire-types.test.ts`, helper `packages/devtools/test/helpers/wireTypes.ts`, built like
`compile-cli-ts.test.ts` (temp project, real binary, `runIfBinary`).

- One case table. Each case: a name, the type source, sample values, the expected `W` text, the expected `WP` text,
  and bad documents.
- One row at least for every row of the per kind table, every "dropped" row, every union rule U1 to U9, F4, F5,
  every parse form rule P1 to P5 and every merge step, with the example table of Plan step 5 as a minimum.
- The helper writes one project with one file per case. Each file has BOTH call shapes (Marker test coverage rule,
  `ts-go-runtypes/AGENTS.md`): `createJsonEncoderFn<T>()` and `createJsonEncoderFn(sample)`, same for the decoder,
  and `getRunTypeId<T>()` / `getRunTypeId(sample)`.
- One `mion compile --emit-mode ts`, one node run (type stripping) that prints, per case and per call shape: the
  type id, and the real `clone` and `mutate` documents of every sample.
- Then the helper writes a check file per case and runs `strictestTypeCheck`
  (`packages/devtools/test/helpers/typedEmit.ts:42-50`) once:

```ts
import type {W_abc, WP_abc} from '../.mion/types/w/abc.ts';
const doc0: W_abc = [2, '1970-01-01T00:00:00.000Z']; // a real encoder document, pasted as a literal
const parse0: WP_abc = [2, '1970-01-01T00:00:00.000Z']; // the same literal fits the parse form
// @ts-expect-error wrong index for this payload
const bad0: W_abc = [0, '1970-01-01T00:00:00.000Z'];
```

- Paired `it` per case, static then reflection. Each asserts:
  1. the printed `W_<id>` and `WP_<id>` texts equal the case's expected texts,
  2. every real document type checks as `W_<id>` and as `WP_<id>` (stringify side),
  3. `decode(JSON.parse(doc))` deep equals the sample, for clone and mutate (parse side),
  4. every bad document fails the type check (an unused `@ts-expect-error` is an error),
  5. the check file and the `WP_` text hold no `any` and no `unknown` keyword (parsed with the TypeScript parser),
     and the `W_` text holds `unknown` only in a case marked "written untyped".
- A case with a `jsonEncoder` override: the `ts` build passes and writes no wire module for it.
- bigint cases: a digit string decodes, a JSON number in the same slot fails validation (Plan step 6).
- Cases with no parse form (a written `any` / `unknown` / `object`, two object arms in one envelope) assert that
  `WP_<id>` is NOT exported and that the printer's reason names the right member or arm.
- One paired test asserts the two call shapes give the same type id, so the same wire module.
- One test: the list of function modules, their keys and their text are the same as an emit mode `both` build
  (wire modules feed no id or hash), and every `w/` module strips to nothing (`typeModuleViolation`,
  `typedEmit.ts:79-85`).

Existing tests to touch: the `t/` checks must also treat `w/` as type modules:
`packages/devtools/test/compile-cli-ts.test.ts:171`, `:201`, `:211`,
`packages/run-types/test/fuzz/type/typedEmitFuzz.ts:140`,
`packages/run-types/test/fuzz/type/typedEmitPatternPool.smoke.test.ts:33`. Add `W_` expectations for the
`User` / `Shape` / `TreeNode` models already in `compile-cli-ts.test.ts:24-49`.

Add `helpers/wireTypes.ts` to the declared inputs in `scripts/core/test-skip.mjs:65`.

### b. Fuzz

See Fuzzing.

### c. Go unit tests

New `typefunctions/wire_type_test.go`, on hand built `RunType` graphs like `union_flat_layout_test.go`:

- `TestWireType_EveryKindHasARow`: loops every kind (copy `TestNonDataAgreement_EveryKindHasARow`,
  `nondata_agreement_test.go:107`). Each kind has a row: its text, "dropped", or "no wire". Break one row on purpose
  once and watch it fail.
- `TestWireType_Leaves`, `TestWireType_Objects` (optional, dropped members, index signatures, guarded members),
  `TestWireType_Tuples` (fixed, optional, rest, both forms), `TestWireType_Iterables`.
- `TestWireType_Union*`: raw, envelope, boolean and enum split, `-1` arm, index gaps, sub wrap with and without a
  tag, stripped candidate, named class, index signature member, nested object union (F4), `undefined` member.
- `TestWireType_IndexesMatchEncoder`: for each union fixture, the indexes in the printed text equal the `[N,`
  indexes in the clone encoder's emitted code. This is the drift guard.
- `TestWireType_Recursive`: the cycle closes through a reference, both forms.
- `TestWireType_Override`: `ok false` with `NoWireOverride`, for the type and for a parent that names it.
- `TestBigintWire_StringOnly`: the emitted decoder has no number branch, in `clone` and `mutate`.
- `TestWireType_NeverUnknownFallback`: over every kind and every fixture, the exact text holds `unknown` only
  where the source type has a written `any` or `unknown`, the parse text never holds `unknown`, and neither holds
  `any`.
- Parse form rows (`WP` beside `W` in each table test, mostly `TestWireType_Tuples` and `TestWireType_Unions`): P2
  to P5 and each merge step: duplicates dropped, array arms merged (also nested),
  one object arm kept, two object arms `NoWireOverlap`, a written `any` / `unknown` / `object` `NoWireUntyped`,
  the reason travels up from a child.
- `TestWireType_ParseFormEveryKindHasARow`: every kind has a parse row: a text, "same as exact", or a reason.
- A resolver test: a type that is not data fails the typed build through its encoder's own error, the same codes
  as the both build, and writes no `w/` module; with that error silenced, no other error and no module.
- A resolver test: a type with a `jsonEncoder` override in emit mode `ts` builds with no error, writes no `w/`
  module for it or for a type that names it, and every written module's imports resolve.
- `TestWireType_NoDiagnostics`: printing a type with dropped members records nothing.

In `ts-go-runtypes/pkg/compiler/entrymodules/typed_test.go`: `TestRenderGrouped_WireModules` (imports, both exports,
alias when equal, `WP_` left out when there is no parse form, untyped mode ignores them).
In `ts-go-runtypes/pkg/compiler/resolver/wire_modules_test.go`, paired `TestWireModules_*`: seeds only from keyed
JSON families, closure over references, a json override writes nothing, a type that is not data writes nothing,
and the function entries and keys are identical with and without wire modules. `TestDropUnresolvedWireModules`
(`wire_modules_internal_test.go`) covers the drop rules. U8 (an envelope must arrive as a 2 item array) is the decoder's,
covered by `packages/run-types/test/features/unionEnvelopeIndex.test.ts`.

### d. scriptc in CI

- Not wired into CI in this change. The platform part of the general plan owns the scriptc install and its CI gate.
- Add ONE opt in test now, `packages/devtools/test/wire-types-scriptc.test.ts`. It runs only when
  `MION_SCRIPTC_BIN` points at a scriptc binary, else it is skipped. The variable is documented where
  `.agents/docs/env-vars.md` says: its registry row in `scripts/lib/env.mjs` and `.env.sample`.
- Per case with a parse form it builds a small program: `JSON.parse(doc) as WP_<id>` for every real document of
  both call shapes (a bad document only fails the type check), and `JSON.stringify` of a `W_<id>` value. Shipped without the hand written narrowing read
  of each arm (that belongs to the static emit work), and never run against a real scriptc binary here.
- The gate, the same everywhere in the native work: `scriptc coverage --tier static-only --fail-on blockers` exits
  0 AND the report has no `in dynamic tier` line. Then build, run, and compare with the expected lines.
- The program files hold no `any` / `unknown` keyword (same parser check as Tests a).
- Guards kept from the experiments, each as a case that must behave as measured:
  - the exact type is never used as a parse target (first round row 1);
  - `[0,[]]` and `[1,[]]` both parse for `string[] | number[] | Date` (S3);
  - a value type holding an optional tuple slot is a blocker (S9). When a newer scriptc accepts it, this guard
    fails and P4 / P5 can be looked at again.

### e. Large numbers in every validate and serialize suite

Part of the bigint change of Plan step 6, and a user requirement of its own: "ensure we also add proper large
numbers to all the validate and serialize suites". Paths are under `packages/run-types/test/`.

What exists today: bigints past 2^53 round trip through the string form (`suites/serialization/Atomic.ts:107`,
`Tuples.ts:51`, `Unions.ts:298`, `:776`, `Objects.ts:1605`, `suites/format-serialization/BigintFormat.ts:22`, the
cloning twins, `features/jsonDecodeWireForm.test.ts:18`, `:107`), and `Number.MAX_SAFE_INTEGER` for numbers
(`suites/serialization/Atomic.ts:43`, `suites/format-serialization/NumberFormat.ts:19`). The gap: nothing
asserts what a JSON number above 2^53 does in a bigint slot, because the lenient number form was never checked
for precision.

1. **The lenient number form leaves no trace.** Rewrite what pins it: the header comment and the cases of
   `features/jsonDecodeWireForm.test.ts` (`:3`, "A WHOLE number for a bigint stays accepted"), and the bigint
   arm of `fuzz/security/attackDictionary.ts:563` with its comment. No test and no comment names the old rule.
   Add the refusal tests, paired (both call shapes), `clone` and `mutate`. A JSON number in a bigint slot is
   left in place by the decoder and refused by validate, for each of: a safe whole number (`42`), a number above
   2^53, a negative whole number, a float. And in each position: the root, an object member, an array item, a
   tuple item, a Map key and value, a Set item, a union arm.
2. **One shared set of large number samples**, new `suites/largeNumbers.ts`, used by every validate suite and
   every serialize and clone suite:
   - numbers: `Number.MAX_SAFE_INTEGER`, `Number.MIN_SAFE_INTEGER`, `2 ** 53`, `2 ** 53 + 1`, `1e21`,
     `Number.MAX_VALUE`, `Number.MIN_VALUE`, `-0`, a large float. Each sample carries its expected verdict per
     number format (plain `number`, Integer, Int32, UInt32 and the other bounded formats: inside or outside the
     bounds, whole or not);
   - bigints: `2n ** 53n - 1n`, `2n ** 53n`, `2n ** 53n + 1n`, `2n ** 63n - 1n`, `2n ** 63n`, `2n ** 64n`, a 30
     digit value, and the negative of each;
   - every sample asserts one of two things: the exact round trip (same value back, and for a bigint the exact
     digit string in the document), or the exact refusal (which validator error).
   Suite files to extend, each keeping the paired-test rule (static shape and value shape): `suites/validation/*`
   (`Atomic`, `Array`, `Tuple`, `Object`, `Union`, `Native`), `suites/serialization/*`, `suites/cloning/*`,
   `suites/format-validation/` and `suites/format-serialization/` for the Number and Bigint formats.
3. **Fuzz.** The value generator (`genValidValue`, `fuzz/value/shapeValue.ts:62`) and the attack dictionary draw these values for number and
   bigint slots. The dictionary's verdict for a number in a bigint slot changes from accepted to refused
   (`attackDictionary.ts:563`), and each shared large sample is a `number.large.<i>` attack a plain number slot
   accepts. A count of rounds that drew a large sample must be above zero.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output"
  (`:98-100`): one sentence and one example for the `w/` modules and their two exports.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`:
  - existing section "Union Encoding" (`:35`): correct it. A required `T | undefined` takes the envelope, object
    members travel as `[-1, object]`, the index is not the written order.
  - existing section "Typing the JSON Output" (`:154`): `JSONShape<T>` after the fix, and a pointer to the exact
    wire modules of emit mode `ts`.
  - the section that describes bigint on the wire: a bigint travels only as a digit string, and the decoder no
    longer accepts a JSON number for it (a breaking change, named in the changelog).
  - example file `packages/private-examples/src/guide/json-wire-format.ts` (the `start-unions` block) gets the
    `undefined` and object cases.
- `packages/run-types/test/fuzz/README.md` (`:298-310`) and `docs/FUZZING.md` (layout table, lane list at `:160-163`):
  the new oracles.
- `typefunctions/AGENTS.md`: Plan step 8.

Could go stale once this merges: the `JSONShape` header comment, and the "Union Encoding" tip about other tools
reading the JSON.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Good candidate. Cheap oracle: compare to a trusted source, the real encoder.

Extends the `typedemit` lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`, registry row
`scripts/miondevx.mjs:97`). It already compiles each generated type in emit mode `ts`, has the real
encoders wired (`compiled.wired.jsonEncode`, `mutateEncode`, `typeFuzzHarness.ts:71-88`) and ends with one strict
`tsc` run (TE3, `typedEmitFuzz.ts:108-113`). New rules, same lane, same budget variable:

- **WT1 type only.** Every `w/` module strips to nothing but its comment.
- **WT2 real documents fit.** For N valid values per type (`genValidValue`), the clone and mutate documents, pasted
  as literals into a check file, type check as `W_<root>` and as `WP_<root>` in the end of run `tsc`.
- **WT3 exact fits parse.** `declare const w: W_<root>; const p: WP_<root> = w;` type checks. Skipped for a type
  holding a tuple with an optional slot: TypeScript does not assign an optional slot to a union of fixed lengths
  or to a plain item array (checked, `rv2/a1.ts`). WT2 covers those with real documents.
- **WT4 round trip.** `jsonDecode(document)` re-encodes to the same document (reuse RT-STABLE's idea,
  `packages/run-types/test/fuzz/roundtrip/roundtripOracle.ts:5`). This keeps WT2 honest: the documents are ones the
  decoder accepts.
- **WT5 no id moves.** The function module names and texts of the `ts` build equal the `both` build (TE1 already
  compares each pair; add the count and name set with wire modules present).
- **WT6 same text twice.** Compiling the same type again prints the same wire module.
- **WT7 no untyped text.** Over every printed module and every check file of the round: no `any` keyword at all,
  no `unknown` in a `WP_` text, `unknown` in a `W_` text only where the generated source type wrote `any` or
  `unknown`. A generated type the printer cannot spell in the exact form fails the round.
- **WT8 refusals are the marked ones.** The generator marks each type it makes that has no parse form, with the
  reason (`untyped`, `overlap`). The round fails when the printer's answer differs from the mark in either
  direction: a marked type that got a `WP_`, or an unmarked type that got none.

Unions first:

- `genUnion` only draws three disjoint flavours (`packages/run-types/test/fuzz/core/typeGen.ts:1338-1343`): literals,
  primitives, tagged objects. None of them reaches the envelope with mixed arms.
- Add a `GenOptions` switch `mixedUnions` and a fourth flavour: 2 to 5 members drawn from Date, bigint, `undefined`,
  `null`, `number[]`, `Date[]`, tuple, Map, Set, record, tagged objects with a Date field, objects sharing a key with
  different types, a class, a written `unknown`. Unlike the other flavours, members may overlap at the value level
  (`Date | URL`, two array arms): the lane checks only the typed emit rules, so no value oracle needs them disjoint.
- The typedemit lane turns `mixedUnions` on. Two rounds of three draw a data type with a mixed union root and the
  mark, starting from each hard case in turn (`MIXED_CASES`, the counted ones first, so the 10 s quick budget
  reaches every count); the third draws the wild space. The mark only models a data preset (`wild` and
  `nonDataTypes` off), and tagged union arms then get their own field names.
- The flavour must also draw the hard cases on purpose: two array arms (`string[] | number[]`, a Map beside a Set),
  two arms with the same wire text (`Date | URL`), two object arms (a class beside an object literal: marked
  `overlap`), a tuple with an optional or a rest slot, a written `unknown` member (marked `untyped`).
- New generator support: `GenOptions.markNoParseForm`. The generated type carries `noParseForm?: 'untyped' |
  'overlap'`, set where the generator builds the shape, never worked out afterwards from the printer's output.
- Counts, each must be above zero or the run fails (not empty by accident): rounds with an enveloped union, with
  merged array arms, with a P4 tuple, with a P5 tuple, with each mark.

Negative controls, in `packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`: break each rule on purpose
(a document with a wrong index, a `w/` module with runtime code, a different text on the second print, a `WP_`
text with `unknown` put in by hand, a wrong `noParseForm` mark) and watch it fire.

Also add a `mixedUnions` pass to the Go side only if a Go sweep already walks generated graphs for the typed emit;
otherwise `TestWireType_IndexesMatchEncoder` is the Go guard.

## Found while building

- A root `undefined` or `void` printed `null`, but the encoder writes `[null]` (its root wrap). Found by WT2, fixed
  in the printer (`rootNeedsDataOnlyWrap`), with a kind row and a paired case.
- The Go fuzz pass was not added: no Go sweep walks generated graphs, so `TestWireType_IndexesMatchEncoder` is the
  Go guard.
- The JSONShape all-optional object gap and the mutate encoder leaking a RegExp member as `{}` were fixed here too.
- A class's static members were listed in map order, so a static member's id changed from build to build. Found
  by the wire parity test, fixed in `appendStaticMembers` (declaration order), with a paired resolver test.

## Decided

By the user. Each is stated where the plan specifies the behaviour:

- **Index order across builds (F3).** Not a problem. Two builds can number the arms differently, but the version
  is in every type id and the client's version middleware keeps client and server on the same build. No sorting.
- **bigint.** Encoder and decoder use ONLY strings. The JS decoder stops accepting a bigint sent as a JSON
  number, in every build, with a test. A `string | number` wire slot is rejected (Plan step 6).
- **Class with a custom `serialize` (F6).** A native build refuses it. The wire type is the structural one; the
  build error belongs to the work that adds the static emit mode.
- **`unknown` fallback.** None, anywhere. A type the printer cannot spell fails the build. The parse form never
  holds `any` or `unknown`. A written `any` / `unknown` stays data in the other emit modes and is a build error
  in a static build.
- **A wrong layout under a native build** is answered with the error type `typed-parse-error`, a known
  difference from Node for now. Nothing to do here: this work only prints types.
- **The exception E1** (`JSON.parse(s) as <type>`) is accepted.

## Open questions

Each has a recommended answer. The plan above follows the recommendation.

1. **An override in emit mode `ts`** (F7). DECIDED by the user: only a static build fails. No new build error in that existing
   mode. The wire module of the type is not written; the strict build error exists in `static` mode only, under
   one code. Alternative: fail a `ts` build too, which would break `ts` builds that pass today.
2. **Two spellings (`W_` exact and `WP_` parse form), or only the parse form?**
   Recommended: both. The exact one is what tests and the stringify side check. The parse form is the only safe
   `JSON.parse` target (first round row 1).
3. **Root `undefined` / `void`.** The encoder document is `[null]`. DECIDED while building: `W_<id> = [null]`,
   exactly what the encoder writes, so a real document type checks (Found while building).
4. **Fix `JSONShape<T>` here (F1)?** Recommended: yes, it is the same wire and the tests sit side by side.
5. **scriptc in CI.** Recommended: the opt in test only (Tests d).
6. **Two object arms in one envelope** (`UserClass | {a: string} | Date`, a record beside an object, two different
   candidate objects under one sub wrapped key, two different object slots beside a rest slot). No typed parse
   form is proven: scriptc picks one layout at parse and a cast to the other arm fails (first round row 2).
   Recommended: no parse form, so a static build refuses the type and says which two arms. A later piece of work
   may merge the objects into one record and rebuild each arm key by key; it needs its own scriptc proof,
   recursive types included. Object LITERAL members are not hit: they already travel as one `[-1, merged]` arm.

## Out of scope

- The `compact` wire.
- Typing the generated JSON functions with `W_` / `WP_`, and writing the per arm narrowing. Next part.
- The build errors of a static build for a type with no parse form. Next part; this work gives it the reason.
- A typed parse form for two object arms in one envelope (Open question 6).
- The generated body parser, the calling file, route bodies and the `[null]` root wrapper.
- Removing `typeof` checks the typed parse already did.
- Installing scriptc in CI.
- Binary serialization.
- Sorting union members: not needed, client and server are always the same build.

## Done when

- `mion compile --emit-mode ts` writes `w/<id>.ts` with `W_<id>`, and `WP_<id>` when the type has a parse form,
  for every type on a keyed JSON road, references and circular types included, and the tree passes the strictest
  type check.
- No `WP_` text holds `any` or `unknown`, no text holds `any`, and `unknown` shows in a `W_` text only where the
  author wrote it. Go test, paired tests and fuzz rule WT7 enforce it.
- A type that is not data fails the build through its encoder's own error and writes no `w/` module, and adds no
  error when that one is silenced. A type with a `jsonEncoder` /
  `jsonDecoder` override raises nothing here: in emit mode `ts` its wire module is not written.
- The bigint decoder takes only the string form in every build, with its refusal tests in every position, and
  no test or comment names the old number form.
- Every validate, serialize and clone suite runs the shared large number samples, numbers and bigints, each
  with an exact round trip or an exact refusal, and the fuzz generator and attack dictionary draw them.
- With `MION_SCRIPTC_BIN` set, every case with a parse form passes `--tier static-only` with a dynamic tier count
  of 0.
- Every row of the per kind table and every union rule has a paired test (both `getRunTypeId` call shapes) where a
  real encoder document type checks against the printed type and decodes back to the sample.
- The Go coverage test has a row for every kind, and the index guard test passes.
- Type ids, fn hashes and function module text are the same with and without wire modules.
- The `typedemit` lane runs WT1 to WT8 with mixed unions, quick budget green on the PR, negative controls in place.
- `JSONShape<T>` matches the encoder for a required `T | undefined`.
- Docs listed above are updated.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
