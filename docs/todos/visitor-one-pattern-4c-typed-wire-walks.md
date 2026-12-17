---
type: chore
spec: full-plan
size: medium
status: ready
created: 2026-12-17
---

# Visitor one pattern, part 4c: the typed-wire walks as visitors, entered through the walker

Part 4c of the `feature-visitor-one-pattern` umbrella.

Preconditions: `visitor-one-pattern-4a-emit-visitors.md` (families have `EmitVisitor` + `AfterVisit`) and
`visitor-one-pattern-4b-family-options.md` (`FamilyOptions` on each family row, set on the walker) are merged.

## Size

`medium`: about 6 files in `cachegen/typefunctions`, two new walker helpers, no new layer. It carries one real
risk, decided by the byte-identical gate (Plan step 5).

## Problem

A "code family" is one generated function kind; its `Emitter` answers one node through `EmitVisitor`, a single
`switch` over every kind, and the `Walker` reaches every node through `compileNode` (resolve refs, push a stack
frame, dispatch, latch unsupported nodes, pop). Families are rows in `Families` with a `FamilyOptions` value.

Under `{typedInput: true}`, three families build a different output: a statically typed decode from the wire
type `W_<id>` to `T_<id>`. Parse (clone and compact strategies), restoreFromJsonClone and compactFromJson do it with
a second, hand-written walk, entered from the top of their `EmitVisitor`:

- `if ctx.TypedInput() { return emitTypedWire...(...) }` sits before the switch: a second dispatch, which the
  umbrella's rule forbids (a different output is its own walk, picked by the walker, never by the visitor).
- The typed walks (`emitTypedWireParseKind`, `emitTypedWireRestore`) end in a `default:` instead of listing every
  kind, and are not named `...Visitor`.
- They drive the walker's stack by hand: three sites push and pop frames, one rewrites the top frame's `Vλl`, the
  walker's `Vλl` and the `typedInput` flag in place, then restores them.
- Typed parse children skip the gates `compileNode` runs (step 5).

This todo makes the two typed walks visitors, lets `Walker.dispatch` pick them, and keeps every stack edit inside
`tf/walker.go`. Same output byte for byte, unless step 5's experiment is kept.

## Plan

Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from `1272c62`,
before the two preconditions merged: confirm each before editing. Each numbered step is its own commit; run the
gate (below) after each one.

### 1. Rename the typed-wire walks (pure rename commit)

- `emitTypedWireParseKind` (`tf/typed_wire.go:550`) becomes `typedWireParseVisitor`.
- `emitTypedWireRestore` (`tf/typed_wire.go:187`) becomes `typedWireRestoreVisitor`.
- Callers include `tf/typed_wire_test.go:20,142,150,161`, `tf/typed_wire_union.go:271`, `tf/json_restore_clone.go:61`
  and `tf/json_compact_restore.go:61`.

### 2. Typed visitors list every kind

Each formerly-defaulted kind gets its own case returning exactly what the `default` returned; then
`panic("unreachable")` after the switch.

- Parse (`default:` `tf/typed_wire.go:629`): Never, Symbol, Regexp, Method, Function, Parameter, Promise,
  TypeParameter, EnumMember, Rest, MethodSignature, Infer, CallSignature: `("", "", false)`.
- Restore (`default:` `:258`): the same 13 plus IndexSignature: `CodeNS`.
- Both also get `case reflection.KindRef:` with the old answer. `TestTypedWire_KindCoverage`
  (`tf/typed_wire_test.go:21`) calls both directly with an unresolved ref; through the walker no ref arrives.

### 3. The walker picks the typed walk

- `FamilyOptions` gains `TypedWire typedWireWalk`: `typedWireNone`, `typedWireParse` (rows parseClone,
  parseCloneStrict, parseCloneUnionKeys, parseCompact, parseCompactUnionKeys) or `typedWireRestore` (rows
  restoreFromJsonClone, compactFromJson). The parseMutate rows stay `typedWireNone`, matching today's
  `strategy != parseStrategyMutate` test.
- `Walker.dispatch` (`tf/walker.go:702-706`): when `w.TypedInput()` and the option is set, run
  `emitTypedWireParse` (the adapter at `tf/typed_wire.go:442`, which wraps `(prologue, expr, ok)` as an `RTCode`)
  or `typedWireRestoreVisitor(rt, emitCtx, emitCtx.Vλl)`; otherwise `EmitVisitor` then `AfterVisit`.
- Delete the pre-switch tests: `tf/parse.go:82` (`ctx.TypedInput() && strategy != mutate`),
  `tf/json_restore_clone.go:60`, `tf/json_compact_restore.go:60`.

### 4. Stack pokes move into the walker

Two `Walker` methods in `tf/walker.go`, the only code outside `compileNode` that touches `Stack`:

- `visitChildFrame(resolved, visit func())`: push, visit, pop. It replaces the hand-driven push / pop in
  `compileTypedWireParseChild` (`tf/typed_wire.go:472-480`, its depend and root-recursion check kept inside),
  `emitTypedWireUnionParseArms` (`tf/typed_wire_union.go:134-136`) and `typedObjectRestoreArms` (`:270-272`).
- `visitUntyped(local string, emit func() RTCode) RTCode`: saves and restores `w.Vλl`, the top frame's `Vλl` and
  the `typedInput` variant flag. It replaces the edits in `emitTypedWireLooseFallback`
  (`tf/typed_wire.go:135-162`). Clearing the flag is what routes the subtree back to the untyped `EmitVisitor`
  through step 3, as the deleted check did before.

### 5. The risk: typed parse children skip the walker's gates

`compileTypedWireParseChild` reaches a child without `compileNode` (`tf/walker.go:585`), so it skips the
`IsUnsupported` short-circuit, `refusesAllSkipped` (`:622`) and the `UnsupportedLeaf` latch. A child that fails
returns `ok=false` up to the root frame, which latches the root, not the leaf, as the unsupported node: the
alwaysThrow message names the root's kind. Routing the child through full `compileNode` is not an option: it wraps
results as `RTCode` and hoists statement bodies into context functions (`handleCodeInterpolation`), where the
typed walk inlines `(prologue, expr)`, which changes output everywhere.

Steps 1-4 keep today's behaviour exactly. Then, as its own last commit, add the three gates (not the hoisting)
in `compileTypedWireParseChild` around its `visitChildFrame` call, and let the gate decide:

- Gate empty and Go tests green: keep the commit.
- Any diff: drop the commit, ship steps 1-4, and file the diff as a `fix` todo (`create-todo`, guidelines) naming
  the first differing entry. It is a behaviour change with its own review, not part of a refactor.

### The gate (every step)

- Build base and branch: `go build -buildvcs=false -o <bin> ./cmd/mion` in `ts-go-runtypes`.
- In `packages/run-types`, run each with `<bin> compile --tsconfig tsconfig.json --emit-mode ts
--pattern-sample-count 0 --gen-dir <dir>`, then again with `tsconfig.fixedTuples.json`. `diff -r` must be empty.
  `--pattern-sample-count 0` stops unseeded pattern `mockSamples` re-rolling per build.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green, golden fixtures included (the scriptc typed-input lanes
  exercise these walks).

## Tests

No new tests: the gate is the test, and new row tests come with the visitor contract test todo.

- `TestTypedWire_KindCoverage` (`tf/typed_wire_test.go:21`) and the tests at `:157` and `:167` call the renamed
  visitors (step 1); their rows, the `KindRef` row included, keep running unchanged.
- `newTypedWireTestWalker` (`tf/typed_wire_test.go:11`) builds walkers straight from an emitter: it sets the
  walker's `FamilyOptions.TypedWire` for the family under test, so tests reaching the typed walk through the
  walker still do.

## Docs

None, because no site page or example changes. Comments on the typed-wire functions and the deleted pre-switch
checks are rewritten in the step that changes them.

## Out of scope

- Adding the gates to the typed child if the gate shows a diff: its own fix todo (step 5).
- `FamilyTag` string compares in the typed-wire code (`tf/typed_wire.go:62,84,92`, `tf/json_restore_clone.go:123`,
  `tf/walker.go:814-815`): they pick TS annotations by family identity, not a walk; their own cleanup.
- The untyped family visitors and the other family options: the two precondition PRs.
- `//mion:visitor` labels, the contract test, new `_EveryKindHasARow` tests: the visitor contract test todo.

## Done when

- The typed walks are `typedWireParseVisitor` and `typedWireRestoreVisitor`: one `switch` over all 36 kinds plus
  `KindRef`, no `default`, `panic("unreachable")` after it.
- No family's `EmitVisitor` tests `TypedInput()` before its switch; `Walker.dispatch` picks the typed walk from
  `FamilyOptions.TypedWire`.
- Only `tf/walker.go` pushes, pops or edits `Walker.Stack`, `Walker.Vλl` or the `typedInput` flag.
- Generated output byte-identical to the base for both tsconfigs at every commit; Go tests green.
- The step 5 decision is recorded in the PR (kept, or dropped with the fix todo's name).
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched).
