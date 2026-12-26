---
type: chore
spec: full-plan
size: complex
status: done
created: 2026-12-26
final-size: complex
---

# Visitor contract test, part 2: every typefunctions walk labelled, every visitor with a row test

## Size

`complex`: one Go package tree (`cachegen/typefunctions` and its `codenode` sub-package), but about 40 visitors to
label, 26 other kind switches (18 of them under the `every-kind` label, each naming a row test), five new
table-driven row tests (one a grid of 13 families by 36 kinds, one a table of 15 every-kind helpers). Upper end of
`complex`. The one large fix the investigation found (the format transform skips unions, records, Map and Set) is
part 2b's, not this part's (section "Handed to part 2b").

Final size: `complex`, as planned: 68 labels, two contract callers, five row tests, no output change.
The grid has no `KindRef` row: the walker resolves a ref before `EmitVisitor`.

## Problem

Go does not check that a `switch` on a kind lists every kind. Part 1 adds the contract test (a shared helper reading
the source with `go/parser`) and three labels: `//mion:visitor <RowTest>` on a visitor, `//mion:every-kind <RowTest>`
on a helper that is not a visitor but lists every kind (checked for every kind, no `default`), `//mion:kind-subset`
on any other function holding a kind switch. This part brings the biggest package, typefunctions (the generated-code
families: validate, the JSON pairs, parse, removeUnknownKeys, format transform, ...), under that contract.

Today in typefunctions a visitor can drift with nothing failing:

- 22 of the 36 visitors with a real answer per kind have no row test (a row test: one row per kind, run against the
  real function, failing on a missing or wrong row).
- The 13 family emitters (`EmitVisitor`) are covered only at the root, and only for the error a non-data root
  throws. Which kinds an emitter descends into, refuses or leaves as is, nothing pins.
- The noop predicates ("would this family's entry be the identity?") are pinned only by one corpus test over real
  types, which checks one direction (a "noop" verdict must give a noop body) and only for kinds the corpus happens to
  hold.

Tiny example of what a row test pins. The format transform family, given `{a: Lower | null}` (`Lower` a string
format with `transform: {lowercase: true}`), renders the identity: the union arm does nothing, so `a` is never
lowercased. No test says whether that is the intended answer.

## Context

### How typefunctions walks types today

- A family is one `Emitter` (13 emitter types, 22 rows in the `Families` table: variants such as `validateStrict`
  reuse an emitter with an option). Its `EmitVisitor` is the family's one kind switch.
- The front door for emitters is the `Walker`: it resolves refs, guards cycles, pre-answers non-data (throws the
  family's code), decides inline versus dep call, asks the family's noop predicate before a dep call, then runs
  `EmitVisitor` and `EmitConstraints`. Nothing else calls `EmitVisitor`.
- Check walks (yes/no questions over a subtree: noop predicates, JSON-compat, extra-proof, accepts-null, ...) enter
  through `reflection.CheckWalk`, with the visitor bound as its `Visitor` field. `jsonKindsVisitor` is the named
  exception: no guard, and it switches on the wire shape (13 wire shapes), not on the kind.
- The two wire-type printers (`CloneWireTypePrinter`, `CompactWireTypePrinter`) enter through `typeprint.Print`.
- `codenode` (the tree the generated code is built as) has its own enums: node kinds (13), TS type kinds and accessor
  steps. Its six visitors (`nodeVisitor` twice, `markVisitor`, `stepVisitor` twice, `typeVisitor`) follow the same
  one-switch pattern over those enums, not over RunType kinds.
- Model for a row test over a family emitter: `TestTypedWire_KindCoverage` (one expected `CodeType` per kind for the
  typed wire walks). Model for a soundness oracle: `NoopPredicateAgreement` (exported from typefunctions, used by the
  resolver's corpus test): it computes a predicate's verdict, then compiles the same type with the noop gate off and
  everything inlined, and says whether the body really is the identity.

### Counts on main (2026-12-26)

How to re-count: a throwaway Go program (standard library only) that parses every `.go` file of the package with
`go/parser`, and for each function lists each `switch` whose `case` lines name `reflection.Kind*` constants (count
the distinct kinds, note a `default`), plus every function whose name ends in `Visitor`.

- 59 switches on a RunType kind in non-test typefunctions code (all without `default` but one):
  - 33 inside visitors: 11 family `EmitVisitor`s, the 2 wire printers' `PrintVisitor`, 20 check or helper visitors.
  - 18 one-node helpers that list every kind and end in `panic("unreachable")`, as the visitor rule asks of a helper
    whose fallback would answer kinds it never names (`DefaultIsRTInlined`, `jsonWireSupports`, `validationSupports`,
    `unknownKeysSupports`, `leafKindLabel`, `rtTypeName`, `isNoopForPrepareJsonSafe`, `canMutateInPlace`,
    `directBaseWireGuard`, `typedWireScalarGuard`, `nonDataTypeLabel`, `indexSignatureText`, `TypedUniqueItemsCheck`,
    `memberIsOptional`, `rawJsonKinds`, and the three with a row test: `isInlinableLeafValidateKind`,
    `baseKindGuard`, `wireShapeOf`).
  - 8 true subsets ("one of these few kinds?"): `isObjectLikeKind`, `isMethodMember`, `hasMixedIndexSigObject`,
    `eachObjectMember`, `compactUnionMemberTransforms`, `spanRegexPattern`, `unionMemberBearsKeys`,
    `refusesAllSkipped` (the one with a `default`).
- Functions named `...Visitor` with no kind switch: `jsonKindsVisitor` (wire shapes), the two root-only families'
  `EmitVisitor` (`classSerializerReg`, `jsonSchema`: render the root whole, visit no node; the visitor rule exempts
  them from the switch), and two test fakes implementing `Emitter` (`lyingNoopEmitter`, `emittedIDs`).
- One kind switch in a test: the sample builder inside `TestTypedWire_KindCoverage` (6 kinds).
- Visitors with a row test today (14): `encodedWireClassesVisitor`, `childPositionVisitor`, `takenRulesVisitor`,
  both wire printers, `baseShapeKeyVisitor` and `postConstraintPredicateVisitor` (one shared test),
  `canReadAsPairVisitor`, `mayBeNumberVisitor`, `typedWireRestoreVisitor` and `typedWireParseVisitor` (one shared
  test), `atomicExtraProofVisitor`, `uniqueKeyVisitor`, `jsonKindsVisitor`.
- Visitors with none (22 plus the 2 fakes): the 11 switching family emitters and the 2 root-only ones;
  `restoreKeyGuardVisitor`, `jsonNoopVisitor` (3 modes: prepare, restore, dropped key), `formatNoopVisitor`,
  `compactFromJsonNoopVisitor`, `restoreJsonSafeNoopVisitor`, `removeUnknownKeysNoopVisitor`; `jsonCompatVisitor`,
  `extraProofVisitor`, `acceptsNullVisitor`.
- `_EveryKindHasARow` tests today that no visitor names: `TestNonDataAgreement_EveryKindHasARow` (checks only that the
  non-data root table has a row per kind; Blocker 3), and the three helper tests `TestIsInlinableLeafValidateKind_`,
  `TestBaseKindGuard_`, `TestWireShapeOf_EveryKindHasARow` (named by their helpers' `every-kind` labels).
- Every-kind helpers with no row test: 15 (the 18 above minus those three).

### Corrections to the umbrella (written 2026-12-16)

- `uniqueKeyGen` has a row test: `TestUniqueKeyGen_KeysOrRefusesEachKind`.
- `jsonStringifyLeaks` holds no kind switch: one `Kind == Union` test, then a switch on the non-data class. The
  contract does not flag it. A small row test over every non-data class still fits this part (Design).
- "`formatNoopVisitor` and `removeUnknownKeysNoopVisitor` answered `true` in their old default; some are wrong":
  not confirmed against the emitters. Probe (throwaway test in the package, deleted after): for every family in
  `Families`, 25 hand-built shapes (union, nullable union, record, index signature, property, tuple member, array,
  Map, Set, promise, any, unknown, object, template literal, the never-built kinds below, ...) over 6 children (a
  lowercasing string format, `Date`, bigint, `string[]`, `undefined`, plain string), both tuple modes, through
  `NoopPredicateAgreement`: zero pairs where the verdict says noop and the compiled body is not. Every `true` either
  matches an emitter arm that writes nothing, or sits on a kind the resolver never builds.
- What is wrong is one level up, in the format transform emitter itself (section "Handed to part 2b").
- Not in the umbrella: the `codenode` visitors, the root-only and fake `EmitVisitor`s, the 18 every-kind helpers.

### Kinds the resolver never builds

The serializer never sets `KindTypeParameter`, `KindIntersection` (collapsed in Go before the wire: see the comment
on the intersection case in `cachegen/runtype/serialize.go`), `KindEnumMember` (enum members live in `EnumVal`),
`KindRest` (a tuple rest is a tuple member with a rest flag) or `KindInfer`. Re-check: search the non-test sources of
`cachegen/runtype` for these constants; only the type-id hasher names `KindIntersection`. Visitors still answer
them; a row test marks those rows "never built" so a reader knows the answer is not load-bearing.

### Owner decisions (2026-12-26)

- The format transform gap is fixed in a new part 2b of this feature, its own todo and PR right after this part.
  This part pins today's rows with a reason naming the gap by shape and hands it to part 2b by number.
- Part 1 adopts the five helper rules this part asked for (Blocker 2). For helpers that list every kind the owner
  chose a third label, `//mion:every-kind <RowTest>`, instead of `kind-subset` plus a row test: the switch is checked
  for every kind and no `default`, and the named test must exist and reach the helper. The three existing helper
  `_EveryKindHasARow` tests stay and are named by `every-kind` labels.

### Todo check against main (2026-12-26, after part 1, #929)

Range `46f5b5d..ed3e3cd` on typefunctions, `testfixtures`, `ts-go-runtypes/AGENTS.md`, add-diagnostic: part 1's
commits only. Checked with a throwaway `visitorcontract.Check` call in both packages through `go test -overlay`.

- Part 1's helper is `visitorcontract.Check(t, frontDoorExempt map[string]string)` and holds every Blocker 2 rule:
  nothing to add. Its module guard lists both packages in `pendingPackages`: this part deletes both entries.
- Counts match: 59 unlabelled kind switches (33 inside visitors), 36 typefunctions `...Visitor` plus 6 in
  `codenode`, 12 `_EveryKindHasARow` tests named by nothing.
- Row test names: `encodedWireClassesVisitor` is covered by `TestCompactWireClasses_EveryKindHasARow`,
  `childPositionVisitor` by `TestCircularSkeleton_EveryKindHasARow`.
- `_test.go` functions are exempt from the label rules, so the two fakes and the typed wire sample builder stay
  unlabelled (End state).
- `jsonKindsVisitor` calls itself (`case wireMember`): front-door exemption with its reason.
- Never-built kinds and the format transform gap: unchanged on main.

## Handed to part 2b

Facts for the part 2b planner (the format transform reaching inside unions, records, Map and Set):

- Behaviour: `FormatTransformEmitter.EmitVisitor` (the `formatTransform` family behind `createFormatTransformFn<T>`,
  and the params sanitizer a mion route runs with `sanitizeParams`) writes no code for `KindUnion`,
  `KindIndexSignature`, and `KindClass` with the Map or Set subkind. The Map / Set arm says "out of scope: Date, Map,
  Set and native classes pass through unchanged"; union and index signature sit on the identity `case` line, kept
  from the old `default` when the visitor refactor listed every kind (no recorded decision behind it).
- Effect: `{a: Lower | null}` (`Lower` a string with format `stringFormat` and `transform: {lowercase: true}`) renders
  the identity for the object, the property and the union: `a` is never lowercased. Same for `Record<string, Lower>`,
  `Lower | number`, `Map<string, Lower>`, `Set<Lower>`. A nullable formatted route param is never sanitized.
- Re-check: a throwaway test in `typefunctions` building those nodes by hand and rendering `formatTransform` with the
  package's `renderWithDiag` helper: every entry above the string comes out as `init('<id>','<kind>',,true)` (the
  noop short form); the string's own entry has `v=v.toLowerCase()`.
- The docs page on string formats (`02.runtypes/03.type-formats/02.string.md`, "Transformation Rules") does not say
  unions, records, Map or Set are skipped.
- Only string formats transform (the six `EmitFormatTransform` implementers are all in `formats/string`), so number
  and bigint formats are not affected.
- The noop predicate `formatNoopVisitor` mirrors the emitter arm by arm and is sound today (probe in Context). It
  must follow each new arm in the same change, or the walker's noop gate elides the new code. The resolver's
  corpus test `TestNoopPredicate_SoundAgainstEmitters` and this part's noop row test catch a predicate left behind.
- Likely shape of the fix: a union needs a per-member guard before transforming (atomic members by `typeof`; object
  members need the member pick the JSON families use: flat union layout, discriminators); a record a key loop; Map a
  rebuild of its values; Set a rebuild (strings are immutable, so the set's items are replaced). Typed bodies
  (`typedBodyInPlace`) and scriptc profiles apply.
- Rows this part pins as "identity, the format transform does not reach inside this shape yet" in the family grid's
  format column and the noop table's format column: union, index signature, record, Map, Set. Part 2b flips them.

## Blockers

**1. The format transform gap is not this part's fix.** The family grid and the noop table will show the format
transform answering "identity" for a union, an index signature, a record, Map and Set. Solution (owner decision):
pin those rows as they are, each with the reason "the format transform does not reach inside this shape yet";
part 2b fixes the emitter and flips them. All facts are in "Handed to part 2b". Rejected: fixing it here (past
`complex`); pinning it with no reason (hides a user-visible gap).

**2. What part 1's helper provides for typefunctions (adopted by part 1, 2026-12-26).** This part relies on all of
it; if part 1 merged without one rule, add it to the helper first, with a helper self-test, and say so in the PR.

- Visitors over another enum. `jsonKindsVisitor` (wire shapes) and the six `codenode` visitors switch on
  package-local enums. The every-case check reads the enum from the constants the `case` lines name (the const block
  that declares them, minus an unexported count sentinel such as `kindCount`). Only switches over RunType kinds need
  a label; a non-visitor switch over another enum stays unlabelled. Rejected: leaving `codenode` out (its
  `...Visitor` names would be the only unchecked ones); a label argument naming the enum (the cases already say it).
- A visitor with no kind switch. The two root-only families and the two test fakes are named `EmitVisitor` by the
  `Emitter` interface. A `visitor` label on a function with no kind switch passes the switch checks and still needs
  its row test.
- Helpers that list every kind: `//mion:every-kind <RowTest>`. The 18 helpers end in `panic("unreachable")`, so a
  missed kind panics on a user's type at build time. The label checks every kind and no `default`, and names a row
  test that must exist and reach the helper. The three existing helper `_EveryKindHasARow` tests stay as they are and
  count as named.
- "The row test reaches the function". A family emitter is reached only through the `Walker`, a check visitor only
  through its walk's entry function. The check accepts a row test that names the function, its receiver type, or the
  entry that builds its walk (identifiers in the test body and the same-package test helpers it calls). This part
  keys its tables by those names (`ValidateEmitter{}`, `isNoopForFormatTransform`, `DefaultIsRTInlined`, ...).
- Several labels may name the same row test.

**3. `TestNonDataAgreement_EveryKindHasARow` would be named by nothing.** Its table of one root per kind is the
fixture the family grid needs. Solution: the grid takes over that table and that check, and the old test goes.
`TestNonDataAgreement_RootThrowsWithItsOwnCode` stays as is (it checks the thrown code over the same table). The
test name is quoted in the visitor rule's "Copy one" line in `ts-go-runtypes/AGENTS.md` and in the add-diagnostic
skill (section 3): both lines move to the new name. Rejected: keeping it and labelling some visitor with it (it pins
no visitor's answer).

**4. Generated output must not move.** Labels and tests change no code. The only output change would be a fix a row
proves (the format transform gap is part 2b's). Check: generated output byte-identical on `tsconfig.json` and
`tsconfig.fixedTuples.json`, the gate the visitor feature used.

None found beyond these. Checked: no other caller depends on a visitor's name (only the `Walker`, `CheckWalk` fields
and the walks' own recursion reference them); the probe above found no unsound noop answer; the umbrella's other
named bugs (canonical keys, the `apitypes` cycle guard) are part 1's packages.

## Design

### End state

- Every typefunctions and `codenode` function named `...Visitor` outside `_test.go` carries
  `//mion:visitor <RowTest>`; the 18 helpers that list every kind carry `//mion:every-kind <RowTest>`; every other
  function outside `_test.go` holding a switch on a RunType kind carries `//mion:kind-subset` (the 8 subsets). 68
  labels in all: 42 visitor, 18 every-kind, 8 kind-subset. The contract test runs in both packages, as part 1's
  helper asks (one small test per package); typefunctions exempts `jsonKindsVisitor` from the front-door check
  (it calls itself on `wireMember`: no guard, recursion ends in `unionKindsOf`), codenode passes `nil`.
- Existing row tests keep their names. New kind row tests end in `_EveryKindHasARow`.
- Five new row tests, all in `typefunctions`, each one table with a row per kind (all 36 kinds plus `KindRef` where
  the visitor has a `KindRef` arm), the never-built kinds marked as such:

1. **Family grid** (`TestFamilyEmitters_EveryKindHasARow`, labels on all 13 `EmitVisitor`s). One fixture per kind:
   the non-data root table grown to the member kinds (a member renders as its own entry, so every kind can be a
   root); a container kind wraps a "busy" child (an object with a `Date`, a lowercasing format string and a
   `string[]`), so every family has something to do under it. One column per emitter type, keyed by the emitter
   value, each cell one answer: `code` (a non-empty body), `identity`, `refused <diag code>` (the front door or the arm
   throws), or `unsupported` (the family's `Supports` refuses the root). Run through the family's render (the
   `Walker`), not by calling `EmitVisitor` directly: the row then shows what a user gets, front door included. Base
   variant of each emitter only; variants (strict, union keys, parse strategies) read an option inside a `case` and
   keep their own tests. The format column pins the union, index signature, record, Map and Set rows as "identity,
   the format transform does not reach inside this shape yet" (part 2b flips them).
2. **Noop predicates** (`TestNoopPredicates_EveryKindHasARow`, labels on the five noop visitors and
   `restoreKeyGuardVisitor`). Same fixtures. One column per predicate (the JSON one per mode, so 8 columns), each cell the expected
   verdict. Every row whose predicate backs a family's noop gate also runs `NoopPredicateAgreement`: a `true` verdict
   over a non-identity body fails (the data-corruption direction). The dropped-key mode and the key-guard walk are
   asked through their entries from a test walker's context. The format column pins the same shapes as the grid,
   with the same reason.
3. **Small checks** (`TestJsonChecks_EveryKindHasARow`, labels on `jsonCompatVisitor`, `extraProofVisitor`,
   `acceptsNullVisitor`). One column each, the expected yes/no with a short reason on any row that is not obvious.
4. **`jsonStringifyLeaks`**: a row per non-data class plus the union case (not a kind visitor, so no label; listed
   by the umbrella, and it decides which keys the mutate encoder deletes).
5. **Every-kind helpers** (`TestKindHelpers_EveryKindHasARow`, named by the `every-kind` label of the 15 helpers with
   no row test today). One column per helper, keyed by the helper's name, each cell its answer for a minimal node of
   that kind (a bool, a label, a `CodeType`, an "is nil" for the code-returning ones). The three helpers with a test
   (`isInlinableLeafValidateKind`, `baseKindGuard`, `wireShapeOf`) keep theirs and name it. Rejected: one test per
   helper (15 near-identical loops); folding them into the family grid (their answers are not a family's output).

- Labels for the rest point at existing tests: the 14 covered visitors at their tests above; `codenode`'s at
  `TestKindWalks_KnowEveryKind` (both `nodeVisitor`s, `markVisitor`), `TestTypeWalks_KnowEveryKind` (`typeVisitor`),
  `TestAccessor_PrintsItsStepsAndListsItsLocals` (printer `stepVisitor`), `TestPath_WalksEveryStep` (path
  `stepVisitor`); the root-only `EmitVisitor`s at the family grid. Functions in `_test.go` (the two fakes, the typed
  wire sample builder) stay unlabelled: the helper exempts them, and a label would fail, as their tests do not loop
  every kind.
- A row that disagrees with today's code is a bug: fixed in its own commit with its own focused test, or, if it is
  behaviour the owner must rule on, raised before the PR. The format transform gap is part 2b's, never fixed here.

### As built (2026-12-26)

- Labels only, first: no helper rule was missing. Six existing row tests (named by eight labels) failed "loops every kind": five ranged
  `kind <= reflection.KindCallSignature` (now `< reflection.NumKinds`, which also catches a kind added later), and
  `jsonKindsVisitor` switches on `wireShape`, which had no count. `wireShape` gained `wireShapeCount`, and its row
  test now checks every wire shape is reached (a Map row covers `wireEntries`, the one shape no bare kind reaches).
- The module guard's pending list emptied, so the pending mechanism went with it: the guard has one rule now.
- `kindRoot` moved into `family_grid_test.go`, grown to the member kinds over the busy object; the root-throw test
  skips kinds whose grid row is `rootless` (a parameter, and the never-built kinds but intersection), which parse
  compiles to a throw with no code of its own (`internal-kind-not-compilable`), as it did before for kinds the
  table left out.
- The grid reads each answer from the root entry's structured facts (`Throw`, `IsNoop`), never from the code text.
- The every-kind helpers test and the typefunctions contract call live in `kind_rows_test.go`; codenode's contract
  call sits in `declaration_test.go`.
- The grid and the noop table add three shape rows (record, Map, Set) for the format transform's `notYet` cells.
- The JSON checks ask each kind over a plain string child, not the busy object, so a container shows its own arm.
- The every-kind helpers table asks `DefaultIsRTInlined` of a named node, `memberIsOptional` of an optional one and
  `indexSignatureText` of a signature indexed by the kind: the switch only shows then.
- `jsonStringifyLeaks`: `TestJsonStringifyLeaks_EachNonDataClass`.
- Generated output byte-identical (and the same diagnostics) on both tsconfigs: base and branch binaries built with
  `go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`, each run in `packages/run-types` as
  `<bin> compile --tsconfig <tsconfig> --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, `diff -r` empty.
- Each new table was broken once (one cell flipped) and seen failing, then restored. Same for the contract: a
  label removed, a `default` added to a noop visitor, a noop row deleted.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` and `pnpm run lint` green.

### Stages, each leaving the tree green

1. Labels on every walk and the contract test call in both packages (needs part 1's helper with Blocker 2's rules; add
   any missing rule to the helper first, with its self-test). Labels naming a row test not written yet fail the
   contract test, so stages 1 to 5 are one commit series, pushed once the contract test is green.
2. The family grid, taking over the non-data root table and its check; the old `_EveryKindHasARow` test goes; the
   two doc lines (Blocker 3) follow.
3. The noop predicates test.
4. The small checks and `jsonStringifyLeaks` tests.
5. The every-kind helpers test.
6. Fixes, one commit each, for any row that proved a bug.
7. Comment pass, docs pass.

## Tests

- Go unit tests only, in `typefunctions`: the five tables above, and the contract test in `typefunctions` and
  `codenode`. Break one row on purpose in each new table and watch it fail (the visitor rule's last line).
- The contract test itself: delete one label, add a `default` to one visitor, drop one row: each fails.
- No marker API change, so the paired `getRunTypeId` rule does not apply.
- Full gates: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm run lint`, generated output byte-identical on
  both tsconfigs.

## Docs

No user-facing behaviour or page changes. Agent docs touched: the "Copy one" line of the visitor rule in
`ts-go-runtypes/AGENTS.md` (new family grid name, plus `TestNoopPredicates_EveryKindHasARow` as the model for a check
visitor's row test); the add-diagnostic skill, section 3 (the non-data root table moved into the family grid) and
section 6 (a new or changed noop / JSON-compat / extra-proof arm gets its row in the matching row test). The string
formats page is part 2b's.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a chore with no new behaviour. The noop grid uses the existing oracle (`NoopPredicateAgreement`).

## Out of scope

- The contract helper itself and the rule text for the three labels: part 1 (this part only adds a Blocker 2 rule
  part 1 merged without).
- `reflection`, `typeprint`, `convert`, `schemadoc`, `apitypes`, `routerrules`: part 1.
- TS visitors: part 3.
- Format transform over unions, records, Map and Set: part 2b (section "Handed to part 2b").

## Limits

- The family grid pins one fixture per kind and the base variant of each emitter. A wrong answer only another shape
  of the same kind triggers (a class subkind, a literal flavour, a variant option) is still caught only by the
  existing focused tests and the resolver corpus.
- Rows for the five never-built kinds pin today's answer without proving it right; no user type reaches them.
- Until part 2b lands, the format transform still skips unions, records, Map and Set.

## Done when

- Every switch on a RunType kind in typefunctions carries `//mion:visitor`, `//mion:every-kind` or
  `//mion:kind-subset`; every `...Visitor` outside `_test.go` in typefunctions and `codenode` carries `//mion:visitor`; the contract test
  passes in both packages.
- Every visitor and every-kind helper names a row test, and every `_EveryKindHasARow` test in both packages is named
  by a label.
- The five new row tests exist, each broken once on purpose and seen to fail.
- The format transform rows (union, index signature, record, Map, Set) are pinned with their reason for part 2b.
- Every other bug a row proved is fixed in its own commit with its own test.
- Generated output byte-identical on `tsconfig.json` and `tsconfig.fixedTuples.json`, except a fix the owner
  approved; `go -C ts-go-runtypes test ./pkg/... ./cmd/...` and `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
