---
type: chore
spec: guidelines
status: done
created: 2026-12-12
---

# One wire-shape model per type

## Intent

Work out each type's JSON wire shape once, in one Go model, and derive everything that depends on it from that
model: the typed wire type `W_<id>`, the encoders (`clone`, `mutate`, `compact`) and the decoders / parse. Today each
of them works out the shape on its own, so they can disagree, and every disagreement is a bug that only a scriptc
build or a long fuzz run finds.

This is an architectural refactor, the same kind as the type printer refactor (one TS type generator per output).
Plain JS output stays byte-identical except where a disagreement was a real bug; each such change is named.

## Why (evidence)

Recent bugs were the wire type and the encoder/decoder disagreeing:

- A root `undefined` / `void` is typed `W = undefined` while its wire is `[null]`; scriptc checks the cast natively
  and the decoder rejects valid JSON (root undefined wire type todo).
  Patched narrowly: `typedDelegateOptions` (`typed_delegate.go`) skips the typed delegate for a root `undefined` /
  `void` restore. The `[null]` wrap still lives in the JSON composite, outside `W_<id>`, so the restore's real input is
  the wrapped wire; the model should own that envelope and drop the special case.
- A batch `null` placeholder in a required root tuple slot: the encoder passes it, the typed `[bigint]` wire refused
  it, fixed by typing only those slots `null | T` / `null | W` (`placeholderRefs`, `json_shared.go`).
- Optional tuple slots: the absent marker (`absent_marker.go`, `firstFreeAbsentMarker`: `0`, then `null`, then
  `false`) is chosen in one place, but each emitter and `CloneWireTypeGen.TupleMember` (`json_wire_type.go`) apply it
  separately.
- A required `unknown` key holding `undefined`: the encoder drops it, the parser refuses `{}` (JSON required unknown
  key round trip todo).
- Non-data nodes (binary buffers and views, symbols, `RegExp`, functions, promises): `CloneWireTypeGen.nonData`
  (`json_wire_type.go`) prints them `null` only under scriptc (`nonDataNull: opts.Scriptc`). In the typed TS output of
  every other target their wire is unprintable, so `addTypeModules` (`resolver/typemodules.go`) strips `W_<id>` and
  the function falls back to `v: any` (seen as `Set<SharedArrayBuffer>` in the typed-emit soak). The wire type must
  not depend on the target.

## Where the shape is worked out today (starting points, not a complete list)

`json_wire_type.go`, `typed_wire.go`, `typed_wire_union.go`, `json_prepare.go`, `json_prepare_clone.go`,
`json_restore.go`, `json_restore_clone.go`, `json_compact.go`, `json_compact_restore.go`, `parse.go`,
`absent_marker.go`, `bigint_wire.go`, `union_flat.go`, `union_flat_layout.go`, `union_flat_compact.go`,
all under `ts-go-runtypes/pkg/cachegen/typefunctions/`. Plus the `fixedTuples` and strategy switches they read.

## Direction

- Inventory first: per type kind (atoms, literals, bigint, Date, objects, optional and required members, `unknown` /
  `any`, arrays, tuples with optional and rest elements, Set, Map, records, unions flat and discriminated, classes
  with serializers, void / undefined, branded formats), what the wire is in each strategy and with `fixedTuples` on
  and off, and which file decides it. Note every place two files decide the same thing.
- Design the model: a Go value per type (or per node) that says its wire form, per slot its absent marker or
  placeholder, what may be dropped, and how compact lays it out. Emitters and the wire type printer read it; none
  decides the shape itself.
- Migrate emitter family by emitter family, wire type printer first. After each step: plain JS byte-identical on the
  full suites (diff the generated modules of main vs branch), typed output differs only where a bug is fixed.
- A consistency test that cannot drift: for fuzzed types, every encoder's output is checked against the `W_` type
  (natively under `--target scriptc`, and with a type-level or runtime shape check on Node).
- Every wire type prints in every typed mode: no `StripWireTypeRef` fallback to `any`, and
  `internal-wire-type-unprintable` reported for all typed targets, not only scriptc. A non-data node prints the same
  in every target (`never` if the model can carry it, else `null` as today under scriptc). The same for value types:
  `TypeModuleText` failing degrades `T_<id>` to `unknown` silently today; report it, and list what still cannot print.
- Coordinate with the capability profile todo (scriptc-only wire choices become capabilities, not `ctx.Scriptc()`
  checks inside the model).

## Architectural decisions

Every design decision (model shape, where it lives, what it replaces, what it leaves) is sent to the orchestrator as
it is taken, for the owner, and recorded in this spec.

## Done when

- One model decides the wire shape; no emitter or wire type printer decides it on its own.
- Plain JS output byte-identical except the named bug fixes; typed output differences listed.
- The consistency test runs in CI.
- No typed function falls back to `any` / `unknown` because a wire or value type did not print, in any typed target.
- Strict pins only go down.
- simplify-docs and simplify-comments passes, each its own commit.

## Plan: wire-shape model (approved 2026-12-13)

Mode: automatic. Paths under ts-go-runtypes/pkg/cachegen/typefunctions/ unless noted.
Baseline taken: generated modules of main (671aee2) for run-types' full program (tsconfig.json, 568 files) in 4 modes
(js=emitMode both, ts, ts+fixedTuples, scriptc), --pattern-sample-count 0 (mock samples are random; with them off two
runs are byte-identical). 6,684 / 8,594 / 8,611 / 7,590 files. Re-run after every step and diff.

### 1. Inventory

Families: mutate = pj (encode) / rj (restore) / prm* (parse); clone = pjs / rjs / prs*, plus the typed W->T
siblings (typed_wire.go, only rjs, prs, prst, pruk); compact = cj / cjr / prc*. Mutate and clone write the SAME
keyed wire ("keyed form"); compact writes a positional form. W_<id> describes only the keyed form (no compact type
today: docs/todos/scriptc-typed-compact-strategy.md, blocked on this todo).

#### 1a. Per kind: the wire, and which files decide it

K = keyed form (mutate + clone), C = compact. FT = fixedTuples.

| Kind | Wire K | Wire C | Decided by (each site restates it) |
|---|---|---|---|
| string/number/boolean/null/enum/object/template/any/unknown | raw | raw | each emitter's kind switch: json_prepare.go:52, json_prepare_clone.go:73, json_compact.go:65, json_restore.go:50, json_restore_clone.go, json_compact_restore.go:60, parse.go:244, typed_wire.go:495, json_wire_type.go |
| primitive literal | raw | raw | same 9 switches |
| bigint, bigint literal | decimal string | same | json_prepare.go:63/159, json_prepare_clone.go:83/164, json_compact.go:74, bigint_wire.go (decode), json_restore.go:150, parse.go:326/971, typed_wire.go:154/517, json_wire_type.go:108/129 |
| Date / URL / Temporal | ISO string / href / toJSON | same | encoders: mutate relies on native toJSON (json_prepare.go:83-91), clone/compact call toISOString/href/toJSON (clone:99-107, compact:88-95); decoders json_restore.go:81-88, parse.go:337-359, typed_wire.go:180/825; printer json_wire_type.go:160 |
| object, declared props | keyed object, declared keys only (clone) / in place (mutate) | positional array in canonical slot order; keyed if any index signature | slot list restated: json_prepare.go:186-201, json_prepare_clone.go:249-281, json_compact.go:175-203 (collectCompactDeclaredSlots, walks rt.Children not objectMembers), json_restore*.go, parse.go:425/488, typed_wire.go:233/872, union_flat_layout.go:373-413 (buildMergedProps), noop_types.go:311, json_compat.go:189, absent_marker.go:98, json_wire_type.go:251 (shape) |
| optional prop | key omitted | absent marker (0/null/false) | K presence: accessors.go:74 (propertyPresenceTest, knows NonEnumerable) vs namedPropertyPresenceTest (name only) in rjs/parse/typed; C marker: json_compact.go:204, json_compact_restore.go:172, parse.go:458 |
| required prop | written | slot | as above; `undefined` value: K drops the key, C writes null |
| nonEnumerable / `constructor` | key omitted when not own-enumerable | marker | encoders: accessors.go:60 isEnumerabilityGuarded; union merged paths only test the name (union_flat.go:141, json_prepare_clone.go:953); compact decoders read `slot.optional` only |
| get/set accessor | value read and written | slot | json_prepare.go:171 / union_flat.go:166 (two copies), clone:282, compact:231 |
| non-data prop (symbol, fn, Promise, RegExp, buffers) | key omitted | slot removed | strippedPropertyDrop union_strip.go:35 (shared), but mutate's "must delete" list jsonStringifyLeaks json_prepare.go:242 + noop_types.go:256 lacks RegExp |
| unknown/any required key holding undefined | key dropped (parse refuses `{}`) | slot null | json-required-unknown-key-round-trip todo owns it |
| array | array | array | each emitter; element loop json_shared.go:142 |
| tuple, FT off | short array: missing optional inside = null, trailing absent = shorter; rest spread inline | same | encoders json_prepare.go:379-441, json_prepare_clone.go:692-751; decoders json_restore.go:288, json_restore_clone.go:399, parse.go:875, typed_wire.go:699; printer TupleMemberText |
| tuple, FT on | full length; optional = absentMarkerOf(child); rest = one nested array in its slot | same | marker computed at 8 sites: json_prepare.go:443, json_prepare_clone.go:684, json_restore.go:291, json_restore_clone.go:352, parse.go:878, typed_wire.go:698, json_wire_type.go:323, json_schema_doc.go:47; rest nesting at json_prepare.go:384/426, clone:651/664, restore.go:223/275, restore_clone.go:374, parse.go:762/850, typed_wire.go:606/732, json_wire_type.go:320; plus noop_types.go:237/676/789, json_compat.go:92 |
| tuple, middle rest | FT off: inline; FT on: build error | same | typed decode reads trailing items from the end (typed_wire.go:622); encoders map trailing items with the REST element's fn (clone:716 break, json_prepare.go:427) |
| root tuple batch null (FT) | `null` allowed in a slot that cannot hold null | same | encoders json_prepare.go:424 (InRootTuple) and clone:656 (IsRoot); types placeholderRefs json_shared.go:74 |
| Set / Map | item array / [k,v] entries | same | encoders json_prepare.go:569, clone:1101, compact:253 (fast-path rule differs clone vs compact); decoders json_restore.go:338-353, restore_clone:269-315, parse.go:909-967, typed_wire.go:323/1000/1029; printer json_wire_type.go:166 |
| record / index signature | keyed; declared names skipped; symbol-keyed and fn-valued signatures skipped; keys no signature admits: copied raw on JS, dropped under scriptc (DataOnlyValues, kinds.go:264) | keyed | json_prepare.go:303-375, clone:372-446/786, restore_clone:466, parse.go:619, typed_wire.go:1099; skip rule restated json_prepare.go:306 / clone:375,790 / json_wire_type.go:265 (isNonWireMember) / json_compat.go:111 |
| union | buildFlatLayout: no envelope when every member round-trips raw; else `[idx, v]` atomics + `[-1, merged]` objects; merged multi-candidate prop `[subIdx, v]` | buildCompactFlatLayout mutates the layout (PositionalMerged, placeholders, extra envelope) | layout rebuilt at 12 call sites (union_flat.go:87/266, clone:824, restore_clone:501, parse_union.go:21/23, typed_wire_union.go:15, json_wire_type.go:187, remove_unknown_keys.go:523/722, json_schema_doc.go:55, walker.go:797); envelope rule restated by hand in noop_types.go:339 (unionJsonNoop), json_compat.go:129/174 (contradicts roundTripsRaw), union_flat_compact.go:15 (compactUnionNeedsEnvelope) |
| named user class / registered serializer | union arm forced atomic + envelope; serializer form when registered | positional body | class_serializer.go:138-226, union_flat_layout.go:147/184/250, noop_types.go:289, json_compat.go:161 |
| void/undefined root | `[null]` envelope written by the composite, checked by no decoder | same | json_composite.go:244 (rootNeedsDataOnlyWrap), json_prepare.go:628, typed_delegate.go:25 special case |
| void/undefined nested | key omitted / array slot null | required slot null, optional marker | each emitter |
| branded format / meta | base value | same | typed_wire.go:55 isBrandedPrimitive; printer Format/Meta |
| non-data node (root, array item, Set/Map inner, tuple slot) | never written; root = always-throw | same | encoders CodeNS -> walker always-throw; printer: `null` under scriptc (nonDataNull = DataOnlyValues), refused elsewhere -> StripWireTypeRef -> `any`/`unknown` (resolver/typemodules.go:119-129), diagnostic only under scriptc (BuildsNative, :124) |

Profile capabilities that change bytes: DataOnlyValues (stray record keys + non-data printing; the only shapesWire
entry), StaticClassHandlers (class dispatch, handler form), TypedUnionArms (clone writes per-member literals: a
sibling member's key is written in merged mode, not in typed-arm mode). Typing-only: CastsStringify,
LooseTemplateKeyedRecords, LooseMixedIndexSignatures, UntypedSpreadTupleDecode, UntypedOptionalRestTuples.

#### 1b. Places where two files decide the same thing

1. Optional tuple slot: marker-or-null regime chosen at 8 sites (list above); "present" test differs (parse treats
   undefined as absent, typed FT does not; mutate restore has no plain-wire length guard).
2. FT rest nesting + length refusal: 4 encoders, 4 decoders, printer, 3 noop predicates, compat.
3. Object slot list (static / method / index sig / stripped / unsafe name): 10 copies (list above).
4. Union layout: rebuilt at 12 sites; envelope rule hand-restated in 3 predicates; identity gate differs mutate
   (`!AtomicNeedsTuple`) vs clone (`atomicOnlyJsonIdentity`).
5. Compact placeholders: object slot (absentMarkerOf, ignores "no free marker") vs merged slot
   (mergedSlotAbsentMarker, falls back to keyed).
6. "Has index signature": objectHasIndexSignature (json_compact.go:160) == objectHasIndexSignatureChild
   (unknownkeys_shared.go:148).
7. Property presence: propertyPresenceTest (mutate restore) vs namedPropertyPresenceTest (rest).
8. Record unmatched keys: 4 loops, 4 policies (leave / copy / throw if guarded-only / copy-or-throw by profile).
9. Spread-tuple typedness: untypedSpreadWire checked at 3 sites.
10. Keyed parse guards copied: parse.go:499-593 vs typed_wire.go:881-944.
11. Typed vs untyped union gate: typedWireUnionLayout adds conditions the encoder gate lacks.
12. Class serializer branch: 4 sites; json_compat misses it, hasClassAtomic patches.
13. "Tuple slot reshaped": isReshapedTupleMember vs direct ctx.FixedTuples() in emitters.
14. Literal flavour: literalFlavour vs inline flag scans (json_compat.go:66, union_flat_layout.go:540).
15. Map/Set fast path: clone (compat && extraProof) vs compact (expr identity).
16. Void root envelope: composite vs mutate's undefinedAssign vs typed_delegate special case.
17. Non-data printing: printer vs encoders (target-dependent).

#### 1c. Suspected real bugs (from reading; each gets a failing test first, then a fix as its own named commit
with the exact JS byte change listed; dropped if the test shows no bug)

- B1 mutate writes a RegExp property as `"r":{}`; clone/compact omit it (jsonStringifyLeaks lacks RegExp).
- B2 invalid Date: mutate writes `null`, clone/compact throw.
- B3 nonEnumerable member inside a merged union object: written (name-only presence test); standalone object omits it.
- B4 typed parse of an all-scalar union with `undefined` (`string | undefined`): encoder writes `[0,"x"]`, typed parse
  expects bare `"x"` (typed_wire.go:786).
- B5 void root: `[null]` never checked by a decoder; a prs* void root under TypedDecodeDelegates casts `[null]` to
  `W_ = undefined`.
- B6 plain-wire middle rest: encoders map trailing items with the rest element's fn; typed decode reads them from the end.
- B7 compact: a required prop named `constructor` is guarded (marker) on encode, read as a value on decode.
- B8 optional data prop named like an Object.prototype member (`toString`, `valueOf`): `v.k !== undefined` reads
  present on `{}` in the name-only presence test.
- B9 compact object slot with no free marker: present `null` decodes as absent, while a merged union slot in the
  same situation falls back to keyed.
- B10 TypedUnionArms: a value carrying a sibling member's key is written in merged mode, not in typed-arm mode
  (key set depends on target).
Out of scope, evidence added to the existing todo: compact `{p0: unknown}` holding undefined writes `null`
(json-required-unknown-key-round-trip.md).

Typed fallbacks today (main, run-types program): 4 / 3 / 2 `T_<id> = unknown` modules in ts / tsft / scriptc. W_
fallbacks are silent on non-scriptc typed builds; I count them with a temporary probe in step 1 and list them.

### 2. Model design

Proposed decisions (each reported to you as taken; recorded in the spec's "Architectural decisions"):

D1 Where: new files in typefunctions (wire_model.go + one file per kind group if large). It needs FlatLayout,
   EmitContext, absent markers, objectMembers, which all live there. No new package; nothing on reflection.RunType
   (same rule FlatLayout follows: the protocol describes types, not wire formats).

D2 What: `wireNode`, one per (node, form), built by ONE visitor (`wireOf`, one switch, one arm per kind, coverage
   test per AGENTS: every kind has a row). Form = keyed | compact (mutate and clone share keyed). FixedTuples is an
   input of the build, never re-read by emitters for a shape decision.
   ```go
   type wireForm uint8 // wireKeyed, wireCompact
   type wireNode struct {
       Shape    wireShape   // raw, string (bigint/date/url/temporal + how), itemArray (array/Set), entries (Map),
                            // keyedObject, positionalObject, tuple, union, nonData, voidRoot
       Slots    []wireSlot  // object/tuple: declared order, what each slot holds
       Index    []indexRule // record signatures: written / skipped (symbol key, fn value), stray-key policy
       Union    *FlatLayout // the existing layout, built once (compact = buildCompactFlatLayout)
       Envelope rootEnvelope // `[null]` for a void/undefined root; per-slot batch null for an FT root tuple
   }
   type wireSlot struct {
       Name / Position, Child *reflection.RunType
       Presence  // required | omitKey | marker(text) | shortTuple(null or shorter) | restNested | restInline
       EnumGuard bool // own-enumerable test (nonEnumerable / constructor), one rule for every road
       BatchNull bool // root tuple slot that takes the batch placeholder
   }
   ```
D3 Memo: built once per (id, form) on the session (Walker carries it; the printer's private EmitContext gets the
   same memo). FixedTuples is part of the session, so it is part of the key implicitly.
D4 Readers: emitters ask the model "what is this slot / is this union enveloped / which marker" and only render
   code. The model never emits JS. typeprint stays the printer; CloneWireTypeGen reads the model for every
   wire-shaping arm (tuple member, union, object shape, non-data, root envelope).
D5 Target independence: the model never reads the Profile. Concretely:
   - non-data nodes print the same in every typed target. `null` (compiles under scriptc today; scriptc_mode_test
     pins `= null;`). I will try `never` under scriptc first; if scriptc builds it, `never` everywhere, else `null`
     everywhere. Either way nonDataNull goes, and data-only-values loses `shapesWire`.
   - stray record keys (no signature admits them): the ENCODER drops them in every target (the clone encoder's
     contract is "declared keys only"; JS copies them today, scriptc drops them). Named JS change. Decoder
     tolerance (restore leaves a stray key for validate; scriptc typed restore throws) is not the wire and stays a
     capability, outside the model.
   - TypedUnionArms (B10): the model decides which keys an object arm writes; both modes follow it.
   - StaticClassHandlers stays a capability: it picks how the class form is produced (typed handler vs registry),
     the bytes are the serializer's either way.
   Then `shapesWire` is false for every registry entry; the field and its registry test stay as the guard that the
   next workaround cannot shape the wire silently (registry_test fails if one sets it). I propose deleting the
   field instead only if you prefer: say which.
D6 Root envelope owned by the model: W_ of a void/undefined root stays `undefined` (the value type), the model says
   "root wrapped `[x]`", the composite reads that, and decoders unwrap through one helper that checks the
   envelope (B5). typedDelegateOptions' rjs void special case goes.
D7 Batch null placeholders: model marks the slots; placeholderRefs, both encoders and the composite read it; the
   middle-rest bail-out becomes the model's rule (moot under FT: middle rest is a build error there).
D8 Compact: the model carries the positional form now (slots + placeholders + compact layout), so the compact todo
   only adds a C_ printer over it. No C_ printing in this PR.
D9 Unprintable types: remove StripWireTypeRef and the `any`/`unknown` fallbacks; `internal-wire-type-unprintable`
   reported for every typed target (not only BuildsNative). New code `internal-value-type-unprintable` for T_<id>
   (add-diagnostic skill). Every case the suites hit gets a printer fix; what the non-data todo must decide is listed,
   not decided. If something still cannot print, the module keeps a typed function and the diagnostic fires; I do
   not reintroduce `any`.
D10 Out of the model (decoder policy, not wire): restore-vs-parse strictness, NumberMode, format post-constraints,
   unknown-key checks. Skip-or-throw for non-data is the non-data todo's (it reads reflection.NonDataPositions); the
   model only asks one predicate "is this member on the wire" so that todo changes one place.

### 3. Steps (each its own commit; snapshot diff after each)

0. Probe: count silent W_/T_ fallbacks per mode (temporary, not committed); list them.
1. wire_model.go + coverage test (every kind a row) + unit tests per kind × form × FT. No reader yet: byte-identical.
2. Printer: CloneWireTypeGen reads the model. Typed output identical except D5 non-data (listed).
3. Clone encoder (pjs) reads it. 4. Mutate encoder (pj). 5. Compact encoder (cj) + compact layout.
6. Restores rj / rjs / cjr. 7. Parse (all strategies). 8. Typed W->T bodies (typed_wire*.go), typed_delegate.
9. Predicates that restate the shape (noop_types.go, json_compat.go, union_flat_compact.go envelope, json_schema_doc,
   remove_unknown_keys layout) read the model; delete the duplicates (objectHasIndexSignature, the presence tests ->
   one, literal flavour scans).
10. Root envelope + batch null (D6, D7).
11. Target independence (D5): drop nonDataNull, stray-key drop in every target, registry shapesWire off.
12. Fallback removal + diagnostics for all typed targets (D9), printer gaps fixed.
13. Bugs B1-B10: failing test, fix, own commit each (byte change named).
14. Consistency test (below). 15. Spec reconciled, git mv to docs/done/. Review, docs + comments simplifier passes.
After 3-9: plain JS byte-identical in all 4 modes (diff -r of the snapshots); typed differences listed per step.

### 4. Tests

- Go: model coverage test (every RunType kind has a row; break one, watch it fail), per-kind tables keyed/compact ×
  FT on/off; existing golden tests stay green unchanged (json_wire_type_test, json_tuple_wire_test, typed_wire_test,
  root_wrap_test, void_root_test, scriptc_mode_test); a test that no emitter file reads FixedTuples/Profile for a
  shape decision (grep-style source test like TestProfile_OnlyTargetReadersReadTheTarget); fallback tests in
  resolver (typed_emit_test UnprintableWireFallback turns into "reports the diagnostic, no any").
- Consistency test (Done when): new oracle TE6 in the typedemit fuzz lane (runs in CI `pnpm miondevx core fuzz ...
  typedemit --quick`): for each fuzzed type and sample, the keyed encoder output (mutate and clone) is written as
  `const w: W_<id> = <json literal>` and type-checked with the strictest tsconfig on Node; under `--target scriptc`
  the same wire goes through the checked `JSON.parse(s) as W_<id>` natively. Design goes through the fuzzy-testing
  skill (it is required by the todo, not a new fuzz candidate). Plus a deterministic Vitest over the suites' fixed
  corpus so the check also runs in the plain JS suite.
- Bugs: one Go emit test + one runtime Vitest each.
- Marker API untouched: paired-shape rule does not apply.

### 5. Docs

Check the run-types guide for lines saying the wire or the typed signature depends on the target (non-data `null`
under scriptc, `any` fallback, "Waiting on scriptc Fixes" row for data-only-values). Update those lines; checked with
dev --agent + website-browser. If none exist: no docs change, said so in the PR. Spec gets the decisions section.

### 6. Fuzzing

TE6 above (required by the todo). No other new fuzzing.

### 7. Finish

Gate (lint, format, Go + JS tests, scriptc-suites incl. --fixed-tuples, strict pins only down), spec reconciled,
git mv docs/todos/wire-shape-model.md docs/done/, review-pr, simplify-docs + simplify-comments (own commits), PR with
labels per pr-ready.md, CI green.

### Owner answers (2026-12-13): scope narrowed

The runtime behaviour already works; the types follow the wire the encoders write. This todo makes no plain-JS change.

- Q1: a non-data member is not in W_ (not serialized). A non-data root always throws, so its W_ is the simplest
  spelling: `never`, the same in every typed target. Nothing is built around it.
- Q2: no encoder change; the type follows the index signature (a stray key is already a type error). D5's stray-key
  change is dropped.
- Q3: the registry `shapesWire` field is left as it is.
- Q4 / B5: no decoder envelope check; W_ of a void root is what the composite writes today. D6 is limited to the
  model owning the envelope decision (wireRootWrapped).
- Where the typed side (W_ printer, typed W->T, typed parse) disagrees with the encoder, the typed side is fixed (B4,
  B6's typed decode).
- B1, B2, B3, B6 (encoder side), B7, B8, B9, B10 would change what an encoder writes: each gets a failing repro filed in
  docs/todos/encoder-wire-inconsistencies.md, not a fix here.
- B11 (non-public class members): open with the owner; nothing touches private / protected members here.
- In scope: the model (steps 1-10, done, byte-identical), StripWireTypeRef / `any` fallback removal with the
  unprintable diagnostics, and the main deliverable: the wire-shape check (TE6 + a deterministic Vitest), runnable
  per type.

Remaining steps: 11 non-data prints `never` in every typed target. 12 fallback removal + diagnostics, printer gaps.
13 typed-side fixes (B4, B6 typed decode) + the encoder repro todo. 14 wire-shape check. 15 finish (section 7).

## What shipped

Steps 1-10 are byte-identical plain JS in all 4 modes. Steps 11-14 change typed output only. No plain-JS change.

### Decisions as built

- D1-D4: `wire_model.go` decides the shape: members (`wireObjectOf`), tuple slots (`wireTupleOf`, `wireTupleSlotOf`:
  required / optional / rest, short or reshaped, absent marker, batch null), the union layout (`wireUnionOf`), the root
  envelope (`wireRootWrapped`) and per kind what a node's JSON is (`wireShapeOf`, read by the `W_` printer). The
  object and tuple models are memoised per walk. Readers: the printer, all three encoder families, the restores,
  parse, the typed W->T bodies and the shape predicates. `fixedTuples` is only an input to the model. Left as is:
  each family keeps its own per-kind dispatch, which renders the model's decisions; `removeUnknownKeys` is off the
  model (it copies the value and keeps methods, it does not write the wire); the JSON schema document reads the
  shared `absentMarkerOf`.
- D5: only the non-data part shipped (step 11): a non-data root, array item, Set/Map inner type or tuple slot prints
  `null` in every typed target (`nonDataWire`, one constant). Its function always throws, so the spelling only has to
  build everywhere: `never` once scriptc compiles `never[]` (SC2009), `null` until then. A non-data property or union
  arm is left out of `W_`. Stray-key and registry changes dropped (owner answers Q2, Q3).
- D6: the model owns the root envelope decision (`wireRootWrapped`). No decoder envelope check (owner answer Q4).
- D7, D8 as planned. No `C_` printer.
- D9 + D15: `StripWireTypeRef` and the `any` / `unknown` fallbacks are gone. An unprintable `W_` / `T_` gets no module,
  its reference stays unresolved and `internal-wire-type-unprintable` / `internal-value-type-unprintable`
  (LevelRuntimeError) fires in every typed target. The message says to report it as a mion bug and names the user's
  type (an unnamed type by kind and id, such as `tuple xyz`).
- D10 as planned.
- D11: the model is pure and emits no diagnostics. Readers report drops at their own loop position, so diagnostic order
  is unchanged.
- D12: duplicates deleted: `objectHasIndexSignatureChild`, `allTupleMembersRequired`, `hasOptionalTupleMember`,
  `hasReshapedTupleMember`, `strippedValueDrop`; two copies of the index-signature drop loop became one.
- D13: the predicates use `wireWalkedMembers` (members minus statics and methods), the emitters' skip set.
- D14: the restore-key predicate emits no diagnostics (a predicate never reports).

### Typed-side fixes found by the wire-shape check

- JSON undefined: an array, Set or tuple slot that can hold `undefined`, and an optional slot of a short tuple, is
  typed `| null` (JSON writes `null`). A key that can hold `undefined`, `unknown` or `any` is optional (JSON drops
  it). An `[index, value]` union pair holding undefined is typed `[i, null]`.
- A child no value is ever written to (`never`, or non-data with no skip position: an always-throw entry) is looked up
  with its wire input as `unknown`, other parameters unchanged: it takes whatever the caller read, and an `any` input
  moved the caller to scriptc's dynamic tier. `features/scriptcStrictFastPath` pins it on the strict static tier.
- B4: typed parse reads a wrapped all-scalar union (`string | undefined`) as the `[index, value]` pair the encoder
  writes.
- B11: private and protected fields are data on the wire (`JSON.stringify` writes them), so `W_` and `T_` include them.
  `#private` fields stay out. `DataOnly<T>` leaves them out by design (keyof sees public members only).

### Wire-shape check (main deliverable)

- TE6 in the typed-emit fuzz lane: each keyed encoder's output (clone, and mutate on Node) is written as
  `const wire: W_<id> = <json>` and type-checked with the strictest tsconfig, on ts and scriptc targets.
- `packages/run-types/test/fuzz/type/wireShapeCorpus.integration.test.ts`: a fixed corpus, one row per type, with a
  negative control. Add a row to check a type.

### Deviations

- B1, B2, B3, B6 (encoder side), B7-B10 change what an encoder writes: filed as failing repros in
  `docs/todos/encoder-wire-inconsistencies.md` (B7 and B10 did not reproduce). B5 dropped (owner answer Q4).
- TE6 skips the mutate wire when the type names `RegExp` (B1) and types whose encoder names no `W_` (a noop encoder, a
  wrapped `undefined` root).
- The scriptc side of TE6 type-checks the wire with tsc, not a native `JSON.parse(s) as W_<id>` binary.
