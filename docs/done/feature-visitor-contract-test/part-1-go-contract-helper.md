---
type: chore
spec: full-plan
size: complex
status: done
created: 2026-12-26
final-size: complex
---

# Visitor contract part 1: the Go contract helper, labels and row tests outside typefunctions

## Size

`complex`: adds a shared abstraction (a test-only contract helper every Go package with kind walks calls, plus a
module-wide check that no such package skips it), labels every kind switch in eight packages, adds about ten
row tests, and fixes one real crash (`apitypes`). Several areas (reflection, typeprint, convert, schemadoc,
cachegen, compiler, cmd, contributor rule) but one PR: the helper is useless without its first callers, and every
other piece is small. Not bigger: no generated output, wire or API change unless a new row test proves a bug.

Final size: `complex`, as planned: the helper, 22 fixtures, 8 callers, 11 new or stronger row tests, two fixes.

## Problem

Part 1 of the umbrella `docs/todos/feature-visitor-contract-test/feature.md` (read it first). Every walk over
RunType kinds is now one `switch` on the kind (a visitor, "giant switch"), but Go does not check that a switch
names every kind. The per-walk row test (one row per kind, run against the real function, fails on a kind with no
row or a wrong row) is opt-in, and nothing makes a writer add one or keep it linked to its walk.

Tiny example of what slips today: add `KindFoo` to the kind list in `reflection`. `KindLabel` (schemadoc) has
no `case` for it and panics at run time the first time a `KindFoo` node reaches it; nothing fails at build or in
`go vet`, and only walks that happen to have a row test notice.

This part builds the enforcement and applies it to every Go package except `cachegen/typefunctions` (part 2).

## Context

### How the pieces work today

- The kind list: `reflection.ReflectionKind`, one `iota` block in `pkg/reflection/runtype.go`, 36 kinds from
  `KindNever` to `KindCallSignature`, closed by the sentinel `NumKinds`. `KindRef` (-1) sits outside the block: a
  "points at type id" slot, not a kind. Two tests already read this block with `go/parser` (the family test in
  `reflection`, the dispatch test in `typeprint`), so reading kinds from source is an accepted pattern.
- A walk's "front door" resolves refs, guards cycles and may pre-answer, then calls the visitor:
  `reflection.CheckWalk` (check walks), `typeprint.Print` (printers), `typefunctions.Walker` (code families).
  Visitors behind a front door never see `KindRef` and list 36 kinds; one-node helpers and the other visitors
  list 37 (with `KindRef`). Both are correct.
- The rule lives in `ts-go-runtypes/AGENTS.md`, section "Every walk over kinds is a visitor (giant switch)". It
  already exempts: yes/no "one of these few kinds?" helpers, root-only families visiting no node, tsgo syntax
  trees. It also names "one-node helpers whose fallback answers kinds it never names": they list every kind but
  keep their own name (`FamilyOf`, `KindLabel`), because only a real walk's name ends in `Visitor`.
- The prerequisite feature (`docs/done/feature-visitor-one-pattern/`) removed every `default` from complete
  switches and added `panic("unreachable")` after them; its follow-ups put the last check walks on `CheckWalk`.

### Inventory today (re-checked 2026-12-26 on `main`)

Found with a throwaway AST scan (switches whose `case` values are `reflection.Kind*` constants, `_test.go`
files and `third_party/` left out). Re-check: same scan, or `grep -rn "case reflection.Kind" pkg cmd`.

| Package | Function | Switch | Label to give | Row test today |
| --- | --- | --- | --- | --- |
| reflection | `FamilyOf`, `NonDataOf`, `MustValidateJson` | every kind | every-kind | panic-only (`TestFamilyOf_EveryDeclaredKind`): no wrong-answer check |
| reflection | `valueNonDataVisitor`, `nonDataPositionVisitor` | every kind | visitor | yes (`TestValueNonData_…`, `TestNonDataPositions_…`) |
| reflection | `skippedMembers` | 6 kinds + `default` | kind-subset | n/a |
| typeprint | `recordAliasCycleVisitor` | every kind | visitor | `TestRecordAliasCycleVisitor_EveryKindHasARow` |
| typeprint | `admitMember`, `templateSpanText` | every kind | every-kind | none |
| typeprint | `ReferenceWorthy`, `IsNonDataMember` | 9 / 3 kinds | kind-subset | n/a |
| typeprint (test file) | `namingPrinter.PrintVisitor` | every kind | visitor | `TestDispatch_EveryKindReachesThePrinter` |
| convert | 3 × `PrintVisitor` (source, decl, data-only printers) | every kind | visitor | `TestPrinters_PrintOrRefuseEachKind` |
| convert | `structuralVisitor` | every kind | visitor | `TestPrinters_NeverDropStructuralParams` loops every kind with an answer per kind: name it |
| convert | `builderVisitor`, `literalValueVisitor`, `eagerTupleSlotVisitor` | every kind | visitor | none (eager tuple has one shape test only) |
| convert | `hasSignatureMembers` | 3 kinds | kind-subset | n/a |
| schemadoc | `admitsUndefinedVisitor`, `holdsOnlyPrimitivesVisitor` | every kind | visitor | yes |
| schemadoc | `docVisitor` | every kind | visitor | `TestDocVisitor_EveryKindRenders` only checks "not empty": no answer per kind |
| schemadoc | `KindLabel`, `TemplateSpanSchemaText`, `keepObjectMember` | every kind | every-kind | none |
| schemadoc | `unionNaturalText` | 2 kinds + `default` | kind-subset | n/a |
| cachegen/jsonsize | `jsonSizeVisitor` | every kind | visitor | none |
| cachegen/runtype | `splitUnionItems` | 4 kinds + `default` | kind-subset | n/a |
| cachegen/runtype/typeid | `Computer.dispatch` | 13 kinds | kind-subset | n/a |
| cmd/gen-type-formats | `kindJsName` | 8 kinds + `default` (panics) | kind-subset | n/a |

30 non-test functions to label, plus the `namingPrinter` test fake (re-counted 2026-12-26 with an AST scan), about ten
row tests to add or strengthen.

### Corrections to the umbrella (written 2026-12-16, code moved since)

- **`apitypes` and `routerrules` have no RunType kind walk.** Every switch there is on tsgo syntax kinds
  (`ast.Kind*`), which the rule exempts. No label or row test is owed there; the only `apitypes` work is the
  cycle guard below. `TestOutside_EveryTypeNodeKindHasARow` and `TestDrizzleVisitor_EveryTypeNodeKindHasARow` are
  syntax-node tests and stay as they are.
- **Four packages were in no part**: `cachegen/jsonsize` (a visitor with no row test), `cachegen/runtype`,
  `cachegen/runtype/typeid` and `cmd/gen-type-formats` (subset switches only). This part takes them.
- **`convert/canonical.go` drops its slots on purpose**, not by accident. Its header names each dropped slot with
  a reason (`TypeArguments` and `Extends` / `ExtendsArguments` / `Implements` are authoring trail already merged
  into `Children`; `SafeUnionChildren` / `UnionDiscriminators` are derived from `Children`), and
  `TestCanonicalCoversRunType` makes every `RunType` field classified "compared" or "excluded". Today the compared
  slots plus the excluded slots are exactly what `EachRefSlot` visits: nothing is missing. The real gap is
  smaller: the classification lists live in the test, so a field marked "compared" that the projection forgot to
  copy still passes. See Design, stage 5.
- **`uniqueKeyGen` has a row test now** (`TestUniqueKeyGen_KeysOrRefusesEachKind`, typefunctions, part 2).
  `docVisitor` has a test, but a weak one (above).
- The umbrella's "17 walks have one": today about 30 Go tests have a per-kind row shape (count of
  `func Test…EveryKind… / …EachKind… / …CoversEvery…`), the syntax-node ones included.

### The `apitypes` crash (confirmed)

`addMemberIDs` (`compiler/apitypes/ids.go`) expands a member whose type is a `PublicApi` alias by recursing into
it, with no record of the aliases already on the path. A routes type that refers to itself loops forever. Repro,
run through the package's own `exportedMemberIDs` with a local alias named `PublicApi` (the check is by alias
name):

```ts
type PublicApi<T> = {[K in keyof T]: T[K] extends {r: any} ? PublicApi<T[K]> : string};
interface R { r: 1; sub: R }
export declare const api: PublicApi<R>;
```

The process grows without bound and was OOM-killed after about 6 s; the same file with a non-recursive `sub` gives
`{api.r, api.sub.leaf, api.sub.r}` in 0.05 s. Re-check without touching the tree: write the probe as a test file in
a scratch folder and run `go test -overlay <json> -run <probe> ./pkg/compiler/apitypes/`. With the real
`PublicApi` this needs a routes type that names itself (`interface R extends Routes { sub: R }`): rare, but
then `mion` hangs while building the API types package, on the server side and on the client parity check.

### Decisions settled for this part

- Owner, umbrella: a visitor carries a Go directive comment naming its row test, and one shared helper, standard
  library only (`go/parser`, `go/ast.ParseDirective`, which exists since Go 1.26, the module's minimum), is called
  from a test in each package with walks. Row tests keep their shape.
- Owner, umbrella: output changes only where a test proves a bug, each fix with its own test.
- Owner, 2026-12-26: a third label `//mion:every-kind <RowTest>` (blocker 1); the helper adopts part 2's needs,
  each with a self-test (blockers 7 and 9); the TS side gets its own contract test in part 3, and the contributor
  rule leaves room for its one line.
- Planner: the per-package calls get a guard of their own (stage 2), because "called from each package" alone has
  the umbrella's original weakness: a new package with a visitor and no call is never checked.

## Blockers

1. **One-node helpers that list every kind fit neither umbrella label.** The umbrella fixes two labels,
   `//mion:visitor <RowTest>` and `//mion:kind-subset`, and says a `visitor` label on a function not named
   `...Visitor` fails. But `FamilyOf`, `KindLabel`, `admitMember` and the like list every kind (the rule tells them
   to) and keep their names (the rule tells them that too). `kind-subset` would switch off the "every kind" check
   they most need; `visitor` breaks the name rule. Solution, owner decision 2026-12-26: a third label,
   `//mion:every-kind <RowTest>`, with exactly the visitor checks except the name. It also makes the existing
   `…_EveryKindHasARow` tests of helpers (part 2's `TestBaseKindGuard_EveryKindHasARow`, ...) count as named.
   Rejected: renaming them to `...Visitor` (they are not walks, and `FamilyOf` / `KindLabel` are exported across
   packages); letting complete unlabelled switches pass (no row test would be owed, and the umbrella names
   `admitMember` as owing one); keeping two labels and accepting `//mion:visitor` on any function whose switch
   lists every kind (then "visitor" no longer means a walk, and a name search for `Visitor` misses labelled
   functions).
2. **`ts-go-runtypes/AGENTS.md` is at the 100-line limit** (`node scripts/ci/check-tree.mjs`, limits in
   `AGENT_DOC_MAX_*`). The rule must gain the labels and the contract test. Solution: run the compact-agent-docs
   skill on that file in the same PR (it frees lines without losing a rule), then add the lines, leaving at least
   one free line in the visitor section's budget for part 3's TS contract test line. Rejected: a new doc file for
   one paragraph.
3. **Printers are called through another package.** The three `convert` printers' `PrintVisitor` is only ever
   called by `typeprint.Print`, so a "the row test reaches the visitor" check limited to one package fails on
   them. Solution: the reach check reads a name graph over every non-test file of the module plus the checked
   package's test files (parsing the whole `pkg/` tree takes well under a second). Rejected: dropping the reach
   check (the umbrella asks for it); go/types or `go/packages` (not standard library, and type-checking tsgo per
   package is slow). The family emitters' `EmitVisitor` is reached only through `typefunctions.Walker`, so the
   reach check also accepts a test that reaches the visitor's receiver type or the function that builds its walk
   (owner decision, part 2's need); see Design.
4. **Matching by name over-approximates.** Without types, a call `x.PrintVisitor(...)` matches every method of
   that name, and `Print`, `Visit`, `Emit` are common. Consequence: the reach check proves "the row test reaches
   some function of that name", not that exact method. Accepted; the strong checks are existence, "loops every
   kind" and the reverse direction. Written down in Limits.
5. **`NumKinds` appears in shipped code** (`typeprint.Print`'s range guard), so "the row test reaches a use of
   `NumKinds`" would pass for any test that prints. Solution: the "loops every kind" check looks only at the row
   test and the test-file functions it reaches.
6. **Three every-kind helpers end with a fallback, not `panic("unreachable")`** (`templateSpanText`,
   `TemplateSpanSchemaText`, `KindLabel`: they answer an int outside the enum, which `typeprint.Print`'s range guard
   relies on). Solution: the helper checks "every kind, no `default`" and nothing after the switch. Helpers that do
   end in `panic("unreachable")` take the same `every-kind` label.
7. **Part 2 must reuse the helper unchanged**, and typefunctions has shapes part 1 does not (owner decision
   2026-12-26: adopt them here, each with a self-test):
   - other enums: `codenode.Kind` (count constant `kindCount`) and the wire shape enum `jsonKindsVisitor`
     switches on (`wireShape`, no count constant). Solution: the enum is read from the constants the `case` lines
     name, not passed in; only RunType-kind switches need a label (blocker 9).
   - `...Visitor` methods with no switch at all (the root-only families `ClassSerializerRegEmitter`,
     `JsonSchemaDocEmitter`, test fakes). Solution: a `visitor` or `every-kind` label on a function with no kind
     switch passes the switch checks but still owes its row test.
   - family emitters reached only through `typefunctions.Walker` (blocker 3).
   - one row test covering many walks (`TestNonDataAgreement_EveryKindHasARow`, codenode's
     `TestKindWalks_KnowEveryKind`). Solution: several labels may name the same row test.
   - `jsonKindsVisitor` calling itself past the front door (a documented exception), and codenode tree walks that
     recurse directly (trees, no refs, no front door needed). Solution: the front-door check applies only to
     visitors taking a `*reflection.RunType`, with a per-package exemption map holding a reason each.
9. **Inferring the enum from `case` lines** has two traps. (a) A RunType visitor often nests another enum switch
   inside a `case` (`switch rt.SubKind` with three subkinds, `json_restore_clone.go`): checking it for completeness
   would fail. Solution: a labelled function's checked switch is its RunType-kind switch when it has one, else its
   only switch on another enum declared in the module; other switches are not checked, and two candidate switches
   with no RunType one is a finding. (b) Which members are required: `KindRef` is declared outside the kind block,
   and the blocks end with a count (`NumKinds`, `kindCount`) while `wireShape` has none. Solution: an enum is every
   constant of the named type; constants of that type declared outside its `iota` block, and a block's last
   constant named as a count (`Num…`, `…Count`), are optional. A constant from a package outside the module (tsgo's
   `ast.Kind*`) never makes an enum switch, so syntax walks stay unchecked.
8. **gofmt rewrites doc comments.** Since Go 1.19 it moves directive lines to the end of a doc comment. Harmless:
   the label then sits right above `func`, as in the umbrella's example. Helper fixtures under `testdata/` are
   also inside `pnpm run format`'s `gofmt -w ts-go-runtypes/pkg`, so they must be valid, gofmt-clean Go.

Nothing else found: no generated output, wire, cache key or public API depends on labels or tests. The
`apitypes` fix changes output only for inputs that hang today.

## Design

### End state

- **Labels**, a Go directive comment as the last line of the function's doc comment:
  - `//mion:visitor <RowTest>`: the function's name ends in `Visitor`; its checked switch (blocker 9) names every
    required member of its enum (optional ones such as `KindRef` allowed) and has no `default`. No kind switch at
    all passes these switch checks (a root-only family answers every kind alike); the row test is still owed.
  - `//mion:every-kind <RowTest>` (blocker 1, owner decision): same checks, name not ending in `Visitor`.
  - `//mion:kind-subset`: the function's RunType-kind switches answer only some kinds; `default` allowed. Fails if
    one of them names every kind (then it owes a row test: use one of the two labels above).
  - Several labels may name the same row test.
- **The contract helper**, a new standard-library-only test package under `pkg/testfixtures/` (it reads
  `reflection` from source, never imports it, so `reflection`'s own internal tests can call it without a cycle).
  It checks the package in the test's working directory, all files, both test packages. Failures:
  - a non-test function holds a RunType-kind switch and no label (switches on other enums need no label; a label
    on them is checked);
  - a non-test function named `...Visitor` has no `visitor` label (test functions `Test…` and functions in
    `_test.go` files are exempt; a label in a test file is still checked, so test fakes such as `namingPrinter`
    can opt in);
  - a label's switch rules fail (above), or a label sits on a function of the wrong name;
  - a label names a row test that is not a `Test…` function of this package directory;
  - the named row test does not loop every kind: neither it nor a test-file function it reaches refers to
    `NumKinds` or to the count constant of the enum the labelled function switches on (`kindCount`);
  - the named row test reaches none of: the labelled function's name, its receiver type's name, or a function that
    refers to it (the entry that builds its walk, such as the one setting `CheckWalk.Visitor` or constructing the
    family's `Walker`). Name graph, blocker 3;
  - a test named `…_EveryKindHasARow` is named by no label (the other direction, as
    `TestRegistry_EveryBugHasItsReproAndBack` does for the target bug registry);
  - front door, for a `visitor` taking a `*reflection.RunType`: it calls itself directly (a plain call to its own
    name, or a call on its own receiver), skipping the ref and cycle guard. Per-package exemption map with a
    reason, empty in part 1 (part 2 decides `jsonKindsVisitor`).
- **Enums are read from the `case` lines** (blocker 9), never passed in: the helper finds the declaration of the
  constants a switch names, in this package (bare names) or in the module package the file imports them from
  (whatever name it imports it under), and reads every constant of that type from source. RunType kinds
  (`reflection.ReflectionKind`) are the one enum whose switches must be labelled.
- **Entry points**: one call per package (`Check(t, options)`, options = the front-door exemption map, empty by
  default), and a findings-returning form the helper's own tests use on fixtures.
- **The module guard**, in the helper's own test: scans `pkg/` and `cmd/` for packages holding a non-test
  RunType-kind switch or a non-test `...Visitor` function, and fails on any whose test files do not call the helper. A pending
  list names the packages part 2 takes (`cachegen/typefunctions`, `cachegen/typefunctions/codenode`) and fails
  when a listed package already calls the helper, so part 2 must delete its entries (no trace left after).
- **Callers in this part**: `reflection`, `typeprint`, `convert`, `schemadoc`, `cachegen/jsonsize`,
  `cachegen/runtype`, `cachegen/runtype/typeid`, `cmd/gen-type-formats`.

### Stages (each leaves the tree green)

1. **The helper and its fixtures.** One tiny fixture package per failure under the helper's `testdata/`, on the
   real RunType kinds where the rule is about them. Each fixture breaks exactly one rule; the test asserts that one
   finding and no other, and a clean fixture gives none. Self-tests for part 2's needs (owner decision): a labelled
   switch on a fixture enum declared in the fixture (with a count constant, and one without) checked for
   completeness, and the same switch unlabelled passing; a RunType visitor with a nested `SubKind`-style switch
   passing; a `visitor` and an `every-kind` label on a function with no kind switch passing the switch checks but
   failing with no row test; a row test reached only through the receiver type, and one only through the entry
   that builds the walk; two labels naming one row test; a direct self-call failing, exempted by reason, and
   ignored on a visitor not taking a RunType; an `every-kind` helper ending in `panic("unreachable")`.
2. **The module guard** with the pending list. It fails until stage 3 lands, so stages 2 and 3 share a commit or
   the guard lands last.
3. **Labels and calls, package by package**, row tests named where they exist. The `KindRef`-less visitors pass
   (extra constant). Fix whatever the first run reports beyond the inventory.
4. **Missing row tests**, one commit per package. Form: loop `KindNever` (or `KindRef` when the function can see
   refs) to `NumKinds`; a table keyed by kind with the expected answer; a kind with no row fails; build the smallest
   node that reaches the arm (a container for member kinds, as `printerKinds` in convert does). Where several
   helpers in one file share fixtures, one table with a column per helper and one test named by all their labels
   (the codenode `TestKindWalks_KnowEveryKind` model). To write: the reflection classifiers (`FamilyOf`,
   `NonDataOf`, `MustValidateJson`, replacing the panic-only loop), typeprint (`admitMember`, `templateSpanText`),
   convert (`builderVisitor`, `literalValueVisitor`, `eagerTupleSlotVisitor`), schemadoc (`KindLabel`,
   `TemplateSpanSchemaText`, `keepObjectMember`, and `docVisitor` turned from "renders something" into an expected
   answer per kind), jsonsize (`jsonSizeVisitor`). A wrong answer found → fix it in its own commit with its own
   focused test.
5. **Canonical projection tied to `EachRefSlot`.** A convert test fills every child slot of a node (by Go
   reflection, like `TestEachRefSlot_CoversEveryChildSlot` does), each child named after its field, runs the
   projection, and checks: every "compared" slot shows up in the output, no "excluded" slot does, and compared plus
   excluded slots equal what `EachRefSlot` visits. Output unchanged. Rejected: rebuilding the projection on
   `EachRefSlot` (the callback does not say which field a child came from, and the projection must keep each slot
   in its own field).
6. **`apitypes` cycle guard.** `addMemberIDs` keeps the set of `PublicApi` types on the current path; a type met
   again is recorded as one member with its type id (the type id computer already handles recursive types) instead
   of being expanded. Server and client run the same function, so the parity compare stays fair. Test: the repro
   above finishes and gives a finite, stable id map. Rejected: a depth cap (an arbitrary number, and cuts legit deep
   route trees).
7. **Contributor rule.** Compact `ts-go-runtypes/AGENTS.md` (blocker 2), then add to the visitor section: the three
   labels and what each promises, that the contract test runs per package and the module guard makes new packages
   call it, and that switches in tests are exempt. Keep "Break one row on purpose, watch the test fail". Leave at
   least one line free for part 3's TS contract test line (owner decision).

## Tests

All Go unit tests (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`):

- Helper fixtures: one per failure, plus a clean one (stage 1). Break-on-purpose run by hand once on a real
  package too: drop a `case` from `KindLabel`, rename a row test, add a `default`; each must fail with a clear
  message naming file, function and fix.
- Module guard (stage 2), its pending list's staleness check included.
- About ten new or strengthened row tests (stage 4), each broken once on purpose before trusting it.
- Canonical slot test (stage 5), `apitypes` cycle test (stage 6).
- Marker API not involved: no `getRunTypeId` pairing needed.

## Docs

None for users: no page, option or output changes. The contributor rule in `ts-go-runtypes/AGENTS.md` gains the
labels and the contract test (stage 7).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: the contract test is static, and row tests are exhaustive over the kind enum already.

## Out of scope

- `cachegen/typefunctions` and `codenode`: labels, row tests, the `formatNoopVisitor` and
  `removeUnknownKeysNoopVisitor` answers, the `jsonKindsVisitor` front-door exemption or move (part 2, reusing this
  helper unchanged, deleting its pending-list entries).
- TS row tests and the TS contract test, plus its one line in the contributor rule (part 3).
- Other enums in part-1 packages (convert's `DeclKind`, which already has `TestDeclKind_EveryKindAnswersEveryQuestion`):
  not RunType kinds; nobody.
- tsgo syntax-kind switches (`apitypes`, `routerrules`, `purefunctions`, ...): exempt by the rule; nobody.

## Limits

- Kind tests written as `if node.Kind == …` chains or tagless `switch { case node.Kind == … }` are not seen (about
  90 such comparisons in part-1 packages, nearly all yes/no checks the rule allows). A walk written that way
  escapes the contract.
- The reach check matches by name (blocker 4), and also accepts the receiver type or the entry that builds the
  walk: a label naming a test that reaches a same-named method, the same receiver type or the same entry still
  passes.
- Switches in `_test.go` files are not checked unless their function carries a label.
- A visitor that skips its front door through a helper (indirect recursion) is not caught; only a direct self-call
  is.

## What shipped

Built as designed, with these differences:

- **Helper**: `pkg/testfixtures/visitorcontract`, one export `Check(t, frontDoorExempt)` (callers pass `nil`).
  Each finding has a stable rule code. Rules added beyond the design, each with a fixture: `kind-subset` on a
  function with no RunType-kind switch fails, an unknown or doubled `//mion:` label fails, a label with the wrong
  argument count fails (`kind-subset` takes none, the other two exactly one), an exemption entry that names no
  self-calling visitor fails. An enum with no count constant counts as looped when the row test names
  every member. Module paths and kinds are read from source, so the fixtures under `testdata/` are never compiled.
- **Module guard** lands after the callers (every commit stays green). It also fails on a pending entry naming no
  package.
- **Row tests**: `TestKindClassifiers_EveryKindHasARow` (replaces `TestFamilyOf_EveryDeclaredKind`, named by
  `FamilyOf`, `NonDataOf`, `MustValidateJson`), `TestAdmitMember_…`, `TestTemplateSpanText_…`,
  `TestJsonSizeVisitor_…`, `TestDocVisitor_EveryKindHasARow` (replaces `TestDocVisitor_EveryKindRenders`),
  `TestKindLabel_…`, `TestTemplateSpanSchemaText_…`, `TestKeepObjectMember_…`, `TestBuilderVisitor_…`,
  `TestLiteralValueVisitor_…`, `TestEagerTupleSlotVisitor_…`. Canonical: `TestCanonicalGraph_CopiesEveryComparedSlot`.
- **Bug found by a new row test**: the Go drizzle literal walk (`literalValueVisitor`, `convert/drizzle.go`) refused
  `null`, so a column with `default: [null]` did not convert. Fixed (`TestDrizzle_NullDefaultPrints`). The TS twin
  stays part 3's.
- **apitypes**: the path set is keyed by the checker's type; the repro test runs under a 2 s deadline so an unguarded
  cycle fails instead of exhausting memory.
- **Contributor rule**: compacting `ts-go-runtypes/AGENTS.md` moved its extension points section to
  `ts-go-runtypes/pkg/cli/AGENTS.md`; the file is at 93 lines after the new visitor lines.

## Done when

- Every non-test RunType-kind switch in the eight packages carries a label, and each package's contract test passes.
- Every `visitor` / `every-kind` label names a row test that exists, loops every kind and reaches it; every
  `…_EveryKindHasARow` test is named by a label.
- The module guard passes, listing only part 2's packages as pending.
- The `apitypes` repro finishes with a finite id map; the canonical slot test passes with no output change.
- `ts-go-runtypes/AGENTS.md` describes the labels and the contract test, within the line limits, with a line left
  for part 3.
- Every bug a new test found is fixed in its own commit with its own test.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
