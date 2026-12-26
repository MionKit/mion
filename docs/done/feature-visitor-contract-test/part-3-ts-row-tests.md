---
type: chore
spec: full-plan
size: medium
status: done
created: 2026-12-26
final-size: medium
---

# TS visitors: a row test per kind for every walk, and a contract test that keeps it so

## Size

`medium`: JS only, one PR. Row tests for 14 walks in three packages (`run-types`, `core`, `drizzle-orm`) on one
small shared helper, one AST contract test in `devtools`, two small fixes (the mock walker's child match, the
guide sample; part 1 fixed the drizzle-orm `null` default), one rule line. No new abstraction, flag or diagnostic. Re-sized after the owner's
2026-12-26 decisions: the mock walker rows went out (fewer rows), the contract test and two fixes came in. Net about
the same, still `medium`, at the top of it.

Final: `medium`, as planned. 15 row tests (13 visitors, 2 helpers), the contract test, 3 fixes, one rule line.

## Problem

A TS visitor is one function with one `switch` on the node's `kind`, every kind listed, and
`default: { kind satisfies never; ... }`. Typecheck then fails on a missing kind. It never checks the answer a
kind gets. A row written in a hurry (a kind put on the wrong shared `case` line) passes lint, typecheck and every
test that never sends that kind. No TS walk today has a test that tries every kind, and nothing asks a writer for
one.

Go solved the same problem with the per-walk `..._EveryKindHasARow` test (loops over every kind, runs the real
function, fails on a missing or wrong row), and part 1 makes it enforced. This part gives TS walks the same test,
adds the TS twin of the enforcement, and fixes what the rows prove wrong.

Tiny example of what a row test catches (found by reading the code, not yet run; see Blockers):

```ts
// run-types mocking: `Date[]` with a `contains` rule asks the mock walker to match a candidate against a class
// likely today: throws "cannot test a candidate against child kind 20"
```

## Context

### How TS walks over kinds work today

- A RunType node is a plain object written by the Go resolver: `kind` (a number from `RunTypeKind`, generated from
  Go into `packages/run-types/src/go-generated/runTypeKind.generated.ts`), plus slots that depend on the kind
  (`child`, `children`, `literal`, `values`, `subKind`, `index`, `parameters`, `return`, ...).
- There are 37 kinds: 36 real ones (`never` = 0 to `callSignature` = 35) and `ref` (-1), the "points at type id X"
  slot. `RunTypeKindName` covers all 37, `ref` included, so "one row per kind and `ref`" means one row per name.
- Kinds the wire never carries to JS, but which every walk still lists:
  - `intersection`: Go collapses it before writing ("so consumers never see a raw KindIntersection on the wire",
    in the Go runtype serializer). Re-check: search the Go serializer for that sentence.
  - `ref`: the cache loader shares one object per cyclic type, so walks see the target, not a `ref` node (comment
    on `mockRunType`). Hand-built nodes still reach it.
  - `typeParameter`, `infer`: type-level only.
  Their rows pin the defensive answer. A row is still needed: a node built by hand, or a future resolver change,
  reaches them.
- Since the earlier "visitor one pattern" feature merged, every TS walk casts `node.kind as RunTypeKindValue`
  (drizzle-orm uses its local `reflectedKinds`, checked `satisfies typeof RunTypeKind`, so the kind is still the
  union) and ends in `default: { kind satisfies never; <fallback> }`. The `default` keeps an answer right for any
  kind, else throws the version-mismatch error (owner decision of the merged "TS visitors: throw on an unknown
  kind" todo). This part changes no `default`.

### The walks, counted on main (`3fadf23`, 2026-12-26, after parts 1, 2 and 2b)

Re-check: list every function whose body has a `switch` ending in `kind satisfies never` (or `k satisfies never`)
over `RunTypeKindValue`, in `packages/*/src` and `packages/*/test`. Leave out the fuzz generator's own `TypeShape`
and `Decl` walks (`shape satisfies never`, `decl satisfies never`): they walk the generator's type model, not
RunType kinds (owner decision of the merged "fuzz shape walks" todo).

16 functions named `...Visitor`, none with a per-kind row test. 13 get rows here, 3 are exempt (owner decisions
below):

| Walk | Package / area | Front door today | Answer shape | Here |
| --- | --- | --- | --- | --- |
| `mockVisitor` | run-types, mocking (shipped) | `mockRunType` | a mock value, or a throw | exempt |
| `childMatchVisitor` | run-types, mocking (shipped) | `childSchemaMatches` | boolean, or a sampling throw | exempt, class bug fixed |
| `describeVisitor` | private-examples, the guide sample | none (module runs it on import) | a TS-like string | exempt, crash fixed |
| `headerNamesVisitor` | core (shipped, client bundle) | `getHeaderNamesFromRunType` (one line) | header names or `undefined` | rows |
| `literalValueVisitor` | drizzle-orm (shipped) | `literalValue` (private, adds a cycle guard) | the literal value, or a throw | rows (`null` fixed in part 1) |
| `jsonSchemaVisitor` | run-types `test/features/jsonSchemaOutput.proto.ts` | `walk` / `runTypeToJsonSchema` | a schema, `DROP`, or a throw | rows |
| `invalidValueVisitor` | run-types fuzz `value/invalidValue.ts` | itself (exported) | `{value, proven}` | rows |
| `mutationTargetVisitor` | same file | `collectMutationTargets` | target list | rows |
| `cloneVisitor` | fuzz `cloning/referenceClone.ts` | the module's clone entry (needs a ref table) | cloned value | rows |
| `extrasPositionVisitor` | fuzz `cloning/extrasValue.ts` | `collectExtrasPositions` | path list | rows |
| `unknownKeyPositionVisitor` | fuzz `value/unknownKeyPositions.ts` | `collectUnknownKeyPositions` | position list | rows |
| `declaresEveryKeyVisitor` | same file | `wireKeyAdmitted` (mixes it with the next one) | boolean | rows |
| `containersBelowVisitor` | same file | `wireKeyAdmitted` | node list | rows |
| `memberMismatchVisitor` | fuzz `type/dataOnlyOracle.ts` | itself (exported) | message list | rows |
| `heldNonDataGapVisitor` | same file | `heldNonDataGaps` (it is a closure inside it) | gap paths | rows |
| `holdsNoDataVisitor` | same file | private, used by the gap walk | boolean | rows |

4 more full-kind switches, not named `...Visitor` on purpose (the rule: "a one-node helper whose fallback answers
kinds it never names lists every kind, same name"):
- `restElementType` (`referenceClone.ts`) and `restMemberElement` (`unknownKeyPositions.ts`): fuzz oracle
  helpers, rows here.
- `kindMatchesValue` and `negativeFor` (run-types `mocking/mockInvalid.ts`): part of the runtime mock generator
  (the invalid-mock half). No rows, for the same reason as `mockVisitor` (decision 1 below applied to its two
  helpers; the owner named only the two visitors, so the plan review may overrule this). The contract test does
  not require them, since they are not named `...Visitor`.

Corrections to the umbrella's part 3 line, written 2026-12-16: the names it lists still exist. It names only the
11 test-side walks; the shipped and sample walks (`headerNamesVisitor`, `literalValueVisitor`, and the three
exempt ones) and the 4 helpers were missing, though its rule is "every TS `...Visitor` in `packages/`". No TS walk
had a row test then or now.

### Owner decisions (2026-12-26)

1. **The runtime mock generator is going away.** A later feature (generated mock functions per type) replaces it.
   So no row tests for `mockVisitor` and `childMatchVisitor`. But the `childMatchVisitor` class bug (Blocker 5)
   is fixed now, shown failing first, with its own test.
2. **The guide sample `describeVisitor`:** no row test (`private-examples` has no Vitest project, and the module
   runs a marker on import). Fix its bigint-literal crash (print `10n`) and its unique-symbol literal printing
   `undefined`.
3. **TS contract test: yes**, at `packages/devtools/test/visitor-rows-contracts.test.ts`, TypeScript parser, both
   directions, with an exemption list giving a reason per entry. The reasons say what the walk is, never a todo
   file name: for the two mock walker visitors "runtime mock generator, replaced by generated mocks"; for
   `describeVisitor` "docs sample in a package with no test runner; typecheck proves every kind is listed".
4. Re-size after these changes (done: still `medium`).

Earlier umbrella decisions: row tests are "one row per kind, run against the real function". TS needs no tool for
the missing-kind check (typecheck does it). Output changes only where a test proves a bug, each fix with its own
test.

### Existing tests near these walks

- `invalidValue.unit.test.ts`, `dataOnlyOracle.unit.test.ts`, `fromType.spec.ts` (drizzle-orm),
  `mockCreditCard.test.ts` (mocking) already build nodes by hand and call the real function. That is the model.
  None tries every kind.
- `fromType.spec.ts` pins only an unknown kind (999) throwing the mismatch error.
- Go precedent to copy in spirit: `expectKindRows` in `ts-go-runtypes/pkg/schemadoc/kind_rows_test.go` loops over
  every kind, builds `&RunType{Kind: kind}`, compares with the expected set, then adds a few extra rows for
  shapes one kind alone does not show (a union with an `undefined` arm).
- `packages/devtools/test/repo-contracts.test.ts` already parses TS files with `ts.createSourceFile`: the
  precedent for the contract test.

### Rules that bind this part

- `packages/run-types/test/AGENTS.md`: tests go by what they check. A `features/` file must not grow
  per-node-family rows. Every new file in `suites/` or `features/` goes into the scriptc `SUITES` or
  `JS_ONLY_FILES` list (`scripts/core/scriptc-suites.mjs`); hand-built nodes with no marker give a
  `JS_ONLY_FILES` entry with a one-line reason.
- Tests live in each package's `test/`, never beside the code.
- Code that reads source code uses the TypeScript parser, never a regex (`code-style.md`). Binds the contract test.
- `packages/devtools/test/*-contracts.test.ts` pin cross-file invariants only, and never restate a single file's
  wording.
- No file names a `docs/todos/` or `docs/done/` doc (root `AGENTS.md`): the exemption reasons describe the walk.
- A removed thing leaves no trace (root `AGENTS.md`): when the mock walker is deleted, its exemption entries go
  with it. The contract test forces that (a stale entry fails).
- "Break one row on purpose, watch the test fail, then trust it" (the visitor rule, `ts-go-runtypes/AGENTS.md`).

## Blockers

**1. Most walks are private.** A row test must run the real function. Solution, per walk:
- Shipped modules: use the existing exported front door when it adds no kind logic
  (`getHeaderNamesFromRunType`). Where the door adds real logic, export the visitor or its thin guard from the
  module, never from the package index (`drizzle-orm/src/index.ts` and `run-types` use named exports, so a module
  export changes no public surface). `literalValue` (cycle guard plus visitor) is the drizzle door to export.
- Test-side modules (fuzz, the JSON Schema prototype): export the visitor directly. `heldNonDataGapVisitor` is a
  closure: test it through `heldNonDataGaps`, or lift it out if the rows need it bare.
- Check first whether a repo check fails on an unused or test-only export. If one does, use the door instead.
- Rejected: copy the switch into the test. It tests the copy.

**2. One bare node per kind does not show every answer.** A `literal` node's answer depends on the literal value,
`class` on its `subKind`, a wrapper on its `child`, a value walk on the value. Solution: one shared fixture per
kind (a minimal well-formed node: `literal` with a value, `enum` with values, a wrapper with a `string` child, a
container with one child, `class` as a plain user class, `indexSignature` with a key and value, a callable with
`parameters` and `return`, `ref` with an id), plus a matching valid value for value walks. Then walk-specific
extra rows for the sub-shapes that walk branches on (class `subKind` date / map / set / nonSerializable / user;
bigint, symbol and null literals; a tuple with a rest member; an object with an index signature; a union of two
arms). Same as the extra rows in the Go tests.

**3. Answers that throw.** Several walks refuse kinds with a throw (`literalValueVisitor`, `jsonSchemaVisitor`). A
row's expectation is a value, a predicate or an expected throw whose message names the kind.

**4. 14 walks times 37 kinds is a lot of rows.** One record row per kind would be about 600 lines. Solution: the
Go form. The helper takes answer groups (an answer and its list of kind names, like Go's
`expectKindRows(t, yes, fn)`) and fails at run time when a kind is in no group or in two. Typecheck checks the
names are real kinds. Rejected: `satisfies Record<RunTypeKindName, Row>` per walk: also exhaustive, but about
three times longer for the same check.

**5. Some rows will look wrong, and two bugs are already known.** Each surprising answer is either a bug (fix
it, own failing-first test, own commit) or a deliberate choice (keep it, the row's group says why in a few words).
- **`childMatchVisitor` refuses every `class` (likely; owner: fix now).** It throws "cannot test a candidate
  against child kind 20" for a Date, URL, Map, Set, Temporal or user class. The mock walker calls
  `childSchemaMatches(item, child)` with the array's item type when an array has a `contains` rule, and with the
  key and value types of a Map with a `contains` rule. So `Date[]`, a user-class array, or `Map<string, Date>`
  with a `contains` rule likely cannot be mocked. Prove it first: mock each of the three through the real resolver
  (a `suites/mocking/` test) and watch it fail. Fix: a user class matches like an object literal (same member
  walk), a builtin by its `subKind` (`instanceof Date` / `URL` / `Map` / `Set`, the Temporal type by its
  constructor, checking keys and values for Map and Set where the node carries them), a non-serializable class
  stays refused. No row table for this walk (decision 1); the three types are the test.
- **`describeVisitor` crashes on a bigint literal, prints `undefined` for a unique symbol.** Go writes a bigint
  literal as a real `BigInt` (decimal string plus the `bigint` flag, wrapped by the renderer), and the sample
  prints a literal with `JSON.stringify`, which throws "Do not know how to serialize a BigInt". A unique-symbol
  literal (a `literal` node with the `symbol` flag) gives `JSON.stringify(symbol)` = `undefined`. Fix: a bigint
  prints `10n`, a unique symbol prints `unique symbol` (check what the `literal` slot holds for it at run time).
  Keep the sample short: it is a page readers copy. No test project exists there (decision 2): check by running
  the sample once by hand on a type with both literals, and say so in the PR.
- **Coverage gaps, not wrong answers (fix only if cheap):** `unknownKeyPositionVisitor` and
  `extrasPositionVisitor` stop at a bare `indexSignature` root (the clone walk treats it as an object holding
  that index signature) and plant nothing below it. A missed plant only costs fuzz coverage. Decide per row.
- Go mirrors: `holdsNoDataVisitor` mirrors Go's `ValueNonData` (only through `notSupported` leaves); the
  reference clone walks mirror the Go clone emitters. A row that disagrees with the Go walk's row is a finding.

**6. The host must be bootstrapped.** Planning ran on a host where `pnpm exec vitest run` failed in the resolver
client during plugin start. Run the mion-setup skill before trusting any result. Never report "tests pass" from an
unbuilt host.

**7. Shared edits with part 1.** Part 1 writes the Go labels and the Go contract test into the visitor rule in
`ts-go-runtypes/AGENTS.md`. This part adds the TS lines (row test title, TS contract test) to the same rule
section, plus root `AGENTS.md` if the TS form lives there. Rebase onto whichever lands first. No code file is
shared with parts 1 or 2.

**8. The exemptions must not outlive what they exempt.** When the mock walker is deleted, its entries must go too
(root `AGENTS.md`: a removed thing leaves no trace). Solution: the contract test fails on an exemption naming a
function that no longer exists, so the deleting PR has to remove the entry.

## Design

### End state

- **One shared row helper** in `packages/run-types/test/util/` (for example `kindRows.ts`):
  `expectKindRows(groups, run, fixture?)`. It loops over every `RunTypeKindName`, builds the kind's fixture
  (default: the shared fixture, overridable per walk), runs the real function and compares with the group's
  expected answer (value, predicate, or expected throw). It fails on a kind in no group, a kind in two groups, or a
  wrong answer, and names the kind in the failure. It also exports the per-kind fixtures and sample values.
- **core and drizzle-orm** cannot import `run-types`' test folder. Each gets a few-line local loop over its own
  kind table: `RunTypeKind` (core imports it as a value) or `reflectedKinds` (drizzle-orm's local copy), with the
  same "every kind exactly once" check. Rejected: export the helper from `run-types` (test code in a shipped
  package, for two callers).
- **A row test per walk**, one `describe` per walk titled `<walkName> every kind has a row` (the title is what
  the contract test reads). Placement, by `test/AGENTS.md`:
  - fuzz walks and their two helpers: in each module's existing `*.unit.test.ts`, or a new one beside it
    (`referenceClone`, `extrasValue` and `unknownKeyPositions` have none).
  - `jsonSchemaVisitor`: in the prototype's own test file. The kind table is the prototype's unit test, not a
    feature check over real types. Flag it in the PR; moving the prototype to a suite is out of scope.
  - `headerNamesVisitor`: `packages/core/test/runtypes/mionAdapter.spec.ts`.
  - `literalValueVisitor`: `packages/drizzle-orm/test/fromType.spec.ts`.
- **The TS contract test**, `packages/devtools/test/visitor-rows-contracts.test.ts`:
  - Parses every `.ts` file under `packages/*/src` and `packages/*/test` (skip `node_modules`, dists,
    `go-generated`, `third_party`) with the TypeScript parser.
  - Collects function names ending in `Visitor` (function declarations, and `const` arrow or function
    expressions, closures included), with their file.
  - Collects every `describe` call whose first argument is a string literal ending in ` every kind has a row`,
    and reads the walk name from it.
  - Holds an exemption list: file, function name, reason (decision 3's wording).
  - Fails when: a visitor is neither named by such a `describe` nor exempt; a `describe` names a function that
    does not exist (any function counts, so the two fuzz helpers can have rows too); an exemption names a function
    that does not exist (Blocker 8); an exempt function also has a row `describe` (pick one).
  - Its own check: a planted visitor with no row fails, a row naming a missing function fails, a stale exemption
    fails (run on small in-memory sources through the same parsing function, so the real tree is not edited).
  - Rejected: a name convention with no checker (today's state: nothing reminds a writer); a regex over the files
    (code-style forbids it, breaks on a string or a comment); a lint rule (more code for the same check, and it
    must see test files across packages).
- **Fixes**, each with its own failing-first test and commit: `childMatchVisitor` classes, `describeVisitor` bigint and unique symbol (checked by hand, no test project).
- **Rule line** in the visitor rule: every TS walk has a `<walkName> every kind has a row` test; the TS contract
  test checks it; an exemption needs a reason saying what the walk is.

### Stages (each leaves the tree green)

1. Bootstrap the host. Add the shared helper and fixtures, with a self-test: a group set missing a kind fails, and
   so does a kind in two groups.
2. The `childMatchVisitor` class fix: three failing mocking tests (`Date[]`, a user-class array,
   `Map<string, Date>`, each with a `contains` rule), then the fix.
3. Shipped walks with rows: core header names, drizzle-orm literal. Derive each group from today's code, then
   question every group.
4. Fuzz walks (10 plus `restElementType`, `restMemberElement`). Fixes here are test code; a fuzz fix must keep
   seed-pinned draws in the same order (fuzzy-testing skill).
5. `jsonSchemaVisitor`.
6. `describeVisitor` bigint and unique-symbol fix, checked by hand.
7. The TS contract test with its exemption list, and the rule line.
8. Every row test: break one row on purpose, see the failure name the kind, restore. Same for the contract test:
   delete one row `describe`, see it fail, restore.

### Options rejected for the row tests

- Snapshot answers (`toMatchSnapshot`): a snapshot update accepts every row without review, which is the step
  that finds bugs.
- Rows from real types through the resolver: slow, needs the binary, and cannot reach the kinds the wire never
  carries (`intersection`, `ref`, `typeParameter`, `infer`).
- A no-crash smoke over every kind (like Go's `TestNonDataAgreement_RootThrowsWithItsOwnCode`): it never checks
  an answer, which is the point of a row.
- Checking TS rows against the Go walk's rows by machine (`holdsNoDataVisitor` against `ValueNonData`): it couples
  the test suites across languages for three walks. Reading the Go row during review is enough.
- Rows for the mock walker anyway: owner decision 1, the walker is being replaced.
- A Vitest project for `private-examples` to test one sample: owner decision 2.

## Tests

- JS unit (Vitest), hand-built nodes, no resolver for the rows themselves.
- Per walk with rows: every kind name in exactly one group, the extra sub-shape rows, the failure names the kind.
- Helper self-test: a missing kind and a duplicate kind each fail.
- Contract test: passes on the tree; its own cases (planted visitor without a row, row naming a missing function,
  stale exemption, exempt function with a row) each fail.
- Fixes: the `childMatchVisitor` class fix through mocking tests on real types with a `contains` rule, in
  `suites/mocking/` (check whether the new file needs a scriptc list entry: it uses markers, so it may go into
  `SUITES`, else `JS_ONLY_FILES` with the reason). Each seen failing before the fix.
- No marker API changes, so the "both `getRunTypeId` call shapes" rule does not apply.

## Docs

- The guide page `container/website/content/02.runtypes/02.guide/02.reflection.md`, existing section "Walking the
  RunType Graph": it imports `describeVisitor` through `code-import`, so the fixed sample shows there. Refresh the
  page's code-import timestamp if the repo's tooling asks for it.
- The visitor rule in `ts-go-runtypes/AGENTS.md` (and root `AGENTS.md` where the TS form lives): the TS row test
  and contract test line.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new. This part adds rows to the fuzz oracles' own walks, which makes the existing fuzz runs more trustworthy.
Seed-pinned fuzz runs must give the same types and values after any oracle fix.

## Out of scope

- Go walks: part 1 (`reflection`, `typeprint`, `convert`, `schemadoc`, `apitypes`, `routerrules`) and part 2
  (`typefunctions`).
- Row tests for the runtime mock generator (`mockVisitor`, `childMatchVisitor`, `kindMatchesValue`,
  `negativeFor`): the later generated-mocks feature replaces it and removes its exemption entries.
- The fuzz generator's `TypeShape` / `Decl` walks: not RunType kinds (already exhaustive switches).
- Moving the JSON Schema prototype out of `features/`: nobody; it stays a prototype.
- Changing any `default` body: settled by the earlier "TS default throw" decision.

## Limits

- A row test pins one answer per kind and the sub-shapes listed. A wrong answer that shows only on a deeper shape
  (a nested union inside a class) can still pass. The fuzz runs remain the net for those.
- The mock walker keeps no row tests until it is replaced: a wrong row there is caught only by the mocking suites.
- The guide sample has no automated test: a future edit can break it again, caught only by typecheck (missing
  kind) or by a reader.
- The contract test only sees functions named `...Visitor`. A full-kind helper with another name (allowed by the
  rule) needs a row test by review, not by the checker.

## What shipped

Built as designed, with these differences:

- **Front doors, few new exports.** core rows run through `getHeaderNamesFromRunType`, drizzle-orm rows through
  the column config path of `buildRtTableFromGraph` (the real `literalValue` door), and `jsonSchemaVisitor` rows
  through `runTypeToJsonSchema`: no shipped module gained an export. Test-side fuzz modules export their visitors
  bare (`mutationTargetVisitor`, `extrasPositionVisitor`, `unknownKeyPositionVisitor`, `declaresEveryKeyVisitor`,
  `containersBelowVisitor`, `restMemberElement`, `holdsNoDataVisitor`, `restElementType`), since their doors unwrap
  property-like kinds. `cloneVisitor` runs through `referenceClone`, `heldNonDataGapVisitor` through
  `heldNonDataGaps`. No repo check flags an unused export.
- **Helper**: `packages/run-types/test/util/kindRows.ts` (`expectKindRows`, `kindFixture`, `kindSample`, `rtNode`;
  its two per-kind switches list every kind, ending in `satisfies never`),
  self-tested in `kindRows.test.ts`. Walks whose answer depends on held non-data pass their own fixture.
- **The `childMatchVisitor` fix also covers `Set<Date>`, `URL[]` and `Temporal.PlainDate[]`**, and the test uses
  class `contains` children (`Date[]` containing a `Date`): a `contains: unknown` child draws non-class items,
  which the walker rightly calls contradictory. A user class skips its methods, as the validators and the mock
  builder do (the fixture class has one). The URL and Temporal cases are left out of the scriptc run (no lowering).
  A Date, URL or Temporal node with a format annotation still refuses (its bounds are not reproduced). Mock output
  changes only for these types, which threw before; no generated function changes, so no `behaviour-change` label.
- **One more bug found by the rows**: the unknown-key wire judge (`declaresEveryKeyVisitor`,
  `containersBelowVisitor`) refused a key under a bare index-signature root, which the reference clone reads as an
  object holding the signature. Fixed (a false refusal fails the oracle on correct code). It only judges results,
  so no seed-pinned draw changed.
- **Rows that pin a defensive answer** (no change): an `intersection` (never on the wire) clones to `{}` and has no
  mutation target, its children being member types, not properties; a bare index-signature root plants no extra or
  unknown key (coverage only).
- **Guide sample**: besides `10n` and `unique symbol`, its printed-output comment listed the union in another order
  than the walk prints. Fixed. Checked by hand: a one-off Vite build of the sample with a `{big: 10n; tag: typeof
  tag}` type printed `{ big: 10n; tag: unique symbol }`.
- **`jsonSchemaVisitor` rows stay in the prototype's `features/` test file**, against the `test/AGENTS.md` rule
  that a `features/` file grows no per-kind rows: moving the prototype to a suite is out of scope (above). Flagged
  in the PR.
- **Contract test**: also reads that `kindMatchesValue` and `negativeFor` are not `...Visitor`s, so it does not
  require them (said in its header comment).
- **Breaking a row**: each walk's code was broken for one kind (a wrong early return); each row test failed and
  named the kind.

## Done when

- Every TS `...Visitor` in `packages/` not on the exemption list (13 on `3fadf23`, re-counted), plus
  `restElementType` and `restMemberElement`, has a `<walkName> every kind has a row` test: every kind name in
  exactly one group, extra rows for the sub-shapes the walk branches on, run against the real function. Each was
  seen failing on a row broken on purpose.
- `visitor-rows-contracts.test.ts` passes, with exactly three exemptions (`mockVisitor`, `childMatchVisitor`,
  `describeVisitor`), each with a reason saying what the walk is. Its own failure cases pass.
- Fixed, each with its own failing-first test and its own commit: `Date[]`, a
  user-class array and `Map<string, Date>` with a `contains` rule mock without the child-kind error. The guide
  sample prints a bigint literal as `10n` and a unique symbol without `undefined`, checked by hand.
- Every other bug a row proved is fixed the same way.
- The visitor rule carries the TS row test and contract test line.
- `pnpm run lint`, `pnpm run format` and the touched packages' tests green on a bootstrapped host. New
  `suites/` / `features/` files are in the scriptc lists.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
