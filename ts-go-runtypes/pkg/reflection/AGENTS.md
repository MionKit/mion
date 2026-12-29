# reflection: whole-type rules are walks

Read before writing any rule or check that must hold for a whole type.

## ⚠️ A whole-type rule is a walk, never a look at the root

Root-only rules let a member one object deeper slip through: prototype-named property check,
Map/Set circular-ref skeleton, silent-`any` guards, bare-generic check. These make that bug a failing test.

### One walk per side

- Standalone pass over a `RunType` graph (build rule, "graph contains X" predicate) → `reflection.WalkGraph`
  ([walk.go](walk.go)).
- It resolves refs, guards cycles, descends via `EachRefSlot` → a new `RunType` slot reaches every pass unchanged.
- Checker-side twins: `detectSilentAnyInGraph` (resolver, over `*checker.Type`), `marker.EachWrittenTypeRef`
  (written syntax, follows each reference into the declaration it names).
- Hand-rolled `for _, child := range node.Children` in a new pass = the bug.
- A `WalkGraph` callback that switches on kind is a visitor instead.
- A kind-aware check over a graph is a visitor entered through `CheckWalk` ([checkwalk.go](checkwalk.go)): it resolves
  refs, guards cycles, asks the pre-answers (non-data, memo). Exception: `jsonKindsVisitor` (typefunctions): no guard;
  recursion ends in `unionKindsOf`.
- Four exceptions, each a visitor: the first three mirror per-kind cases elsewhere:
  - kind-aware noop + compat predicates in [cachegen/typefunctions](../cachegen/typefunctions/) (their emitter's
    arms), entered through `CheckWalk`;
  - `NonDataPositions` ([nondata_positions.go](nondata_positions.go)): DataOnly's mapped slots only, never a parent
    interface, type argument, parameter or pattern-keyed value. Its row test runs every kind (`nonDataPositionVisitor`).
  - `ValueNonData` ([value_nondata.go](value_nondata.go)): the positions every emitter skips (member, index
    signature, union arm) vs those it cannot (array, tuple, Map and Set items). Its row test runs every kind
    (`valueNonDataVisitor`).
  - `NoValueIDs` ([no_value.go](no_value.go)): the types no value can exist for (`{a: never}`), found bottom-up over
    all nodes at once: `CheckWalk` reads a loop as an answer, here it may turn later. The mock reads the
    `noValue` mark it puts on a row. Its row test runs every kind (`noValueVisitor`).
  - `NoValueUnderRules` (same file): the same, plus the types whose rules refuse every value. The `mk` family gives it
    the rules (`MockImpossibleIDs`) and marks those rows `impossible`: a mock throws before it draws.
- Their object members go through `objectMembers`: THE member list a codec walks
  (declared children + patternProperties entries as synthetic index signatures).

### The slot list is gated

- `EachRefSlot` ([refslots.go](refslots.go)) = the one enumeration of child-bearing slots.
- `refslots_test.go` fills every `*RunType` / `[]*RunType` field via Go reflection, fails when one is not visited.
  → a new slot cannot go unwired.

### Every diagnostic declares its Scope

- `ScopeRoot`: fires for the root type by design. `ScopeGraph`: anywhere in the type. `ScopeNotSource`: not from a type.
- `Register` panics without it.
- `ScopeGraph` code with an `Example` in its row ([diagnostics](../diagnostics/)) MUST also carry a `NestedExample`:
  same trigger one object deeper.
- `TestDiagExamples_TriggerAtDepth` in [compiler/resolver](../compiler/resolver/) feeds it through the real scan.
- That "same test, one level deeper" twin is the cheapest detector: write it for any new rule, gate or not.

### "Is it data?" is decided once

- `reflection.NonDataOf` ([nondata.go](nondata.go)) = the Go mirror of `DataOnly<T>`.
- `reflection.ValueNonData` = how every emitter treats a whole value, built on `NonDataOf` leaves: a value holding
  non-data deeper inside, an object or union with nothing left to write.
- Strip checks, root codes, JSON noop / compat / safe-to-share shortcuts and the wire `NotSupported` flag all read
  `ValueNonData` via `isStrippedUnionMember` (removeUnknownKeys under JS: `NonDataOf` leaves only).
- Hand-written kind test in an emitter or a shortcut = the bug.
- `nondata_agreement_test.go` in [cachegen/typefunctions](../cachegen/typefunctions/) fails when a kind has no row
  or a family's root disagrees.
- Platform-declared classes + `URL`: [typeid/AGENTS.md](../cachegen/runtype/typeid/AGENTS.md).

### A finding reaches the sites whose FUNCTION calls its entry

- Never the sites whose type merely contains it.
- A walk reports at the sites that named its type. `ReportReachedFindings` walks the entry graph for the rest
  (other families + noop-skipped children included).
- `TestNestedDiagCorpus` in [compiler/resolver](../compiler/resolver/) puts every non-data trigger
  at every position under every family.
- It fails on a silent throw, a silent drop, or a build that disagrees with the dev scan.
- Its `Covers*` gates fail when a family or a non-data kind has no row.
