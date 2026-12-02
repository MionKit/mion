---
type: feature
spec: full-plan
status: ready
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
| `any`, `unknown` | `unknown` | `json_prepare_clone.go:73-78` |
| `object` | `object` | same |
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
| index signature | `{[key: string]: W(V)}` beside the named keys | `json_prepare_clone.go:301-341`, `:624-651` |
| class (user class) | same as an object over its data properties | `json_prepare_clone.go:108-110` |
| `undefined` as array item, tuple slot or union payload | `null` | JSON writes `null`; decoder sets it back, `json_restore.go:61-63` |
| required property typed `undefined` or `void` | key left out: print `k?: null` | `json_prepare_clone.go:95-96`, `json_restore.go:61-64` |
| root `undefined` / `void` | value: `null`. The encoder document is `[null]` | `json_composite.go:218-229`, `:250-255` |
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

Decoder is looser than the encoder in two places. The wire type describes what the ENCODER writes:

- bigint also accepts a whole JSON number (`typefunctions/bigint_wire.go:40-42`).
- an optional tuple slot accepts a missing slot or `null` (`json_restore.go:276-282`).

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
  `{x: {a: string} | {b: number}} | string` is `[0, string] | [-1, {x: {a?: string; b?: number}}]`
  (`json_compat.go:135-141`). The printer gets this right for free because it reads the layout, never its own rule.
- **F5. Sub wrap without a tag.** When the object members share no literal tag property, the candidate is the first
  one whose validator accepts the value (`json_prepare_clone.go:826-834`), and a value matching none drops the key.
  So such a key prints as the union over ALL candidates and optional. With a tag (`union_flat_layout.go:469-527`)
  each member has a fixed candidate, but the merged object is still printed as one object.
- **F6. A registered class serializer can change the wire at run time.** `serialize` may return anything
  (`typefunctions/class_serializer.go:95-116`, `packages/run-types/src/runtypes/classSerializerRegistry.ts:39-41`).
  The printed type is the structural one. See Open questions.
- **F7. A type with a `jsonEncoder` or `jsonDecoder` override** has a user written wire
  (`typefunctions/json_composite.go:128`). No wire type can be printed for it: build error, same strict rule as
  any other type the printer cannot spell.

## scriptc experiments (0.4.17, Linux x64)

Files are in `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/wire/`. Scratch only, they
may be gone. Each was built and run, and `scriptc coverage` was read.

| # | File | Shape | Result |
| --- | --- | --- | --- |
| 1 | `w1` | `JSON.parse(x) as [0, number] \| [1, string[]] \| [2, string]`, then `if (w[0] === 0)` | Compiles, 100% static. scriptc drops the literal index: it reads the type as `[number, string] \| [number, string[]] \| [number, number]`. `[0,"x"]` is accepted, then the narrowing **aborts the process** ("a narrowed value does not have the type its narrowing proved"). Not catchable. **Blocker.** |
| 2 | `x1`, `q1` | `[number, A \| B \| C]`, cast the payload per index | Static. A wrong payload throws a catchable error. But valid data is refused when arms overlap: `[0,[]]` for `string[] \| number[]`, `[0,{"a":"x"}]` between object arms. **Rejected.** |
| 3 | `x2`, `q2` | `[number, unknown]`, cast the payload per index | 100% static. Every valid document accepted. Wrong payload, wrong index, wrong length: catchable errors with a path. **Chosen.** |
| 4 | `x3` | `[number, A \| B]` with `typeof` narrowing | Static. Only works for arms `typeof` can tell apart. |
| 5 | `w2`, `w3` | `[-1, {...}]` arm, merged object as one object type with optional keys | Static, parses, optional keys read as `undefined`. |
| 6 | `x4`, `w2` | object union with a literal tag | Different layouts: wrong tag or shape is refused, catchable. Same layout: the tag is not checked. |
| 7 | `y3`, `x5` | recursive wire type with exact envelopes | Parse and stringify are static. Reading `a[0]` on the recursive union is refused: SC1090 "element access on non-array values". |
| 8 | `r1` | recursive type, `[number, unknown]` envelopes, `unknown[]` tuple, full encode and decode | 100% static, round trip equal, all bad inputs catchable. |
| 9 | `w5` | `{[k: string]: string}`, `Record<string, number>`, named keys plus index signature | Static. Values checked, error has the path. |
| 10 | `w6` | `a?: string`, `u?: null`, `e: number \| null`, `[0, null] \| [1, string]` | Static. `null` for an optional string is refused. A missing required key is refused. |
| 11 | `w6`, `r1` | tuple with an optional slot | Works, but SC6104: a dynamic slot. Any type holding it turns dynamic. |
| 12 | `x6`, `z1` | union of fixed length tuples in place of optional slots | Static, length and slots checked. `.length` on it is refused (SC1090). |
| 13 | `x7` | `(A \| B \| null)[]` in place of an optional tuple | Static for primitive slots. Has the overlap problem of row 2 for array or object slots. |
| 14 | `z2`, `w8` | rest tuples | `[number, ...string[]]`: SC6104, dynamic, tail not checked. `[string, ...string[]]`: read as `string[]`, static. |
| 15 | `w8` | `[string, string][]` (Map), `string[]` (Set), literal unions, `'1'`, `0 \| 1` | Static. Pair length checked. Literals accepted but not checked. |
| 16 | `k1` | `object`, `{}`, `null`, template literal, `true`, `readonly string[]` | Static. `object` and `{}` read as `unknown`. `null` reads as `null \| undefined`. |
| 17 | `x8`, `z3` | stringify side: functions returning the exact type, `JSON.stringify` | 100% static, right output. Building an exact envelope is safe, only narrowing a parsed one is not. |

What this decides:

- The exact type is right for TypeScript and for the stringify side. It is NOT safe as a `JSON.parse` target (row 1).
- So each type gets a second spelling, the **parse form**:
  - enveloped union, and a sub wrapped key: `[number, unknown]`. The decoder casts the payload per index (row 3).
  - tuple with an optional or rest slot: `unknown[]`, cast per slot (rows 11, 13, 14). One exception: every slot has
    the same parse text, then `X[]`.
  - everything else: same as the exact type, children in parse form.
- A raw union (no envelope) keeps its members in both forms. It is the user's own type, nothing casts between arms.

## Plan

### 1. Names and where the modules live

- A sibling of the type modules: `<genDir>/types/w/<typeId>.ts`, emit mode `ts` only.
- Each exports two types:

```ts [.mion/types/w/Egk9N5A.ts]
import type {W_AGmxwJE, WP_AGmxwJE} from './AGmxwJE.ts';
/** wire of T_Egk9N5A */
export type W_Egk9N5A = [0, number] | [1, W_AGmxwJE] | [2, string];
export type WP_Egk9N5A = [number, unknown];
```

- `WP_<id> = W_<id>` when both texts are the same.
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
// Text prints node in form. refs = type ids of the wire modules the text names. ok false = no wire (print unknown).
func (p *WirePrinter) Text(node *reflection.RunType, form WireForm) (text string, refs []string, ok bool)
func WireRef(typeID string, form WireForm) string
```

- `Text` must work on ANY node, not only module roots. The later static function emit uses it to spell the cast of
  each union arm and tuple slot.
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
  - overrides: `runType.Overrides` holding `jsonEncoder` or `jsonDecoder`: `ok false`, a build error (F7).
- It needs an `EmitContext` only for `ResolveRef` and the facts memo. Build one the way `NoopPredicateAgreement`
  does (`typefunctions/noop_types.go:846-856`): `NewWalker(node, "wire", PrepareForJsonCloneEmitter{})`, set
  `RefTable` and `facts`. With no `DiagSink` the walker records no diagnostic (`typefunctions/walker.go:344-347`), so
  printing never adds or repeats a warning.
- Cycle guard: a module worthy child below the root prints as a reference and is not entered. For a non worthy
  re-entry (should not happen) return `ok false`.
- Property names: quote with the existing helper when not a safe identifier (`jsonObjectKeyLiteral`,
  `json_prepare_clone.go:441-446`). Sort members by name like the type modules do, so output is stable.
- No wire (`never` root, unsupported slot, an override): `ok false`. STRICT, decided by the user: the printer never
  falls back to `unknown`. A type it cannot spell is a build error that names the type and the slot, so nothing
  slips through quietly. Add the error with the add-diagnostic checklist (one code, Error level), raised by the
  code that writes the wire module, not by the printer itself. The only `unknown` in a printed wire type is one
  the author wrote: a written `any` or `unknown` is data and prints as `unknown` (per kind table).

### 3. Wire modules in the graph

- `ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go`:
  - new kind `KindWireDecl` beside `KindTypeDecl` (`:52-53`), field `ParseText` beside `TypeText` (`:96-99`).
  - `WireDeclKey(typeID)` beside `TypeDeclKey` (`:103-105`), `ExportName` arm (`:267-269`).
  - `renderWireDecl` beside `renderTypeDecl` (`:761-777`), called from `renderModule` (`:497-499`). It writes the
    type only imports of both names, the doc line, then the two exports.
- `ts-go-runtypes/pkg/compiler/resolver/typemodules.go`: new `addWireModules(graph, resolve, facts)` next to
  `addTypeModules` (`:12`).
  - Seeds: the root type id of every `KindTypeFn` entry whose family tag is `pj`, `pjs`, `rj`, `rjs`, `jeCL`,
    `jeMU`, `jdCL`, `jdMU` (read with `keyFamily`, `tsmark.go:181`). Not the compact tags.
  - Then close over the `refs` each printed module names, like the queue in `addTypeModules` (`:27-54`).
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

As decided by the experiments:

- enveloped union: `[number, unknown]`.
- sub wrapped key in a merged object: `[number, unknown]`.
- tuple with an optional or rest slot: `unknown[]`, or `X[]` when every slot has the same parse text.
- everything else: exact text with children in parse form.

### 6. The general plan text

`docs/scriptc-native-compile-plan.md` blocker 3 says the index is "the member's position in the union". Replace
with U1, add the abort from experiment 1 and the parse form.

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
- One row at least for every row of the per kind table, every "dropped" row, and every union rule U1 to U9, F4, F5.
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
const parse0: WP_abc = doc0;                        // exact fits the parse form
// @ts-expect-error wrong index for this payload
const bad0: W_abc = [0, '1970-01-01T00:00:00.000Z'];
```

- Paired `it` per case, static then reflection. Each asserts:
  1. the printed `W_<id>` and `WP_<id>` texts equal the case's expected texts,
  2. every real document type checks as `W_<id>` and as `WP_<id>` (stringify side),
  3. `decode(JSON.parse(doc))` deep equals the sample, for clone and mutate (parse side),
  4. every bad document fails the type check (an unused `@ts-expect-error` is an error).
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
- `TestWireType_Override`: `ok false`.
- `TestWireType_NeverUnknownFallback`: over every kind and every fixture, the printed text holds `unknown` only
  where the source type has a written `any` or `unknown`.
- A resolver test: a type the printer cannot spell fails the build with the new error, naming the type.
- `TestWireType_NoDiagnostics`: printing a type with dropped members records nothing.

In `ts-go-runtypes/pkg/compiler/entrymodules/typed_test.go`: `TestRenderGrouped_WireModules` (imports, both exports,
alias when equal, untyped mode ignores them).
In `ts-go-runtypes/pkg/compiler/resolver/typed_emit_test.go`: seeds only from keyed JSON families, closure over
references, and the function entries and keys are identical with and without wire modules.

### d. scriptc in CI

- Not wired into CI in this change. The platform part of the general plan owns the scriptc install and its CI gate.
- Add ONE opt in test now, `packages/devtools/test/wire-types-scriptc.test.ts`: it takes the case table, builds a
  small program per case that does `JSON.parse(doc) as WP_<id>` and `JSON.stringify` of a `W_<id>` value, and runs
  `scriptc coverage --fail-on blockers`. It runs only when `MION_SCRIPTC_BIN` points at a scriptc binary, else it
  is skipped. Document the variable in `.agents/docs/env-vars.md`.
- It must include the abort case of experiment 1 as a guard: the exact type is never used as a parse target.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing section "Typed Output"
  (`:98-100`): one sentence and one example for the `w/` modules and their two exports.
- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`:
  - existing section "Union Encoding" (`:35`): correct it. A required `T | undefined` takes the envelope, object
    members travel as `[-1, object]`, the index is not the written order.
  - existing section "Typing the JSON Output" (`:154`): `JSONShape<T>` after the fix, and a pointer to the exact
    wire modules of emit mode `ts`.
  - example file `packages/private-examples/src/guide/json-wire-format.ts` (the `start-unions` block) gets the
    `undefined` and object cases.
- `docs/scriptc-native-compile-plan.md`: Plan step 6.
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
`scripts/lib/devx-registry.mjs:97`). It already compiles each generated type in emit mode `ts`, has the real
encoders wired (`compiled.wired.jsonEncode`, `mutateEncode`, `typeFuzzHarness.ts:71-88`) and ends with one strict
`tsc` run (TE3, `typedEmitFuzz.ts:108-113`). New rules, same lane, same budget variable:

- **WT1 type only.** Every `w/` module strips to nothing but its comment.
- **WT2 real documents fit.** For N valid values per type (`genValidValue`), the clone and mutate documents, pasted
  as literals into a check file, type check as `W_<root>` and as `WP_<root>` in the end of run `tsc`.
- **WT3 exact fits parse.** `const p: WP_<root> = null as unknown as W_<root>` type checks.
- **WT4 round trip.** `jsonDecode(document)` re-encodes to the same document (reuse RT-STABLE's idea,
  `packages/run-types/test/fuzz/roundtrip/roundtripOracle.ts:5`). This keeps WT2 honest: the documents are ones the
  decoder accepts.
- **WT5 no id moves.** The function module names and texts of the `ts` build equal the `both` build (TE1 already
  compares each pair; add the count and name set with wire modules present).
- **WT6 same text twice.** Compiling the same type again prints the same wire module.
- **WT7 no silent `unknown`.** A printed wire type holds `unknown` only where the generated source type has a
  written `any` or `unknown`. A generated type the printer cannot spell fails the round.

Unions first:

- `genUnion` only draws three disjoint flavours (`packages/run-types/test/fuzz/core/typeGen.ts:1338-1343`): literals,
  primitives, tagged objects. None of them reaches the envelope with mixed arms.
- Add a `GenOptions` switch `mixedUnions` and a fourth flavour: 2 to 5 members drawn from Date, bigint, `undefined`,
  `null`, `number[]`, `Date[]`, tuple, Map, Set, record, tagged objects with a Date field, objects sharing a key with
  different types, a class. Keep the members value level disjoint so `genValidValue` and the strong oracles stay
  sound (same rule as the comment at `typeGen.ts:1335-1337`).
- The typedemit lane turns `mixedUnions` on and draws a union root in at least half of its rounds.
- Count how many rounds printed an enveloped union. The run fails when the count is zero (not empty by accident).

Negative controls, in `packages/run-types/test/fuzz/type/typedEmitFuzz.unit.test.ts`: break each rule on purpose
(a document with a wrong index, a `w/` module with runtime code, a different text on the second print) and watch it
fire.

Also add a `mixedUnions` pass to the Go side only if a Go sweep already walks generated graphs for the typed emit;
otherwise `TestWireType_IndexesMatchEncoder` is the Go guard.

## Open questions

Each has a recommended answer. The plan above follows the recommendation.

1. **Two spellings (`W_` exact and `WP_` parse form), or only the parse form?**
   Recommended: both. The exact one is what tests and the stringify side check. The parse form is the only safe
   `JSON.parse` target (experiment 1).
2. **Index order across builds (F3).** DECIDED by the user: not a problem. Two builds can number the arms
   differently, but the version is in every type id and the client's version middleware keeps client and server on
   the same build. Always assume both sides are the same build. No sorting, no fix.
3. **bigint sent as a JSON number.** DECIDED by the user: a bigint always travels as a string. The wire type is
   `string`, and a native build accepts only the string form. The encoder already writes a string in every build.
   Still open, small: whether the JS decoder also stops accepting the number form, so both builds behave the same.
   Recommended: yes, in this change, with a test.
4. **Class with a custom `serialize` (F6).** DECIDED by the user: a native build refuses it. The wire type is the
   structural one; the build error belongs to the static function emit.
5. **Root `undefined` / `void`.** The encoder document is `[null]`, the value level wire is `null`.
   Recommended: `W_<id> = null`. The document wrapper is the router part's job.
6. **Fix `JSONShape<T>` here (F1)?** Recommended: yes, it is the same wire and the tests sit side by side.
7. **scriptc in CI.** Recommended: the opt in test only (Tests d).
8. **`unknown` fallback.** DECIDED by the user: none. A type the printer cannot spell fails the build, loudly.
   Allowing `unknown` from the start would let many types slip. The fuzz lane fails on any such type it generates,
   unless the generator marks it as one the build is meant to refuse (those are counted).

## Out of scope

- The `compact` wire.
- Typing the generated JSON functions with `W_` / `WP_`, and writing the per arm casts. Next part.
- The generated body parser, the calling file, route bodies and the `[null]` root wrapper.
- Removing `typeof` checks the typed parse already did.
- Installing scriptc in CI.
- Binary serialization.
- Sorting union members: not needed, client and server are always the same build.

## Done when

- `mion compile --emit-mode ts` writes `w/<id>.ts` with `W_<id>` and `WP_<id>` for every type on a keyed JSON road,
  references and circular types included, and the tree passes the strictest type check.
- Every row of the per kind table and every union rule has a paired test (both `getRunTypeId` call shapes) where a
  real encoder document type checks against the printed type and decodes back to the sample.
- The Go coverage test has a row for every kind, and the index guard test passes.
- Type ids, fn hashes and function module text are the same with and without wire modules.
- The `typedemit` lane runs WT1 to WT7 with mixed unions, quick budget green on the PR, negative controls in place.
- `JSONShape<T>` matches the encoder for a required `T | undefined`.
- Docs listed above are updated.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
