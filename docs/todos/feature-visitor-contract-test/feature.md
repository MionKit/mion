---
type: chore
spec: guidelines
size: feature
status: ready
created: 2026-12-16
---

# Visitor contract test: every kind switch labelled, every visitor with a row test

## Size

`feature`: a contract test over every Go package with visitors, then the missing row tests (Go and TS), fixing
what each surfaces. One PR per part.

## Intent

Starts after the todo "Visitor (the giant switch): one pattern for every type walk" merges: every type walk is
then one `switch` on the kind (the visitor, or giant switch). Go does not check a switch covers every kind. The
repo's answer, the per-walk `..._EveryKindHasARow` test (one row per kind, run against the real function), is
opt-in: 17 walks have one, and the risky ones do not. Nothing reminds a writer to add one.

Make it enforced: each visitor carries a Go directive comment naming its row test, and a contract test fails on a
visitor with no label, a missing kind, a `default`, or a row test missing on either side.

Known bugs the new tests will hit (more may surface; each gets fixed in the part that finds it, with its own test):

- `formatNoopVisitor` (`noop_types.go`) and `removeUnknownKeysNoopVisitor` (`remove_unknown_keys.go`) answered
  `true` ("no code needed") in their old `default`. The move kept those answers; some are wrong.
- `convert/canonical.go` picks child slots by hand and skips `TypeArguments`, `Extends`, `Implements`,
  `SafeUnionChildren`, `UnionDiscriminators` (check whether on purpose).
- `apitypes/ids.go:52` has no cycle guard.
- No row test today: the noop / compat / extra-proof checks, `acceptsNull`, `jsonStringifyLeaks`, `builderVisitor`,
  `literalValueVisitor`, `docVisitor`, `uniqueKeyGen` and `admitMember` (`typeprint`).
  The 13 code families are covered only by `TestNonDataAgreement_RootThrowsWithItsOwnCode` (every kind at the root,
  checking only the error thrown).
- Each printer's `PrintVisitor` (`typeprint.Printer`, the test fake `namingPrinter` included) has a row test to name
  in its label: `TestPrinters_PrintOrRefuseEachKind` (the three `convert` printers),
  `TestWireTypePrinters_PrintsOrRefusesEachKind` (the two wire printers), `TestDispatch_EveryKindReachesThePrinter`
  (`namingPrinter`). `recordAliasCycleVisitor` has `TestRecordAliasCycleVisitor_EveryKindHasARow`.

## Direction

The implementer plans the details. Fixed points:

- A visitor (named `...Visitor`) carries a label naming its row test:

  ```go
  //mion:visitor TestValidate_EveryKindHasARow
  func (e ValidateEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
  ```

### The contract test

One shared helper, called from a test in each package that has walks, standard library only
(`go/parser`, `go/ast.ParseDirective`). A prototype of about 150 lines caught each break on purpose. It fails when:

- a `switch` on a kind sits in a function with neither label;
- a function named `...Visitor` has no `visitor` label, or a `visitor` label sits on a function not named
  `...Visitor`;
- a `visitor` switch misses a kind or has a `default` (kinds read from `reflection`, so a new kind needs no edit);
- a `visitor` names a row test that does not exist or never calls it;
- an `..._EveryKindHasARow` test is named by no `visitor` (both directions, like
  `TestRegistry_EveryBugHasItsReproAndBack` in `pkg/target`);
- where the implementer finds it checkable: a `visitor` that does not go through a front door.

Row tests stay as they are: one row per kind, run against the real function. TS needs no tool:
`default: kind satisfies never` fails typecheck on a missing kind (the kind must be typed as the kind union).
It does not catch a wrong answer, so TS visitors still need row tests (part 3).

## Parts

1. The contract test helper and the two labels, run per package. Label and add the missing row tests in
   `reflection`, `typeprint`, `convert`, `schemadoc`, `apitypes`, `routerrules`. Fix what they surface, including
   canonical key missing child slots (read them via `EachRefSlot`) and the missing cycle guard in
   `apitypes/ids.go`. Add the labels and the contract test to the visitor rule in
   `ts-go-runtypes/AGENTS.md`. `complex`, open.
2. Same for `typefunctions`: label every walk, add the missing row tests, fix what they surface, including the two
   defaults that answered `true` (`formatNoopVisitor`, `removeUnknownKeysNoopVisitor`). `complex`, open.
3. TS: a Vitest row test (one row per kind and `ref`, run against the real function) for every TS `...Visitor` in
   `packages/` that has none, including the fuzz oracle visitors (`invalidValueVisitor`, `mutationTargetVisitor`,
   `cloneVisitor`, `extrasPositionVisitor`, the three unknown-key visitors, the three data-only visitors) and the
   JSON Schema prototype's `jsonSchemaVisitor`. Fix what they surface. `medium`, open.

Output changes only where a test proves a bug, each fix with its own test.

## Docs

None, because no user-facing behaviour or page changes. The contributor rule gains the labels and the contract
test in part 1.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every `switch` on a kind in Go carries `//mion:visitor` or `//mion:kind-subset`, and the contract test passes
  in every package with visitors.
- Every visitor has a linked `..._EveryKindHasARow` test, and every such test is named by a visitor.
- Every TS `...Visitor` has a per-kind row test.
- Every bug the new tests found is fixed, each with its own test.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
