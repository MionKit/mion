---
type: chore
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Check walks: the last four onto the shared front door

## Size

`complex`: changes a shared abstraction (`reflection.CheckWalk`) or adds a second way to enter a check walk, in
`cachegen/typefunctions`, `convert` + `reflection`, with generated output byte-identical. The owner picks the
approach first.

Final: as sized. The shared helper did not change; three walks moved onto it, with three behaviour commits.

## Intent

Every check walk should enter a node the same way. Part 2 of the umbrella "Visitor (the giant switch): one pattern
for every type walk" adds `reflection.CheckWalk` (the check front door) and moves 13 check walks onto it, but
leaves three on their own cycle guard; its part 4 leaves a fourth. Find the best way to bring those four onto the
shared pattern, recommend it, and after the owner decides, move them.

Blocked until parts 2 and 4 of that umbrella have merged: the four walks are then named `jsonKindsVisitor`,
`childPositionVisitor`, `baseShapeKeyVisitor` (part 2) and `eagerTupleSlotVisitor` (part 4), and `CheckWalk`
exists.

## Context

- Owner decision (umbrella planning, 2026-12-17), in the owner's words: "Leave them but open a guidelines todo
  about best way to move into the common pattern, or if the walker should be copies of the shared one etc. So
  ideally everything should follow same pattern. But first leave them out." This is that todo. No prior
  discussion of the answer itself.
- `CheckWalk[T]` as part 2 plans it (`reflection/checkwalk.go`; confirm against what merged): fields `Resolve`,
  `Visitor func(*RunType) T`, optional `Known` pre-answer, `OnNil`, `OnReentry`, `KeepSeen` (path guard or
  visited-ever), a seen set keyed by node `ID` (an ID-less node is never guarded). `Visit` order: resolve a
  `KindRef` → nil gives `OnNil` → `Known` → guard → `Visitor`. `Visitor` and `Known` are bound once as method
  values of the walk's state struct, never a closure per node (the noop predicates run on every dispatch-gate
  decision, so a per-node allocation shows as a slowdown).
- Why each of the four stayed out (the parts' reasons; line numbers at HEAD `ab2f061`, `tf/` =
  `ts-go-runtypes/pkg/cachegen/typefunctions/`):
  - `jsonKindsVisitor` (`tf/wire_model.go:144`): switches on `wireShapeOf(rt, ctx)` (13 wire shapes), not on the kind;
    takes a `form` per call; has no cycle guard. It resolves the ref itself, and a union met again inside its own
    layout reads the assumed kinds from `ctx.unionKindsInProgress` (the fixpoint of `buildFlatLayoutForm`,
    `tf/union_flat_layout.go:137-145`), memoized in `ctx.walker.unionKinds`.
  - `(*circSkeletonBuilder).childPositionVisitor` (`tf/circular_skeleton.go:141`): void, one level only, yields
    each child position (path segments + child) to a callback. The walk and its guard live in the caller,
    `computeEdges` (`:107`): resolve, stop at a circular node, prune with `leadsToCircular` (`:241`), an `onPath`
    path guard keyed by ID, and a path of segments carried per call.
  - `baseShapeKeyVisitor` (`tf/parse_union_group.go:45`, entry `baseShapeKey` `:41`): carries `compactMode` and
    `isRoot` per call (children get `isRoot` false), refuses a node before the guard (`NotSupported`,
    `IsCircular`, an override hash, pattern props), and keys its path guard by pointer
    (`map[*reflection.RunType]bool`); re-entry answers `("", false)`. Part 2 rejected an ID key as a behaviour
    question, not a move.
  - `selfLandsInEagerTupleSlot` (`ts-go-runtypes/pkg/convert/print.go:542`, becomes `eagerTupleSlotVisitor` in
    part 4): a yes/no walk ("does the root reach itself through a tuple slot?") with a `crossedTuple` flag per
    call. Its seen set keys the node together with that flag (`ID` + `"!"` once inside a tuple), so a node first
    reached outside a tuple slot stays walkable inside one; it derefs through `ctx.walk.Deref` and answers true
    on reaching `RootID` with the flag set.
- Part 2 also rejected a pointer key inside `CheckWalk` (ten walks key by ID, and `acceptsNull` gives the same
  answers under an ID key).
- Related, also left off `CheckWalk` by the umbrella's parts 1 and 2: the `reflection` front doors
  `valueWalk.value` (its `onStack` cycle reads decide whether a verdict may be memoized) and
  `nonDataWalk.visitChildren` (memo keyed by `(id, level)`, feeds `MorePaths`). Assess whether the same answer
  fits them; the owner decides if they join this PR.
- Options to weigh (none decided):
  - Extend `CheckWalk`: per-call arguments (a second type parameter, or state fields the case sets around a
    recursive call), a pointer-keyed guard option, a non-`ID` key.
  - Copies of the shared shape: each walk keeps a small front door of its own, written in the same order and
    named the same way as `CheckWalk.Visit`, so a reader sees one pattern even where one type does not fit.
  - Another way: for example, treat `childPositionVisitor` as a child enumerator (not a walk) and put
    `computeEdges` behind the front door; or show `jsonKindsVisitor` needs no guard and only a shared resolve step.

## Todo check (against `3d1b064`)

- Since the todo: part 4 lifted the eager walk (`763fa73`, `ee83fdc`), part 2 listed every kind in the one-node
  helpers (`c4a1ac4`). `CheckWalk` and its 13 callers match the Context above.
- Lines now: `jsonKindsVisitor` `tf/wire_model.go:148`, fixpoint `tf/union_flat_layout.go:135-160`,
  `leadsToCircular` `tf/circular_skeleton.go:256`, `selfLandsInEagerTupleSlot` `convert/print.go:530` (front door
  `eagerTupleWalk.visit` `:541`).
- Part 6's todo hands a fifth own-guard walk here, `recordAliasWouldCycle` (`typeprint/shape.go:209`).
- Probe (throwaway counters, every Go test plus both corpus compiles): no old guard of the four walks ever fires,
  no ID-less node reaches them, `jsonKindsVisitor` never unwraps a member twice. Every cycle holds an `IsCircular`
  node, which `baseShapeKey` refuses and `computeEdges` stops at before their guards.

## Owner decisions (plan review, 2026-12-18)

- Option A: `CheckWalk` unchanged. `baseShapeKey`, the eager tuple walk (one `CheckWalk` per side of a tuple slot)
  and the circular skeleton edges move onto it. `jsonKindsVisitor` is the named exception: no guard; recursion ends
  in `unionKindsInProgress`.
- The ID key for `baseShapeKey`, and "an ID-less node is never guarded" for the eager walk and the circular
  skeleton path guard, each land in their own commit with a hand-built-graph test.
- `recordAliasWouldCycle`: part 6 builds it straight onto `CheckWalk[bool]`.
- `valueWalk.value` and `nonDataWalk.visitChildren` stay off `CheckWalk`: `value` decides from its cycle hits
  whether a verdict may be memoized, `visitChildren` memoizes by `(id, level)` and builds paths.

## Direction

- Re-read the four walks and `CheckWalk` as merged. For each, list what its own door does that `CheckWalk` does
  not (per-call args, key, refusals, fixpoint reads) and whether moving it can change an answer.
- Recommend one approach per walk (the same for all four is the aim) with its cost: changes to `CheckWalk`'s
  other 13 callers, allocations per node, behaviour risk. The owner decides in the plan review.
- Then move them. A behaviour change (an ID key for `baseShapeKeyVisitor`, a flag-free key for
  `eagerTupleSlotVisitor`) is never hidden in the move: it gets
  its own commit and test, or the owner rules it out.
- The implementer plans the details.

## Docs

Agent docs only, no site page (the walk pattern is internal): the front-door line of the visitor rule in
`ts-go-runtypes/AGENTS.md` and the `CheckWalk` line in `ts-go-runtypes/pkg/reflection/AGENTS.md`, if the shape or
the list of front doors changes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The owner picked an approach from the recommendation, and the four walks follow it; no check walk keeps a
  private guard the pattern does not name.
- Generated output byte-identical on `tsconfig.json` and `tsconfig.fixedTuples.json` (the umbrella's gate), unless
  the owner approved a behaviour change with its own commit and test; compile wall time not slower.
- Every row test of the four walks keeps its rows; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`,
  `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: Option A (approved 2026-12-18)

- `CheckWalk` unchanged; its 13 callers untouched.
- `baseShapeKey` → `CheckWalk[string]` ("" = not groupable; every groupable key is non-empty). Refusals are
  `Known`. `walk.root` is set only when `isRoot`, after resolving, and a slot order sorts when `rt == walk.root`:
  no descendant can equal the root, since reaching it again is a cycle and a cycle's `IsCircular` node is refused.
  The ID key lands first in its own commit (`TestBaseShapeKey_PathGuardKeysByID`).
- Eager tuple walk → two `CheckWalk[bool]`, `outside` and `inside` a tuple slot (today's `ID + "!"` key is two seen
  sets). `Resolve` = `ctx.walk.Deref`, both `KeepSeen`, the root check is `Known` on the inside walk only. "An
  ID-less node is never guarded" lands first in its own commit
  (`TestSelfLandsInEagerTupleSlot_IDLessNodesAreNeverGuarded`).
- Circular skeleton `computeEdges` → `CheckWalk[struct{}]`: `Known` records the edge at a circular node and prunes
  a node that reaches none; the path is a field saved and restored around each `Visit`; the start node goes through
  the visitor directly, so it is never on the guarded path (as before). `childPositionVisitor` keeps its callback.
  "An ID-less node is never guarded" lands first in its own commit (`TestCircularSkeleton_IDLessNodesAreNeverGuarded`;
  before, an ID-less child under an ID-less ancestor was skipped, found in review).
- `jsonKindsVisitor` stays: no guard; recursion ends in `unionKindsInProgress`.
- Gates per build commit: generated output byte-identical on both tsconfigs; every answer of the four walks logged
  over all Go tests plus both corpus compiles, base vs branch, the same; the new guards (`OnReentry`, ID-less
  visits) counted for the three moved walks.
