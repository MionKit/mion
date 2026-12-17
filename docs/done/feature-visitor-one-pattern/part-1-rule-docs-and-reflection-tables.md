---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-17
---

# Visitor part 1: rule docs and the `reflection` arm tables

## Size

`medium`: one PR in one area (`ts-go-runtypes/pkg/reflection`: 5 source files, 2 test files) plus 3 agent docs,
and a one-line loop bound in 8 more Go test files. No new abstraction, no output change: the pattern itself was
decided in the umbrella.

Final: `medium`, as planned (19 files, about +130 / -115 lines; one more loop and 4 dead guards in tests).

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

- `valueWalk.skippedMembers` (`value_nondata.go:161`, `switch member.Kind` with `default: continue`): a member filter
  over 6 member kinds inside `valueOfClass` / `valueOfObject`.
- `valueOfClass` / `visitClass` `switch node.SubKind`: a subkind switch inside one case.
- `AllSkippedParts` (`node.Kind == KindUnion`), `WalkGraph` / `WalkGraphResolved` (`reflection/walk.go`, kind-blind).

### One-node classifiers that list every kind (owner's one-node rule)

Owner decision: a helper that looks at one node and never visits children, whose fallback answers for kinds it
never names, lists every kind (same-answer kinds on shared `case` lines) and keeps its name. All three below
answer unnamed kinds through their fallback, so all three change. Names kept, no `Visitor` suffix, no rename:

| Helper | Fallback today | Kinds it answers for |
| --- | --- | --- |
| `NonDataOf` (`reflection/nondata.go:25`, fallback :53) | `return Data` (3 cases fall through to it) | 24 + `KindRef` |
| `FamilyOf` (`reflection/family.go:26`, fallback :51) | `return FamilyUnknown` | 2 + `KindRef` |
| `MustValidateJson` (`reflection/must_validate_json.go:19`, :39) | `return false` | 32 + `KindRef` |

- `NonDataOf`: `KindLiteral`, `KindClass`, `KindObjectLiteral` each end with `return Data` inside their case. One
  shared case line returns `Data` for `KindAny`, `KindUnknown`, `KindVoid`, `KindObject`, `KindString`,
  `KindNumber`, `KindBoolean`, `KindBigInt`, `KindNull`, `KindUndefined`, `KindTemplateLiteral`, `KindProperty`,
  `KindParameter`, `KindTypeParameter`, `KindEnum`, `KindIntersection`, `KindArray`, `KindTuple`,
  `KindTupleMember`, `KindEnumMember`, `KindRest`, `KindIndexSignature`, `KindPropertySignature`, `KindInfer`,
  `KindRef`. The `nil` check before the switch stays (no node, no kind).
- `FamilyOf`: `case KindRef, KindTypeParameter, KindInfer: return FamilyUnknown` (the doc comment already names
  these three).
- `MustValidateJson`: one shared `return false` line for the other 32 kinds plus `KindRef`; the `nil` check stays.
- Each gets `panic("unreachable")` after the switch. That breaks the 10 test loops that probe `kind < 256` through
  `FamilyOf` to find the known kinds (`FamilyOf` answered `FamilyUnknown` past `NumKinds`, and each loop skipped
  those). Their bound becomes `kind < NumKinds`, the same set of rows (no row exists past `NumKinds`):
  `reflection/value_nondata_test.go:48`, `tf/nondata_agreement_test.go:134`, `tf/wire_model_test.go:31,190`,
  `tf/absent_marker_test.go:99`, `tf/parse_recursive_test.go:365`, `tf/plain_call_gate_test.go:120`,
  `tf/json_wire_type_test.go:317`, `convert/print_coverage_test.go:270`,
  `compiler/resolver/nested_diag_corpus_test.go:421` (re-grep `< 256` before editing).
- No production caller hands these an int outside the enum: kinds come from the resolver, and the enum is
  append-only (`reflection/runtype.go:11`). `schemadoc.SpanKind` reads a wire number but feeds only labels.
- Left as is: `skippedMembers`' member filter (`default: continue`). It runs over an object's member list inside a
  walk, not one node, and its `Property` / `IndexSignature` cases fall through to shared code after the switch, so a
  `panic` after it cannot work.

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
  Moving it into each case would copy `NonDataOf`'s kind list into the visitor. Owner decision (umbrella "Owner
  decisions"): "A front-door pre-answer over the whole subtree (the non-data verdict, a memo) may run before the
  switch: it is not a kind dispatch." The same holds for the `done` memo read in `valueWalk.value`.
- **Formerly-defaulted kinds** (umbrella "Every part" rule), each listed in a `case` returning exactly what the
  default returned, then `panic("unreachable")` after the switch. Owner decision: kinds with the same answer share
  one `case` line. Here each visitor has one such kind:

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
- Owner decisions (umbrella "Owner decisions", 2026-12-17) the rule docs carry:
  - "A front-door pre-answer over the whole subtree (the non-data verdict, a memo) may run before the switch: it
    is not a kind dispatch."
  - "Formerly-defaulted kinds with the same answer share one `case` line."
  - "Root-only families (classSerializerReg, jsonSchema) visit no nodes: a named exception, no switch."
    (`tf/families.go:49,51`; both emitters panic on a dep-call: `class_serializer_reg.go:43`,
    `json_schema_doc.go:78`.)
  - TS form: `default: { kind satisfies never; <today's fallback> }`. "TS walks keep today's runtime fallback";
    throwing instead is its own guidelines todo, not this feature.
  - Bare printing is an option field, not its own printer (already the option-field line).
  - One-node helpers (look at one node, never visit children): if the fallback answers for kinds the helper never
    names, it lists every kind, same-answer kinds on shared `case` lines, and keeps its name (no `Visitor`). A
    plain "is it one of these few kinds?" yes/no stays as it is.
- No function name ends in `Visitor` today (verified by grep over `ts-go-runtypes/pkg`, `cmd` and `packages`).
- Examples a doc cites must exist. Verified at HEAD: `emitObjectValidate` (`tf/validate.go:1022`),
  `isObjectLikeKind` (`tf/kinds.go:12`), `typefunctions.Walker` (`tf/walker.go:130`), `typeprint.Print`
  (`typeprint/typeprint.go:174`), `visitTypeUse` (`compiler/apitypes/outside.go:155`), and every test the "Copy one"
  line names. The umbrella's `printUnion` does NOT exist: cite `valueOfUnion` instead.

### Doc limits

- Agent docs: max 100 lines, max 120 chars per line (`node scripts/ci/check-tree.mjs`, `AGENT_DOC_MAX_*`).
  `ts-go-runtypes/AGENTS.md` is at 99 lines, root `AGENTS.md` at 90, `reflection/AGENTS.md` at 62.
- No em or en dashes in agent docs. No doc names a `docs/todos/` or `docs/done/` file.

### Todo check (2026-12-17)

Range `627896b..2d633f6` (origin/main): no commit touches a named path. Every pointer above holds; no earlier part
merged; owner decisions followed. Re-run: 10 `< 256` loops, same lines; kind counts per classifier match.

Plan review asked for every non-test caller that builds a kind from a number read off disk or the wire. None reaches
`NonDataOf`, `FamilyOf`, `MustValidateJson` or either visitor, so none can hit the new panics:

- `schemadoc.SpanKind` (`schemadoc/leaf.go:299`) and its callers `schemadoc/keywords.go:297`,
  `typeprint/helpers.go:196`: each switches locally over a few kinds, with its own fallback.
- `tf/validate.go:968` (`spanRegexPattern`) and `cachegen/jsonsize/jsonsize.go:285` (`spanKind`): same, local switch.
- No Go code decodes a `RunType` back from JSON: the disk cache stores no `RunType`, `protocol.Request` carries none.

Review found an 11th loop, `tf/wire_model_test.go:141` (`kind < 255`, missed by the `< 256` grep): it ends at
`NumKinds` too. With every loop ending at `NumKinds`, four guards that skipped kinds past it could never fire, so they
went: `reflection/value_nondata_test.go:49`, `tf/wire_model_test.go:32,191`, `tf/plain_call_gate_test.go:121`.

No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions" section.

## Plan

Branch from `origin/main`. Commits in this order, each Conventional, each green on
`go -C ts-go-runtypes test ./pkg/reflection/...`.

1. **Rename only** (`refactor(reflection): name the two kind tables ...Visitor`). `valueNonDataArm` →
   `valueNonDataVisitor`, `nonDataPositionArm` → `nonDataPositionVisitor`, at every use: `value_nondata.go:41,50-51`,
   `nondata_positions.go:122,148,150`, `value_nondata_test.go:52-53`, `nondata_positions_test.go:10-11,36` (the
   identifier inside test error strings too). No other change in this commit, bodies and signatures untouched.
2. **`valueNonDataVisitor` answers per case** (`refactor(reflection): walk value non-data through one switch`).
   - Method `func (walk *valueWalk) valueNonDataVisitor(node *RunType) NonData`, body one `switch node.Kind` with
     the same 36 kinds grouped as today, `KindRef` on the shared `return Data` line, no `default`,
     `panic("unreachable")`.
   - Cases: `KindUnion` → `valueOfUnion(walk, node)`; `KindArray` → `walk.slot(node.Child)`; `KindTuple` →
     `valueOfTuple(walk, node)`; `KindClass` → `valueOfClass(walk, node)`; `KindObjectLiteral` →
     `valueOfObject(walk, node)`; the 10 leaf kinds → `NonDataOf(node, walk.resolve)`; the 21 data kinds →
     `Data`. Keep the comment on the data group ("An intersection reaches the emitters merged; ...").
   - `value` (line 41-42) becomes `verdict := walk.valueNonDataVisitor(node)`. Delete `valueOfData`,
     `valueOfLeaf`, `valueOfArray`. Replace the line-50 comment with one line naming the row test.
   - Test reach, same commit (see Tests).
3. **`nonDataPositionVisitor` answers per case** (`refactor(reflection): walk non-data positions through one
   switch`).
   - Method `func (walk *nonDataWalk) nonDataPositionVisitor(node *RunType, path string, level int)`, one
     `switch node.Kind`: the 13 descending kinds call today's functions (`KindArray` and `KindTupleMember, KindRest`
     inlined as above), the 23 leaf kinds plus `KindRef` share one `return` line (each case ends in `return`: the
     method returns nothing), `panic("unreachable")` after.
   - `visitChildren`: drop the `descend` lookup and its nil early return (lines 122-125); both `descend(...)` calls
     (lines 127, 142) become `walk.nonDataPositionVisitor(node, path, level)`. Rest unchanged. Delete
     `visitArrayItem`, `visitTupleSlot`. Keep the line-148/149 comment's second line ("Slots follow DataOnly, not
     EachRefSlot: ...") on the visitor.
   - Test reach, same commit (see Tests).
4. **Kind loops end at `NumKinds`** (`test: loop kinds up to NumKinds`): the 10 loop bounds of Context, "One-node
   classifiers". No other change; all green before and after.
5. **One-node classifiers list every kind** (`refactor(reflection): list every kind in NonDataOf, FamilyOf and
   MustValidateJson`): the cases of Context, "One-node classifiers", then `panic("unreachable")` after each switch.
6. **Rule docs** (`docs(agents): one walk pattern, the visitor (giant switch)`). See Docs for the text.
7. Gates (below), then the simplify-docs commit, then the simplify-comments commit (`implement-todo` runs both).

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
- One-node classifiers: `TestFamilyOf_EveryDeclaredKind` (`reflection/family_test.go:44`, its `unclassifiedKinds`
  list unchanged) runs `FamilyOf` on every declared kind, and now also `NonDataOf` and `MustValidateJson` on every
  declared kind plus `KindRef`, each inside `panicked`: a dropped case fails with "kind %d has no case in ...". No
  existing test reached `MustValidateJson` on every kind, nor `NonDataOf` on `KindTypeParameter` / `KindInfer`.
  Rows unchanged.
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
  Draft (21 lines with the kept bullets: the file lands at exactly 100), implementer tightens if a line runs past
  120 chars or the file past 100 lines:

  ```markdown
  ## ⚠️ Every walk over kinds is a visitor (giant switch), and a test proves it reaches every node

  - Visitor = ONE function named `...Visitor`, its body one `switch` on the kind: every kind, no `default`,
    `panic("unreachable")` after. Never an interface with one method per kind (the textbook visitor).
  - Trivial kind → inside its `case`; kinds sharing an answer share one `case` line. Others → a named fn, TS-style
    (`emitObjectValidate`, `valueOfUnion`). Model: `valueNonDataVisitor` (pkg/reflection/value_nondata.go).
  - Only a visitor's name ends in `Visitor`. No switch rule: a yes/no "one of these few kinds?" (`isObjectLikeKind`),
    a root-only family visiting no node (classSerializerReg, jsonSchema), tsgo trees (`ForEachChild` + one switch).
  - One-node helper whose fallback answers kinds it never names → lists every kind (shared `case` lines), same name.
  - Each node enters through its front door (resolves refs, guards cycles, may pre-answer the whole subtree, e.g.
    the non-data verdict): `typefunctions.Walker`, `typeprint.Print`. Never a kind dispatch before the switch.
  - A variant (strict, bare, fixed tuples) → an option field read inside a `case`. Another output → its own
    visitor. Never a type test on the emitter, never a nil-field check.
  - Kind-blind graph question → `reflection.WalkGraph` / `EachRefSlot` callback; one switching on kind = a visitor.
    Never a hand-picked `range node.Children`: [walk rule](pkg/reflection/AGENTS.md).
  - (keep the "Coverage test per walk" (2 lines), "Copy one" (3 lines) and "Break one row" bullets as they are)
  ```

  Gone: lines 18-19 ("Any walk over ..." scope line, "Pattern = TypeScript's own"), "An output = its own
  `typeprint.Generator`, one method per kind", "never an embedded generator", "A render option the generator
  shares with its encoder ... stays a field of it" (covered by the option-field line), the `visitTypeUse` model
  (tsgo trees are named in the exception line). The TS form lives in the root bullet (below), not here: this
  file is Go only.
- Root `AGENTS.md`: one bullet in "Where things live", after the "Code style + comments" bullet, at most 4 lines
  (root goes 90 → 94):

  ```markdown
  - Walk over kinds, Go or TS = a visitor (giant switch): one `...Visitor` fn, one `switch` on the kind, every
    kind listed, same-answer kinds on one `case` line. Never one method per kind. Go: no `default`,
    `panic("unreachable")` after. TS: `default: { kind satisfies never; <today's fallback> }`, so a missing kind
    fails typecheck. [Rule](ts-go-runtypes/AGENTS.md#<section anchor>).
  ```

  Check the anchor the way the existing `#marker-test-coverage-rule` link resolves.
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

- The shared check front door (`reflection.CheckWalk`), its name in the rule doc's front-door line, the
  typefunctions check walks and the kind-aware noop + compat predicates `reflection/AGENTS.md:19` names: part 2.
  Part 2 also decides whether `valueWalk.value` and `nonDataWalk.visitChildren` move onto its helper; this part
  keeps both front doors as they are.
- Every code family's `Emit` → `EmitVisitor` and the `EmitConstraints` step (the rule line naming it, if any),
  the root-only families' code: part 3a. Emitter type tests → family options: part 3b. Typed-wire parse and
  restore as their own visitors: part 3c.
- `convert` builders (`DeclPrinter`, `expandClassDecl`), `schemadoc`, `jsonsize`, drizzle walks, the eager tuple
  slot walk: part 4.
- Shipped TS walks (run-types mocking, core, drizzle-orm) and the guide example, each written in the TS form this
  part puts in the rule: part 5a. TS fuzz and test oracles, copied helpers, the "giant switch" wording in
  `docs/FUZZING.md` / `packages/run-types/test/fuzz/README.md`: part 5b.
- Removing `typeprint.Generator` from the code (this part only drops it from the docs), one `PrintVisitor` per
  printer: part 6.
- Throwing instead of the old fallback at TS run time, moving the check walks that keep their own guard onto the
  shared pattern: their own guidelines todos (umbrella "Owner decisions"), not this feature.
- `//mion:visitor` labels, the contract test, new `..._EveryKindHasARow` tests (a `KindRef` row included): the
  visitor contract test the umbrella's `## Problem` names, after this feature.
- tsgo checker-type and syntax walks (`apitypes`, `marker`, `typeid`, serializer, purity): umbrella out of scope.
- `skippedMembers`' member filter, the `SubKind` switches: not walks, not one-node helpers, they stay (Context).

## Done when

- `valueNonDataVisitor` and `nonDataPositionVisitor` are each one `switch` over all 36 kinds plus `KindRef`, no
  `default`, `panic("unreachable")` after; no function in `reflection` returns a per-kind function value; the
  rename landed as its own commit.
- `NonDataOf`, `FamilyOf` and `MustValidateJson` list every kind plus `KindRef` (shared case lines), no fallback,
  `panic("unreachable")` after; no kind loop in Go tests runs past `NumKinds`.
- `TestValueNonData_EveryKindHasARow`, `TestNonDataPositions_EveryKindHasARow` and
  `TestNonDataPositions_EveryArmReports` keep every row and fail on a dropped case (checked by hand once).
- Byte-identical gate empty for both tsconfigs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`
  and `pnpm test` green on a bootstrapped host.
- Root `AGENTS.md` and `ts-go-runtypes/AGENTS.md` name one pattern, the visitor (giant switch), with the
  one-line "never an interface with one method per kind", the front-door pre-answer, the shared `case` line for
  same-answer kinds, the root-only family exception, the one-node helper rule and the TS
  `default: { kind satisfies never; ... }` form; no agent doc names `typeprint.Generator` as the pattern;
  `node scripts/ci/check-tree.mjs` clean.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
