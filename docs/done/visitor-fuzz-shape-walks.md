---
type: chore
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-17
---

# Fuzz shape walks: one exhaustive switch each

## Size

`medium`: test-only, one area (`packages/run-types/test/fuzz`), five files, following the TS visitor pattern the
umbrella sets. No new abstraction.

Final: `medium` as planned. Seven files (two of them unit-test helpers), net +318 lines of test code (cap raised
from +290 to +330 by the orchestrator; the `default` blocks were under-counted), almost all of it listed kinds.

## Intent

The random type generator describes each type with its own `TypeShape` (`kind: 'number' | 'array' | 'ref' | ...`),
not a RunType node. Five fuzz files walk those shapes with `switch (shape.kind)` plus a `default`, or with if-chains.
A shape kind they do not name silently gets the default answer, so a new shape kind can quietly shrink what the
fuzz tests check. Give each such walk the TS visitor form: one switch listing every shape kind, no hidden answer,
a missing kind fails typecheck.

Waited for part 5b (#834) of the umbrella "Visitor (the giant switch): one pattern for every type walk": it moved
the RunType fuzz oracles in the same folders and set the TS form these walks copy.

## Context

- Owner decision (umbrella planning, 2026-12-17): these shape walks are not RunType walks, so they stay out of the
  umbrella; the owner asked for their own todo. This is it. No prior discussion of the details.
- The TS visitor form (umbrella, parts 5a / 5b): one `switch` listing every kind, `default: { kind satisfies
  never; <today's fallback> }`, today's run-time answer kept. Here the union is `TypeShape['kind']` (string
  literals), so narrowing works with no cast:

  ```ts
  switch (shape.kind) {
    case 'number': return ...;
    // ...every TypeShape kind
    default: {
      shape satisfies never; // a new shape kind fails typecheck here
      return <today's fallback>;
    }
  }
  ```

- `TypeShape` is in `packages/run-types/test/fuzz/core/typeGen.ts:32` (about 30 kinds, `ref` included); `Decl`
  (`interface`, `type`, `class`, `enum`) at `:587`. Several walks also branch on `decl.kind` with if-chains inside
  their `ref` case.
- The five files and their shape switches at HEAD `ab2f061` (confirm after part 5b):
  - `test/fuzz/core/typeGen.ts`: `:466`, `:514`, `:1489` (and `decl.kind` at `:1596`);
  - `test/fuzz/value/shapeValue.ts`: `:81`, `:242`, `:324`, `:397`;
  - `test/fuzz/convert/convertRoundtrip.ts`: `:72` (and `decl.kind` at `:91`);
  - `test/fuzz/roundtrip/roundtripOracle.ts`: `:353`, `:432`, `:473`; if-chains `:342-346`, `:419-426`;
  - `test/fuzz/security/positions.ts`: `:65`, `:259`; if-chains `:235-239`.
  Some have a `default`, some already list every kind; a one-shape test (`shape.kind === 'function'`) is not a
  walk.
- Fuzz rules (the fuzz-testing skill): seed-pinned types must not move. A switch rewrite must keep every random
  draw in the same order, or every pinned seed changes (`typeGen.ts:657` notes how easily that happens).
- Open for the owner: whether these walks take the `...Visitor` name. The umbrella reserves `Visitor` for walks
  over RunType kinds; a shape walk is a walk over the generator's own type graph. The implementer recommends.

## Direction

- After part 5b, list every function in `test/fuzz/` that walks a `TypeShape` or `Decl` by kind, switch or
  if-chain; leave one-shape tests alone.
- Give each one switch over every kind with `satisfies never` in the `default`, keeping today's fallback and
  today's answers.
- Shared copied helpers (ref resolution through `decls`, object props of a shape) may move to one file next to
  part 5b's `test/fuzz/core/runTypeNodes.ts` if they are true copies.
- Same seeds give the same types and values before and after.
- The implementer plans the details.

## Docs

None, because only test code changes.

## Done when

- Every shape walk in `test/fuzz/` is one exhaustive switch; dropping a `case` from any of them fails
  `pnpm run lint` (typecheck).
- Seed-pinned fuzz runs give the same types and values; the run-types tests green on a bootstrapped host.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Todo check (2026-12-18, `fb9a68c..d4809da`)

Two commits touch these files since the todo: `b31e6d0` (docs + `typeGen.ts` comments) and `e964d0c` (comment
trims). No walk logic moved. Line drift only: `typeGen.ts` switches now `:463`, `:511`, `:1486`, `decl.kind` at
`:1593`. Three `typeGen.ts` walks the todo did not list: `describeShape` (`:1630`), `collectRefs` (`:1669`),
`countNodes` (`:1745`). Part 5b's `core/runTypeNodes.ts` holds RunType helpers only. No change to scope or size.

## Plan (approved 2026-12-18)

Every walk over `TypeShape` / `Decl` kinds in `test/fuzz/` gets one switch over every kind with
`default: { x satisfies never; <today's fallback> }`, or loses its kind dispatch to a kind-blind helper:

- `core/typeGen.ts`: `childShapes` lists every kind (the one child list); `collectRefs`, `countNodes`,
  `isConvertibleShape` and the unit test's `eachShape` descend through it. `declShapes` moves here from
  `convert/convertRoundtrip.ts`; `anyShape`, `declRefs`, `countNodes` and the unit tests' decl walks use it.
  `hasStructuralParams` becomes kind-blind (`'structural' in shape`), so it has no kind list to drift.
  `admitsUndefined` and `describeShape` list every kind. `renderType` / `renderDecl` already fail typecheck on a
  missing case: unchanged.
- `value/shapeValue.ts`: `valueOf`, `floorValue`, `safe` (its `SAFE_LEAF` pre-check becomes case labels),
  `collectSites` list every kind; `refValue` and the `ref` cases switch on `decl.kind`. `disjointValue` becomes one
  "accepts a string" yes/no.
- `roundtrip/roundtripOracle.ts`: `walkRisk`, `objectProps`, `wireClasses`, `shapeCanBeNull`.
- `security/positions.ts`: `walk`, `resolveObject`, `matches`.
- Unit test helpers: `conforms` / `refConforms` (`value/shapeValue.unit.test.ts`).
- Stay: one-shape tests and plain yes/no helpers (`renderProp`, `heritageClause`, `rootTuple`,
  `narrowedOverride`, the generator's decl filters, `omitProp`, `dataless`, `dataProps`).
- Names: no `...Visitor` rename (owner, 2026-12-18): the umbrella keeps `Visitor` for walks over RunType kinds,
  and renaming exported shape helpers churns tests and lanes for no check gained.
- Proof: a throwaway differential probe (seeded generator output and every walk's answers, plus a per-kind
  corpus) gives the same output before and after every build commit.

## What shipped

As planned, plus one cut the orchestrator approved: in `security/positions.ts` `walk`, kinds with the
same answer share one `case` (`array` / `set`, and the six scalar leaves push `kind: shape.kind`).

- Inner `switch (decl.kind)` blocks inside a `ref` case carry their own `default: { decl satisfies never; ... }`:
  this tsconfig has no `noFallthroughCasesInSwitch`, so without it a missing decl case would fall silently into the
  next outer case.
- Only `renderType` and `renderDecl` keep no `default`: unchanged, a missing case already fails with TS2366.
- Checked by hand: dropping a case from each switch fails `typecheck:test` (TS1360 on `satisfies never`).
- `anyShape` and the unit tests' `eachShapeIn` and coherence reachability walk now also read interface call
  signatures (through `declShapes`). The generator never emits them today, so the probe shows no change; a unit test
  pins that a format leaf only in a call signature still gets the preamble.
- The coherence test now reaches decls through the shared `childShapes` / `declShapes`, the same helpers the prune
  uses: kept as approved (plan rows 25-27); only its stack walk and `extends` mirror stay independent.
- Review findings left as they are: no every-kind row tests (umbrella: they come with the visitor contract test
  todo; the probe's per-kind corpus covered every row once); `objectRefValue` stays a named function (a non-trivial
  arm, per the visitor rule).
