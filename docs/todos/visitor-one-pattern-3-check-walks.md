---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-17
---

# Visitor (giant switch): the typefunctions check walks

Part 3 of the `feature-visitor-one-pattern` umbrella.

## Size

`complex`: one PR, but it adds a shared abstraction (`reflection.CheckWalk`, the check front door) in `reflection`
and moves 16 walks in `cachegen/typefunctions` onto it or onto the visitor shape, with generated output
byte-identical.

## Problem

A check walk answers one question about a whole type graph ("is this family's entry the identity?", "can this
value's JSON be `null`?"). `cachegen/typefunctions` has 16 of them. Each is a hand-rolled recursive kind
`switch` that:

- resolves refs, guards cycles and reads the facts memo itself, in 11 private copies with small differences
  (ID or pointer key, path or visited-ever guard, answer on re-entry, answer on nil);
- ends in a hidden `default` (or a bare `return` after the switch) that answers for every kind it does not name,
  so a new kind silently gets that answer;
- in three places dispatches on the kind twice: a verdict before the switch (`sharedValueSlot`,
  `isNamedUserClass`) or a fallback to a second walk after it (`atomicExtraProofRecursive`).

Preconditions: part 1 (crash guard, #818) has merged: `atomicExtraProofRecursive` exists with its path guard.
Part 2 (rule docs + `reflection` visitors) has merged: the rule in `ts-go-runtypes/AGENTS.md` names the visitor
(giant switch) and its front doors. Part 2 does NOT add the check front door: this part designs and adds it with
its callers.

Paths below are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from
`97e9dff`: confirm each before editing.

## Plan

### Shared rules for every walk here

- Name: the walk's switch function ends in `Visitor`. Entry functions callers use (`isJsonCompatible`,
  `isExtraProof`, `isNoopFor…`, `canReadAsPair`, `absentMarkerOf`, …) keep their names and signatures, so the
  other 60-odd call sites and the row tests (`everyKindRows` takes `func(*RunType, *EmitContext) bool`) do not
  move.
- Body: one `switch rt.Kind` listing all 36 kinds plus `reflection.KindRef`, no `default`, every `case` ends in a
  `return`, `panic("unreachable")` after the switch (part 2's shape). A void visitor (`circularChildVisitor`) uses
  bare `return`s, then the same panic.
- Each kind the old `default` (or the bare return after the switch) absorbed gets a `case` returning exactly that
  answer, right or wrong. Wrong answers are for the visitor contract test todo. `KindRef` gets the old default too:
  it never reaches the switch after the front door, and if it did the old code took the default.
- A `case` that today falls out of the switch (a loop with no return after it) gets an explicit trailing
  `return <old bottom value>`. Listed per walk below.
- Each walk's rename `xRecursive` → `xVisitor` (or `key` → `keyVisitor`, …) is its own commit with no other
  change; the restructure follows in the next commit.

### Step 1: `reflection.CheckWalk`, the check front door

New `reflection/checkwalk.go` + `checkwalk_test.go`. In `reflection`, not `typefunctions`, because: the umbrella
and the rule name "one small `reflection` helper for checks"; it is kind-agnostic graph plumbing next to
`WalkGraph` (`reflection/walk.go`); and it needs nothing from `typefunctions` (resolver, memo and pre-answers come
in as funcs). Shape:

```go
// CheckWalk is the front door of a check visitor: it resolves refs, answers nil, a known node and a re-entry,
// and hands every other node to Visitor. One value per top-level question; not safe for concurrent use.
type CheckWalk[T any] struct {
	Resolve   func(*RunType) *RunType  // KindRef → node, nil when dangling; nil field = no ref following
	Visitor   func(*RunType) T         // the walk's ...Visitor, bound once
	Known     func(*RunType) (T, bool) // optional pre-answer (memo, non-data), asked before the re-entry check
	OnNil     T                        // answer for a nil node or a dangling ref
	OnReentry T                        // answer for an ID already seen
	KeepSeen  bool                     // false: seen = the current path; true: every ID visited in this walk
	seen      map[string]struct{}      // allocated on first use
}

func (walk *CheckWalk[T]) Visit(node *RunType) T
```

`Visit` order, which every walk below relies on: resolve → nil gives `OnNil` → `Known` → if `node.ID != ""`:
seen gives `OnReentry`, else mark (unmark on return unless `KeepSeen`) → `Visitor(node)`. An ID-less node is never
guarded, as in every walk today. Bind `Visitor` once per walk (a method value stored in the field), never a
closure per node: the noop predicates run on every dispatch-gate decision.

Unit test (`checkwalk_test.go`), plain nodes, no typefunctions: ref resolved before the visitor; dangling ref and
nil answer `OnNil`; `Known` answers before the seen check and before the visitor; a cycle answers `OnReentry`;
`[A, A]` siblings visit `A` twice with `KeepSeen` false and once with it true; an ID-less node is visited every
time.

### Step 2: the noop predicates, `tf/noop_types.go` + `tf/remove_unknown_keys.go`

Each predicate gets a small state struct (`ctx`, its option fields, a `reflection.CheckWalk[bool]`) built by its
existing top-level wrapper. The wrapper keeps its own memo read + `factsStore` of the completed top-level verdict
(only completed walks are stored, `walker.go:295`). Inside the walk, `Known` re-reads the memo per node exactly
as the old body did. `Resolve` is `ctx.ResolveRef`. All these walks keep a visited-ever guard today (the map is
never cleared), so `KeepSeen: true`: switching to a path guard would re-walk every shared subtree, and could
change a greatest-fixpoint answer.

- `restoreKeyGuardRecursive` `:96` (switch `:110`) → `restoreKeyGuardVisitor`. Wrapper
  `restoreKeyGuardReachable` `:79`. `OnNil` false, `OnReentry` false, `Known` = `factRestoreKeyGuard` lookup.
  Helper `restoreKeyGuardInMembers` `:148` becomes a method on the state. 27 kinds → `false`: Never, Any,
  Unknown, Void, Object, String, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp, Literal,
  TemplateLiteral, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection, EnumMember,
  MethodSignature, Infer, CallSignature. The Tuple case's loop falls out today: add `return false`.
- `jsonNoopRecursive` `:181` (switch `:200`) → `jsonNoopVisitor`, option `mode` (prepare / restore) kept as a
  field. Wrapper `jsonNoopTopLevel` `:158`. `OnNil` true, `OnReentry` true, `Known` = `isStrippedUnionMember`
  → false, then the `mode.factKind()` lookup (that order, as today `:188-196`). Helper `jsonNoopObjectChildren`
  `:317` becomes a method. `unionJsonNoop` `:333` is unchanged (it asks fresh `isJsonCompatible` walks). 15 kinds →
  `false`: Never, Void, Symbol, BigInt, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember,
  Rest, MethodSignature, Infer, CallSignature.
- `formatNoopRecursive` `:449` (switch `:468`) → `formatNoopVisitor`. Wrapper `isNoopForFormatTransform` `:432`.
  `OnNil` true, `OnReentry` true, `Known` = `factNoopFormatTransform` lookup, then
  `overrideHashForTag(rt, "fmt") != ""` → false. Today the override test runs after the node is marked seen; in
  `Known` it runs before. Same answers: the walk is a pure AND, so a node answering false ends the whole walk
  before any second visit could read its seen mark. Helper `formatNoopObjectChildren` `:522` becomes a method.
  28 kinds → `true`: Never, Any, Unknown, Void, Object, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp,
  Literal, TemplateLiteral, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection,
  EnumMember, Rest, IndexSignature, MethodSignature, Infer, CallSignature.
- `compactFromJsonNoopRecursive` `:607` (switch `:625`) → `compactFromJsonNoopVisitor`. Wrapper
  `isNoopForCompactFromJson` `:586`. `OnNil` true, `OnReentry` true, `Known` = stripped → false, then
  `factNoopCompactFromJson`. 16 kinds → `false`: Never, Void, Symbol, BigInt, Undefined, Regexp, Method,
  Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature.
  Missed by the first draft: this walk shares its seen set with its union helpers in `tf/union_flat_compact.go`.
  `compactUnionMembersTransform` `:10` and `compactUnionMemberTransforms` `:30` take the walk's state instead of
  `visited` and call `state.check.Visit(...)`. Their callers that start a fresh walk get a constructor
  (`newCompactFromJsonNoopWalk(ctx)`) instead of `make(map[string]struct{})`: `tf/union_flat_layout.go:293,328`
  and `decodesRaw` `tf/wire_model.go:302`. The `keyed` member test in `compactUnionMemberTransforms` (object
  literal or anonymous plain class) is a two-kind test inside the union case's helper, not a second dispatch:
  it stays.
- `restoreJsonSafeNoopRecursive` `:719` (switch `:737`) → `restoreJsonSafeNoopVisitor`. Wrapper
  `isNoopForRestoreJsonSafe` `:702`. `OnNil` true, `OnReentry` true, `Known` = stripped → false, then
  `factNoopRestoreJsonSafe`. Same 16 kinds → `false` as the previous walk.
- `removeUnknownKeysNoopRecursive` `tf/remove_unknown_keys.go:670` (switch `:689`) →
  `removeUnknownKeysNoopVisitor`. Wrapper `isNoopForRemoveUnknownKeys` `:653`. `OnNil` true, `OnReentry` true,
  `Known` = `factNoopRemoveUnknownKeys`. The pre-switch `sharedValueSlot` `:685` (a `NonDataOf` verdict: shared
  for `NonDataFunction` / `NonDataOpaque`, `reflection/nondata.go:26`) is a second kind dispatch: it moves into
  the cases `NonDataOf` can flag.
  - Function, Method, MethodSignature, CallSignature, Promise, Regexp → `false` (always flagged).
  - Class: add `SubKindNonSerializable` to the subkinds answering `false` (`:698`); today it reaches `true` at
    `:705` only because the pre-switch caught it first.
  - Union: the case opens with `if _, shared := sharedValueSlot(rt, ctx); shared { return false }` (a union of
    function / opaque members is flagged as a whole), then its body as today.
  - ObjectLiteral (call-signature interface) already answers `false`; a symbol Literal is `NonDataSymbol`, never
    shared.
  - The other 21 formerly-defaulted kinds → `true`: Never, Any, Unknown, Void, Object, String, Number, Boolean,
    Symbol, BigInt, Null, Undefined, Literal, TemplateLiteral, Parameter, TypeParameter, Enum, Intersection,
    EnumMember, Rest, Infer.
- Comment only: `isNoopForPrepareJsonSafe`'s doc `:389` says its atomic kinds include `undefined`; the switch
  `:400` answers `false` for it and that is right (`PrepareForJsonCloneEmitter.Emit` writes `null` for
  undefined / void, `tf/json_prepare_clone.go:95`). Fix the comment; the function is not a walk and stays.

### Step 3: JSON compat and extra-proof

- `jsonCompatRecursive` `tf/json_compat.go:31` (switch `:49`) → `jsonCompatVisitor`. Wrapper `isJsonCompatible`
  `:12`. `OnNil` false, `OnReentry` true, `KeepSeen` true, `Known` = stripped → false, then `factJsonCompat`.
  It does not resolve refs today; `Resolve: ctx.ResolveRef` is a no-op for it because every caller passes a
  resolved node (the wrapper resolves `:16`, each recursive call resolves first, `objectChildrenCompat` `:219`
  reads `wireWalkedMembers`, which resolves at `tf/wire_model.go:459`). 13 kinds → `false`: Never, Symbol,
  Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer,
  CallSignature.
- `extraProofRecursive` `tf/json_prepare_clone.go:594` (switch `:611`) → `extraProofVisitor`. Wrapper
  `isExtraProof` `:576`. `OnNil` false, `OnReentry` false, `KeepSeen` true, `Known` = stripped → false, then
  `factExtraProof`. Same resolve note as compat. 25 kinds → `false`: Never, Any, Unknown, Void, Object, Symbol,
  BigInt, Undefined, Regexp, Property, Method, Function, Parameter, Promise, Class, TypeParameter, Intersection,
  EnumMember, Rest, ObjectLiteral, IndexSignature, PropertySignature, MethodSignature, Infer, CallSignature.
- `atomicExtraProofRecursive` `tf/union_flat_layout.go:467` (switch `:475`) → `atomicExtraProofVisitor`, its OWN
  walk. Corrected from the first draft, which merged it into `extraProofVisitor` behind an `atomic` option: the
  two answer different questions (strip work vs share by reference), the atomic walk has no memo, no stripped
  check and a path guard, and its fallback asks a fresh, memoized `isExtraProof` walk. A merge changes memo and
  guard behaviour, so it is not a byte-identical move. Wrapper `atomicMemberExtraProof` `:461` builds a
  `CheckWalk` with `KeepSeen: false` (part 1's path guard: `[string[], string[]]` stays true), `OnReentry` false,
  `OnNil` false, no `Known`. Cases: Any / Unknown / Object → true; Array / TupleMember / Tuple as today (the Tuple
  loop keeps skipping a nil member, `:489`). The trailing `return isExtraProof(resolved, ctx)` `:495` becomes one
  `case` listing the 30 other kinds plus `KindRef`, each answering `isExtraProof(rt, ctx)`: a call to another
  walk's entry inside a case, not a dispatch before the switch.

### Step 4: smaller checks

- `acceptsNull` `tf/json_shared.go:118` → wrapper `acceptsNull(rt, ctx)` (drop the `seen` parameter; caller
  `tf/wire_model.go:738`) + `acceptsNullVisitor`. `OnNil` false, `OnReentry` false, `KeepSeen` true. Its seen set is
  pointer-keyed today; `CheckWalk` keys by ID. Same answers: the walk is an OR whose re-entry answer is false
  (its identity), so the key only changes how often a node is asked; cycles pass through ref'd nodes, which carry
  an ID. 32 kinds → `false` (all but Null, Any, Unknown, Union); the Union loop falls out: add `return false`.
- `encodedWireClasses` `tf/absent_marker.go:25` (switch `:40`) → wrapper `encodedWireClasses(rt, ctx)` (drop
  `visited`) + `encodedWireClassesVisitor`. `OnNil` 0, `OnReentry` 0, `KeepSeen` true, `Known` = stripped → 0.
  `wireClassesOfUnion` `:120` takes the state and calls `Visit` from its `anyUnionMember` callback. Callers that
  passed a fresh map: `:131` (`absentMarkerOf`), `:164`, `tf/wire_model.go:473`. 8 kinds → `wireAll`: Never,
  Symbol, Regexp, Method, Function, Promise, MethodSignature, CallSignature.
- `canReadAsPair` `tf/plain_call_gate.go:47` and `mayBeNumber` `:115` → wrappers keep the names and signatures
  (`everyKindRows` calls them) + `readAsPairVisitor`, `mayBeNumberVisitor`. Neither has a guard today; recursion
  only goes through union members, and a union never holds itself, so a `CheckWalk` with `KeepSeen: false`,
  `OnReentry` false, `OnNil` false changes nothing. 30 kinds → `false` each; both Union loops fall out: add
  `return false`. `tupleCanReadAsPair` `:70` keeps calling the `mayBeNumber` wrapper (a fresh walk, as today).

### Step 5: walks that keep their own guard

These are not node → answer checks, so `CheckWalk` does not fit; they keep their guard, get the visitor shape
and say why in one comment line.

- `jsonKindsOf` `tf/wire_model.go:144` → `jsonKindsVisitor`, callers renamed (`tf/typed_wire.go:71`,
  `tf/typed_wire_union.go:102`, `tf/union_flat_layout.go:266,290`, recursion `:177`). It switches on
  `wireShapeOf(rt, ctx)` (the kind classifier, `:55`), not on the kind, and needs no cycle guard (it recurses
  only member → child; a union re-entry reads `ctx.unionKindsInProgress`). Its 13-shape switch lists every
  `wireShape`. The pre-switch `isNamedUserClass(rt)` `:149` moves into the cases a named user class can reach:
  `wireShapeOfClass` `:109` gives `wireObject`, or `wireNonData` when the class is stripped (e.g. a class with
  only methods). Corrected from the first draft, which moved it into the object case only and would have
  answered 0 instead of `jsonEveryKind &^ jsonNull` for a stripped named class. So:
  - `wireObject`: named user class → `jsonEveryKind &^ jsonNull`, then the compact / keyed answer as today.
  - `wireNonData`: named user class → `jsonEveryKind &^ jsonNull`, else 0.
  - `wireNever`, `wireNone` → 0.
- `(*uniqueKeyGen).key` `tf/unique_key.go:134` (switch `:139`) → `keyVisitor`. Each call carries its own
  accessor string, the guard set is filled by the composite helpers (`keyAtomicUnion`, `keyArray`, …), and
  `NextLocalVar` order is part of the output: the `visiting` guard stays as is. 21 kinds → refuse
  (`uniqueKey{}, false`): Never, Any, Unknown, Object, Symbol, Regexp, Property, Method, Function, Parameter,
  Promise, TypeParameter, Intersection, TupleMember, EnumMember, Rest, IndexSignature, PropertySignature,
  MethodSignature, Infer, CallSignature. Callers `:54,71,88,92` and the helpers' recursive calls renamed.
- `(*circSkeletonBuilder).eachChildPosition` `tf/circular_skeleton.go:141` → `circularChildVisitor` (void: it
  yields child positions to `computeEdges` `:107`, whose path guard + `leadsToCircular` prune stay). 24 kinds →
  no child: Never, Any, Unknown, Void, String, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp, Literal,
  TemplateLiteral, Method, Function, Promise, TypeParameter, Enum, EnumMember, IndexSignature,
  MethodSignature, Infer, CallSignature. The `default` inside the Class subkind switch `:165` is a subkind
  default, not a kind one: it stays. `leadsToCircular` `:241` is kind-blind (`EachRefSlot`): it stays.
- `baseShapeKeyWalk` `tf/parse_union_group.go:45` → `baseShapeKeyVisitor`. It carries `isRoot` per call and
  returns `(string, bool)`; its pointer-keyed path guard `:58-62` runs after the node refusals `:55`, and stays.
  It already lists all 36 kinds: add `KindRef` to the refusing group and delete the `default` `:126`. Its
  helpers keep their names (`baseShapeKeyClass` `:172` keeps its subkind `default`).

### Not walks, stay as they are

Non-recursive classifiers (`isNoopForPrepareJsonSafe`, `isNoopForValidate`, `wireShapeOf`, `rawJsonKinds`,
`decodeClassOf`, `jsonWireSupports`, `canMutateInPlace`, `unionMemberBearsKeys`, `hasMixedIndexSigObject`);
`jsonStringifyLeaks` (`tf/json_prepare.go:242`: recurses only through union members and gets its per-kind
answer from `NonDataOf`); kind-blind `WalkGraph` callbacks that test one kind (`EncoderOnly`,
`reachesSpreadTuple`, `unionMayReachItself`, `hasReachableNode`). `wireShapeOf`'s comment `:54` calls it "the
one visitor over every kind": reword to "classifier", since "visitor" now names walks only.

### Build order

1. `reflection/checkwalk.go` + its test.
2. Pure renames, one commit per file (noop_types, remove_unknown_keys, json_compat, json_prepare_clone,
   union_flat_layout, json_shared, absent_marker, plain_call_gate, wire_model, unique_key, circular_skeleton,
   parse_union_group), tests' call sites included.
3. One commit per walk group, in this order (riskiest first, so the gate speaks early): noop predicates (step 2),
   compat + extra-proof (step 3), smaller checks (step 4), own-guard walks (step 5). After each, `go test`
   green; run the byte-identical gate after steps 2 and 3, and at the end.
4. Comment fixes (`:389`, `wireShapeOf`), the rule and doc lines (Docs below), then the simplify-comments pass.

## Tests

No new row tests (they come with the visitor contract test todo); the new helper gets its own unit test (step
1). Every existing test keeps every row; only how it reaches its walk changes:

- `tf/absent_marker_test.go:11` (`encodedWireClasses` loses its map argument); `:98`
  `TestCompactWireClasses_EveryKindHasARow` unchanged.
- `tf/plain_call_gate_test.go:139,161`: unchanged (wrappers keep their signatures).
- `tf/wire_model_test.go:202,231,314` call `jsonKindsVisitor`; `:172` `TestJsonKindsOf_EveryKindHasARow` and `:12`
  `TestWireShapeOf_EveryKindHasARow` keep their rows.
- `tf/unique_key_test.go:224,271,286` call `keyVisitor`; `:159` keeps its rows.
- `tf/parse_recursive_test.go:395` calls `circularChildVisitor`; `:327` keeps its rows.
- `tf/parse_union_test.go:870,932`, `tf/union_flat_layout_test.go:407,435`, `tf/noop_types_test.go`,
  `tf/json_compat_test.go`: unchanged entry points.
- The noop soundness corpus test `compiler/resolver/noop_predicate_test.go:193` stays green: every predicate
  verdict true still implies a noop compile.
- Break one case on purpose in one CheckWalk visitor and one own-guard visitor (delete `KindArray`), watch a
  test fail or the panic fire, restore.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green, `gofmt -l` empty, `pnpm run check:tree` green.
- Byte-identical gate: build base and branch `go build -buildvcs=false -o <bin> ./cmd/mion`; in
  `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` empty. Note the wall time of both compiles in the PR: a clear slowdown
  means a per-node allocation in the front door (an unbound method value or an eager map).

## Docs

Agent docs only, no site page (the walk pattern is internal):

- `ts-go-runtypes/AGENTS.md`: the rule's front-door line (part 2: "One front door resolves refs + guards cycles,
  never each `case`: `typefunctions.Walker`, `typeprint.Print`.") gains `reflection.CheckWalk` for checks. Same
  line count; the file is at the 100-line limit (`scripts/ci/check-tree.mjs`).
- `pkg/reflection/AGENTS.md`, "One walk per side": one line beside `WalkGraph`: a kind-aware check over a graph →
  a visitor entered through `CheckWalk` ([checkwalk.go](checkwalk.go)), which resolves refs, guards cycles and asks
  the memo.
- `.agents/skills/add-diagnostic/SKILL.md:73`: `extraProofRecursive` → `extraProofVisitor`; `:76` "the
  `NonDataOf` guard at the top" → "the non-data guard in the walk's front door".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Fixing any answer a former `default` gave, wrong or not: the visitor contract test todo.
- `isStrippedUnionMember`'s `ctx.keepsNestedNonData()` emitter test and the code families' `Emit` methods:
  part 4.
- Merging `atomicExtraProofVisitor` into `extraProofVisitor`: a behaviour change, not a move.
- Moving `uniqueKeyGen`, `baseShapeKeyVisitor`, `circularChildVisitor` or `jsonKindsVisitor` onto `CheckWalk`.
- `reflection.ValueNonData` / `NonDataPositions` front doors (part 2); `typeprint`, `convert`, TS walks (parts 5,
  6); new row tests and `//mion:visitor` labels (contract test todo).

## Done when

- `reflection.CheckWalk` exists with its unit test, and the 13 check walks of steps 2-4 enter every node through
  it; no `visited` / `seen` map is threaded through their signatures any more.
- The 16 walks are named `...Visitor`, each one `switch` over all 36 kinds plus `KindRef` (`jsonKindsVisitor`:
  every `wireShape`), no `default`, `panic("unreachable")` after.
- No pre-switch kind verdict is left in them: `sharedValueSlot` and `isNamedUserClass` live in their cases, the
  atomic extra-proof fallback is a listed case.
- Generated output byte-identical on both tsconfigs; Go tests, gofmt, check:tree green.
- The rule, `reflection/AGENTS.md` and the add-diagnostic skill name `CheckWalk` and the new walk names.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
