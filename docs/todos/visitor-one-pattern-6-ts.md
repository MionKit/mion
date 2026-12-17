---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-17
---

# Visitor (giant switch), part 6: the TypeScript walks

Part 6 of the `feature-visitor-one-pattern` umbrella.

## Size

`complex`: TS only and a pure refactor, but it crosses four packages (`run-types` mocking, `core`,
`drizzle-orm`, the docs example) plus the fuzz harness, and it makes two owner-visible calls: a
type-only `@mionjs/run-types` import in `drizzle-orm`, and keeping `core`'s public function name.
Wider than the umbrella's `medium`: the umbrella did not count two `mockInvalid.ts` walks, `core`
or `drizzle-orm`.

## Problem

The repo has one pattern for a walk over run-type kinds, the **visitor (giant switch)**: one
function named `...Visitor`, one `switch` on the kind that lists every kind, trivial kinds answered
inside their `case`, non-trivial ones calling a named function. In TS that switch must end in
`default: { kind satisfies never; ... }`, so a kind added to the generated table fails typecheck at
every walk that forgot it.

No TS walk does that today. `RunType.kind` is typed `unknown`
(`packages/run-types/src/runtypes/types.ts:74`), so every walk casts `node.kind as number`, and a
`switch` over a `number` is never exhaustive. Each walk ends in a `default` (or a trailing `if`) that
silently answers for every kind it did not list. The kind type exists:
`RunTypeKindValue` (`packages/run-types/src/go-generated/runTypeKind.generated.ts:66`), the union of
the 37 literal values of the `as const` table `RunTypeKind` (`never: 0` ... `callSignature: 35`,
`ref: -1`), re-exported from the package root (`packages/run-types/src/index.ts:86`).

The walks, every kind each does not list, and what its `default` answers today (paths under
`packages/`; 37 kinds in all):

- `mockKindSwitch`, `run-types/src/mocking/mockType.ts:201`. Not listed: `typeParameter`, `infer`,
  `ref`. Today: throws `Cannot mock runType: kind ${kind} is not yet supported by the mock walker.`
  (`:572`).
- `matches`, `run-types/src/mocking/childMatch.ts:22`. Not listed (19): `symbol`, `regexp`,
  `templateLiteral`, `property`, `method`, `function`, `parameter`, `promise`, `class`,
  `typeParameter`, `intersection`, `tupleMember`, `enumMember`, `rest`, `indexSignature`,
  `propertySignature`, `methodSignature`, `infer`, `callSignature`. Today: throws
  ``childMatchError(`cannot test a candidate against child kind ${kind}`)`` (`:109`).
- `kindMatchesValue`, `run-types/src/mocking/mockInvalid.ts:45`. Not listed (20): `never`, `any`,
  `unknown`, `symbol`, `property`, `method`, `function`, `parameter`, `promise`, `typeParameter`,
  `union`, `tupleMember`, `enumMember`, `rest`, `indexSignature`, `propertySignature`,
  `methodSignature`, `infer`, `callSignature`, `ref`. Today: `return false` (`:76`).
- `negativeFor`, `run-types/src/mocking/mockInvalid.ts:141`. Not listed (16): `never`, `property`,
  `method`, `function`, `parameter`, `promise`, `typeParameter`, `tupleMember`, `enumMember`,
  `rest`, `indexSignature`, `propertySignature`, `methodSignature`, `infer`, `callSignature`,
  `ref`. Today: `return typeofInverse(value)` (`:187`).
- `literalValueOf`, `drizzle-orm/src/fromType.ts:45`, an `if`-chain. Lists `literal`,
  `undefined`, `tuple`, `objectLiteral`; the other 33 kinds reach
  ``fail(`${where} is not a literal type (kind ${String(node.kind)}), ...`)`` (`:66`).
- `getHeaderNamesFromRunType`, `core/src/runtypes/mionAdapter.ts:419`, an `if`-chain recursing
  through unions. Lists `union` and `class`; the other 35 kinds return `undefined` (`:428`).
- `describe`, the docs example `private-examples/src/guide/runtype-walk.ts:12`. Not listed:
  `typeParameter`, `infer`, `enumMember`, `ref`. Today: `` return `/* kind ${rt.kind} */` ``
  (`:95`).
- Test oracle `invalidForKind`, `run-types/test/fuzz/value/invalidValue.ts:54`. Not listed (9):
  `method`, `function`, `promise`, `typeParameter`, `enumMember`, `methodSignature`, `infer`,
  `callSignature`, `ref`. Today: `{value: FRESH_ALIEN(), proven: false}` (`:109`).
- Test oracle `cloneNode`, `run-types/test/fuzz/cloning/referenceClone.ts:81`. Lists 12 kinds
  (`objectLiteral`, `intersection`, `class`, `regexp`, `array`, `tuple`, `indexSignature`, `union`,
  `property`, `propertySignature`, `parameter`, `tupleMember`); the other 25 return `value`
  (`:137`).
- Prototype oracle `walkBody`, `run-types/test/features/jsonSchemaOutput.proto.ts:424`. Not listed
  (10): `property`, `parameter`, `typeParameter`, `tupleMember`, `enumMember`, `rest`,
  `indexSignature`, `propertySignature`, `infer`, `ref`. Today:
  ``fail(`unhandled RunTypeKind ${kindOf(node)} (prototype scope)`)`` (`:495`).

Two of them also dispatch twice:

- `negativeFor` tests `kind === K.union` before its switch (`mockInvalid.ts:144`).
- `walkBody` shares one `case` for `string` and `templateLiteral`, then re-tests
  `kindOf(node) === K.templateLiteral` inside it (`jsonSchemaOutput.proto.ts:431-438`).

The fuzz harness copies the same run-type node helpers between files (under
`packages/run-types/test/fuzz/`):

- `FUNCTION_LIKE_KINDS`: `cloning/extrasValue.ts:18`, `value/unknownKeyPositions.ts:77`,
  `cloning/referenceClone.ts:25`. Identical.
- `unwrap`: `extrasValue.ts:60`, `unknownKeyPositions.ts:80`, `value/invalidValue.ts:158`.
  Identical.
- `isRestMember`: `extrasValue.ts:74` and `unknownKeyPositions.ts:136` are identical and also read
  the `'rest'` flag; `invalidValue.ts:255` differs, with no flag check.
- `isOpaqueValueType`: `extrasValue.ts:22` and `unknownKeyPositions.ts:95` are identical;
  `referenceClone.ts:143` differs, with one more clause (a `literal` carrying the `'symbol'` flag).

## Plan

Behaviour stays the same everywhere: same answers, same thrown messages, same order of `random`
draws in the mock walkers (the seeded mock tests depend on it). Line numbers are from the tree
this was planned on: confirm each before editing.

### The TS visitor shape

```ts
function childMatchVisitor(value: unknown, node: RunType, depth: number): boolean {
  if (depth > MAX_MATCH_DEPTH) throw childMatchError('recursion exceeded MAX_MATCH_DEPTH');
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.any:
    case RunTypeKind.unknown:
      return true;
    // ...every kind the walk answers
    case RunTypeKind.symbol:
    // ...every kind the old default absorbed, listed by name
    case RunTypeKind.callSignature:
      throw childMatchError(`cannot test a candidate against child kind ${kind}`);
    default: {
      kind satisfies never;
      throw childMatchError(`cannot test a candidate against child kind ${String(node.kind)}`);
    }
  }
}
```

- Narrow once: `const kind = node.kind as RunTypeKindValue` (a `const` local: TS cannot narrow a
  call such as `switch (kindOf(node))`, so those switches move onto the local too). Case labels stay
  `RunTypeKind.x` or a `const K = RunTypeKind` alias: both keep the literal types.
- Every kind the old `default` absorbed gets its own `case`, grouped above one shared body that
  returns exactly what the default returned, wrong or not.
- The `default` stays reachable at run time (a bundle from a newer compiler can carry a kind this
  build does not know), so its body repeats today's fallback, reading `node.kind`, never `kind`
  (`never` there).
- Checked: `kind satisfies never;` as a statement is accepted by `tsc`, by the root eslint
  (`tseslint` recommended, `@typescript-eslint/no-unused-expressions` does not flag it) and by
  oxlint `correctness` (`no-unused-expressions` does not flag it). `satisfies` already ships in
  `run-types/src` (`entryTuple.ts:743`). If the scriptc lane objects, fall back to the form at
  `run-types/src/runtypes/entryTuple.ts:624` (`const unhandled: never = kind;`).
- A walk that was an `if`-chain becomes the same switch; its kind tests leave the chain.

### Commit 1: renames only

One commit, no other change (umbrella rule). Every call site follows.

- `mockKindSwitch` to `mockVisitor`: `mockType.ts:179,185`.
- `matches` to `childMatchVisitor`: `childMatch.ts:19,29,65,80,82,86,95,104,124,137,145`, comment
  `:117`.
- `kindMatchesValue` to `kindMatchesValueVisitor`: `mockInvalid.ts:84,128`.
- `negativeFor` to `negativeVisitor`: `mockInvalid.ts:283,284`, comments `:139,192,217`;
  `run-types/test/suites/mocking/mockInvalidDistribution.test.ts:23,309,312`.
- `literalValueOf` to `literalValueVisitor`: `fromType.ts:49,62,116,127,144,177,179`.
- `describe` to `describeVisitor`: `runtype-walk.ts` recursive calls (`:52-90`) and `:100`.
- `invalidForKind` to `invalidValueVisitor`: `invalidValue.ts:103,229,281`, header comment `:11`;
  `invalidValue.unit.test.ts:4,24-48` and its `describe('fuzz / invalidForKind')` title (`:22`).
- `cloneNode` to `cloneVisitor`: `referenceClone.ts:29,113,131,217,223,239,255,260,284,285,294`,
  `:310,312,318-321`.
- `walkBody` to `jsonSchemaVisitor`: `jsonSchemaOutput.proto.ts:411,418`.

`getHeaderNamesFromRunType` keeps its name: `core/index.ts:21` re-exports all of
`mionAdapter.ts`, so it is public API. Its switch moves into a new internal `headerNamesVisitor`
in commit 3.

### Commit 2: shared fuzz node helpers

New `packages/run-types/test/fuzz/core/runTypeNodes.ts` (the fuzz README calls `core/` the shared
layer). It exports, moved verbatim from `extrasValue.ts`:

- `FUNCTION_LIKE_KINDS` (`extrasValue.ts:18`)
- `unwrap` (`extrasValue.ts:60`)
- `isRestMember` with the `'rest'` flag check (`extrasValue.ts:74`)
- `isOpaqueValueType` (`extrasValue.ts:22`)

Then:

- `extrasValue.ts` and `unknownKeyPositions.ts` delete their four copies and import these.
- `invalidValue.ts` deletes `unwrap` (`:158`) and imports it. Its `isRestMember` (`:255`) has no
  flag check, so it stays local, renamed `isRestKindMember` so no two helpers share a name with
  different answers. Switching it to the shared one would change which tuple slots the oracle
  targets.
- `referenceClone.ts` deletes `FUNCTION_LIKE_KINDS` (`:25`) and imports it. Its
  `isOpaqueValueType` (`:143`) becomes `isOpaqueCloneValue(node)`: the shared
  `isOpaqueValueType(node)` or-ed with its symbol-literal clause (`:148`), same answers.
- Not shared, because each answers something different: `isPlainRecordValue` (`extrasValue.ts:46`
  also refuses `URL`, `unknownKeyPositions.ts:124` does not), `isPlainRecord`
  (`invalidValue.ts:260`), the rest-element readers `restMemberElement`
  (`unknownKeyPositions.ts:405`) and `restElementType` (`referenceClone.ts:269`, resolves refs).

### Commit 3: production visitors

**`run-types/src/mocking/mockType.ts`, `mockVisitor` (`:201`).**

- `:206` `const kind = runType.kind as number` becomes `as RunTypeKindValue` (already imported,
  `:10`); the cast in `getMockingFunction(kind as RunTypeKindValue)` (`:217`) goes.
- Add `case RunTypeKind.typeParameter:`, `case RunTypeKind.infer:`, `case RunTypeKind.ref:`
  throwing today's message (`:572`); `default: { kind satisfies never; throw <same message with
String(runType.kind)>; }`.
- What stays before the switch, and why it is not a second dispatch: the caller hook gate
  `isWrapperKind(kind)` (`:208`, the hook's own rule for every kind) and the user-registered format
  mock lookup `getMockingFunction` (`:217`, the extension point `registerMockingFunction` fills).
  Both run for every kind and never pick the kind's answer.
- The index-key `switch (keyKind)` (`:486`) and `renderTemplateLiteralPlaceholder` (`:939`) are
  few-kind switches over a key or a placeholder, not walks: untouched.

**`run-types/src/mocking/childMatch.ts`, `childMatchVisitor` (`:22`).** `:24` casts to
`RunTypeKindValue` (import it type-only from `../go-generated/runTypeKind.generated.ts`). The 19
unlisted kinds get cases above one `throw childMatchError(...)` with today's text; then the
`default` as in the shape above.

**`run-types/src/mocking/mockInvalid.ts`.**

- `kindOf` (`:20`) returns `RunTypeKindValue`; each visitor puts it in a `const kind` local first.
- `kindMatchesValueVisitor` (`:45`): the 20 unlisted kinds become cases returning `false`;
  `default: { kind satisfies never; return false; }`.
- `negativeVisitor` (`:141`): the pre-switch union test (`:144`) becomes
  `case K.union: return negativeForUnion(node.children ?? [], value);` inside the switch. The 16
  unlisted kinds become cases returning `typeofInverse(value)`; same in the `default`. The
  `string` case keeps its coin flip first (`:151`): the order of `random` draws must not move.

**`drizzle-orm/src/fromType.ts`, `literalValueVisitor` (`:45`).**

- The file avoids a runtime `@mionjs/run-types` import on purpose (`:9,17`) and lists only four
  kinds (`reflectedKinds`, `:20-25`). A switch needs all 37 to be exhaustive, so `reflectedKinds`
  grows to the full table, pinned at compile time:
  `export const reflectedKinds = {never: 0, ..., ref: -1} as const satisfies typeof RunTypeKind;`
  with `import type {RunTypeKind} from '@mionjs/run-types';` (type-only, erased; `src/refine.ts:10`
  already imports types from the peer). `satisfies typeof RunTypeKind` fails on a missing, extra or
  wrong value, so the copy cannot drift.
- `KIND_*` consts (`:26-29`) stay for `readNames` (`:86`) and `buildColumn` (`:105`).
- The visitor: `const kind = node.kind as (typeof reflectedKinds)[keyof typeof reflectedKinds];`
  then `case reflectedKinds.literal`, `.undefined`, `.tuple`, `.objectLiteral` with today's bodies
  (`:46-65`); the other 33 kinds as cases above the existing `fail(...)` (`:66`); the same `fail`
  in the `default` after `kind satisfies never`.

**`core/src/runtypes/mionAdapter.ts`, `getHeaderNamesFromRunType` (`:419`).**

- New internal `headerNamesVisitor(node: RtNodeLike): string[] | undefined` holds the switch on
  `node.kind as RunTypeKindValue` (type import from `@mionjs/run-types`, already a dependency,
  `:8`). `case RunTypeKind.union:` loops `children` as `:421-427` does, recursing into
  `headerNamesVisitor`. `case RunTypeKind.class:` returns `undefined` when `typeName !==
'HeadersSubset'`, else today's lines `:429-432`. The other 35 kinds return `undefined`, as does
  the `default`.
- `getHeaderNamesFromRunType` stays exported with the same signature and becomes
  `return headerNamesVisitor(runType as RtNodeLike);`.
- Other kind tests in this file are predicates, not walks, and stay: `:292`, `:303-304`,
  `:316-320`, `:335`, `:372`.

### Commit 4: test oracles

**`invalidValue.ts`, `invalidValueVisitor` (`:54`).** `:55` `const k = runType.kind as number`
becomes `as RunTypeKindValue` (keep the name `k`: the file aliases `const kind = RunTypeKind`,
`:47`). The 9 unlisted kinds become cases returning `{value: FRESH_ALIEN(), proven: false}`; same
in the `default` after `k satisfies never`.

**`referenceClone.ts`, `cloneVisitor` (`:81`).** `:83` casts to `RunTypeKindValue`. The 25
unlisted kinds become cases returning `value`, `ref` included (refs are resolved at `:82`, so it is
unreachable, but it must be listed); `default` returns `value`.

**`jsonSchemaOutput.proto.ts`, `jsonSchemaVisitor` (`:424`).** `kindOf` (`:64`) returns
`RunTypeKindValue`; `const kind = kindOf(node)` before the switch (`:427`). Split the shared
`string` / `templateLiteral` case (`:431-438`): `case K.templateLiteral:` pushes today's warning and
returns `{type: 'string'}`; `case K.string:` returns `withFormat({type: 'string'})`. The 10 unlisted
kinds become cases above the existing `fail(...)` (`:495`); same in the `default`.

### Commit 5: docs example

`private-examples/src/guide/runtype-walk.ts`: `switch (rt.kind as number)` (`:13`) becomes
`const kind = rt.kind as RunTypeKindValue; switch (kind)` (add `type RunTypeKindValue` to the
`@mionjs/run-types` import, `:1`). The four rare kinds get cases returning
`` `/* kind ${kind} */` ``; the comment above them stays; then
``default: { kind satisfies never; return `/* kind ${String(rt.kind)} */`; }``.
Output unchanged: the `// { id: string; ... }` line under the call (`:101`) stays true.
Keep the example short: it is read on the page.

## Tests

No new tests: this is the move only (the umbrella's "no new row tests"; the contract test todo
adds them). The existing ones pin each answer:

- `pnpm --filter @mionjs/run-types typecheck:test` (src and test in one program,
  `run-types/tsconfig.json:32`), `pnpm --filter @mionjs/core typecheck:test`,
  `pnpm --filter @mionjs/drizzle-orm typecheck:test`,
  `tsc -p packages/private-examples/tsconfig.runtypes.json` (part of the root `pnpm run typecheck`).
- Exhaustiveness, once by hand per visitor: delete one `case` label, typecheck, see the
  `satisfies never` error, restore. Not committed; the contract test todo makes it permanent.
- Mocking: `run-types/test/suites/mocking/` (`mockSeed.test.ts` pins draw order;
  `mockInvalid.test.ts`, `mockInvalidDistribution.test.ts` pin `negativeVisitor` and
  `kindMatchesValueVisitor`; `respectCollectionKeywords.test.ts`, `isMultipleOf.test.ts` reach
  `childMatchVisitor`), plus `run-types/test/features/mockGenerators.test.ts`.
- `run-types/test/features/jsonSchemaOutput.proto.test.ts` for `jsonSchemaVisitor`.
- `drizzle-orm/test/fromType.spec.ts`: widen the kind check (`:82-87`) to
  `expect(reflectedKinds).toEqual(RunTypeKind)`; the rest of the file pins `literalValueVisitor`.
- `core/test/headers.spec.ts` and `core/test/runtypes/mionAdapter.spec.ts` for the header names.
- Fuzz, same seeds as `main`: `pnpm miondevx core fuzz unit value cloning --quick`
  (`invalidValue.unit.test.ts`, `unknownKeyPositions.unit.test.ts`, the clone oracle).
- `pnpm miondevx core scriptc-suites` once: the mocking files are in the scriptc program
  (`run-types/tsconfig.scriptc.json` includes `src/**/*`).
- `pnpm run lint` at the root (oxlint, eslint, typecheck).

## Docs

- `container/website/content/02.runtypes/02.guide/02.reflection.md`, existing section "Walking
  the RunType Graph": after "A full walk is a switch over `kind` ...", one sentence: cast `kind` to
  `RunTypeKindValue` and end the switch with `default: { kind satisfies never; ... }`, so TypeScript
  reports a kind the walk forgets. The example it imports is
  `packages/private-examples/src/guide/runtype-walk.ts` (commit 5); check it renders with
  `pnpm miondevx website check --docs`.
- `packages/run-types/test/fuzz/README.md`, section "The shared core (`core/`)": one bullet for
  `runTypeNodes.ts`, the run-type node helpers the oracles share.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page
and example this change touched, review its report against the code, and commit it as its own
commit.

## Out of scope

- Retyping `RunType.kind` from `unknown` to `RunTypeKindValue` (`types.ts:74`): a public type
  change for every consumer that builds or reads nodes. Each visitor narrows locally instead.
- Few-kind predicates and switches that are not walks keep their shape and names: `isItemCollection`
  (`mockType.ts:101`), `isWrapperKind` (`:112`), `isRestTupleMember` (`:739`), the index-key and
  template-placeholder switches; `memberChild`, `restElement` (`childMatch.ts:113,154`);
  `memberForValue`, `propChildNode`, `elemNodeAt` (`mockInvalid.ts:81-109`); the `mionAdapter.ts`
  predicates listed above; `cloneUnion`'s member matching (`referenceClone.ts:299`);
  `dataOnlyOracle.ts`'s two-graph comparisons.
- The fuzz position collectors written as `if`-chains: `walk` in `invalidValue.ts:182`,
  `extrasValue.ts:90`, `unknownKeyPositions.ts:214`, and `containersBelow` / `declaresEveryKey`
  (`unknownKeyPositions.ts:354,363`). Each descends three to five container kinds and treats every
  other kind as "not a position" by its soundness contract (a missed position only costs
  coverage), so a new kind cannot give a wrong answer there.
- Switches over other discriminants: the fuzz `Shape.kind` model (`test/fuzz/core/typeGen.ts`,
  `value/shapeValue.ts`, `roundtrip/roundtripOracle.ts`, `security/positions.ts`,
  `convert/convertRoundtrip.ts`), attack kinds (`security/attackDictionary.ts:559`,
  `private-test-router-fuzz/test/fuzz/security/httpFuzzRunner.ts:509`), `subKind` switches
  (`temporalSchema`, `jsonSchemaOutput.proto.ts:224`), and the `devtools/test` assertions.
- Go walks (the other parts), the `//mion:visitor` labels and every-kind row tests (the visitor
  contract test todo).

## Done when

- Every walk listed under Problem is named `...Visitor` (or, for `getHeaderNamesFromRunType`,
  delegates to `headerNamesVisitor`), switches once on a `RunTypeKindValue` local, lists all 37
  kinds and ends in `default: { kind satisfies never; ... }`; deleting any `case` fails typecheck.
- No double dispatch left in `negativeVisitor` or `jsonSchemaVisitor`.
- `unwrap`, `FUNCTION_LIKE_KINDS`, the flag-reading `isRestMember` and `isOpaqueValueType` exist
  once, in `test/fuzz/core/runTypeNodes.ts`; the two differing variants are renamed locals.
- `reflectedKinds` is checked against `RunTypeKind` at compile time; `@mionjs/drizzle-orm` still
  has no runtime `@mionjs/run-types` import.
- Typechecks, lint, the mocking, core, drizzle and json-schema tests, the fuzz `unit`, `value` and
  `cloning` lanes and the scriptc lane are green, with no behaviour change.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched
  source file, each committed on its own.
