---
type: chore
spec: full-plan
size: complex
status: done
final-size: complex
created: 2026-12-17
---

# Visitor (giant switch), part 5a: shipped TS walks and the guide example

Part 5a of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder: read it first, the pattern,
the "Every part" rules and the "Owner decisions" live there).

## Size

`complex`: one PR across four packages on two release lines (`@mionjs/run-types` mocking and `@mionjs/core` on
the lockstep train, `@mionjs/drizzle-orm` on the drizzle line, `@mionjs/examples`) plus one website page, two CI
labels. No new abstraction. One bug fix (a recursive literal
type overflows the stack in drizzle-orm), in its own commit; everything else keeps behavior.

Final: `complex`, as planned (9 files, product code +216 net before review fixes).

## Problem

The shipped TS code walks `RunType` graphs with kind switches that end in a `default` (or an if-chain that ends in
a fallback). A new kind lands silently in that fallback; nothing fails at typecheck. The rule part 1 writes says a
TS walk is one `...Visitor` function, one `switch` on the kind, every kind listed, and
`default: { kind satisfies never; <today's fallback> }`, so a missing kind fails typecheck.

Walks this part moves (verified at HEAD `ab2f061`):

| Today | Becomes | File | What it walks |
| --- | --- | --- | --- |
| `mockKindSwitch` | `mockVisitor` | `packages/run-types/src/mocking/mockType.ts:201` | mock value per node, recurses via `mockRunType` |
| `matches` | `childMatchVisitor` | `packages/run-types/src/mocking/childMatch.ts:22` | "does this candidate match the child schema?" |
| `literalValueOf` (if-chain) | `literalValueVisitor` | `packages/drizzle-orm/src/fromType.ts:45` | literal value of a column config type |
| `describe` (guide sample) | `describeVisitor` | `packages/private-examples/src/guide/runtype-walk.ts:12` | prints a node as TS |
| `getHeaderNamesFromRunType` body (if-chain) | `headerNamesVisitor` | `packages/core/src/runtypes/mionAdapter.ts:419` | finds the `HeadersSubset` class through union arms |

A real bug, found while planning: `literalValueOf` has no cycle guard. A recursive literal type in a drizzle table
type (`type R = readonly [1, R]` or `type O = {a: O}` as a column config value or a table entry's args) makes
`tableFromType` overflow the stack. Fixed here (related work, root `AGENTS.md`: same PR, own commit, own test).
Part 4 fixes the Go twin of this walk (`convert` drizzle `literalText`) with the same refusal text.

Two kind classifiers the mock walk leans on (they recurse into no child) list every kind too, names unchanged:
`kindMatchesValue` (`mockInvalid.ts:45`) and `negativeFor` (`mockInvalid.ts:141`, which also tests `union` before
its switch, `:144`).

Preconditions: part 1 has merged (root `AGENTS.md` carries the TS form, `ts-go-runtypes/AGENTS.md` the rule).
Parts 2 to 4 come first in the umbrella order only: they touch Go files, none of this part's files. In substance
this part depends on part 1 alone.

## Todo check (2026-12-18, against `9bede7d`)

No commit since `d3e42c6` touches this part's files. Every pointer holds except the two `readEntries` calls (now
`fromType.ts:177,179`) and the scriptc pin (now `scripts/core/scriptc-suites.mjs:314`, still `SC6107: 159`),
both fixed below. Part 4 (#830) ships the Go refusal text this part reuses. No change to scope, size or order.

## Context

Paths below are rooted at the repo. Line numbers from HEAD `ab2f061`: confirm each before editing.

### The TS form (owner decisions, umbrella)

- "TS walks keep today's runtime fallback in their `default: { kind satisfies never; ... }`." Throwing instead is
  its own guidelines todo, not this feature.
- "Formerly-defaulted kinds with the same answer share one `case` line." In TS that is one group of `case`
  labels with one body (the formatter puts each label on its own line).
- Each formerly-defaulted kind returns exactly what the `default` gave, wrong or not.
- `kind` must be typed for the `never` check: `const kind = node.kind as RunTypeKindValue;` then `switch (kind)`.
  `RunType.kind` is `unknown` (`packages/run-types/src/runtypes/types.ts:74`); every walk casts it to `number`
  today, which defeats the check. `RunTypeKindValue` is the 37-value union from
  `packages/run-types/src/go-generated/runTypeKind.generated.ts` (36 kinds plus `ref: -1`), exported from the
  `@mionjs/run-types` root (`packages/run-types/src/index.ts:86`).
- Verified with `tsc --strict` on a probe: a missing kind fails with
  `TS1360: Type '-1' does not satisfy the expected type 'never'`. `oxlint`'s `no-unused-expressions` does not flag
  the bare `kind satisfies never;` statement (probed), but does flag a bare `kind;`.
- Inside `default`, `kind` is `never`: build the fallback message from the node (`String(node.kind)`), not from
  `kind`, so no lint rule trips on a `never` in a template. The text stays the same.
- A visitor may keep setup lines before its `switch` (option reads, a depth guard) and a front-door pre-answer
  over the whole node (owner decision: "A front-door pre-answer over the whole subtree ... may run before the
  switch: it is not a kind dispatch"). What it may not do is pick an arm by kind before the switch.

### What counts as a walk here

Same line parts 1 and 2 drew:

- A walk recurses into the children of several kinds and answers per kind: it becomes a `...Visitor`.
- A classifier answers per kind for one node and recurses into no child. A classifier over most kinds keeps its
  name but lists every kind (part 2 does this for `wireShapeOf`, `rawJsonKinds`): here `kindMatchesValue` and
  `negativeFor`.
- Owner decision (umbrella "Owner decisions", one-node helpers): a `default` hides answers, so a helper over one
  node lists every kind too. That covers `kindMatchesValue` and `negativeFor`.
- Owner decision (2026-12-17): core's `getHeaderNamesFromRunType` is converted, although it recurses only through
  union arms (part 2 keeps its Go look-alike `jsonStringifyLeaks` as it is). Its public name stays; its body moves
  into a new internal `headerNamesVisitor`.

### How each walk works today

- **`mockKindSwitch`** (`mockType.ts:201-574`). Front door `mockRunType` (`:24`: cycle stack, nest-level decay,
  format transform after) → `mockSwitch` (`:175`: structural-format rejection loop, calls `mockKindSwitch` at `:179`
  and `:185`) → `mockKindSwitch`. Its head (`:202-222`): random source, `const kind = runType.kind as number`
  (`:206`), `hookNode` built unless `isWrapperKind(kind)` (`:208`), the hook's `value` pre-answer (`:209-212`), the
  format's registered mock fn `getMockingFunction(kind as RunTypeKindValue)` (`:216-222`, the public
  `registerMockingFunction` plug-in). Then `switch (kind)` (`:224`), 34 kinds listed, `default` (`:571-572`) throws
  `` `Cannot mock runType: kind ${kind} is not yet supported by the mock walker.` ``.
  Formerly defaulted: `typeParameter`, `infer`, `ref`.
- **`matches`** (`childMatch.ts:22-111`). Entry `childSchemaMatches` (`:18`, exported, name unchanged). Head: depth
  guard (`:23`), `const kind = node.kind as number` (`:24`). 18 kinds listed (the `ref` case resolves through
  `getRTUtils().getRunType`), `default` (`:108-109`) throws
  `` childMatchError(`cannot test a candidate against child kind ${kind}`) ``. Called recursively at `:29,65,80,82,
  86,95,104` and from `containsSatisfied` (`:124`) and `patternKeysSatisfied` (`:137,145`); comment `:117` names
  `matches()`. Formerly defaulted (19): `symbol`, `regexp`, `templateLiteral`, `property`, `method`, `function`,
  `parameter`, `promise`, `class`, `typeParameter`, `intersection`, `tupleMember`, `enumMember`, `rest`,
  `indexSignature`, `propertySignature`, `methodSignature`, `infer`, `callSignature`.
- **`kindMatchesValue`** (`mockInvalid.ts:45-78`): `switch (kindOf(node))`, 17 kinds listed, `default: return
  false`. `kindOf` (`:20`) returns `number`. Formerly defaulted (20): `never`, `any`, `unknown`, `symbol`,
  `property`, `method`, `function`, `parameter`, `promise`, `typeParameter`, `union`, `tupleMember`, `enumMember`,
  `rest`, `indexSignature`, `propertySignature`, `methodSignature`, `infer`, `callSignature`, `ref`.
- **`negativeFor`** (`mockInvalid.ts:141-189`, internal, imported by
  `packages/run-types/test/suites/mocking/mockInvalidDistribution.test.ts:23`): nil node → `typeofInverse` (`:142`,
  not a kind test, stays), `if (kind === K.union) return negativeForUnion(...)` (`:144`, a kind test before the
  switch), 20 kinds listed, `default: return typeofInverse(value)` (`:186-187`). Formerly defaulted (16): `never`,
  `property`, `method`, `function`, `parameter`, `promise`, `typeParameter`, `tupleMember`, `enumMember`, `rest`,
  `indexSignature`, `propertySignature`, `methodSignature`, `infer`, `callSignature`, `ref`.
- **`literalValueOf`** (`fromType.ts:45-67`): if-chain over `literal`, `undefined`, `tuple` (recurses on
  `member.child ?? member`), `objectLiteral` (Sql carrier or a record of recursed members), then
  `` fail(`${where} is not a literal type (kind ${String(node.kind)}), only literal values can ride a column type`) ``
  (`:66`, pinned by `packages/drizzle-orm/test/fromType.spec.ts:211`). Called from `buildColumn` (`:116`, `:127`,
  `:144`) and `readEntries` (`:177`, `:179`), each call a fresh walk. No cycle guard (see below). The package has no
  runtime `@mionjs/run-types` import on purpose (`:8-10`, `:17-19`): it keeps a local `reflectedKinds` with 4
  kinds (`:20-25`), pinned against `RunTypeKind` by `fromType.spec.ts:83-86`. `@mionjs/run-types` is its peer and
  dev dependency; `src/refine.ts:10` already imports types from it.
- **`describe`** (`runtype-walk.ts:12-97`): `switch (rt.kind as number)`, 33 kinds, `default` (`:93-95`, comment
  "typeParameter, infer, ref, enumMember: rare in data shapes") returns `` `/* kind ${rt.kind} */` ``. Shown on
  `container/website/content/02.runtypes/02.guide/02.reflection.md:43` ("Walking the RunType Graph") through
  `<code-import ... commentStart="// start-walk" commentEnd="// end-walk" />`.

### The drizzle-orm crash (verified at planning)

- At run time `tableFromType<T>()` reads `getRunType<T>()` (`packages/drizzle-orm-pg-core/src/table.ts:207` →
  `rtTableFromRunType` → `buildRtTableFromGraph`). The runtime graph patches each ref slot to the one shared node
  object, so a recursive type is a reference cycle: a tuple member's `child` is the tuple itself.
- Probe (scratch, esbuild bundle of `fromType.ts`, Node 26): a table graph built with the `fromType.spec.ts`
  node shapes, one column config key holding a shared tuple `R` whose second member's `child` is `R`.
  `buildRtTableFromGraph` throws `RangeError: Maximum call stack size exceeded`. The same holds for an object
  cycle (`O = {a: O}`) and for a table entry's `args` (`readEntries` calls the same walk).
- Not checked end to end through the resolver (host not bootstrapped). The implementer runs one pg
  `tableFromType<T>()` with `default: [R]` on a bootstrapped host and notes in the PR whether it crashes today.

### Decisions taken in this plan (each with its reason)

- **The mock pre-answers stay at the head of `mockVisitor`.** The hook value and the format's mock fn each answer
  the whole node (owner decision: a front-door pre-answer may run before the switch). `isWrapperKind` there only
  decides whether a hook may answer this node; it picks no arm. Rejected: moving them into a new front-door
  function between `mockSwitch` and the visitor. A new function in mocking can move the exact strict scriptc pin
  of `features/inlineFactoryCalls` (`SC6107: 159`, counted per dynamic function, `scripts/core/scriptc-suites.mjs:314`),
  for no change in behavior. Rejected: copying the hook check into each of the ~30 non-wrapper cases.
- **No new helper functions in mocking** (same pin reason). The fallback throw is written twice, once in the
  shared `case` group and once in `default`.
- **`childMatchVisitor` keeps its depth guard as its first line** (a guard, not a kind dispatch). The `ref` case
  stays a case: moving ref resolution before the switch would be a kind test before it.
- **`negativeFor`'s union pre-test moves into the switch** as `case K.union:` with the same body. Part 2 does
  the same for `rtTypeName`'s pre-switch test.
- **Classifiers keep their names** (`kindMatchesValue`, `negativeFor`): only walks end in `Visitor` (umbrella).
  `kindOf` (`mockInvalid.ts:20`) returns `RunTypeKindValue` instead of `number`; its other callers compare with
  `===` and keep compiling.
- **drizzle-orm lists every kind locally.** `reflectedKinds` grows to all 37 entries in `RunTypeKind` order,
  `as const satisfies typeof RunTypeKind` with `import type {RunTypeKind, RunTypeKindValue} from '@mionjs/run-types'`
  (type-only, erased: the "no runtime import" rule holds). Probed with `tsc`: a wrong value, a missing key and an
  extra key all fail typecheck, so the switch casts `kind` to `RunTypeKindValue` (no local copy of that type).
  `KIND_LITERAL` and `KIND_TUPLE` stay for the one-kind checks elsewhere; `KIND_UNDEFINED` and
  `KIND_OBJECT_LITERAL` go (unused once the switch names the kinds). `fromType.spec.ts:83-86` stays as is.
- **The drizzle cycle guard is path-scoped, in a front door.** New `literalValue(node, where, onPath)`: a node already
  in `onPath` fails with `` `${where}: a recursive type has no literal spelling` `` (the Go refusal text part 4 uses,
  so one search finds both); else add it, call `literalValueVisitor(node, where, onPath)`, delete it, return the
  value. Path-scoped like the #818 fix and part 4: a non-recursive alias used twice as siblings (`[P, P]`, one shared
  `P` object) still yields `[[1, 2], [1, 2]]`. Keyed by object identity (`Set<ReflectedNode>`): the cycle is a
  reference cycle, and the mock walker keys its cycle check the same way (`mockType.ts:23`). The five call sites call
  `literalValue(..., new Set())`; the visitor's `tuple` and `objectLiteral` cases recurse through `literalValue`.
  Rejected: the guard inside the visitor with `try`/`finally` (setup that is not the switch, and every case returns
  directly). Commit type `fix`, so the changelog lists it.
- **`getHeaderNamesFromRunType` keeps its public name** (exported from `@mionjs/core` through
  `packages/core/index.ts:21` `export *`): renaming it would break consumers. It becomes `return
  headerNamesVisitor(runType as RtNodeLike);`. No test calls it directly; its callers are `mionAdapter.ts:387` and
  `:486`.
- **Random draws keep their order** in every mock path: no case body is reordered.

### Not walks, stay as they are

`isWrapperKind`, `isItemCollection`, `isRestTupleMember`, `buildObjectLiteral`'s member tests,
`renderTemplateLiteralPlaceholder`, the index-key `switch (keyKind)` inside the `indexSignature` case
(`mockType.ts`); `restElement`, `memberChild`, the format-key switches (`childMatch.ts`); `memberForValue`,
`propChildNode`, `elemNodeAt`, `canCorrupt`, `collect` (walks the value, not the kinds) (`mockInvalid.ts`);
`readNames`, `buildColumn` and the other one-kind `KIND_*` tests (`fromType.ts`); every kind test in
`mionAdapter.ts` (`:292`, `:316-320`, `:335`, `:372`). No other shipped TS package walks kinds (grep of
`packages/*/src` for `RunTypeKind.`, `ReflectionKind.`, `.kind ===`: only `devtools/src/core/protocol.ts`
re-exports the enum).

### Order with other work

An open todo types the mock walker for scriptc's strict build (same `mockType.ts`, `mockInvalid.ts`,
`childMatch.ts`). Either order works; the one that merges second rebases. A typed `kind` helps that work.

## Plan

Branch from `origin/main`. Commits in this order, Conventional, each green on
`pnpm run typecheck` and the touched package's tests.

1. **Renames, one commit each, no other change** (umbrella "Renames first"):
   - `refactor(run-types): rename mockKindSwitch to mockVisitor`: `mockType.ts:179,185,201`.
   - `refactor(run-types): rename matches to childMatchVisitor`: `childMatch.ts:19,22` and every call listed in
     Context, plus the comment `:117`.
   - `refactor(drizzle-orm): rename literalValueOf to literalValueVisitor`:
     `fromType.ts:45,49,62,116,127,144,177,179`.
   - `refactor(examples): rename describe to describeVisitor`: `runtype-walk.ts:12`, every recursive call
     (`:52-91`, `.map(describe)` included), `:100`.
2. **`mockVisitor` lists every kind** (`refactor(run-types): mockVisitor lists every kind`):
   - `:206` → `const kind = runType.kind as RunTypeKindValue;`; `:217` drops its cast.
   - Before `default`, add one group `case RunTypeKind.typeParameter: case RunTypeKind.infer: case
     RunTypeKind.ref:` throwing today's message.
   - `default: { kind satisfies never; throw new Error(...same text, from String(runType.kind)...); }`.
   - Head lines `:202-222` and every case body unchanged.
3. **`childMatchVisitor` lists every kind** (`refactor(run-types): childMatchVisitor lists every kind`):
   - `:24` → `RunTypeKindValue`. One group with the 19 formerly-defaulted kinds throwing today's
     `childMatchError(...)`; `default: { kind satisfies never; throw childMatchError(...String(node.kind)...); }`.
4. **Classifiers list every kind** (`refactor(run-types): invalid-mock classifiers list every kind`):
   - `kindOf` returns `RunTypeKindValue`.
   - `kindMatchesValue`: `const kind = kindOf(node); switch (kind)`, one group with the 20 formerly-defaulted kinds
     → `return false`, `default: { kind satisfies never; return false; }`.
   - `negativeFor`: delete `:144`, add `case K.union: return negativeForUnion(node.children ?? [], value);`, one
     group with the 16 formerly-defaulted kinds → `return typeofInverse(value);`,
     `default: { kind satisfies never; return typeofInverse(value); }`.
5. **`literalValueVisitor` is one switch** (`refactor(drizzle-orm): literalValueVisitor lists every kind`):
   - `reflectedKinds` with all 37 kinds, `satisfies typeof RunTypeKind`, the type import; reword
     the comment `:17-19` in one line (local list, typecheck pins it to `RunTypeKind`).
   - Body: `const kind = node.kind as RunTypeKindValue; switch (kind)`: `literal`, `undefined`, `tuple`,
     `objectLiteral` with today's bodies; the other 33 kinds in one group → `return fail(...)` (eslint
     `no-fallthrough` rejects a bare `fail(...)` before `default`);
     `default: { kind satisfies never; fail(...same...); }`.
6. **The recursive literal fix**, failing test first, own commit
   (`fix(drizzle-orm): refuse a recursive literal type in tableFromType instead of overflowing the stack`):
   - Test first (Tests, `fromType.spec.ts`), watch the recursive rows fail (a `RangeError`, not the refusal).
   - Add the `literalValue` front door (Decisions), point the five call sites and the two recursive cases at it.
7. **Core header names** (two commits):
   - `refactor(core): move getHeaderNamesFromRunType's body into headerNamesVisitor`: new internal
     `function headerNamesVisitor(node: RtNodeLike): string[] | undefined` holding today's body (`:420-432`)
     unchanged, its union loop calling `headerNamesVisitor`; the public function only calls it. No other change.
   - `refactor(core): headerNamesVisitor lists every kind`: import `type RunTypeKindValue` from
     `@mionjs/run-types` (core already imports `RunTypeKind` there, `:8`); `const kind = node.kind as
     RunTypeKindValue; switch (kind)`: `union` → today's arm loop; `class` → `if (node.typeName !== 'HeadersSubset')
     return undefined;` then today's headers read; the other 35 values in one group → `return undefined;`;
     `default: { kind satisfies never; return undefined; }`.
8. **Guide example and page** (`docs(runtypes): the walk example lists every kind`):
   - `runtype-walk.ts`: import `type RunTypeKindValue`; `const kind = rt.kind as RunTypeKindValue; switch (kind)`;
     the `default` comment becomes the group `typeParameter`, `infer`, `ref`, `enumMember` (keep the comment
     "rare in data shapes") returning today's `` `/* kind ${String(rt.kind)} */` ``; then
     `default: { kind satisfies never; return ...same...; }`. No comment on the `satisfies` line: the page says it.
   - `02.reflection.md:41`: one sentence after "This printer renders any node back to a TypeScript-like string.":
     "Its `default` holds `kind satisfies never`, so TypeScript reports any kind the switch misses." Follow
     `.agents/docs/website-writing.md`. Do not touch the `code-import-timestamp` comment (the site writes it).
9. `pnpm run lint` + `pnpm run format`, the gates below, then the simplify-docs commit and the simplify-comments
   commit (`implement-todo` runs both).

PR labels at open time: `drizzle-e2e` (drizzle-orm source changed) and `website` (private-examples and a page
changed). `@mionjs/core` rides the lockstep train with no public API change (same export, same signature), so it needs
no label: the default lanes run its tests and its dependents' (`pnpm miondevx core test-pr`). No hand-written
CHANGELOG entry: the `fix` commit is the only user-visible change and the changelog lists it. drizzle-orm's patch
version moves at the release cut on its own.

### Same-behavior gate (TS stand-in for the umbrella's byte-identical gate)

No Go file changes, so the generated output cannot move; the umbrella's `mion compile` diff does not apply.
Instead:

- Seeded mocks equal. A throwaway vitest file (not committed) in `packages/run-types/test/suites/mocking/`, built
  like `mockSeed.test.ts` (`createMockDataFn(schema, {mock: {seed}})`), writes the JSON (bigint, Date, Map, Set
  and symbol made printable) of: seeds 1-30 over the `composite` schema and each atomic case of `mockSeed.test.ts`,
  the same with `invalid: true`, and one schema with `contains`, `patternProperties` and a structural format. Run
  it at the branch point and at the branch head; the two outputs are equal.
- `pnpm miondevx core scriptc-suites --suite mocking/,features/inlineFactoryCalls`: every mocking suite passes and
  the strict pin of `features/inlineFactoryCalls` holds exactly. If scriptc refuses the `kind satisfies never;`
  statement, stop and report to the owner (the TS form is an owner decision).

## Tests

No new row tests (umbrella: contract tests come after this feature). Every existing test keeps running unchanged.
One new test, for the bug fix:

- `packages/drizzle-orm/test/fromType.spec.ts`, `it.each` with the file's node builders (`tuple`, `obj`, `lit`,
  `colNode`, `tableNode`), a cycle made by pointing a member's `child` back at its parent node:
  - column config value `R` (`readonly [1, R]`), column config value `O` (`{a: O}`), a table entry whose `args`
    holds `R`, the same with `O`: each `toThrowError(/a recursive type has no literal spelling/)`, with the `where`
    path in the message.
  - one shared `P = [1, 2]` used twice as siblings (`[P, P]`): builds, and the replayed builder call carries
    `[[1, 2], [1, 2]]` (path-scoped guard).
  - Before the fix the recursive rows fail with `RangeError` (vitest catches it, the run continues).

- Break one case on purpose in each of the seven switches (drop one label from a group), watch `pnpm run typecheck`
  fail with `TS1360 ... does not satisfy the expected type 'never'`, restore. Once by hand, not committed.
- Must stay green: `packages/run-types/test/suites/mocking/*` (`mockInvalid`, `mockInvalidDistribution` reads
  `negativeFor`, `isMultipleOf` reads `childSchemaMatches`, `mockSeed`, `mockHook`, `respectCollectionKeywords`,
  `symbolIndexKeys`), `packages/run-types/test/features/mock*.test.ts`, the run-types fuzz lanes (they mock every
  generated type), `packages/drizzle-orm/test/*` (`fromType.spec.ts:211` pins the fallback text) and the dialect
  packages' tests, `packages/core/test/runtypes/mionAdapter.spec.ts` (HeadersSubset params, `:497-522`),
  `packages/core/test/headers.spec.ts` and the router's header tests, root typecheck (compiles `private-examples`).
- Full gate: `pnpm run lint`, `pnpm test` on a bootstrapped host, the same-behavior gate above, CI with both
  labels (`drizzle-e2e` runs the real-database lanes, `website` builds the page).

## Docs

- `container/website/content/02.runtypes/02.guide/02.reflection.md`, existing section "Walking the RunType
  Graph": one sentence (Plan step 6) and the example it imports. Owner asked for exactly this.
- No agent doc: part 1 writes the TS form into root `AGENTS.md`. No other doc names the renamed functions
  (grep of `*.md` outside `node_modules`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no new behavior. The existing mock fuzz lanes and the seeded-mock gate are the oracle.

## Out of scope

- The rule text and the Go `reflection` tables: part 1. Go check walks: part 2. Go code families: parts 3a, 3b,
  3c. Go `convert`, `schemadoc`, `jsonsize`, drizzle walks (the Go compiler side), and the Go twin of the
  recursive literal fix: part 4.
- TS fuzz and test oracles (`test/fuzz/value/invalidValue.ts`, `fuzz/cloning/referenceClone.ts`,
  `test/features/jsonSchemaOutput.proto.ts`, the walks in `extrasValue.ts`, `unknownKeyPositions.ts`,
  `dataOnlyOracle.ts`), the copied helpers (`unwrap`, `isRestMember`, `isOpaqueValueType`) and the "giant switch"
  wording in `docs/FUZZING.md` / `packages/run-types/test/fuzz/README.md`: part 5b.
- `typeprint` printers: part 6.
- Throwing at run time instead of the old fallback: its own guidelines todo (umbrella "Owner decisions"), not this
  feature.
- Typing the mock walker for scriptc's strict build: its own open todo (see "Order with other work").
- The helpers under "Not walks": they stay.

## Done when

- `mockVisitor`, `childMatchVisitor`, `literalValueVisitor`, `describeVisitor` are each one `switch` on a typed
  `kind` listing all 37 values, formerly-defaulted kinds in one group with the old answer,
  `default: { kind satisfies never; <old fallback> }`; each rename landed as its own commit.
- `kindMatchesValue` and `negativeFor` list every kind the same way, names unchanged, no kind test before the
  switch.
- `headerNamesVisitor` (core) is one switch over every kind the same way; `getHeaderNamesFromRunType` keeps its
  public name and signature and only calls it.
- Dropping a kind from any of the seven fails `pnpm run typecheck` (checked by hand once).
- A recursive literal type in a drizzle table type refuses with "a recursive type has no literal spelling" (column
  config and table entry args, tuple and object cycles); `[P, P]` still builds. Its test was seen failing first.
- Seeded mocks equal before and after; the mocking scriptc suites and the `inlineFactoryCalls` strict pin
  unchanged; `pnpm run lint`, `pnpm test` and CI (with `drizzle-e2e` and `website`) green.
- The guide page has the one sentence, its example compiles under root typecheck.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
