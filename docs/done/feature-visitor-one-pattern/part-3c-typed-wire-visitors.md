---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Visitor (giant switch), part 3c: typed-wire parse and restore become their own visitors

Part 3c of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder).

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), but it adds a way into the walker (the walker picks the
typed-wire walk itself, and two frame methods replace direct stack pokes) and moves two typed-wire walks and the
unique-key walk onto the visitor shape (plus four one-node guard helpers listing every kind), output byte-identical.

Final: `complex`, kept. Shipped with two frame methods, not three (see Decisions).

## Problem

A typed-input variant (`{typedInput: true}`, only the decoder families `rjs`, `cjr`, `prs`, `prst`, `pruk`, `prc`,
`prck` render one, `cachegen/operations/operations.go:81`) reads the typed wire `W_<id>` and returns a typed
`T_<id>`. Its body is a different output from the family's plain body, so it is a walk of its own. Today:

- The family picks it with an option test above its kind switch: `if ctx.TypedInput() { return <typed walk> }`
  at the top of parse, restoreFromJsonClone and compactFromJson. Umbrella rule: "A different output is its own
  walk. Never ... a second kind dispatch before the switch."
- The two typed walks end in a `default` that absorbs 14 (restore) and 13 (parse) kinds plus `KindRef`.
- The typed parse walk recurses on its own (it returns `(prologue, expr, ok)`, not an `RTCode`) and enters each
  inline child by poking the walker: `pushStack` / `shouldDependOnChild` / `popStack` in
  `compileTypedWireParseChild`, `pushStack` / `popStack` around both typed union object-arm loops, and the loose
  fallback overwrites the walker's and the top frame's accessor and flips `VariantOptions[typedInput]` by hand.
- The unique-key walk (`uniqueKeyGen.key`, writes the typed `uniqueItems` key JS) falls out of its switch for 21
  kinds. Four one-node guard helpers answer for kinds they never name: `atomicWirePreGuard`,
  `typedWireScalarGuard` and `TypedUniqueItemsCheck` after their switch, `directBaseWireGuard` in a `default` it
  keeps although it lists every kind.

Preconditions: parts 1, 2, 3a and 3b have merged. Part 3a renamed every `Emit` to `EmitVisitor`, added the
`EmitConstraints` step the walker runs after it, and left the three typed-input branches above the switch, plus
`ParseEmitter.typedWire(ctx)` that both parse methods read. Part 3b added `FamilyOptions` (one struct per family,
returned by the required `Emitter.FamilyOptions()`, copied once into `Walker.options` by `NewWalker`). Part 2 renamed
`jsonKindsOf` → `jsonKindsVisitor` (its calls at `tf/typed_wire.go:71`, `tf/typed_wire_union.go:102`).

## Context

- Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from `481433e`
  (no Go file changed between it and the plan's HEAD `ab2f061`). Parts 2, 3a and 3b move some of them: confirm each
  before editing. No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions".
- 36 kinds: `reflection.KindNever` .. `KindCallSignature` (`reflection/runtype.go:16-51`); `KindRef` (-1) is the
  ref sentinel.

### Todo check (against `fab34b9`, parts 2, 3a, 3b merged)

- Moved lines: the typed parse branch is now in `ParseEmitter.EmitVisitor` (`tf/parse.go:241-243`), `typedWire`
  at `:70-73`, `EmitConstraints` at `:84-89`; restoreFromJsonClone's branch `tf/json_restore_clone.go:58-60`, its
  `EmitVisitor` doc `:53`; `atomicWirePreGuard` `tf/parse_union.go:476`, `directWireMatchGuard` `:446`. Every other
  cited line matches.
- Assumptions hold: `FamilyOptions` (`tf/families.go`) has no typed field yet; `baseOnly` is built only in
  `emitParseBase`, which calls `EmitVisitor` directly; restore families' `EmitConstraints` return `base`; `dispatch`
  never gets a nil node. Kind counts in the table and the 14 hits of the step 4 `rg` match. No change in scope.

### How the typed walks run today

- Walker: `compileNode` (`tf/walker.go:585`) resolves a ref, pushes the frame, calls `dispatch` (`:666`), which
  either emits a dependency call or calls the family (`:703-706`; after part 3a: `EmitVisitor` then
  `EmitConstraints`).
- Restore (`rjs`, `cjr`): `RestoreFromJsonCloneEmitter.Emit` (`tf/json_restore_clone.go:60-62`) and
  `CompactFromJsonEmitter.Emit` (`tf/json_compact_restore.go:60-62`) return
  `emitTypedWireRestore(rt, ctx, ctx.Vλl)` (`tf/typed_wire.go:187`, switch `:191`, `default` `:258`) when typed.
  Its children compile through `safeChildExpr` → `ctx.CompileChild` → `compileNode` → `dispatch` → the same typed
  branch, so the walker drives it node by node. Typed union object arms call it directly
  (`tf/typed_wire_union.go:270-272`, with a hand `pushStack` / `popStack`).
- Parse (`prs`, `prst`, `pruk`, `prc`, `prck`): `ParseEmitter.Emit` (`tf/parse.go:82-84`) returns
  `emitTypedWireParse(rt, ctx)` (`tf/typed_wire.go:442`) when typed and the strategy is not mutate (a mutate parse
  never gets a typed variant: `operations.go:81-87`, `fnhash.go:147`). Only the root goes through the walker.
  `emitTypedWireParseExpr` (`:486`) = `emitTypedWireParseKind` (`:550`, the switch, `default` `:629`) +
  `applyTypedWireParsePostConstraints` (`:494`): the typed walk's own front door and its own constraints step, per
  node. Children enter through `compileTypedWireParseChild` (`:463-484`): resolve, push, `shouldDependOnChild` or
  the root → pop + `safeChildExpr` (a dependency call), else recurse into `emitTypedWireParseExpr`, pop. Typed
  union object arms push / pop by hand (`tf/typed_wire_union.go:134-136`).
- Loose fallback: `emitTypedWireLooseFallback` (`tf/typed_wire.go:135-173`) renders a subtree the plain way over
  an `any` local `u<n>`: it sets the walker's `Vλl`, the top frame's `Vλl` and `ctx.Vλl` to the local, switches
  `VariantOptions[typedInput]` off so child dispatches render plain, runs the plain emit, restores all three.
  `TestTypedWire_ParseFallbackClearsTypedInputForTupleUnionClass` (`tf/typed_wire_test.go:167`) pins the restore.
- `ctx.TypedInput()` is read in many other places (dependency calls `tf/parse.go:54`,
  `tf/json_restore_clone.go:33`, `tf/json_compact_restore.go:33`, `wrapDepCallPath` `tf/walker.go:696`, validate
  `tf/validate.go:631,694`, `tf/validationerrors.go:961`, `tf/unique_key.go:16,34`, `tf/emitter.go:515,523`,
  `tf/wire_model.go:307`). Those are option reads inside a case or a method: they stay. A validate walker can carry
  the typed option too (cross-family `validate` lookups, `tf/typed_wire.go:922`) and must keep rendering its plain
  body.
- Part 3a's typed parse seam: `ParseEmitter.typedWire(ctx)` = `!emitter.baseOnly && ctx.TypedInput() &&
  emitter.strategy != parseStrategyMutate`; `EmitVisitor` takes the typed branch on it, `EmitConstraints` returns
  `base` on `rt == nil || emitter.typedWire(ctx)` (typed parse applies its own post-checks). `baseOnly` is the union
  group's base parse (`emitParseBase`), which calls `EmitVisitor` directly and never took the typed branch.

### The unique-key walk

`(*uniqueKeyGen).key` (`tf/unique_key.go:134`): resolves the ref, refuses a nil node and an ID already on the
path (`gen.visiting`, path-scoped: each container helper marks its own ID and deletes it on return), then one
`switch rt.Kind`; 21 kinds fall out to `return uniqueKey{}, false` (keep the pure fn). Callers
`tf/unique_key.go:54,71,88,92`; recursive calls `:179,189,215,239,274,290,291`; tests
`tf/unique_key_test.go:224,271,286`. It carries `value string` per call, so it does not fit `reflection.CheckWalk`
(part 2): owner decision, such walks keep their own guard.

### Decisions (each with its reason)

- **The walker picks the typed walk, from a family option.** `FamilyOptions` (part 3b) gains
  `typedWire typedWireWalk`, an enum: zero (no typed walk), `typedWireParse`, `typedWireRestore`. Set in the
  family's `FamilyOptions()` (part 3b groups them in `tf/families.go`): `ParseEmitter` → `typedWireParse` for every
  strategy; `RestoreFromJsonCloneEmitter`,
  `CompactFromJsonEmitter` → `typedWireRestore`; every other family keeps the zero value.
  - The old `strategy != parseStrategyMutate` test is dropped: a mutate parse never renders a typed variant
    (`prm*` is not in `Operation.SupportsTypedWire`), and the byte-identical gate showed no change.
  - Read per dispatch, with the live `w.TypedInput()`: the loose fallback switches the typed option off mid-walk,
    and its children must then render plain. A pick stored once at build would need a second flag kept in sync.
  - Rejected: a function value in `FamilyOptions` (a func field makes `FamilyOptions` and the emitters that hold
    it non-comparable, and a func in the `Families` table risks a Go initialization cycle).
  - Rejected: a new required `Emitter` method (`EmitTypedWire`): 10 one-liners answering "none" for a fact that is
    one enum value, and part 3b already set the rule: a fixed per-family fact is an option.
  - Rejected: picking by `FamilyTag`: a hand-built test walker has no tag, and a tag test is a type test in
    disguise.
- **`dispatch` picks the walk that renders a node.** Its family call (after part 3a: `EmitVisitor` then
  `EmitConstraints`) sits behind the typed pick. Planned as its own method `emitNode`; folded into `dispatch`, its
  one caller, to cut lines:

  ```go
  	var result RTCode
  	// Read per node: the loose fallback turns the typed option off for the subtree it renders plain.
  	switch typed := w.TypedInput(); {
  	case typed && w.options.typedWire == typedWireParse:
  		result = emitTypedWireParse(rt, emitCtx)
  	case typed && w.options.typedWire == typedWireRestore:
  		result = typedWireRestoreVisitor(rt, emitCtx, emitCtx.Vλl)
  	default:
  		result = w.Emitter.EmitConstraints(rt, emitCtx, w.Emitter.EmitVisitor(rt, emitCtx, expectedCType))
  	}
  ```

  A typed walk never gets `EmitConstraints`, as today: typed parse applies its own post-checks per node
  (`applyTypedWireParsePostConstraints`), and restore families have none. So part 3a's `ParseEmitter.typedWire`
  helper and the typed early return in `ParseEmitter.EmitConstraints` lose their reason: both go, and with them
  the `!emitter.baseOnly` part (part 3a: "Part 3c also drops `!emitter.baseOnly` from `typedWire`").
  `EmitConstraints` keeps its `rt == nil` early return.
- **Two walker frame methods replace every stack poke** (`tf/walker.go`, next to `pushStack`):

  ```go
  // inlineFrame runs visit with child pushed as the current frame, for a visitor that composes a member's code
  // itself (typed union object arms).
  func (w *Walker) inlineFrame(child *reflection.RunType, visit func())

  // looseFrame runs emit as the plain variant over tmp, an `any` local: the walker's and the current frame's
  // accessor read tmp and the typed-input option is off while emit runs; all three are restored after.
  func (w *Walker) looseFrame(tmp string, emit func() RTCode) RTCode
  ```

  The typed parse child keeps today's order: it runs `shouldDependOnChild` inside `inlineFrame`'s `visit` and
  records the answer; after the pop it emits `safeChildExpr` (which pushes its own frame through `compileNode`).
  Its old root-ID test was dead (the root stays at `Stack[0]`, so `inlineWouldCycle` already depends on a child
  with the root's ID): removed in its own commit, pinned by `TestTypedWire_ParseRecursiveChildCallsTheRoot`.
  `looseFrame` re-indexes the top
  frame after `emit` (a push inside `emit` may grow `Stack` into a new array; never hold a `*StackItem` across
  it), and switches the option off only when it was on (a nil `VariantOptions` map is never written), as
  `:148-163` do. `ctx.Vλl` is the `EmitContext`'s own: its swap stays in `emitTypedWireLooseFallback`.
  - Rejected: a third method `inlineChild` (`inlineFrame` plus the depend check), or one method with a
    `checkDepend bool`: the check is not a stack poke, so it stays with its one caller. The union arms must never
    take it (a named object member would turn into a dependency call: an output change).
  - Rejected: closures allocate per inline child: fine, this runs at build time per inline child only, not per
    dispatch-gate decision. The PR states both `tsconfig.json` compile wall times (median of 5) anyway.
- **Formerly-defaulted kinds** (umbrella "Every part"), one shared `case` line per answer (owner decision),
  `panic("unreachable")` after the switch:

  | Visitor | Kinds listed with the old `default` answer |
  | --- | --- |
  | `typedWireRestoreVisitor` → `RTCode{Code: "", Type: CodeNS}` | Never, Symbol, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest, IndexSignature, MethodSignature, Infer, CallSignature, `KindRef` |
  | `typedWireParseVisitor` → `"", "", false` | Never, Symbol, Regexp, Method, Function, Parameter, Promise, TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature, `KindRef` |
  | `uniqueKeyVisitor` → `uniqueKey{}, false` | Never, Any, Unknown, Object, Symbol, Regexp, Property, Method, Function, Parameter, Promise, TypeParameter, Intersection, TupleMember, EnumMember, Rest, IndexSignature, PropertySignature, MethodSignature, Infer, CallSignature |

  `KindRef` is listed in the two typed visitors: `TestTypedWire_KindCoverage` passes a bare ref straight to each
  (its `KindRef` row, `tf/typed_wire_test.go:28,68`), and the union arms call them without the walker's resolve.
  `uniqueKeyVisitor` lists no `KindRef`: its front door `key` resolves first, and the row test never passes one.
- **`uniqueKeyGen.key` stays the front door, the switch moves out.** `key` keeps the resolve, nil and `visiting`
  refusal (the walk's own path guard, owner decision for walks that carry per-call arguments) and calls
  `gen.uniqueKeyVisitor(rt, value)`, which holds the switch; the helpers keep marking their own ID and keep calling
  `gen.key`. No identifier is renamed (callers and tests unchanged), so there is no rename commit: the extraction is
  its own commit.
- **The `rt == nil` guard at the top of `typedWireRestoreVisitor` stays** (a nil check, not a kind test; kept for
  the direct union-arm calls, as today).
- **One-node helpers** (owner decision, umbrella "Owner decisions": a helper that looks at one node and never
  visits children, whose fallback answers for kinds it never names, lists every kind with shared `case` lines,
  `KindRef`, then the panic, and keeps its name; a plain "is it one of these few kinds?" yes/no stays):
  - `directBaseWireGuard` (`tf/parse_union_group.go:616`): already lists all 36 kinds and `KindRef`; only its dead
    `default` (`:688-689`) goes.
  - `atomicWirePreGuard` (`tf/parse_union.go:470`, switch `:474`): 10 kinds named, `""` (no pre-filter) after the
    switch. One shared `case` returns `""` for the other 26 (Never, Any, Unknown, Void, Object, Symbol, BigInt,
    Undefined, Regexp, Literal, Property, Method, Function, Parameter, Promise, TypeParameter, Enum, Union,
    Intersection, TupleMember, EnumMember, Rest, PropertySignature, MethodSignature, Infer, CallSignature) and
    `KindRef`. The `rt == nil` guard stays.
  - `typedWireScalarGuard` (`tf/typed_wire.go:803`, switch `:807`): 5 kinds named, `"", false` (not a bare scalar)
    for the rest. One shared `case` returns `"", false` for the other 31 kinds and `KindRef`. The Literal case's
    `switch lit := member.Literal.(type)` falls out today: add an explicit `return "", false` after it. The
    `member == nil || member.FormatAnnotation != nil` refusal is not a kind test: it stays.
  - `TypedUniqueItemsCheck` (`tf/unique_key.go:14`, `switch {` `:20` on `rt.Kind` / `rt.SubKind`): `""` (keep the
    pure fn) for every node it does not name. Becomes `switch rt.Kind`: Array as today; Class with its Set / Map
    tests moved into a `SubKind` switch inside the case, `return ""` after it; every other kind and `KindRef` →
    `""`. The option / profile / nil early return above it stays.
  - Stay as they are: `typedRawArmGuard` / `typedBareArmGuard` (`tf/typed_wire_union.go:45,64`: no kind switch,
    they read the arm class and delegate to `directWireMatchGuard`), `directWireMatchGuard` (`tf/parse_union.go:441`:
    three kind tests that override answers before delegating to `directBaseWireGuard`, which then answers every
    other kind and panics on a new one), `UniqueItemsHelperArg` (`tf/unique_key.go:34`: one yes/no kind test, then
    a `SubKind` switch), every `SubKind` switch (`emitTypedWireClassParse` `:891`, the restore Class case,
    `keyClass`), `withMergedView` (`tf/typed_wire_union.go:87`: typed-wire bookkeeping on the walker, not traversal
    state).
- **Two related gaps fixed here, each its own commit** (root rule: a finding during the task is fixed):
  - `typedWireDecodeFamilies` (`tf/must_validate_json_test.go:176-181`) runs the MustValidateJson guard test over 4
    of the 7 typed decoders. Add `compactFromJson`, `parseCompact`, `parseCompactUnionKeys`. Verified at HEAD with a
    `go test -overlay` copy: it passes as is, so no output changes.
  - `tf/AGENTS.md:12-13` names the JSON decoder roads a new converting kind must guard as `json_restore.go`,
    `json_compact_restore.go`, `json_restore_clone.go`; `parse.go` and the typed-input visitors in `typed_wire.go`
    convert too. Add both.

## Plan

Branch from `origin/main` with parts 1, 2, 3a and 3b merged. Each commit Conventional and green on
`go -C ts-go-runtypes test ./pkg/cachegen/... ./pkg/compiler/...`; the byte-identical gate after commits 3, 4 and at
the end.

1. **Renames only** (`refactor(typefunctions): name the typed-wire walks ...Visitor`). `emitTypedWireRestore` →
   `typedWireRestoreVisitor`: `tf/typed_wire.go:186-187` (comment + def), `tf/json_restore_clone.go:61`,
   `tf/json_compact_restore.go:61`, `tf/typed_wire_union.go:271`, `tf/typed_wire_test.go:20,142,144,161`.
   `emitTypedWireParseKind` → `typedWireParseVisitor`: `tf/typed_wire.go:487,550`,
   `tf/typed_wire_test.go:20,150,152`. Error strings in the tests too. Nothing else.
2. **Every kind listed** (`refactor(typefunctions): typed-wire visitors list every kind`). Replace both `default`s
   (`tf/typed_wire.go:258-259`, `:629-630`) with the table's shared `case` line, add `panic("unreachable")` after
   each switch.
3. **The walker picks the typed walk** (`refactor(typefunctions): the walker picks the typed-wire walk`).
   - `tf/families.go`: `typedWireWalk` enum next to part 3b's enums, field `typedWire` on `FamilyOptions`, set in
     the three `FamilyOptions()` methods as in Decisions.
   - `tf/walker.go`: the typed pick in `dispatch`, between `getEmitContext` and `putEmitContext` (Decisions).
   - Delete the typed branch above the switch in `ParseEmitter.EmitVisitor`, `RestoreFromJsonCloneEmitter.EmitVisitor`,
     `CompactFromJsonEmitter.EmitVisitor` (today `tf/parse.go:82-84`, `tf/json_restore_clone.go:60-62`,
     `tf/json_compact_restore.go:60-62`), `ParseEmitter.typedWire`, and the `emitter.typedWire(ctx)` half of
     `ParseEmitter.EmitConstraints`' early return. Fix the comments that say the family picks the typed body
     (`RestoreFromJsonCloneEmitter`'s `EmitVisitor` doc, today `:55`; the `FamilyOptions` doc if it lists the fields).
   - Check: `rg -n "TypedInput\(\)" tf/parse.go tf/json_restore_clone.go tf/json_compact_restore.go` shows only the
     three `EmitDependencyCall` reads.
4. **Frame methods** (`refactor(typefunctions): typed-wire walks enter children through the walker`).
   - `tf/walker.go`: `inlineFrame`, `looseFrame` (Decisions).
   - `compileTypedWireParseChild` (`tf/typed_wire.go:463`): nil and resolve as today; `ctx.walker == nil` →
     `emitTypedWireParseExpr` as today; else `inlineFrame` with a `visit` that runs `shouldDependOnChild` and,
     when it says inline, `emitTypedWireParseExpr`; a dependency child then gets `safeChildExpr` after the pop.
   - Typed union arms: `tf/typed_wire_union.go:134-136` and `:270-272` become one `ctx.walker.inlineFrame(...)` each.
   - `emitTypedWireLooseFallback` (`tf/typed_wire.go:135`): `uVar`, then the `ctx.Vλl` swap around
     `ctx.walker.looseFrame(uVar, func() RTCode { return emit(uVar) })` (the walker is never nil there:
     `NextLocalVar` reads it first); the tail
     from `:164` unchanged. Drop the `constants` import if it goes unused.
   - Check: `rg -n "pushStack\(|popStack\(|Stack\[len\(ctx\.walker\.Stack\)-1\]|VariantOptions\[constants\.TypedInputOption\] =|ctx\.walker\.Vλl ="
     ts-go-runtypes/pkg/cachegen/typefunctions -g '!walker.go' -g '!*_test.go'` is empty (14 hits at HEAD, all in
     `typed_wire.go` and `typed_wire_union.go`).
5. **Unique key** (`refactor(typefunctions): the unique key walks through one switch`). Extract
   `func (gen *uniqueKeyGen) uniqueKeyVisitor(rt *reflection.RunType, value string) (uniqueKey, bool)` from `key`
   (`tf/unique_key.go:138-156`), cases verbatim plus the 21-kind `case`, panic after; `key` keeps lines `:135-137`
   and returns `gen.uniqueKeyVisitor(rt, value)`. One-line comment on `key`: the walk's front door (resolve, path
   guard).
6. **One-node helpers** (`refactor(typefunctions): one-node guard helpers list every kind`): `directBaseWireGuard`
   (delete `:688-689`, add the panic), `atomicWirePreGuard`, `typedWireScalarGuard`, `TypedUniqueItemsCheck`, as in
   Decisions.
7. **Related fixes**, one commit each: the three families in `typedWireDecodeFamilies` (`test(typefunctions): ...`);
   the `tf/AGENTS.md` road line (Docs).
8. Gates, then the simplify-docs commit, then the simplify-comments commit (`implement-todo` runs both).

## Tests

No new row tests (umbrella). Every existing row keeps running; only names change in how tests reach the walks.

- `tf/typed_wire_test.go:21` `TestTypedWire_KindCoverage` keeps all 37 rows per side (36 kinds + `KindRef`), now
  calling `typedWireRestoreVisitor` / `typedWireParseVisitor`; `:157` and the other typed-wire tests unchanged
  (`newTypedWireTestWalker` builds through `NewWalker`, so the walker gets the family options and picks the typed
  walk). `:167` still proves the typed option is back on after a fallback.
- `tf/unique_key_test.go:159` `TestUniqueKeyGen_KeysOrRefusesEachKind` and `:256`, `:280` unchanged (they call
  `key`).
- `tf/parse_union_test.go:870` `TestBaseShapeKeyAndPostConstraint_EveryKindHasARow` unchanged (it reads
  `directBaseWireGuard` for all 36 kinds).
- New unit test, not a row test, in `tf/walker_test.go`: `looseFrame` turns the typed option off inside `emit` and
  back on after (orchestrator's call: the accessor swap is today's code moved, already covered by `:167` and the
  byte-identical gate).
- New `TestTypedWire_ParseRecursiveChildCallsTheRoot` (`tf/typed_wire_test.go`): a typed parse child with the
  root's ID decodes through a call to the root, the case the removed root-ID test used to answer.
- `tf/must_validate_json_test.go:183` `TestMustValidateJson_EveryFlaggedArmIsGuarded`, over 7 typed families now.
- The one-node helpers keep their callers' tests: `tf/parse_union_test.go:870` (`directBaseWireGuard`), the typed
  union and parse-union tests (`atomicWirePreGuard`, `typedWireScalarGuard`), `tf/unique_key_test.go:44-124`
  (`TypedUniqueItemsCheck`). No new rows.
- Break one case on purpose in each of the three visitors (drop a kind from its `case` line), watch the row test
  fail or the panic fire, restore.
- Full gate: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` (golden fixtures included), `pnpm run lint`,
  `pnpm run check:tree`, then `pnpm test` on a bootstrapped host.
- Byte-identical gate, as the umbrella's "Every part": base and branch binaries
  (`go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`); in `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` of each pair empty. Put both `tsconfig.json` compile wall times (median of
  5) in the PR.

## Docs

Agent doc only, no site page (internal refactor), no CHANGELOG entry.

- `ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md:12-13`: the road list becomes `json_restore.go`,
  `json_compact_restore.go`, `json_restore_clone.go`, `parse.go`, and the typed-input visitors in `typed_wire.go`.
  Stays within 120 chars per line (`node scripts/ci/check-tree.mjs`).
- No rule-doc change: the walker stays the code families' front door, and "another output → its own visitor" is
  already in the rule part 1 writes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor with no new behaviour; the byte-identical gate is the oracle.

## Out of scope

- `emitChildPostConstraintPredicate` → `postConstraintPredicateVisitor`, the `EmitConstraints` step, every
  family's `EmitVisitor`, `ParseEmitter.baseOnly`: part 3a.
- `FamilyOptions` itself, the `ctx.ChecksUnknownKeys()` / `ChecksUnionMemberKeys()` reads at `tf/typed_wire.go:921`
  and `tf/typed_wire_union.go:12` (already option reads after part 3b; they stay inside their cases): part 3b. The
  family short-name checks (`tf/typed_wire.go:62`, `tf/walker.go` `useLooseInner`): their own guidelines todo
  (owner decision, umbrella), not this part.
- `jsonKindsOf` → `jsonKindsVisitor` and its calls in the typed-wire files: part 2.
- `convert` builders, `schemadoc`, `jsonsize`, drizzle walks, the eager tuple slot walk: part 4. TS walks: parts 5a,
  5b. The W_ and compact wire-type printers (`tf/json_wire_type.go`, `tf/json_compact_wire_type.go`): part 6.
- Fixing any answer a former `default` gave, `//mion:visitor` labels, a `KindRef` row for `uniqueKeyVisitor`: the
  visitor contract test the umbrella's `## Problem` names, after this feature.
- Moving `uniqueKeyGen`'s own path guard onto the shared pattern: its own guidelines todo (umbrella "Owner
  decisions"), not this feature.
- The planned generated-code node tree rewrites these case bodies in place; the orchestrator sets the order
  (umbrella "Order with other work").

## Done when

- `typedWireRestoreVisitor`, `typedWireParseVisitor` and `uniqueKeyVisitor` are each one `switch` listing all 36
  kinds (the two typed ones plus `KindRef`), no `default`, `panic("unreachable")` after; `directBaseWireGuard`,
  `atomicWirePreGuard`, `typedWireScalarGuard` and `TypedUniqueItemsCheck` keep their names, list every kind plus
  `KindRef` (shared `case` lines) and end in the panic; the typed renames landed as their own commit.
- No family picks its typed body: the three `if ctx.TypedInput()` branches above a switch and
  `ParseEmitter.typedWire` are gone; the walker picks through `FamilyOptions.typedWire` in `dispatch`.
- No file in `tf/` but `walker.go` pushes, pops or rewrites a walker frame or the typed option (the step 4 `rg` is
  empty); typed children enter through `inlineFrame`, the fallback through `looseFrame`.
- `TestTypedWire_KindCoverage`, `TestUniqueKeyGen_KeysOrRefusesEachKind`,
  `TestBaseShapeKeyAndPostConstraint_EveryKindHasARow` keep every row; the frame unit test and the 7-family
  MustValidateJson guard test pass.
- Generated output byte-identical on both tsconfigs; Go tests, `pnpm run lint`, `pnpm run check:tree` and
  `pnpm test` green on a bootstrapped host.
- `tf/AGENTS.md` names every JSON decoder road.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
