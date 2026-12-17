---
type: chore
spec: full-plan
size: medium
status: ready
created: 2026-12-17
---

# Visitor one pattern, part 2: the rule docs and the `reflection` arm tables

Part 2 of the `feature-visitor-one-pattern` umbrella.

## Size

`medium`: one PR, three agent docs plus two files in `pkg/reflection` and their tests. No new abstraction: the
pattern was decided in the umbrella, and the two tables become the first visitors and the models the rule names.

## Problem

The rule in `ts-go-runtypes/AGENTS.md:16-35` still describes the textbook visitor ("An output = its own
`typeprint.Generator`, one method per kind", :25) and "each kind → own fn" (:21), the opposite of the chosen
pattern. Nothing in the root `AGENTS.md` points at the rule, so a TS walk never meets it.

`pkg/reflection` has the 2 per-kind function tables of the umbrella: `nonDataPositionArm(kind) (fn, ok)`
(`nondata_positions.go:148-179`) and `valueNonDataArm(kind) (fn, ok)` (`value_nondata.go:50-73`). Each returns a
function per kind and an `ok` flag that the row tests read; the walk then calls the function. Each falls back past
its `switch` (`return nil, false` / `return valueOfData, false`), which today answers `KindRef` (-1): a leaf / `Data`.

Paths below are relative to `ts-go-runtypes/pkg/`. Lines are from `1272c62`: confirm each before editing.

## Plan

Build order: one commit per step. No pure-rename commit: the table function is replaced by the visitor, not renamed.

### 1. `valueNonDataVisitor` (`reflection/value_nondata.go`)

- Add `newValueWalk(resolve) *valueWalk` and use it in `ValueNonData` (:8) and `AllSkippedParts` (:190), which
  build the same struct inline today.
- Replace `valueNonDataArm` (:50-73) with
  `func valueNonDataVisitor(walk *valueWalk, node *RunType) NonData`, one `switch node.Kind`, same 36 kinds:
  - `KindUnion` / `KindArray` / `KindTuple` / `KindClass` / `KindObjectLiteral` → `return valueOfUnion(walk, node)` etc.
  - the 10 leaf kinds (:63-64) → `return NonDataOf(node, walk.resolve)` inline; delete `valueOfLeaf` (:77).
  - the 21 data kinds (:67-69, keep the intersection / member comment at :66) → `return Data`; delete `valueOfData`.
  - `case KindRef: return Data` (what the fallback gave an unresolved ref when `resolve` is nil).
  - `panic("unreachable")` after the switch, no `default`.
- `value()` (:27-48) stays the front door (deref, cycle read, memo); :41-42 become
  `verdict := valueNonDataVisitor(walk, node)`. Comment :50 names the row test, one line.

### 2. `nonDataPositionsVisitor` (`reflection/nondata_positions.go`)

- Add `newNonDataWalk(refTable, depth) *nonDataWalk` (the literal at :37); `NonDataPositions` keeps its depth
  default (:34-36) and calls it.
- Replace `nonDataPositionArm` (:148-179) with
  `func nonDataPositionsVisitor(walk *nonDataWalk, node *RunType, path string, level int) (descends bool)`:
  - the 13 descending kinds (:152-171) call their `visit*` fn (`visitProperty`, `visitMethod`,
    `visitIndexSignature`, `visitTupleSlot`, `visitClass`, `visitMembers`, `visitUnionArms`, `visitIntersection`,
    `visitArrayItem`, `visitTupleSlots`) then `return true`;
  - the 23 leaf kinds (:172-176) → `return false`; `case KindRef: return false`; `panic("unreachable")` after.
- `visitChildren` (:118-146) keeps the cycle and `walked` bookkeeping as the front door and drops the leaf
  shortcut (:122-125): the `ID == ""` branch (:126-129) and :142 call the visitor, discarding `descends`. A leaf
  now passes the bookkeeping; it adds no hit, so output is unchanged. `descends` exists for the arm test (below).
- Keep the slots comment (:149, DataOnly not `EachRefSlot`) on the visitor.

### 3. Agent docs (after the code, so the models they name exist)

`ts-go-runtypes/AGENTS.md` is 99 lines (limit 100 lines, 120 chars: `scripts/ci/check-tree.mjs:190`). Replace
:16-27 (12 lines) with these 13; keep :28-35 (`WalkGraph` / `EachRefSlot`, coverage test, copy-one list) as is:

```markdown
## ⚠️ Every walk is a visitor (giant switch), and a test proves it reaches every node

A walk visits every node of a `RunType` graph (Go or TS) and answers per kind.

- One function named `...Visitor`, body = one `switch` on the kind: every kind, no `default`, `panic("unreachable")`
  after. TS: `default: { kind satisfies never; throw … }`, so a new kind fails typecheck.
- Trivial kind → answered inside its `case`; any other → one named fn, TS-style (`visitUnionArms`, `valueOfClass`).
  Never an interface with one method per kind (textbook visitor, `typeprint.Generator`). Model: `valueNonDataVisitor`.
- One front door resolves refs + guards cycles, never each `case`: `typefunctions.Walker`, `typeprint.Print`.
- A variant (strict, bare, fixed tuples) = an option field read in a `case`; another output = its own visitor. Never
  a type test on the emitter, a second kind dispatch before the switch, or a nil-field check.
- No `Visitor` name: a small kind switch that walks nothing (`isObjectLikeKind`), checker-type + tsgo syntax walks
  (one switch over tsgo's kinds, model `visitTypeUse` in apitypes).
```

Root `AGENTS.md` (90 lines), "Where things live", after the Go resolver bullet (:77-79):

```markdown
- Walks over `RunType` kinds, Go + TS: the visitor (giant switch), [rule](ts-go-runtypes/AGENTS.md).
  Read before writing or changing a walk.
```

`reflection/AGENTS.md:18-23` (same 6 lines; keep :19, the typefunctions predicates line, unchanged):

```markdown
- Three exceptions are visitors (giant switch, [rule](../../AGENTS.md)), each mirroring per-kind arms elsewhere:
  - kind-aware noop + compat predicates in [cachegen/typefunctions](../cachegen/typefunctions/) (their emitter's arms);
  - `nonDataPositionsVisitor` ([nondata_positions.go](nondata_positions.go)): DataOnly's mapped slots only, never a
    parent interface, type argument, parameter or pattern-keyed value. Its row test runs every kind.
  - `valueNonDataVisitor` ([value_nondata.go](value_nondata.go)): the positions every emitter skips (member, index
    signature, union arm) vs those it cannot (array, tuple, Map and Set items). Its row test runs every kind.
```

Then grep every agent doc (`AGENTS.md`, `CLAUDE.md`, `.agents/**/*.md`) for `Generator`, `method per kind`,
`one arm per kind`, `each kind → own fn`: none may describe a visitor that way (only `ts-go-runtypes/AGENTS.md`
does today). A doc over the limit → compact-agent-docs skill.

## Tests

Same rows, reached through the visitor; no new row (new rows come with the visitor contract test todo).

- `reflection/nondata_positions_test.go:8-14` `TestNonDataPositions_EveryKindHasARow`: per kind, call
  `nonDataPositionsVisitor(newNonDataWalk(nil, DefaultDataOnlyDepth), &RunType{Kind: kind}, "", 0)` under a
  `defer recover()` that reports "kind %d has no case in nonDataPositionsVisitor: say which of its slots hold data".
- `:35-50` `TestNonDataPositions_EveryArmReports`: `descend, _ := nonDataPositionArm(kind)` becomes the same call
  returning `descends`; `descend == nil` becomes `!descends`. Rows unchanged.
- `reflection/value_nondata_test.go:52-54` `TestValueNonData_EveryKindHasARow`: call
  `valueNonDataVisitor(newValueWalk(nil), &RunType{Kind: kind})` under the same recover, message "kind %d has no case
  in valueNonDataVisitor: say how a value of it is read". The `ValueNonData(row.node, nil)` row check stays.
- Break one case on purpose (delete `KindArray` from each visitor), watch both tests fail, restore.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` green (33 callers of `NonDataPositions` / `ValueNonData` /
  `AllSkippedParts` keep their signatures), `gofmt -l` empty, `pnpm run check:tree` green.
- Byte-identical gate (`ValueNonData` feeds every emitter): build base and branch
  `go build -buildvcs=false -o <bin> ./cmd/mion`; in `packages/run-types` run each with
  `<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, again with
  `tsconfig.fixedTuples.json`; `diff -r` empty.

## Docs

Agent docs only, as in Plan step 3: `ts-go-runtypes/AGENTS.md`, root `AGENTS.md`, `pkg/reflection/AGENTS.md`. No
site page: the walk pattern is internal.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- The check-walk front door helper in `reflection` (the umbrella's "one small `reflection` helper for checks"):
  built with the check walks it serves, by the part that moves them, which also adds it to the rule.
- Kind classifiers that walk nothing stay as they are: `NonDataOf` (`nondata.go:26`), `MustValidateJson`
  (`must_validate_json.go:19`), `FamilyOf` (`family.go:26`), the member switch in `skippedMembers`
  (`value_nondata.go:161`, its `default: continue`).
- `WalkGraph`'s doc comment (`walk.go:19-22`, "must stay per-kind"): still true, left as is.
- Every other walk, the `Generator` interface, TS walks: later parts. The rule names the target; code still in the
  old shape until its part lands is expected.
- New row tests, `//mion:visitor` labels: the visitor contract test todo.

## Done when

- `nonDataPositionArm` and `valueNonDataArm` are gone; `nonDataPositionsVisitor` and `valueNonDataVisitor` are one
  `switch` each over all 36 kinds plus `KindRef`, no `default`, `panic("unreachable")` after.
- Both row tests reach their visitor per kind and fail when a case is deleted; no row dropped.
- `ts-go-runtypes/AGENTS.md`, root `AGENTS.md` and `pkg/reflection/AGENTS.md` carry the wording above (or
  tighter); no agent doc describes a visitor as a method-per-kind interface or a `Generator`; `check:tree` green.
- Go tests green, generated output byte-identical (both tsconfigs).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
