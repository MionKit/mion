---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Visitor (giant switch), part 2: the typefunctions check walks and the shared check front door

Part 2 of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder).

## Size

`complex`: one PR in one area (`cachegen/typefunctions` + one new file in `reflection`), but it adds a shared
abstraction, `reflection.CheckWalk` (the check front door), and moves 16 walks onto the visitor shape and makes 14
one-node helpers list every kind, with generated output byte-identical.

Final: `complex`, as sized.

## Problem

A check walk answers one question about a whole type graph ("is this family's entry the identity?", "can this
value's JSON be `null`?"). In `cachegen/typefunctions` each one is a hand-written recursive kind `switch` that:

- resolves refs, guards cycles and reads the facts memo itself: 11 private copies with small differences (ID or
  pointer key, path or visited-ever guard, answer on re-entry, answer on nil, a `visited` map threaded through
  every signature);
- ends in a bare `return` after the switch that answers every kind it does not name, so a new kind silently
  gets that answer;
- in three places dispatches on the kind twice: `sharedValueSlot` before the switch
  (`removeUnknownKeysNoopRecursive`), `isNamedUserClass` before the switch (`jsonKindsOf`), and a fallback to a
  second walk after it (`atomicExtraProofRecursive`).

Fourteen one-node helpers (they look at one node and never visit children) end the same way: a fallback that
answers for kinds they never name. Four of them test kinds before their switch.

Preconditions: part 1 has merged (the rule in `ts-go-runtypes/AGENTS.md` names the visitor (giant switch) and
its front doors; `reflection` has its first visitors). Part 1 does not add the check front door: this part
designs it and adds it with its callers.

## Context

- Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from
  `481433e` (they moved since the umbrella's `5c909a5`, #818 touched `tf/union_flat_layout.go`): confirm each
  before editing.
- The 36 kinds are `reflection.KindNever` .. `KindCallSignature` (`reflection/runtype.go:16-51`); `KindRef` (-1)
  is the ref sentinel, not a kind.
- The noop predicates obey a one-way contract (`tf/noop_types.go:13-23`): true must imply the emitted body is the
  identity; a false positive is data corruption. Re-entry answers true (greatest fixpoint); only COMPLETED
  top-level verdicts are memoized (`factsStore` in each wrapper), while every node re-reads the memo
  (`factsLookup`) during the walk. All of this stays exactly as is.
- The #818 fix: `atomicMemberExtraProof` (`tf/union_flat_layout.go:461`) recurses through
  `atomicExtraProofRecursive` (`:467`) with a path-scoped `onPath` set: a node already on the path answers false;
  a repeated sibling (`[string[], string[]]`) still answers true. The umbrella says the guard moves into this
  part's front door.
- Seam with part 3, agreed through the coordinator: part 2 takes every `tf/` walk or kind classifier reached
  outside `Emit` that answers a question (bool, bitset, key, label, shape): the walks below plus
  `baseShapeKeyWalk`, `wireShapeOf`, `rawJsonKinds`, `encodedWireClasses`, `rtTypeName`, `leafKindLabel`, and
  the other question-answering one-node helpers of step 6 (`canMutateInPlace` included, though it sits in
  `parse_union.go`: it answers a yes/no and writes no JS). Part 3a owns `isInlinableLeafValidateKind` and
  `baseKindGuard`, and keeps `refusesAllSkipped` and `structuralWrapperName` as they are.
  Part 3 (3a/3b code families, 3c typed-wire visitors) takes every walk that writes JS: each `Emit`,
  `emitKindDefault` (validate, validationErrors), `emitParseKind`, `emitChildPostConstraintPredicate`,
  `directBaseWireGuard`, `atomicWirePreGuard`, `uniqueKeyGen.key`, and the typed-wire walks.

### Decisions

- **One front door, in `reflection`.** Kind-agnostic plumbing next to `WalkGraph` (`reflection/walk.go`); it needs
  nothing from `typefunctions` (resolver, memo and pre-answers come in as funcs). The umbrella names "one small
  `reflection` helper for checks".
- **The non-data verdict and the memo are pre-answers of the front door (`Known`), not cases.**
  `isStrippedUnionMember` reads `reflection.ValueNonData`, a whole-value verdict that depends on the subtree
  (an array of functions, an all-skipped object), so it cannot be split per kind; like the memo, it is a fact
  decided once elsewhere. It stays a single call before the switch, owned by the front door. Owner decision
  (umbrella): a front-door pre-answer over the whole subtree is not a kind dispatch.
- **A per-kind non-data test moves into its cases.** `sharedValueSlot` reads `reflection.NonDataOf`, which is
  decided by kind (plus a union's members and an object's call signature), so it maps onto cases.
  `isNamedUserClass` is a plain kind test: into its cases.
- **Three walks keep their own guard**, get the visitor shape and say why in one comment line: `jsonKindsOf`
  (switches on `wireShape`, carries `form`, needs no guard, a union re-entry reads `ctx.unionKindsInProgress`),
  `eachChildPosition` (void: yields child positions to `computeEdges`, whose path guard + `leadsToCircular` prune
  stay), `baseShapeKeyWalk` (carries `isRoot` per call, pointer-keyed path guard; moving it to an ID key is a
  behaviour question, not a move). Owner decision (umbrella): they keep their own guard; moving them onto the
  shared pattern is not this part's work.
- **One-node helpers are not walks**: they keep their names (no `Visitor` suffix) but list every kind and `KindRef`
  with the answer the fallback gave, `panic("unreachable")` after, no test before the switch. `KindRef` is
  listed in a one-node helper because it has no front door and a caller may pass an unresolved node; a visitor behind
  `CheckWalk` never sees one, so it lists no `KindRef`.
- **Rejected:** merging `atomicExtraProofRecursive` into `extraProofRecursive` behind an option. They answer
  different questions (strip work vs share by reference), the atomic one has no memo, no non-data check and a path
  guard; a merge changes memo and guard behaviour, so it is not a byte-identical move.
- **Rejected:** a pointer key in `CheckWalk`. Ten of the walks key by ID today; `acceptsNull` (pointer) gives the
  same answers under an ID key (see its row).
- **Rejected:** moving part 1's `reflection` front doors (`valueWalk.value`, `nonDataWalk.visitChildren`) onto
  `CheckWalk` (part 1 left the call here). `value` keeps an `onStack` guard whose cycle reads (`cycleReads`)
  decide whether a verdict may be memoized, and `visitChildren` keys its memo by `(id, level)` and feeds
  `MorePaths`: neither is a plain node → answer check, and `ValueNonData` feeds every emitter. They stay.

## Todo check (against `af97672`)

- Only part 1 (#823) touched the area since this plan: in `tf/` it changed test files only (kind loops stop at
  `reflection.NumKinds`). Every `tf/` source line cited here still matches.
- `NonDataOf` now lists every kind with the same answers: the `sharedValueSlot` mapping in step 3 holds.
- Part 1 already wrote the pre-answer half of the front-door line in `ts-go-runtypes/AGENTS.md` (Docs).
- Plan review rules: a `Child == nil` / `resolved == nil` check at a call site stays ahead of `Visit` with its
  answer; walk state is a pointer, `Visitor` / `Known` bound after construction; a `KeepSeen: false` walk unmarks
  only its own mark; every wrapper reads its memo before building a walk; `Known` runs on ID-less nodes too
  (memo part gated on the ID). A throwaway fact-diff gate (every `factsStore` write plus `acceptsNull` and
  `atomicMemberExtraProof` answers, base vs branch) runs beside the byte gate; it is not committed.

## Plan

### Shared rules for every walk here

- The switch function ends in `Visitor`. Entry functions callers use (`isJsonCompatible`, `isExtraProof`,
  `isNoopFor…`, `canReadAsPair`, `atomicMemberExtraProof`, `restoreKeyGuardReachable`, …) keep their names and
  signatures, so their call sites and `everyKindRows` (`tf/plain_call_gate_test.go:117`, takes
  `func(*RunType, *EmitContext) bool`) do not move.
- Body: one `switch rt.Kind` listing all 36 kinds, no `default`, every `case` ends in a `return`,
  `panic("unreachable")` after the switch. `eachChildPosition`'s visitor is void: bare `return`s, same panic.
- Each kind the fallback absorbed is listed in a `case` returning exactly that answer, right or wrong. Kinds with
  the same answer share one `case` line (owner decision, umbrella). Wrong answers are for the visitor contract
  test todo.
- A `case` whose loop falls out of the switch today gets an explicit trailing `return <old bottom value>`
  (listed per walk).
- Case bodies move verbatim; only the recursive calls change (`walk.check.Visit(child)`), and the `visited`
  parameter disappears.
- Renames first: each `xRecursive` → `xVisitor` (and the other renames below) is its own commit with no other
  change, comments and test call sites included. Where the old name becomes the entry wrapper
  (`acceptsNull`, `encodedWireClasses`, `canReadAsPair`, `mayBeNumber`), the rename commit renames every use to
  `xVisitor`; the restructure commit then adds the wrapper under the old name and points callers back.

### Step 1: `reflection.CheckWalk`

New `reflection/checkwalk.go` + `reflection/checkwalk_test.go`:

```go
// CheckWalk is the front door of a check visitor: it resolves a ref, answers a nil node, a known node and a
// re-entry, and hands every other node to Visitor. One value per top-level question; not safe for concurrent use.
type CheckWalk[T any] struct {
	Resolve   func(*RunType) *RunType  // KindRef → node, nil when dangling
	Visitor   func(*RunType) T         // the walk's ...Visitor, bound once
	Known     func(*RunType) (T, bool) // optional pre-answer (non-data verdict, memo), asked before the guard
	OnNil     T                        // answer for a nil node or a dangling ref
	OnReentry T                        // answer for an ID already seen
	KeepSeen  bool                     // false: seen = the current path; true: every ID visited in this walk
	seen      map[string]struct{}      // allocated on first use
}

func (walk *CheckWalk[T]) Visit(node *RunType) T
```

`Visit` order, which every walk below relies on: resolve a `KindRef` → nil gives `OnNil` → `Known` → if
`node.ID != ""`: seen gives `OnReentry`, else mark (unmark on return unless `KeepSeen`) → `Visitor(node)`. An
ID-less node is never guarded, as in every walk today. Each walk binds `Visitor` and `Known` once, as method values
of its state struct; never a closure per node (the noop predicates run on every dispatch-gate decision).

Unit test, plain nodes, no `typefunctions`: a ref is resolved before the visitor; a dangling ref and nil answer
`OnNil`; `Known` answers before the guard and before the visitor; a cycle answers `OnReentry`; `[A, A]` siblings
visit `A` twice with `KeepSeen` false and once with it true; an ID-less node is visited every time.

### Step 2: renames (one commit per file, pure)

`restoreKeyGuardRecursive`, `jsonNoopRecursive`, `formatNoopRecursive`, `compactFromJsonNoopRecursive`,
`restoreJsonSafeNoopRecursive` (`tf/noop_types.go`), `removeUnknownKeysNoopRecursive`
(`tf/remove_unknown_keys.go`), `jsonCompatRecursive` (`tf/json_compat.go`), `extraProofRecursive`
(`tf/json_prepare_clone.go`), `atomicExtraProofRecursive` (`tf/union_flat_layout.go`) → `…Visitor`.
`acceptsNull` → `acceptsNullVisitor` (`tf/json_shared.go`), `encodedWireClasses` → `encodedWireClassesVisitor`
(`tf/absent_marker.go`), `canReadAsPair` / `mayBeNumber` → `canReadAsPairVisitor` / `mayBeNumberVisitor`
(`tf/plain_call_gate.go`), `jsonKindsOf` → `jsonKindsVisitor` (`tf/wire_model.go`; callers `tf/typed_wire.go:71`,
`tf/typed_wire_union.go:102`, `tf/union_flat_layout.go:266,290`), `(*circSkeletonBuilder).eachChildPosition` →
`childPositionVisitor` (`tf/circular_skeleton.go`), `baseShapeKeyWalk` → `baseShapeKeyVisitor`
(`tf/parse_union_group.go`). Comments naming an old name move too: `tf/json_compat.go:13`, `tf/noop_types.go:770`,
`tf/union_flat_compact.go:8`, `tf/json_compat_ref_test.go:11`.

### Step 3: the noop predicates (`tf/noop_types.go`, `tf/remove_unknown_keys.go`, `tf/union_flat_compact.go`)

Each predicate gets a small state struct (`ctx`, its option fields, `check reflection.CheckWalk[bool]`) built by a
`new…Walk(ctx, …)` constructor. The existing top-level wrapper keeps its own memo read and its `factsStore` of the
completed verdict; it builds the state and calls `check.Visit(rt)`. `Resolve` is `ctx.ResolveRef` everywhere. All
six keep a visited-ever guard today (the map is never cleared), so `KeepSeen: true`: a path guard would re-walk
shared subtrees and could move a greatest-fixpoint answer.

- `restoreKeyGuardRecursive` `:96` (switch `:110`). Wrapper `restoreKeyGuardReachable` `:79`. `OnNil` false,
  `OnReentry` false, `Known` = `factRestoreKeyGuard` lookup. `restoreKeyGuardInMembers` `:148` becomes a method.
  27 kinds → false: Never, Any, Unknown, Void, Object, String, Number, Boolean, Symbol, BigInt, Null, Undefined,
  Regexp, Literal, TemplateLiteral, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection,
  EnumMember, MethodSignature, Infer, CallSignature. The Tuple loop (`:137-142`) falls out: add `return false`.
- `jsonNoopRecursive` `:181` (switch `:200`), `mode` an option field. Wrapper `jsonNoopTopLevel` `:158`. `OnNil`
  true, `OnReentry` true, `Known` = `isStrippedUnionMember` → false, then the `mode.factKind()` lookup (this
  order, as `:188-196`). `jsonNoopObjectChildren` `:317` becomes a method; `unionJsonNoop` `:333` is unchanged
  (it starts fresh `isJsonCompatible` walks). 15 kinds → false: Never, Void, Symbol, BigInt, Regexp, Method,
  Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature.
- `formatNoopRecursive` `:449` (switch `:468`). Wrapper `isNoopForFormatTransform` `:432`. `OnNil` true,
  `OnReentry` true, `Known` = `factNoopFormatTransform` lookup, then `overrideHashForTag(rt, "fmt") != ""` →
  false. Today the override test (`:465`) runs after the node is marked seen; in `Known` it runs before. Same
  answers: the walk is a pure AND (every recursive false returns false at once), so a node answering false ends the
  whole walk before a second visit could read its mark. `formatNoopObjectChildren` `:522` becomes a method.
  28 kinds → true: Never, Any, Unknown, Void, Object, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp,
  Literal, TemplateLiteral, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection,
  EnumMember, Rest, IndexSignature, MethodSignature, Infer, CallSignature.
- `compactFromJsonNoopRecursive` `:607` (switch `:625`). Wrapper `isNoopForCompactFromJson` `:586`. `OnNil`
  true, `OnReentry` true, `Known` = stripped → false, then `factNoopCompactFromJson`. 16 kinds → false: Never,
  Void, Symbol, BigInt, Undefined, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest,
  MethodSignature, Infer, CallSignature.
  It shares its seen set with `compactUnionMembersTransform` (`tf/union_flat_compact.go:10`) and
  `compactUnionMemberTransforms` (`:30`): both take the walk's state instead of `visited` and call
  `state.check.Visit`. The callers that start a fresh walk today get `newCompactFromJsonNoopWalk(ctx)` instead of
  a new map, and call `Visit` directly (NOT the wrapper, which adds `requiredAnyProp`, a memo store and the key
  guard): `tf/union_flat_layout.go:293,328`, `decodesRaw` `tf/wire_model.go:302`. The `keyed` member test and the
  member-kind filter (`:31-46`) are a helper's member filter inside the union case, not a second dispatch: they
  stay.
- `restoreJsonSafeNoopRecursive` `:719` (switch `:737`). Wrapper `isNoopForRestoreJsonSafe` `:702`. `OnNil`
  true, `OnReentry` true, `Known` = stripped → false, then `factNoopRestoreJsonSafe`. The same 16 kinds → false.
- `removeUnknownKeysNoopRecursive` `tf/remove_unknown_keys.go:670` (switch `:689`). Wrapper
  `isNoopForRemoveUnknownKeys` `:653`. `OnNil` true, `OnReentry` true, `Known` = `factNoopRemoveUnknownKeys`.
  The pre-switch `sharedValueSlot` `:685` (shared = `NonDataOf` gives `NonDataFunction` or `NonDataOpaque`,
  `reflection/nondata.go:25-52`) moves into the cases it can flag; it already runs after the guard, as the cases
  will:
  - Function, Method, MethodSignature, CallSignature, Promise, Regexp → false (always flagged).
  - Class: add `SubKindNonSerializable` to the subkinds answering false (`:698`); today it would reach `true`
    at `:705`, but the pre-switch caught it first.
  - Union: the case opens with `if _, shared := sharedValueSlot(rt, ctx); shared { return false }` (a union of
    function / opaque members is flagged whole), then its body as today.
  - ObjectLiteral (a call-signature interface) already answers false; Symbol, Never and a symbol Literal are not
    "shared" classes.
  - The other 21 formerly-defaulted kinds → true: Never, Any, Unknown, Void, Object, String, Number, Boolean,
    Symbol, BigInt, Null, Undefined, Literal, TemplateLiteral, Parameter, TypeParameter, Enum, Intersection,
    EnumMember, Rest, Infer.
  `sharedValueSlot` itself stays: `RemoveUnknownKeysEmitter.Emit` (`:74`) still calls it; that call is part 3's.
- Comment fix, related: `isNoopForPrepareJsonSafe`'s doc `:389` says its atomic kinds include `undefined`; the
  switch `:400-406` answers false for it, which is right (`PrepareForJsonCloneEmitter` writes `null` for
  undefined / void, `tf/json_prepare_clone.go:94-96`). Fix the comment; the function is a classifier and stays.

### Step 4: JSON compat and extra-proof

- `jsonCompatRecursive` `tf/json_compat.go:31` (switch `:49`). Wrapper `isJsonCompatible` `:12`. `OnNil` false,
  `OnReentry` true, `KeepSeen` true, `Known` = stripped → false, then `factJsonCompat`. It does not resolve refs
  today; `Resolve: ctx.ResolveRef` changes nothing because every caller passes a resolved node (the wrapper
  resolves `:16`, each recursive call resolves first, `objectChildrenCompat` `:219` reads `wireWalkedMembers`,
  which resolves). Rewrite the comment `:13-15` (there is no "missing `KindRef` arm" any more: the front door
  resolves). `objectChildrenCompat` becomes a method. 13 kinds → false: Never, Symbol, Regexp, Method, Function,
  Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature.
- `extraProofRecursive` `tf/json_prepare_clone.go:594` (switch `:611`). Wrapper `isExtraProof` `:576`. `OnNil`
  false, `OnReentry` false, `KeepSeen` true, `Known` = stripped → false, then `factExtraProof`. Same resolve note.
  25 kinds → false: Never, Any, Unknown, Void, Object, Symbol, BigInt, Undefined, Regexp, Property, Method,
  Function, Parameter, Promise, Class, TypeParameter, Intersection, EnumMember, Rest, ObjectLiteral,
  IndexSignature, PropertySignature, MethodSignature, Infer, CallSignature.
- `atomicExtraProofRecursive` `tf/union_flat_layout.go:467` (switch `:475`), its OWN walk (see Decisions). Wrapper
  `atomicMemberExtraProof` `:461` builds a `CheckWalk` with `KeepSeen: false` (the #818 path guard moves here:
  `[string[], string[]]` stays true), `OnReentry` false, `OnNil` false, no `Known`. Array / TupleMember keep
  `leaf != nil && …` (a dangling child answers false: `OnNil`); the Tuple loop keeps skipping a nil member
  (`:488-492`, resolve before `Visit`). The trailing `return isExtraProof(resolved, ctx)` `:495` becomes one case
  listing the 30 other kinds, each answering `isExtraProof(rt, ctx)`: a call to another walk's entry inside a case,
  not a dispatch before the switch. Callers: `:244`, `tf/noop_types.go:831`.

### Step 5: smaller checks

- `acceptsNull` `tf/json_shared.go:118` → wrapper `acceptsNull(rt, ctx)` (drops the `seen` parameter; caller
  `tf/wire_model.go:738`) + `acceptsNullVisitor`. `OnNil` false, `OnReentry` false, `KeepSeen` true. Its seen set
  is pointer-keyed today, `CheckWalk` keys by ID. Same answers: the walk is an OR that short-circuits on true and
  answers false (the OR identity) on re-entry, so the key only changes how often a node is asked; a cycle passes a
  ref'd node, which has an ID. 32 kinds → false (all but Null, Any, Unknown, Union); the Union loop falls out: add
  `return false`.
- `encodedWireClasses` `tf/absent_marker.go:25` (switch `:40`) → wrapper `encodedWireClasses(rt, ctx)` (drops
  `visited`) + `encodedWireClassesVisitor`. `OnNil` 0, `OnReentry` 0, `KeepSeen` true, `Known` = stripped → 0.
  `wireClassesOfUnion` `:120` takes the state and calls `Visit` from its `anyUnionMember` callback. Callers that
  passed a fresh map: `:131` (`absentMarkerOf`), `:164`, `tf/wire_model.go:473`. 8 kinds → `wireAll`: Never,
  Symbol, Regexp, Method, Function, Promise, MethodSignature, CallSignature.
- `canReadAsPair` `tf/plain_call_gate.go:47` and `mayBeNumber` `:115` → wrappers keep names and signatures +
  `canReadAsPairVisitor`, `mayBeNumberVisitor`. Neither has a guard today; recursion goes only through union
  members, and a union never holds itself on one path (TS flattens unions), so a `CheckWalk` with
  `KeepSeen: false`, `OnReentry` false, `OnNil` false changes no answer. 30 kinds → false each; both Union loops
  fall out: add `return false`. `canReadAsPair`'s Array case and `tupleCanReadAsPair` `:71` keep calling the
  `mayBeNumber` wrapper (a fresh walk, as today).

### Step 6: walks that keep their own guard, and the one-node helpers

- `jsonKindsOf` `tf/wire_model.go:144` → `jsonKindsVisitor`. Its switch is on `wireShapeOf(rt, ctx)` and lists
  all 13 `wireShape` values. The pre-switch `isNamedUserClass(rt)` `:149` moves into the cases a named user class
  can reach: `wireShapeOfClass` `:109` gives `wireObject`, or `wireNonData` when the class is stripped. So:
  - `wireObject`: named user class → `jsonEveryKind &^ jsonNull`, then the compact / keyed answer as today;
  - `wireNonData`: named user class → `jsonEveryKind &^ jsonNull`, else 0;
  - `wireNever`, `wireNone` → 0 (today's bottom return `:180`).
- `(*circSkeletonBuilder).eachChildPosition` `tf/circular_skeleton.go:141` (switch `:142`) →
  `childPositionVisitor` (void). 24 kinds → no child: Never, Any, Unknown, Void, String, Number, Boolean, Symbol,
  BigInt, Null, Undefined, Regexp, Literal, TemplateLiteral, Method, Function, Promise, TypeParameter, Enum,
  EnumMember, IndexSignature, MethodSignature, Infer, CallSignature. The `default` in the Class subkind switch
  `:165` is a subkind default, not a kind one: it stays. `eachObjectMember` `:203` (a member filter) and
  `leadsToCircular` `:241` (kind-blind, `EachRefSlot`) stay.
- `baseShapeKeyWalk` `tf/parse_union_group.go:45` → `baseShapeKeyVisitor`. It already lists all 36 kinds: delete
  the `default` `:126-127` (only a resolved node reaches the switch, `:49-54`), add the panic. Its pre-switch
  refusals `:55` test node flags, not kinds: they stay. Helpers keep their names (`baseShapeKeyClass` `:172`
  keeps its subkind `default`). Entry `baseShapeKey` `:41` unchanged.
- One-node helpers (owner decision, umbrella): a helper that looks at one node and whose fallback answers for
  kinds it never names lists every kind (shared `case` lines, `KindRef` with the old answer, `panic("unreachable")`
  after) and keeps its name. A nil check before the switch is not a kind test: it stays.
  - `wireShapeOf` `tf/wire_model.go:55`: Intersection, TypeParameter, EnumMember, Rest, Infer, `KindRef` →
    `wireNone` (today's bottom return `:94`). Reword its comment `:54` ("the one visitor over every kind") to
    "classifier": "visitor" now names walks only.
  - `rawJsonKinds` `tf/wire_model.go:223`: 28 kinds + `KindRef` → `jsonEveryKind` (`:247`): Never, Any,
    Unknown, Void, Symbol, BigInt, Undefined, Regexp, Property, Method, Function, Parameter, Promise, Class,
    TypeParameter, Union, Intersection, Array, Tuple, TupleMember, EnumMember, Rest, ObjectLiteral,
    IndexSignature, PropertySignature, MethodSignature, Infer, CallSignature.
  - `rtTypeName` `tf/module.go:992`: the pre-switch Class subkind test `:996-1005` moves into the Class case
    (Date / Map / Set names, else `"class"`); the `TypeName` check `:993` is not a kind test and stays.
    Parameter, TypeParameter, Intersection, EnumMember, Rest, Infer, `KindRef` → `""` (`:1069`). Also reached
    from `compiler/resolver/typemodules.go:349` through `KindTypeName`.
  - `leafKindLabel` `tf/module.go:920`: the pre-switch `NonDataOf(...) == NonDataFunction` `:924` moves into the
    cases it can flag: Function, Method, MethodSignature, CallSignature → `"Function"`; ObjectLiteral and Union →
    `"Function"` when `NonDataOf` says so, else `"Unsupported"`. The Literal case's non-symbol path keeps falling
    to `"Unsupported"` (explicit return). The other 24 kinds + `KindRef` → `"Unsupported"` (`:949`): Any,
    Unknown, Void, Object, String, Number, Boolean, BigInt, Null, Undefined, TemplateLiteral, Property, Parameter,
    TypeParameter, Enum, Intersection, Array, Tuple, TupleMember, EnumMember, Rest, IndexSignature,
    PropertySignature, Infer (+ ObjectLiteral / Union when not a function).
  - `jsonWireSupports` `tf/json_shared.go:16`: Parameter, TypeParameter, EnumMember, Rest, Infer, `KindRef` →
    false (`:63`).
  - `validationSupports` `tf/validate.go:45`: Parameter, TypeParameter, Intersection, EnumMember, Rest, Infer,
    `KindRef` → false (`:94`).
  - `unknownKeysSupports` `tf/unknownkeys_shared.go:378`: Parameter, TypeParameter, EnumMember, Rest, Infer,
    `KindRef` → false.
  - `isNoopForPrepareJsonSafe` `tf/noop_types.go:395`: 23 kinds + `KindRef` → false (`:420`): Never, Void, Symbol,
    BigInt, Undefined, Regexp, Property, Method, Function, Parameter, Promise, Class, TypeParameter, Union,
    TupleMember, EnumMember, Rest, ObjectLiteral, IndexSignature, PropertySignature, MethodSignature, Infer,
    CallSignature.
  - `canMutateInPlace` `tf/parse_union.go:304`: delete `default: return true` (`:317-318`); 22 kinds + `KindRef` →
    true: Object, Symbol, Regexp, Property, Method, Function, Parameter, Promise, TypeParameter, Union,
    Intersection, Array, Tuple, TupleMember, EnumMember, Rest, ObjectLiteral, IndexSignature, PropertySignature,
    MethodSignature, Infer, CallSignature.
  - `DefaultIsRTInlined` `tf/inlining.go:41` (switch `:51`): the 31 other kinds + `KindRef` →
    `ctx.RT.TypeName == "" || reflection.FamilyOf(ctx.RT.Kind) != reflection.FamilyCollection` (today's tail
    `:62-65`, negated exactly). The `IsCircular` / `InlineAllInternal` checks before the switch are not kind tests.
  - `memberIsOptional` `tf/validate.go:1109`: every kind but IndexSignature (false), plus `KindRef`, →
    `rt.Optional` on one line (today Property / PropertySignature and the fallback `:1119` give the same).
  - `decodeClassOf` `tf/wire_model.go:272`: its switch on `wireShapeOf` lists all 13 shapes; the `wireText` case
    keeps its bigint / class tests and ends in an explicit `return "member:" + rt.ID`; the other 11 shapes →
    `"member:" + rt.ID` (`:294`). The pre-switch `isNamedUserClass` `:277` moves into the `wireObject` and
    `wireNonData` cases (the only shapes a named user class gets), after `decodesRaw`. Same answers: a named user
    class is never JSON-compatible (`tf/json_compat.go:159`), so `decodesRaw` answers false for it before reaching
    `compactFromJsonNoop`; the one new effect is `isJsonCompatible`'s memo store for that class, the same verdict
    any later caller computes.
  - `nonDataTypeLabel` `tf/union_strip.go:167` (the owner's earlier "leave it" predates the one-node rule: its
    fallback answers `TypeName` or `"value"` for kinds it never names). One `switch node.Kind`; the pre-switch
    `NonDataOf` switch `:171-178` and the `TypeName` test `:185` move into the cases, in today's order:
    Function, Method, MethodSignature, CallSignature → `"function"`; Symbol → `"symbol"`; Never → `"never"`;
    Promise → `"Promise"`; Regexp → `"RegExp"`; Literal → `"symbol"` for a symbol literal; ObjectLiteral and
    Union → the `NonDataOf` label when it is function / symbol / never; then every case: `TypeName` if set, else
    `"object"` (ObjectLiteral), `"union"`, `"array"`, `"tuple"`, Map / Set / `"class"` (Class subkinds), `"value"`
    (the other 26 kinds + `KindRef`). The nil check stays.
  - `indexSignatureText` `tf/union_strip.go:262`: String → `"[key: string]"`, Number → `"[key: number]"`, the other
    34 kinds + `KindRef` → `"[key]"`. A nil index keeps answering `"[key]"` before the switch.

### Not walks, stay as they are

Plain few-kinds yes/no tests (no answer hidden in a fallback): `isNoopForValidate`, `isNoopForValidationErrors`,
`unionMemberBearsKeys`, `hasMixedIndexSigObject`, `FormatTransformEmitter.Supports`, `isObjectLikeKind`,
`isMethodMember`. `jsonStringifyLeaks` (`tf/json_prepare.go:242`): its only kind test is a plain union test, and
every other kind's answer is `reflection.NonDataOf`'s verdict, decided in `reflection` (part 1's area).
Kind-blind `WalkGraph` callbacks that test one kind (`EncoderOnly`, `reachesSpreadTuple`, `unionMayReachItself`,
`hasAnyParsePostConstraints`). Part 3a's: `refusesAllSkipped`, `structuralWrapperName`,
`isInlinableLeafValidateKind`, `baseKindGuard`.

### Build order

1. `reflection/checkwalk.go` + its test.
2. Renames (step 2), one commit per file.
3. One commit per group, riskiest first so the gate speaks early: noop predicates (step 3), compat + extra-proof
   (step 4), smaller checks (step 5), own-guard walks + one-node helpers (step 6). After each, `go test` green; the
   byte-identical gate after steps 3 and 4 and at the end.
4. The comment fixes, the agent docs (Docs), the simplify-comments pass.

## What shipped (differences from the plan)

- `decodeClassOf` now runs `decodesRaw` before the named-class check (that check moved into the `wireObject` /
  `wireNonData` cases). Generated output is byte-identical; the only fact change is a new `isJsonCompatible`
  memo store (`false`) for five go-test corpus IDs, the same verdict the base gave wherever it stored one.
- `nonDataTypeLabel` has 22 "other" kinds, not 26: the count in the plan was off, every kind is listed.
- `CheckWalk` unit tests added at plan review: `KeepSeen: false` unmarks only its own mark, and `Known` runs on
  an ID-less node.
- New `factsKnown(kind, rt)` in `walker.go`: the memo lookup that `Known` uses, gated on the ID.
- `canReadAsPair` and `mayBeNumber` each got their own small walk struct and wrapper, not one shared walk.
- Perf, median of 5 `tsconfig.json` compiles: base 36.09s, branch 35.94s.

## Tests

No new row tests (they come with the visitor contract test todo); the new helper gets its own unit test (step 1).
Every existing test keeps every row; only how it reaches its walk changes:

- `tf/absent_marker_test.go:11` (`encodedWireClasses` loses its map argument); `:98`
  `TestCompactWireClasses_EveryKindHasARow` keeps its rows.
- `tf/plain_call_gate_test.go:139,161`: unchanged (wrappers keep their names).
- `tf/wire_model_test.go:194,223,306` call `jsonKindsVisitor`; `:12` `TestWireShapeOf_EveryKindHasARow` and
  `:172` `TestJsonKindsVisitor_EveryKindHasARow` keep their rows.
- `tf/parse_recursive_test.go:395` calls `childPositionVisitor`; `:327` keeps its rows.
- `tf/parse_union_test.go:870` (through `baseShapeKey`, unchanged); `tf/union_flat_compact_test.go:261` builds
  `newCompactFromJsonNoopWalk`; `tf/union_flat_layout_test.go:407,435` (wrapper unchanged, the three #818
  shapes through every family keep passing); `tf/noop_types_test.go`, `tf/json_compat_test.go`,
  `tf/json_compat_ref_test.go`, `tf/callable_interface_dataonly_test.go:144,147` (`leafKindLabel`, both rows),
  `tf/json_prepare_clone_literal_test.go`, `tf/json_tuple_wire_test.go`: unchanged entry points.
- The one-node helpers keep their names and signatures, so their tests (`tf/wire_model_test.go:254`
  `decodeClassOf`, `tf/noop_types_test.go:204` `isNoopForPrepareJsonSafe`, the `Supports` and label tests) run
  unchanged.
- The rest of the umbrella's row-test list (`nondata_agreement_test.go:133`, `unique_key_test.go:159`,
  `json_wire_type_test.go:46,243`, `typed_wire_test.go:21`, the `reflection`, `cmd/code-digest`, `apitypes`,
  `routerrules` ones) is untouched and stays green.
- The noop soundness corpus `compiler/resolver/noop_predicate_test.go:193`
  (`TestNoopPredicate_SoundAgainstEmitters`) stays green: every predicate true still implies a noop compile.
- Break one case on purpose in one `CheckWalk` visitor and one own-guard visitor (delete `KindArray`), watch a
  row test fail or the panic fire, restore.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green, golden fixtures included; `pnpm run lint`,
  `pnpm run check:tree` green.
- Byte-identical gate: build base and branch `go build -buildvcs=false -o <bin> ./cmd/mion`; in
  `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` empty (`--pattern-sample-count 0`: unseeded pattern `mockSamples`
  re-roll per build by design). Put the wall time of both `tsconfig.json` compiles (median of 5) in the PR: a
  clear slowdown means a per-node allocation in the front door (an unbound method value or an eager map).

## Docs

Agent docs only, no site page (the walk pattern is internal):

- `ts-go-runtypes/AGENTS.md`: the rule's front-door line (part 1 already says it may pre-answer the whole subtree
  and never dispatches on kind before the switch) gains `reflection.CheckWalk` (checks).
  Keep the line count: the file is at the 100-line limit (`scripts/ci/check-tree.mjs:190`).
- `pkg/reflection/AGENTS.md`, "One walk per side": one line beside `WalkGraph`: a kind-aware check over a graph
  is a visitor entered through `CheckWalk` ([checkwalk.go](checkwalk.go)), which resolves refs, guards cycles and
  asks the pre-answers (non-data, memo). The "Three exceptions" bullet on the typefunctions predicates
  points to it, and so does `WalkGraph`'s doc comment (`reflection/walk.go`), which today only says they are not
  candidates.
- `.agents/skills/add-diagnostic/SKILL.md:73`: `extraProofRecursive` → `extraProofVisitor`; `:76` "the
  `NonDataOf` guard at the top" → "the non-data pre-answer in the walk's front door (`CheckWalk`)".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Fixing any answer a former fallback gave, wrong or not: the visitor contract test todo (after the umbrella).
- Every `Emit` method and its helper dispatchers, `RemoveUnknownKeysEmitter.Emit`'s own `sharedValueSlot` call,
  and the JS-writing walks reached outside `Emit` (`emitChildPostConstraintPredicate`, `directBaseWireGuard`,
  `atomicWirePreGuard`, `uniqueKeyGen.key`): parts 3a/3b.
- Emitter type tests, including `ctx.keepsNestedNonData()` inside `isStrippedUnionMember`: the check walks keep
  calling that helper unchanged; turning the test into a family option is parts 3a/3b.
- The typed-wire parse / restore walks (`emitTypedWireParseKind`, `emitTypedWireRestore`,
  `emitTypedWireClassParse`): part 3c. This part only renames their `jsonKindsOf` calls (`tf/typed_wire.go:71`,
  `tf/typed_wire_union.go:102`).
- The W_ and compact wire-type printers in `tf/` (`json_wire_type.go`, `json_compact_wire_type.go`: `typeprint`
  generators, e.g. `wireNativeClassText`): part 6. The root-only jsonSchema family (`json_schema_doc.go`): a named
  exception in part 3a; the schema walk it calls (`schemadoc`): part 4.
- Merging `atomicExtraProofVisitor` into `extraProofVisitor`; an ID key for `baseShapeKeyVisitor`: behaviour
  changes, not moves (see Decisions). Moving the own-guard walks onto the shared pattern: not part of this
  umbrella's parts (owner decision).
- `reflection.ValueNonData` / `NonDataPositions` (part 1); TS walks (parts 5a, 5b); new row tests and `//mion:visitor`
  labels (the visitor contract test todo).

## Done when

- `reflection.CheckWalk` exists with its unit test; the 13 check walks of steps 3-5 enter every node through it
  and no `visited` / `seen` map is threaded through their signatures.
- The 16 walks are named `...Visitor`, each one `switch` listing every kind (`jsonKindsVisitor`: every
  `wireShape`), no `default`, `panic("unreachable")` after; the 14 one-node helpers of step 6 list every kind plus
  `KindRef`, same panic, names unchanged.
- No pre-switch kind test is left in them: `sharedValueSlot`, `isNamedUserClass` (both uses), `rtTypeName`'s
  subkind test, `leafKindLabel`'s and `nonDataTypeLabel`'s non-data tests live in their cases; the atomic
  extra-proof fallback is a listed case.
- The #818 cycle stays fixed: `TestAtomicMemberExtraProof_*` and `TestFamilies_RecursiveArrayUnionCompiles` green.
- Generated output byte-identical on both tsconfigs; Go tests, lint, check:tree green.
- `ts-go-runtypes/AGENTS.md`, `reflection/AGENTS.md` and the add-diagnostic skill name `CheckWalk` and the new
  walk names.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

