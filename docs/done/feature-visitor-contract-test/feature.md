---
type: chore
spec: guidelines
size: feature
status: done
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

Each part: plan, build, PR, merge, before the next starts. A part ticks its line here with its PR number.

1. **Go contract helper and labels**: the shared contract test helper, three labels (`//mion:visitor`,
   `//mion:every-kind`, `//mion:kind-subset`), labels and row tests in every Go package with walks but
   `typefunctions`, the `apitypes` cycle guard, the canonical projection tied to `EachRefSlot`. `complex`. done (#929).
   `part-1-go-contract-helper.md`
2. **typefunctions labelled and row-tested**: every walk labelled (codenode too), the family grid, the noop table,
   the compat / extra-proof / accepts-null table, the kind helpers table. `complex`. done (#930).
   `part-2-typefunctions-labels-and-row-tests.md`
2b. **Format transform inside unions, records, Map and Set** (owner, 2026-12-26: found by part 2, fixed here).
    Behaviour change. `complex`. done (#931). `part-2b-format-transform-inside-containers.md`
3. **TS row tests and the TS contract test**: a row test for every TS `...Visitor` (the runtime mock walker exempt,
   it is replaced by generated mocks), the `childMatchVisitor` class fix, the drizzle `null` literal fix, the guide
   sample's bigint crash. `medium`. done (#932). `part-3-ts-row-tests.md`

Output changes only where a test proves a bug, each fix with its own test.

## Docs

Part 2b changes the string formats page (where transforms reach, the union rule). The contributor rule gains the
labels and the contract test in part 1.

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
