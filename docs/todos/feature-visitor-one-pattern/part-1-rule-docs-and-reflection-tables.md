---
type: chore
spec: full-plan
size: medium
status: ready
created: 2026-12-17
---

# Visitor part 1: rule docs and the `reflection` arm tables

## Size

`medium`: one PR in one area (`ts-go-runtypes/pkg/reflection`: 2 source files, 2 test files) plus 3 agent docs.
No new abstraction, no output change: the pattern itself was decided in the umbrella.

## Problem

Part 1 of the umbrella `docs/todos/feature-visitor-one-pattern/feature.md` (read it first: the pattern, the
"Every part" rules and the order live there).

- The rule docs name the wrong pattern. `ts-go-runtypes/AGENTS.md:16-35` says "One switch per walk, one arm per
  kind" but also "An output = its own `typeprint.Generator`, one method per kind" (lines 25-27): the textbook
  method-per-kind visitor the umbrella rules out. Root `AGENTS.md` names no walk pattern at all.
- `reflection` holds the two per-kind function tables: switches that return a function value per kind, which the
  walk then calls. Neither is a visitor, neither is named `...Visitor`, and each has a formerly-defaulted kind.

## Context

Verified at HEAD `481433e`. Nothing under `pkg/reflection`, `AGENTS.md` or `ts-go-runtypes/AGENTS.md` changed since
`5c909a5`, so the umbrella's line numbers hold for this part. Paths below are relative to `ts-go-runtypes/pkg/`
unless rooted.

### How the two tables work today

- `reflection/value_nondata.go`, `ValueNonData` (public, line 7): `valueWalk.value` (line 27) is the front door:
  `deref` a ref, nil → `Data`, `onStack` cycle guard (a cycle reads as `Data`, counted in `cycleReads`), `done`
  memo kept only when no cycle guess fed the verdict. It then calls `arm, _ := valueNonDataArm(node.Kind)` (line 41)
  and `arm(walk, node)`.
- `valueNonDataArm` (lines 50-73) returns one of `valueOfUnion`, `valueOfArray`, `valueOfTuple`, `valueOfClass`,
  `valueOfObject`, `valueOfLeaf` (= `NonDataOf(node, walk.resolve)`), `valueOfData` (= `Data`). All 36 kinds of
  `reflection/runtype.go:15-54` are listed. Unlisted → `return valueOfData, false`.
- `reflection/nondata_positions.go`, `NonDataPositions` (public, line 33): `visit` (line 103) resolves, calls
  `NonDataOf` and reports a non-data value position (never descends into it), else `visitChildren`.
  `visitChildren` (line 118) is the front door: nil check, `descend, _ := nonDataPositionArm(node.Kind)`, nil
  `descend` (a leaf) returns BEFORE the cycle/memo bookkeeping, `node.ID == ""` descends directly, else `onPath`
  guard, `walked` memo by `(id, min(level, depth))` with hit ranges feeding `MorePaths`.
- `nonDataPositionArm` (lines 148-179) returns `visitProperty`, `visitMethod`, `visitIndexSignature`,
  `visitTupleSlot`, `visitClass`, `visitMembers`, `visitUnionArms`, `visitIntersection`, `visitArrayItem`,
  `visitTupleSlots`, or `nil` for the 23 leaf kinds. All 36 kinds listed. Unlisted → `return nil, false`.
- Callers outside `reflection` use only the public entries (`ValueNonData`, `NonDataPositions`, `AllSkippedParts`):
  `tf/union_strip.go`, `tf/diag_codes.go`, `tf/module.go`, `tf/walker.go`, `typeprint/shape.go`,
  `compiler/resolver/only_data_types.go`. Their signatures do not change. Only the two `_test.go` files name the
  table functions.
- `ValueNonData` feeds generated code (strip checks, noop and compat shortcuts, wire `NotSupported`).
  `NonDataPositions` feeds the `data-only-types-non-data` diagnostic text (`compiler/resolver/only_data_types.go:29`).

### What stays as it is (not walks, not renamed)

A switch over a few kinds that is not a walk stays, and its name does not end in `Visitor` (umbrella rule):

- `NonDataOf` (`reflection/nondata.go:25`), `FamilyOf` (`reflection/family.go:26`), `MustValidateJson`
  (`reflection/must_validate_json.go:19`): per-node classifiers with a fall-through answer.
- `valueWalk.skippedMembers` (`value_nondata.go:161`, `switch member.Kind` with `default: continue`): a member filter
  over 6 member kinds inside `valueOfClass` / `valueOfObject`.
- `valueOfClass` / `visitClass` `switch node.SubKind`: a subkind switch inside one case.
- `AllSkippedParts` (`node.Kind == KindUnion`), `WalkGraph` / `WalkGraphResolved` (`reflection/walk.go`, kind-blind).

### Decisions taken in this plan (each with its reason)

- **Visitor names**: `valueNonDataArm` → `valueNonDataVisitor`, `nonDataPositionArm` → `nonDataPositionVisitor`.
  Both become methods on their walk (`func (walk *valueWalk) valueNonDataVisitor(node *RunType) NonData`,
  `func (walk *nonDataWalk) nonDataPositionVisitor(node *RunType, path string, level int)`), called from the front
  door where the table was called. Each front door stays exactly as it is: it already resolves refs and guards
  cycles.
- **Inline trivial kinds, keep named functions for the rest** (umbrella: "a trivial kind answers inline; a
  non-trivial one calls a named function"). Inlined, then deleted: `valueOfData` (`return Data`), `valueOfLeaf`
  (`return NonDataOf(node, walk.resolve)`), `valueOfArray` (`return walk.slot(node.Child)`), `visitArrayItem`
  (`walk.visit(node.Child, path+"[]", level+1)`), `visitTupleSlot` (`walk.visit(node.Child, path, level+1)`), the
  `nil` leaf rows (`return`). Kept, as free functions with today's signatures (no churn): `valueOfUnion`,
  `valueOfTuple`, `valueOfClass`, `valueOfObject`, `visitProperty`, `visitMethod`, `visitIndexSignature`,
  `visitClass`, `visitMembers`, `visitUnionArms`, `visitIntersection`, `visitTupleSlots`.
- **Leaves now pass through `visitChildren`'s bookkeeping.** Today a leaf returns before the `onPath` / `walked`
  bookkeeping because `descend == nil` is known first. Keeping that early return needs a kind test before the
  switch, which the umbrella forbids ("never a second kind dispatch before the switch"). With the visitor, a leaf
  with an `ID` gets an `onPath` set/delete and an empty `walked` hit range. Output-neutral: an empty range adds no
  `MorePaths`, and a leaf never recurses. Cost: a few map operations per leaf, only on `DataOnly` sites. Rejected:
  a closure-per-case `enter(...)` helper (allocates, and is a table again in disguise).
- **`visit` keeps calling `NonDataOf` before `visitChildren`.** It is the walk's stop rule (a non-data value
  position is reported, never entered), read from the one shared "is it data?" classifier
  (`reflection/AGENTS.md`, "'Is it data?' is decided once"), not a helper that re-tests kinds to pick an arm.
  Moving it into each case would copy `NonDataOf`'s kind list into the visitor. Open for the owner (see below).
- **Formerly-defaulted kinds** (umbrella "Every part" rule), each its own `case` returning exactly what the
  default returned, then `panic("unreachable")` after the switch:

  | Visitor | Kind | Default answer kept |
  | --- | --- | --- |
  | `valueNonDataVisitor` | `KindRef` (an unresolved ref: `resolve` nil or missed) | `return Data` |
  | `nonDataPositionVisitor` | `KindRef` (unreachable today: every caller resolves first) | `return` (no descent) |

  An int outside the enum (never produced by the resolver) answered `Data` / no descent before and panics now.
  The byte-identical gate and `go test` prove no such kind reaches either walk.

### Rule-doc text decided in the umbrella (quote, do not reword the meaning)

- "In this repo a visitor is one function with one big `switch` on the kind, simple kinds handled inside the
  `case`. It is never an interface with one method per kind (the textbook visitor, today's `Generator`). The rule
  says so in one line, because that textbook meaning is what an agent reaches for first."
- Written "visitor (giant switch)" in the rule, so either word finds it.
- "Every visitor's name ends in `Visitor`." "No other function name ends in `Visitor`."
- "A variant of the same output (strict, bare, fixed tuples) is an option field read inside a `case`. A different
  output is its own walk. Never a type test on the emitter, never a second kind dispatch before the switch."
- "Kind-blind graph questions keep `reflection.WalkGraph` with a callback. A callback that switches on kind becomes
  a visitor." tsgo checker-type and syntax walks "keep `ForEachChild` + one switch" and are not renamed.
- No function name ends in `Visitor` today (verified by grep over `ts-go-runtypes/pkg`, `cmd` and `packages`).
- Examples a doc cites must exist. Verified at HEAD: `emitObjectValidate` (`tf/validate.go:1022`),
  `isObjectLikeKind` (`tf/kinds.go:12`), `typefunctions.Walker` (`tf/walker.go:130`), `typeprint.Print`
  (`typeprint/typeprint.go:174`), `visitTypeUse` (`compiler/apitypes/outside.go:155`), and every test the "Copy one"
  line names. The umbrella's `printUnion` does NOT exist: cite `valueOfUnion` instead.

### Doc limits

- Agent docs: max 100 lines, max 120 chars per line (`node scripts/ci/check-tree.mjs`, `AGENT_DOC_MAX_*`).
  `ts-go-runtypes/AGENTS.md` is at 99 lines, root `AGENTS.md` at 90, `reflection/AGENTS.md` at 62.
- No em or en dashes in agent docs. No doc names a `docs/todos/` or `docs/done/` file.

No owner conversation behind this part beyond the umbrella's decisions.

## Plan

Branch from `origin/main`. Commits in this order, each Conventional, each green on
`go -C ts-go-runtypes test ./pkg/reflection/...`.

1. **Rename only** (`refactor(reflection): name the two kind tables ...Visitor`). `valueNonDataArm` →
   `valueNonDataVisitor`, `nonDataPositionArm` → `nonDataPositionVisitor`, at every use: `value_nondata.go:41,50-51`,
   `nondata_positions.go:122,148,150`, `value_nondata_test.go:52-53`, `nondata_positions_test.go:10-11,36` (the
   identifier inside test error strings too). No other change in this commit, bodies and signatures untouched.
2. **`valueNonDataVisitor` answers per case** (`refactor(reflection): ValueNonData walks through one switch`).
   - Method `func (walk *valueWalk) valueNonDataVisitor(node *RunType) NonData`, body one `switch node.Kind` with
     the same 36 kinds grouped as today, plus `case KindRef: return Data`, no `default`, `panic("unreachable")`.
   - Cases: `KindUnion` → `valueOfUnion(walk, node)`; `KindArray` → `walk.slot(node.Child)`; `KindTuple` →
     `valueOfTuple(walk, node)`; `KindClass` → `valueOfClass(walk, node)`; `KindObjectLiteral` →
     `valueOfObject(walk, node)`; the 10 leaf kinds → `NonDataOf(node, walk.resolve)`; the 21 data kinds →
     `Data`. Keep the comment on the data group ("An intersection reaches the emitters merged; ...").
   - `value` (line 41-42) becomes `verdict := walk.valueNonDataVisitor(node)`. Delete `valueOfData`,
     `valueOfLeaf`, `valueOfArray`. Replace the line-50 comment with one line naming the row test.
   - Test reach, same commit (see Tests).
3. **`nonDataPositionVisitor` answers per case** (`refactor(reflection): NonDataPositions walks through one
   switch`).
   - Method `func (walk *nonDataWalk) nonDataPositionVisitor(node *RunType, path string, level int)`, one
     `switch node.Kind`: the 13 descending kinds call today's functions (`KindArray` and `KindTupleMember, KindRest`
     inlined as above), the 23 leaf kinds plus `KindRef` → `return`, `panic("unreachable")` after.
   - `visitChildren`: drop the `descend` lookup and its nil early return (lines 122-125); both `descend(...)` calls
     (lines 127, 142) become `walk.nonDataPositionVisitor(node, path, level)`. Rest unchanged. Delete
     `visitArrayItem`, `visitTupleSlot`. Keep the line-148/149 comment's second line ("Slots follow DataOnly, not
     EachRefSlot: ...") on the visitor.
   - Test reach, same commit (see Tests).
4. **Rule docs** (`docs(agents): one walk pattern, the visitor (giant switch)`). See Docs for the text.
5. Gates (below), then the simplify-docs commit, then the simplify-comments commit (`implement-todo` runs both).

### Byte-identical gate

Exactly as the umbrella's "Every part" bullet: build base (`origin/main` at the branch point) and branch binaries
with `go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`; in `packages/run-types` run each with
`<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, then again with
`tsconfig.fixedTuples.json`; `diff -r` of each pair is empty. `NonDataPositions` only reaches diagnostic text, which
the gen dir does not hold: its gate is the Go and JS test suites below.

## Tests

No new row test (umbrella). Every existing row keeps running; only how two tests reach the walk changes.

- `reflection/value_nondata_test.go:46` `TestValueNonData_EveryKindHasARow`: the `valueNonDataArm(kind)` ok
  check (lines 52-54) goes. The per-row `ValueNonData(row.node, nil)` call (line 60) runs inside a small
  `recover` helper: a panic reports `kind %d has no case in valueNonDataVisitor`. Every row's root has the row's
  kind (`valueRows`, lines 9-43), so the row call reaches that kind's case. Rows, loop and verdict check unchanged.
- `reflection/nondata_positions_test.go:8` `TestNonDataPositions_EveryKindHasARow`: per kind `< NumKinds`, call
  `NonDataPositions(&RunType{Kind: kind}, nil, 0)` inside the same kind of `recover` helper; a panic reports
  `kind %d has no case in nonDataPositionVisitor`. (A bare node is safe in every case: nil slots end at `visit`'s
  nil check, `SubKind` 0 is `SubKindNone`.)
- `reflection/nondata_positions_test.go:18` `TestNonDataPositions_EveryArmReports`: today it reads `descend == nil`
  to tell a leaf from a descender. Replace with a probe node per kind whose every slot holds a function:
  `{Kind: kind, Name: "f", Index: {Kind: KindString}, Child: fn(), Children: [fn(), {Kind: KindTupleMember, Child:
  fn()}, prop("g", fn())]}`. A kind descends iff its probe reports a position (checked by hand: all 13 descending
  kinds report, a leaf reports nothing since it never reads a slot). Keep all three errors with that test:
  `hasRow && !descends` → "is a leaf but has a row here"; `!hasRow && descends` → "descends but has no row here";
  `hasRow && len(inBudget(root, nil)) != 1` → "want one position". The `parents` map (13 rows) is unchanged.
- Break one case on purpose in each visitor (drop a kind from its `case` list), watch the matching test fail with
  the new message, restore.
- Must stay green unchanged: the other row tests the umbrella lists (`tf/nondata_agreement_test.go:133` reads
  `ValueNonData` through every family), `reflection/value_nondata_test.go` `TestValueNonData`,
  `compiler/resolver/only_data_types_test.go`, `data_only_depth_test.go`, `dataonly_test.go`,
  `TestNestedDiagCorpus` (pin `NonDataPositions` paths, `MorePaths` and past-depth lists).
- Full gate: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` (golden fixtures included), the byte-identical gate,
  `pnpm run lint`, then `pnpm test` on a bootstrapped host (JS `DataOnly` diagnostics read `NonDataPositions`).

## Docs

Agent docs only, no website page, no CHANGELOG entry (internal refactor). Each stays within 100 lines and 120 chars
(`node scripts/ci/check-tree.mjs` clean).

- `ts-go-runtypes/AGENTS.md:16-35`: rewrite the section in at most its current 20 lines (file at 99 of 100).
  Draft, implementer tightens to fit:

  ```markdown
  ## ⚠️ Every walk over kinds is a visitor (giant switch), and a test proves it reaches every node

  - Visitor = ONE function named `...Visitor`, its body one `switch` on the kind: every kind, no `default`,
    `panic("unreachable")` after it. Never an interface with one method per kind (the textbook visitor).
  - Trivial kind → answered inside its `case`. Other kinds → a named fn, TS-style: `emitObjectValidate`,
    `valueOfUnion`. Return type free per walk. Model: `valueNonDataVisitor` (pkg/reflection/value_nondata.go).
  - Only a visitor's name ends in `Visitor`. A few-kinds switch that is no walk (`isObjectLikeKind`) stays as is.
  - Each node enters through the walk's front door (resolves refs, guards cycles): `typefunctions.Walker` (code
    families), `typeprint.Print` (printers). Never a second kind dispatch before the switch.
  - Same output, a variant (strict, bare, fixed tuples) → an option field read inside a `case`. Another output →
    its own visitor. Never a type test on the emitter, never a nil-field check.
  - Kind-blind graph question → `reflection.WalkGraph` / `EachRefSlot` callback; one switching on kind = a visitor.
    Never a hand-picked `range node.Children`: [walk rule](pkg/reflection/AGENTS.md).
  - tsgo checker-type + syntax walks: `ForEachChild` + one switch, no `Visitor` name. Model: `visitTypeUse`.
  - (keep the "Coverage test per walk", "Copy one" and "Break one row" bullets as they are)
  ```

  Gone: "An output = its own `typeprint.Generator`, one method per kind", "never an embedded generator", "A render
  option the generator shares with its encoder ... stays a field of it" (covered by the option-field line), and the
  "Pattern = TypeScript's own" line if space runs out.
- Root `AGENTS.md`: one bullet in "Where things live", after the "Code style + comments" bullet, at most 2 lines:
  "Walk over kinds, Go or TS = a visitor (giant switch): one `...Visitor` fn, one `switch` on the kind, every kind,
  no `default`. Never one method per kind. [Rule](ts-go-runtypes/AGENTS.md#<section anchor>)." Check the anchor
  the way the existing `#marker-test-coverage-rule` link resolves.
- `ts-go-runtypes/pkg/reflection/AGENTS.md`:
  - line 18: "Three exceptions, each mirroring per-kind arms elsewhere, so each stays per-kind:" → each is a
    visitor because it mirrors per-kind cases elsewhere.
  - lines 21 and 23: "Its arm test runs every row." → "Its row test runs every kind." and name the visitor
    (`nonDataPositionVisitor`, `valueNonDataVisitor`).
  - "One walk per side": add "A `WalkGraph` callback that switches on kind is a visitor instead."
- Sweep: no agent doc describes a visitor as a method-per-kind interface or a `Generator` after this commit.
  `rg -n "Generator|one method per kind|method-per-kind" -g '*.md' .agents .claude ts-go-runtypes packages/*/AGENTS.md
  AGENTS.md` (outside `third_party/`) finds only unrelated hits (mock generators, codegen READMEs). Verified at
  HEAD: `ts-go-runtypes/AGENTS.md:25-27` is the only one.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor with no new behavior; the byte-identical gate is the oracle.

## Out of scope

- The shared check front door (the small `reflection` helper), its name in the rule doc's front-door line, the
  typefunctions check walks and the kind-aware noop + compat predicates `reflection/AGENTS.md:19` names: part 2.
  Part 2 also decides whether `valueWalk.value` and `nonDataWalk.visitChildren` move onto its helper; this part
  keeps both front doors as they are.
- Every code family's `Emit` → `EmitVisitor`, emitter type tests → family options, typed-wire parse and restore as
  their own visitors: part 3.
- Removing `typeprint.Generator` (the code; this part only drops it from the docs), `convert` (`DeclPrinter`,
  `expandClassDecl`), `schemadoc`, `jsonsize`: part 4.
- TS walks, fuzz oracles and copied helpers, the TS idiom that makes a missing kind fail typecheck and its line
  in the rule docs, and the "giant switch" wording in `docs/FUZZING.md` / `packages/run-types/test/fuzz/README.md`:
  part 5.
- `//mion:visitor` labels, the contract test, new `..._EveryKindHasARow` tests (a `KindRef` row included): the
  visitor contract test the umbrella's `## Problem` names, after this feature.
- tsgo checker-type and syntax walks (`apitypes`, `marker`, `typeid`, serializer, purity): umbrella out of scope.
- `NonDataOf`, `FamilyOf`, `MustValidateJson`, `skippedMembers`' member filter, the `SubKind` switches: not walks,
  they stay (Context, "What stays as it is").

## Done when

- `valueNonDataVisitor` and `nonDataPositionVisitor` are each one `switch` over all 36 kinds plus `KindRef`, no
  `default`, `panic("unreachable")` after; no function in `reflection` returns a per-kind function value; the
  rename landed as its own commit.
- `TestValueNonData_EveryKindHasARow`, `TestNonDataPositions_EveryKindHasARow` and
  `TestNonDataPositions_EveryArmReports` keep every row and fail on a dropped case (checked by hand once).
- Byte-identical gate empty for both tsconfigs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`
  and `pnpm test` green on a bootstrapped host.
- Root `AGENTS.md` and `ts-go-runtypes/AGENTS.md` name one pattern, the visitor (giant switch), with the
  one-line "never an interface with one method per kind"; no agent doc names `typeprint.Generator` as the pattern;
  `node scripts/ci/check-tree.mjs` clean.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Open question for the owner

- `nonDataWalk.visit` calls `NonDataOf` before entering the visitor (Context, decisions). Keep it as the walk's
  stop rule (recommended: it reads the one shared classifier, picks no arm), or fold the check into each case?
