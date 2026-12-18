---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-17
---

# Visitor part 5b: TS fuzz and test oracles, copied helpers

## Size

`medium`: one PR in one area (`packages/run-types/test/`: 6 files, 1 new helper file) plus `docs/FUZZING.md`.
Eleven walks and three one-node helpers move onto the visitor shape, all test code, no shipped code, no new
abstraction, no output change.

Final: `medium` as planned. Net +425 lines of test code (cap +480), ~450 of it the listed kinds.

## Problem

Part 5b of the umbrella `docs/todos/feature-visitor-one-pattern/feature.md` (read it first: the pattern, the
"Every part" rules and the "Owner decisions" live there).

The fuzz and test oracles walk `RunType` graphs with if-chains, or with a `switch` that ends in a `default`:

- Any kind they do not name gets "nothing here, don't go deeper" (or "share the value", or "not proven"). A new
  container kind would quietly shrink fuzz coverage, and no typecheck says so.
- Three walks re-test the kind before their switch (`unwrap` at the walk's own entry), one re-tests it inside a
  shared `case` (`walkBody`'s `string` / `templateLiteral`).
- `unwrap` and `FUNCTION_LIKE_KINDS` are copied three times, `isOpaqueValueType` and `isRestMember` twice each.

Preconditions: part 1 has merged (the rule docs carry the TS form `default: { kind satisfies never; ... }`) and
part 5a has merged (`mockKindSwitch` is `mockVisitor`, which `docs/FUZZING.md` and `invalidValue.ts` cite).

## Context

Verified at HEAD `ab2f061`. Paths are relative to `packages/run-types/test/` unless rooted. Part 5a touches only
`src/`, `core`, `drizzle-orm` and the guide example; nothing here overlaps it.

### Todo check (2026-12-18)

No commits in `6425a2d..219a39e` touch `packages/run-types/test/`, `docs/FUZZING.md` or the kind table. Every
pointer below still holds on `219a39e`; parts 1 and 5a hand the `docs/FUZZING.md` / `fuzz/README.md` wording here,
nothing here was done earlier. No change to scope, size or decisions.

### How the walks work today

| File:line | Walk | Shape today | Fallback for an unnamed kind |
| --- | --- | --- | --- |
| `fuzz/value/invalidValue.ts:54` | `invalidForKind` (exported) | `switch`, 28 kinds | `{value: FRESH_ALIEN(), proven: false}` |
| `fuzz/value/invalidValue.ts:182` | `walk` (mutation targets) | `unwrap`, then if-chain | `invalidForKind`, push if `proven` |
| `fuzz/cloning/referenceClone.ts:81` | `cloneNode` | `resolve`, then `switch`, 12 kinds | `return value` |
| `fuzz/cloning/extrasValue.ts:90` | `walk` (extras positions) | if-chain | nothing |
| `fuzz/value/unknownKeyPositions.ts:214` | `walk` (unknown-key positions) | if-chain | nothing |
| `fuzz/value/unknownKeyPositions.ts:354` | `declaresEveryKey` | `unwrap`, then if-chain | `false` |
| `fuzz/value/unknownKeyPositions.ts:363` | `containersBelow` | `unwrap`, then if-chain | `[]` |
| `fuzz/type/dataOnlyOracle.ts:182` | `holdsNoData` | `deref` + guards, then if-chain | `slotsOf` → `false` |
| `fuzz/type/dataOnlyOracle.ts:156` | `visit` in `heldNonDataGaps` | `deref` + guard, then if-chain | `slotsOf` → nothing |
| `fuzz/type/dataOnlyOracle.ts:90` | `memberMismatches` (exported) | `deref` + guards, then if-chain | `[]` |
| `features/jsonSchemaOutput.proto.ts:424` | `walkBody` | `switch`, 27 kinds | `fail('unhandled RunTypeKind ...')` |

- Kinds: `RunTypeKind` in `src/go-generated/runTypeKind.generated.ts:25-62`, 36 kinds plus `ref: -1`.
  `RunTypeKindValue` (line 66) includes `-1`, so every switch lists `ref`. Checked at `ab2f061` with `tsc --strict`:
  a switch over `node.kind as RunTypeKindValue` missing `callSignature` and `ref` fails with
  `Type '-1 | 35' does not satisfy the expected type 'never'`.
- `RunTypeKindValue` is exported from `@mionjs/run-types` (`src/index.ts:86`), so the proto (which imports the
  package) can name it.
- The value walks feed random picks: `mutateToInvalid` (`invalidValue.ts:277`), `mutateWithExtras`
  (`extrasValue.ts:148`), `plantUnknownKey` (`unknownKeyPositions.ts:313`) pick an entry by index with `rng`. The
  order in which a visitor pushes targets / positions must not change, or every seed replays differently.
- `features/jsonSchemaOutput.proto` is a scriptc suite (`scripts/core/scriptc-suites.mjs:222`, `noCompile: 0,
  noRun: 0`); `satisfies` already compiles there (`test/suites/cloning/Atomic.ts:231`).
- Unit coverage: `fuzz/value/invalidValue.unit.test.ts`, `fuzz/value/unknownKeyPositions.unit.test.ts`,
  `fuzz/type/dataOnlyOracle.unit.test.ts` (fuzz-unit lane, no binary), `features/jsonSchemaOutput.proto.test.ts`.
  `referenceClone` and `extrasValue` are reached only by `fuzz/cloning/cloneFuzz.integration.test.ts` (binary).

### Copied helpers today

- `FUNCTION_LIKE_KINDS`: identical in `extrasValue.ts:18`, `referenceClone.ts:25`, `unknownKeyPositions.ts:77`.
- `unwrap`: identical in `invalidValue.ts:158`, `extrasValue.ts:60`, `unknownKeyPositions.ts:80`.
- `isOpaqueValueType`: identical in `extrasValue.ts:22`, `unknownKeyPositions.ts:95`. The `referenceClone.ts:143`
  one also answers true for a symbol literal (`flags` holds `'symbol'`), mirroring the Go `opaqueValueSlot`.
- `isRestMember`: identical in `extrasValue.ts:74`, `unknownKeyPositions.ts:136` (a `rest` node, a member wrapping
  one, or `flags: ['rest']`). `invalidValue.ts:255` has no `flags` check: a `flags`-marked rest member's first
  element is walked as a target there. Sound (the element is checked against the rest's element type), so not a
  bug, just a different answer.
- `hasIndexSignature` (`unknownKeyPositions.ts:114`, index or call signature child) is the same test as the
  children scan inside `extrasValue.ts:33` `isPlainObjectContainer`.
- Different on purpose, stay local: `isPlainRecordValue` (3 copies, each excludes a different set of natives),
  `atPath` (2, different path types), `isObjectish` / `isObjectContainer` / `isObjectShape` (`?? none` vs strict
  `=== none` on `subKind`).

### Decisions taken in this plan (each with its reason)

- **Names.** `invalidForKind` → `invalidValueVisitor`; `invalidValue.ts` `walk` → `mutationTargetVisitor`;
  `cloneNode` → `cloneVisitor`; `extrasValue.ts` `walk` → `extrasPositionVisitor`; `unknownKeyPositions.ts` `walk`
  → `unknownKeyPositionVisitor`; `declaresEveryKey` → `declaresEveryKeyVisitor`; `containersBelow` →
  `containersBelowVisitor`; `holdsNoData` → `holdsNoDataVisitor`; the `visit` closure in `heldNonDataGaps` →
  `heldNonDataGapVisitor`; `memberMismatches` → `memberMismatchVisitor`; `walkBody` → `jsonSchemaVisitor`.
  Public entries keep their names (`collectMutationTargets`, `mutateToInvalid`, `referenceClone`,
  `collectExtrasPositions`, `collectUnknownKeyPositions`, `wireKeyAdmitted`, `heldNonDataGaps`,
  `checkDataOnlyMembers`, `runTypeToJsonSchema`), as part 1 kept `ValueNonData`.
- **Eight oracle walks, owner decision.** The owner said yes to the 7 (the 3 position collectors,
  `declaresEveryKey`, `containersBelow`, `holdsNoData`, the `heldNonDataGaps` visit), then yes to an 8th,
  `memberMismatches`: same shape (if-chain on `T`'s kind, silent `[]` for the rest), no other part takes it.
- **TS form.** `const k = node.kind as RunTypeKindValue` (named `k` where the file aliases `const kind =
  RunTypeKind`, else `kind`), one `switch (k)`, every kind and `ref` listed, then
  `default: { k satisfies never; <today's fallback> }` (owner decision: keep the old fallback; throwing is its own
  guidelines todo). A void visitor's default is `{ k satisfies never; return; }`.
- **Formerly-defaulted kinds share one `case` line** returning exactly today's answer (owner decision):

  | Visitor | Kinds added to one shared line | Answer kept |
  | --- | --- | --- |
  | `invalidValueVisitor` | method, function, promise, typeParameter, enumMember, methodSignature, infer, callSignature, ref | `{value: FRESH_ALIEN(), proven: false}` |
  | `cloneVisitor` | never, any, unknown, void, object, string, number, boolean, symbol, bigint, null, undefined, literal, templateLiteral, method, function, promise, typeParameter, enum, enumMember, rest, methodSignature, infer, callSignature, ref | `return value` (the old `default` comment moves onto this line) |
  | `jsonSchemaVisitor` | property, parameter, typeParameter, tupleMember, enumMember, rest, indexSignature, propertySignature, infer, ref | `fail(\`unhandled RunTypeKind ${kindOf(node)} (prototype scope)\`)` |

  The if-chain walks list every kind by construction (Plan, per visitor).
- **`unwrap` at a walk's own entry moves into wrapper cases.** It is a kind test before the switch (umbrella: "never
  a second kind dispatch before the switch"). `mutationTargetVisitor`, `declaresEveryKeyVisitor` and
  `containersBelowVisitor` get `case property, propertySignature, parameter, tupleMember:` → recurse on
  `node.child` when set, else the answer a bare wrapper got today (checked: no target / `false` / `[]`). Same
  result as the `unwrap` loop, one level per call. Rejected: keeping `unwrap` as a front door (wrappers are kinds
  with their own case in Go too).
- **`unwrap` at a child call site stays.** Callers that unwrap the child they pass (`collect*` roots,
  `mutateToInvalid`, the extras tuple slot, the unknown-key array / tuple / Map / Set slots, `unionIsCarveOut`,
  `soleUnionMemberFor`, `isUnionType`) keep it: it reads the child slot. In `extrasPositionVisitor` and
  `unknownKeyPositionVisitor` a wrapper kind stays a no-op (today's answer), so nothing there changes.
- **Front doors stay before the switch:** `referenceClone`'s `resolve` and `dataOnlyOracle`'s `deref` (resolve
  refs, like the umbrella's front door); the `visited` / `onStack` / pair `seen` guards and the depth limit; the
  proto's `walk` (`$defs` for `isCircular`, stack guard); `holdsNoData`'s `node.notSupported → true` (the Go
  side's non-data verdict, read off the node: owner decision "a front-door pre-answer ... may run before the
  switch"). `ref` still gets its `case` with today's answer (a `deref` past 16 hops can leave one).
- **Stop rules on a child stay:** `isOpaqueValueType` before recursing into a member value, `isNonData` in the
  proto's `walkMember` / `unionSchema`. Same reason as part 1 keeping `NonDataOf` in `visit`: a predicate on the
  child, not a second dispatch on the node being visited.
- **One-node helpers follow the umbrella rule** (owner decision: a helper that looks at one node and never visits
  children lists every kind when its fallback answers for kinds it never names, and keeps its name; a plain "is
  it one of these few kinds?" yes/no stays). Checked every helper these files keep:
  - List every kind (shared `case` lines, `ref`, TS default with today's fallback), name kept:
    `restElementType` (`referenceClone.ts:269`, switch on
    `member.kind`: `rest` today's line 270, every other kind today's 271-274), `restMemberElement`
    (`unknownKeyPositions.ts:405`, `rest` → `member`, every other kind today's 407-408).
  - Split instead (shipped, orchestrator-approved to hold the line cap): `slotsOf` (`dataOnlyOracle.ts:214`,
    fallback `[]`) is only reached from the array / tuple / class cases, so it became an inline array slot,
    `tupleSlots` and `entrySlots` (Map / Set arguments, `[]` for any other SubKind), each from its own case. No
    helper keeps a fallback for kinds it never names, with no 37-kind switch.
  - Plain yes/no, stay: `isKeptNative`, `isMapOrSet`, `isObjectish`, `isObjectShape`, `isUnionType`,
    `isRestMember` / `isRestNodeMember`, `isOpaqueValueType` / `isOpaqueCloneValue`, `hasIndexSignature`,
    `isNonData`, `coarseClassMatches` (yes/no per value class), `unionIsCarveOut`.
  - Not a one-node kind helper, stay: `soleUnionMemberFor` (the union case's member pick), `cloneUnion`'s member
    pick, the member filters (`keptMembers`, `cloneShapedObject`, `objectSchema`: part 1's `skippedMembers`
    precedent), the `SubKind` switches (`invalidForClass`, `temporalSchema`, `paramChildBySubKind`,
    `TEMPORAL_BUILTIN`: part 1 keeps `SubKind` switches).
- **Helpers that die** (their kinds become case lines): `isObjectContainer` and `NON_TARGET_KINDS`
  (`invalidValue.ts:149,234`), `isPlainObjectContainer` (`extrasValue.ts:33`), `isOpenType`
  (`unknownKeyPositions.ts:348`). Each is used only by the walk it guards (checked by grep).
- **Shared copies move to one new file, `fuzz/core/runTypeNodes.ts`** (`core/` = shared fuzz helpers):
  `FUNCTION_LIKE_KINDS`, `unwrap`, `isRestMember` (the `flags`-aware one), `isOpaqueValueType` (the plain one),
  `hasIndexSignature`. Bodies and doc comments as today. Different on purpose, kept local and renamed so no two
  helpers share a name with different answers: `invalidValue.ts`'s `isRestMember` → `isRestNodeMember`;
  `referenceClone.ts`'s `isOpaqueValueType` → `isOpaqueCloneValue(node)` = shared `isOpaqueValueType(node)` or the
  symbol-literal test. Fixing either difference is a behaviour change, out of a pure move.
- **Not walks, stay as they are:** `containsKeyedShape` (`unknownKeyPositions.ts:190`: kind-blind descent over
  `child` / `children` / `arguments`; its two kind tests only stop the search, so a new kind is still searched),
  `stripDropped` (dispatches on the value's runtime class), `mutationsOf` (value only), `randomRunType`
  (`core/runTypeGen.ts`, a generator, walks no graph).
- **No `Visitor` name elsewhere:** test code has none today (`rg "Visitor\b" packages/run-types/test` empty).

No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions" (the 8 oracle
walks, the one-node rule, the `shape.kind` switches left out).

## Plan

Branch from `origin/main` (after 5a). Before the first commit, run the differential probe once and keep its output
(Tests). Commits in this order, each Conventional, each green on
`pnpm exec vitest run --config packages/run-types/test/fuzz/vitest.fuzz-unit.config.ts` and
`pnpm --filter @mionjs/run-types run typecheck:test`.

1. **Rename only** (`refactor(run-types): name the fuzz oracle walks ...Visitor`). The 11 renames above at every
   use, identifiers inside comments and test titles too: `invalidValue.ts:11,54,103,178,182,197,206,218,229,
   281`, `invalidValue.unit.test.ts:4,22-48`, `referenceClone.ts:29,81,113,131,217,223,239,255,260,284,285,294,
   310,312,318-321`, `extrasValue.ts:86,90,106,115,127`, `unknownKeyPositions.ts:210,214,233,251,259,270,284,285,
   294,337,341,354,358,363,367`, `dataOnlyOracle.ts:74,90,105,156,162,163,175,177,182,189,198,206`,
   `dataOnlyOracle.unit.test.ts:12,68-79`, `jsonSchemaOutput.proto.ts:411,418,424`. No other change.
2. **Shared helpers** (`refactor(run-types): fuzz oracles share one copy of their node helpers`). Add
   `fuzz/core/runTypeNodes.ts`; delete the copies; import it in `invalidValue.ts`, `extrasValue.ts`,
   `referenceClone.ts`, `unknownKeyPositions.ts`; the two local renames above. Pure move.
3. **`invalidValue.ts`** (`refactor(run-types): invalid-value oracle walks through one switch each`).
   - `invalidValueVisitor`: today's 28 cases, same-answer groups merged (review), the formerly-defaulted
     kinds on the `any, unknown, union` line, plus the TS default. Header comment (lines 7, 11, 53): "mirrors `mockVisitor`".
   - `mutationTargetVisitor(node, value, path, out)`, one `switch`, pushes in today's order:
     `objectLiteral, intersection` → member loop (today's lines 187-199, as named fn `mutateObjectMembers`);
     `class` → `(subKind ?? none) === none` ? member loop : `nonSerializable` ? return : leaf target;
     `array`, `tuple` → today's loops (tuple uses `isRestNodeMember`);
     `union, any, unknown, indexSignature, promise, function, method, methodSignature, callSignature,
     typeParameter, infer` → return; wrappers → recurse on `child` if set, else return;
     `never, void, object, string, number, boolean, symbol, bigint, null, undefined, regexp, literal,
     templateLiteral, enum, rest, enumMember, ref` → leaf target (named fn `pushLeafTarget`: `invalidValueVisitor(node)`,
     push if `proven`).
     Delete `isObjectContainer`, `NON_TARGET_KINDS`.
4. **`referenceClone.ts`** (`refactor(run-types): reference clone walks through one switch`). `cloneVisitor`:
   `resolve` first, today's 12 cases (`regexp` joins the shared line, review), the shared line, default.
   `restElementType`: one switch on `member.kind` (`rest` → today's line 270; every other kind on one shared line
   and the TS default → today's 271-274 as named fn `restCarrierElementType`), name kept.
5. **`extrasValue.ts`** (`refactor(run-types): extras positions walk through one switch`).
   `objectLiteral` → `!hasIndexSignature(node)` ? push + member loop (named fn `extrasInObject`) : return;
   `class` → `(subKind ?? none) === none && !hasIndexSignature(node)` ? same : return; `array`, `tuple` → today's
   loops; the other 32 kinds and `ref` → return. Delete `isPlainObjectContainer`.
6. **`unknownKeyPositions.ts`** (`refactor(run-types): unknown-key oracle walks through one switch each`).
   - `unknownKeyPositionVisitor`: `objectLiteral` → object body (named fn `objectKeyPositions`, today's lines
     218-235); `class` → `(subKind ?? none) === none` ? object body : Map / Set body (named fn
     `entryKeyPositions`, today's 276-299); `union` → today's 239-252 (named fn `unionKeyPositions`); `array`,
     `tuple` → today's loops; the rest → return.
   - `declaresEveryKeyVisitor(runType)`: wrappers → `child ? recurse : false`; `any, unknown, object, ref` → true;
     `objectLiteral` → `hasIndexSignature(node)`; `class` → `(subKind ?? none) === none && hasIndexSignature`;
     `union` → `some(declaresEveryKeyVisitor)`; the other 26 kinds → false.
   - `containersBelowVisitor(runType, segment)`: wrappers → `child ? recurse : []`; `any, unknown, object, ref` →
     `[node]`; `union` → `flatMap`; `objectLiteral` → object segment ? `[]` : named-member body (today's
     378-387, named fn `membersBelow`); `class` → object segment ? Map / Set body (today's 370-375) : `(subKind ??
     none) === none` ? `membersBelow` : `[]`; `array` → number segment ? `childOf(node)` : `[]`; `tuple` → number
     segment ? today's 392-395 : `[]`; the other 24 kinds → `[]`. Delete `isOpenType`.
   - `restMemberElement`: one switch on `member.kind` (`rest` → `member`; every other kind on one shared line →
     today's 407-408; TS default with the same answer), name kept.
7. **`dataOnlyOracle.ts`** (`refactor(run-types): data-only oracle walks through one switch each`).
   - `holdsNoDataVisitor`: guards and `notSupported` first, switch inside the `try`: `union` → every arm;
     `objectLiteral` → object body (named fn `objectHoldsNoData`, today's 191-201); `class` → `subKind === none`
     (strict, as `isObjectShape`) ? object body : slots (`slotHoldsNoData`, today's 204-207); `array`,
     `tuple` → slots; the other 32 kinds → false.
   - `heldNonDataGapVisitor`: `union` → arms; `objectLiteral` → members (closure `heldInObject`); `class` → strict
     `none` ? members : slots;
     `array`, `tuple` → slots; the rest → return.
   - `memberMismatchVisitor`: guards first; `objectLiteral` → object body (named fn `objectMismatches`, today's
     109-135, recursing through `type Recurse`); `class` → strict `none` ? object body : today's kept-native check (138-141) else `[]`; `array` →
     `dataOnlyNode.kind === array` ? recurse : `[]`; `tuple` → same with today's 145-147; the rest → `[]` (keep
     the "Unions, Maps and Sets" comment on that line).
   - `slotsOf` split (Decisions) into an inline array slot, `tupleSlots` and `entrySlots`, each a `Slot[]`
     (`type Slot`), called from the visitors' `array`, `tuple` and non-`none` `class` cases.
8. **`jsonSchemaOutput.proto.ts`** (`refactor(run-types): json schema prototype walks through one switch`).
   `jsonSchemaVisitor`: `switch (kind)` with `kind = node.kind as RunTypeKindValue`; split `case K.string` and
   `case K.templateLiteral` (today's 431-440: the template one keeps its warning and `{type: 'string'}`, the string
   one `withFormat`); the shared formerly-defaulted line; default as the table. Import `type RunTypeKindValue`.
9. **Docs** (`docs(fuzz): name the oracle visitors`), see Docs.
10. Gates (Tests), then the simplify-docs commit, then the simplify-comments commit (`implement-todo` runs both).

## Tests

No new row test (umbrella). Every existing test keeps running with the same expected values; two test files
follow renames. Review added three `dataOnlyOracle.unit` assertions for the tuple and Set slot arms and the tuple
mismatch arm, each checked to fail with its arm broken.

- **Differential probe** (the TS twin of the umbrella's byte-identical gate; throwaway, never committed, deleted
  before the PR). An untracked `fuzz/visitorProbe.unit.test.ts` writes, with `util.inspect` (`depth: Infinity`),
  every public entry's output to a file under the scratch dir: once before commit 1, once after commit 8; `diff`
  must be empty. It imports each module as a namespace and picks the old or new name
  (`mod.invalidValueVisitor ?? mod.invalidForKind`, same for `memberMismatches`). Corpus:
  - per kind (36 + `ref`): a bare node; each wrapper with and without a `child`; each container (object member,
    array item, tuple slot, union arm, Map / Set argument, index signature) holding that kind;
  - values per node: `undefined, null, 0, 'x', true, 1n, [], [1], {a: 1}, new Map([[1, 2]]), new Set([1]),
    new Date(0), /x/`;
  - 300 seeded `randomRunType` graphs (`core/runTypeGen.ts`, `withSeededRandom`) with values from `mockRunType`
    drawn as `fuzz/type/mockSeedFuzz.ts` does;
  - entries: `invalidValueVisitor`, `collectMutationTargets`, `mutateToInvalid` (fixed `rng`), `referenceClone`
    (a throw recorded as its message), `collectExtrasPositions`, `collectUnknownKeyPositions`, `wireKeyAdmitted`
    over every position the collector returns plus each segment kind, `heldNonDataGaps`, the mismatch walk on
    `(type, type)` and `(type, sibling)`, `runTypeToJsonSchema` (a throw recorded as its message; this one needs
    `getRunType` roots, so feed it the hand-built graphs only).
- **Typecheck proves the switch is whole**: per visitor and per listed one-node helper, drop one kind from its `case` lines, watch
  `pnpm --filter @mionjs/run-types run typecheck:test` fail on its `satisfies never`, restore.
- Unit lane, unchanged: `pnpm exec vitest run --config packages/run-types/test/fuzz/vitest.fuzz-unit.config.ts`
  (`invalidValue.unit`, `unknownKeyPositions.unit`, `dataOnlyOracle.unit` pin the walks' arms; `referenceClone`
  and `extrasValue` are reached only from the integration lanes).
- On a bootstrapped host, unchanged results with default seeds: `features/jsonSchemaOutput.proto.test.ts`,
  `fuzz/value/fuzz.integration.test.ts`, `fuzz/cloning/cloneFuzz.integration.test.ts`,
  `fuzz/type/typeFuzz.integration.test.ts`, `fuzz/type/nonDataTypeFuzz.integration.test.ts`
  (`pnpm exec vitest run <file>`).
- scriptc: `pnpm miondevx core scriptc-suites --suite features/jsonSchemaOutput.proto` (needs clang; else the CI
  `scriptc` lane), counts unchanged.
- Full gate: `pnpm run lint`, `pnpm test` on a bootstrapped host.

## Docs

No website page (internal test code), no CHANGELOG entry.

- `docs/FUZZING.md`:
  - line 5: "the same giant-switch design as the mock walker" → "the same visitor (giant switch) design as the
    mock walker".
  - line 31: "The metamorphic **giant switch**" → "The metamorphic visitor, `invalidValueVisitor`".
  - lines 64-66: heading "### The giant switch (`invalidForKind`)" → "### The invalid-value visitor
    (`invalidValueVisitor`)"; "Mirrors `mockSwitch` in `mockType.ts`" → "Mirrors `mockVisitor` in `mockType.ts`".
  - lines 28, 321, 327 (`typeGen.ts`, "the THIRD giant switch"): `typeGen` walks its own `TypeShape`, not a
    `RunType`, so "giant switch" there would read as a visitor. Reword to "the third generator" (after the mock
    and invalid-value visitors). The `core/typeGen.ts:1` header comment drops the phrase (comment pass).
  - layout table: add a `core/runTypeNodes.ts` row after `core/runTypeGen.ts` ("RunType node helpers the oracles
    share: `unwrap`, `isRestMember`, `isOpaqueValueType`, `hasIndexSignature`, `FUNCTION_LIKE_KINDS`").
  - Add no em dashes in new text.
- `packages/run-types/test/fuzz/README.md:53` layout tree: `core/` comment adds "+ RunType node helpers". No
  "giant switch" wording there (checked).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor of the fuzz oracles themselves; the differential probe and the unchanged lanes are the
oracle.

## Out of scope

- Shipped TS walks (`mockVisitor`, `childMatchVisitor`, `kindMatchesValueVisitor`, `negativeVisitor`, drizzle
  `literalValueVisitor`, core `headerNamesVisitor`) and the guide example: part 5a.
- Go `typeprint` printers: part 6. Every other Go walk: parts 1-4.
- Throwing instead of the old fallback in a TS `default`: its own guidelines todo (umbrella "Owner decisions"),
  not this feature.
- `//mion:visitor` labels, the visitor contract test, new `..._EveryKindHasARow` tests: the visitor contract test
  todo the umbrella names, after this feature (its part 3 covers these TS visitors).
- Switches over the fuzz generator's own `shape.kind` (`core/typeGen.ts`, `value/shapeValue.ts`,
  `convert/convertRoundtrip.ts`, `roundtrip/roundtripOracle.ts`, `security/positions.ts`): they walk no `RunType`;
  their own guidelines todo (umbrella "Owner decisions"), not this feature.
- Making the differing helper copies agree (`invalidValue`'s rest test, `referenceClone`'s opaque test,
  `isPlainRecordValue`, `atPath`): each is a behaviour change to an oracle, not a move.
- `containsKeyedShape`, `stripDropped`, `mutationsOf`, `randomRunType`, the plain yes/no helpers, the member
  filters and the `SubKind` switches: not walks over kinds, nor one-node helpers that hide answers (Decisions).

## Done when

- The 11 walks are each one `switch` on `RunTypeKindValue` named `...Visitor`, every kind and `ref` listed,
  `default: { k satisfies never; <today's fallback> }`; no `unwrap` or other kind test before a visitor's switch;
  the renames landed as their own commit.
- `restElementType` and `restMemberElement` each list every kind and `ref`, names kept; `slotsOf` split into
  an inline array slot, `tupleSlots` and `entrySlots`, no kind fallback left; every other
  helper these files keep is a plain yes/no or not a kind helper (Decisions).
- `unwrap`, `FUNCTION_LIKE_KINDS`, the shared `isRestMember` / `isOpaqueValueType` and `hasIndexSignature` exist
  once, in `fuzz/core/runTypeNodes.ts`; no two RunType node helpers this part moved or renamed share a name with different answers
  (`isPlainRecordValue`, `atPath` stay local on purpose).
- Differential probe diff empty; a dropped case fails typecheck (checked by hand once per visitor); fuzz-unit lane,
  the integration lanes listed, the proto test and its scriptc suite green; `pnpm run lint` and `pnpm test` green
  on a bootstrapped host.
- `docs/FUZZING.md` names `invalidValueVisitor` and `mockVisitor`, uses "giant switch" only for a visitor, lists
  `core/runTypeNodes.ts`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
