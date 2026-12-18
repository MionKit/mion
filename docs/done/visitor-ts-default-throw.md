---
type: chore
spec: guidelines
size: complex
final-size: medium
status: done
created: 2026-12-17
---

# TS visitors: throw on an unknown kind at run time?

## Size

`complex`: an investigation the owner decides on, then a run-time behaviour change (an error where some walks
return a value today) across three shipped packages (`run-types`, `core`, `drizzle-orm`), the guide example and
the test oracles.

Final: `medium`. The owner picked a narrowed "mixed" answer: two shipped packages (`run-types` mocking,
`drizzle-orm`), three `default` bodies, four tests, one rule line. Shipped code +7 / -3, test code +26.

## Intent

Decide, with evidence, what a TS visitor does when a node's `kind` is not one it knows at run time: keep each
walk's own fallback (throw, `false`, `typeofInverse(value)`, return the value, an empty string, ...) or throw one
clear error everywhere, as Go does with `panic("unreachable")`. Recommend; the owner decides; then apply it.

Was blocked until part 5b of the umbrella "Visitor (the giant switch): one pattern for every type walk" has merged:
by then every TS walk is a `...Visitor` with `default: { kind satisfies never; <today's fallback> }`.

## Context

- A TS visitor (after parts 5a / 5b) is one function with one `switch` on `node.kind as RunTypeKindValue`,
  every kind listed, and a `default` that both fails typecheck on a missing kind and keeps today's run-time
  answer:

  ```ts
  switch (kind) {
    case RunTypeKind.string: return 'string';
    // ...every kind
    default: {
      kind satisfies never; // typecheck: a missing kind fails here
      return `/* kind ${rt.kind} */`; // run time: today's fallback, kept as is
    }
  }
  ```

- Owner decision (umbrella planning, 2026-12-17): the visitor move keeps today's fallback. In the owner's words:
  "If throw is the actual proper solution, let's go with throw, but on a separate todo on its own." This is that
  todo. No prior discussion of the answer itself.
- Why TS differs from Go: in Go the switch and the nodes live in the same resolver binary, so an unknown kind is
  truly unreachable. In TS the nodes are written at build time by the Go resolver (shipped through
  `@mionjs/devtools` / `@mionjs/bin-compiler`) and walked at run time by `@mionjs/run-types` and packages built on
  it. A kind added in Go regenerates `RunTypeKind` (`packages/run-types/src/go-generated/runTypeKind.generated.ts`)
  in the same commit, so inside the repo `satisfies never` already forces every walk to handle it. An unknown kind
  can only come from outside that check.
- Candidate ways an unknown kind reaches a walk (to verify, not assumed):
  - The user's installed packages disagree: a newer resolver writes a kind an older `run-types` does not list.
    The type-system packages ride one lockstep version (`packages/AGENTS.md`), but nothing found so far stops a
    user from installing mismatched ones. `core/src/runtypes/mionAdapter.ts` already throws "Rebuild with a
    matching @mionjs/devtools + RunTypes version." on a malformed injected payload: find out whether any
    handshake (the version folded into type ids, a payload check) would catch a mismatch before a walk runs.
  - `@mionjs/drizzle-orm` rides its own version line with a range peer on `@mionjs/run-types`
    (`>=0.20.0 <0.21.0`).
  - Untyped node shapes: `kind?: unknown` (`RtNodeLike`, `mionAdapter.ts:408`), `node.kind as number` casts, hand
    built nodes, `KindRef` (-1) reaching a walk that does not resolve refs.
- Walks and their fallback at HEAD `ab2f061` (names before the parts 5a / 5b renames; confirm after they merge):

  | Walk (file) | Today's fallback |
  | --- | --- |
  | `mockKindSwitch` (`run-types/src/mocking/mockType.ts:571`) | throws "not yet supported by the mock walker" |
  | `matches` (`run-types/src/mocking/childMatch.ts:108`) | throws `childMatchError` |
  | `kindMatchesValue` (`run-types/src/mocking/mockInvalid.ts:75`) | `false` (union arm pick + "no member accepts") |
  | `negativeFor` (`run-types/src/mocking/mockInvalid.ts:186`) | `typeofInverse(value)`, maybe not invalid at all |
  | `literalValueOf` (`drizzle-orm/src/fromType.ts:66`) | throws through `fail(...)` |
  | `getHeaderNamesFromRunType` (`core/src/runtypes/mionAdapter.ts:419`) | `undefined` (if-chain today) |
  | `describe` guide example (`private-examples/src/guide/runtype-walk.ts:94`) | `/* kind N */` |
  | Part 5b test oracles (`run-types/test/fuzz/`, `jsonSchemaOutput.proto.ts`) | value as is, alien value, `fail` |

  The sub-switches in `mockType.ts` (`:506` index key kind, `:733`, `:953`) are not walks over node kinds:
  check each before counting it.
- Considered, for the implementer to weigh (none decided):
  - Keep per-walk fallbacks: no behaviour change; a silent `false` / inverse value / `undefined` can give a
    wrong mock, a wrong header list or a value that passes validation it should fail, with no hint why.
  - Throw everywhere: one clear, actionable error (which kind, which package versions to align); breaks a caller
    that today gets a soft answer on a mismatch.
  - Mixed: throw only in walks whose fallback can be wrong silently, keep the ones that already throw.
  - A shared helper in `run-types` (for example `unknownKind(kind, where): never`) so every walk throws the same
    message; `drizzle-orm` imports `run-types` type-only today (`literalValueOf`), so a value import there is a
    dependency change: check `packages/AGENTS.md` first.

## Direction

- Map each walk's real entry points and say, per walk, whether an unknown kind can reach it at run time and what
  its fallback does to the user (wrong value, wrong error, crash later).
- Find any existing version or payload check that already stops a mismatch earlier; if one exists, the question
  may shrink to "make that check cover kinds".
- Recommend one answer (keep, throw, mixed, or a version check upstream) with the risk of each; the owner decides
  in the plan review. Then apply it to every TS visitor in one PR, renaming nothing.
- The implementer plans the details.

## Docs

If the answer changes the `default` body: the site page
`container/website/content/02.runtypes/02.guide/02.reflection.md`, existing section "Walking the RunType Graph"
(its sample walk and the sentence on the rule), and the TS form of the visitor rule in `ts-go-runtypes/AGENTS.md`
(and root `AGENTS.md` if the rule lives there). If the answer is "keep": none, because nothing changes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every TS visitor and its run-time paths are mapped, with the fallback of each and whether a mismatch reaches it.
- The owner picked an answer from the recommendation; every TS visitor's `default` follows it, `satisfies never`
  kept; a test per changed walk pins the new run-time behaviour on a node with an unknown kind.
- `pnpm run lint` and the touched packages' tests green on a bootstrapped host.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan and decision (approved 2026-12-18)

### Investigation (against `32bc122`)

- **How an unknown kind arrives.** Nothing pins `@mionjs/run-types` and `@mionjs/devtools` to one version:
  devtools never depends on run-types (one-way rule, `packages/AGENTS.md`) and run-types has no dependency on
  devtools. `@mionjs/drizzle-orm` rides its own line with a range peer on run-types, and keeps a local kind list.
  Inside the repo `satisfies never` catches every walk; test oracles run only against the in-repo resolver.
- **No existing check covers kinds.** The compiled-fn payload checks in `core/src/runtypes/mionAdapter.ts`
  ("Rebuild with a matching @mionjs/devtools + RunTypes version.") check which fn families are present; the entry
  tuple shape check (`entryTuple.ts`) catches only a layout change; the binary version folded into type ids is
  never compared with run-types' own; `x-build-version` is the user's app version.
- **Options weighed.** Keep; throw everywhere (20 sites); mixed; a version stamp in every entry tuple checked by
  run-types (a wire change, past this todo; rejects harmless patch skew; misses drizzle-orm's lagging list).
  Throw everywhere would add +52 B gzip to the client (core's header walk ships there) and crash a working app.

### Owner decision

"Unless there is a clear benefit for always throwing, correct behaviour is ok": keep any `default` whose answer is
correct or harmless for any kind; throw only where the fallback gives a silently wrong result. Per walk:

| Walk | Before | Now | Why |
| --- | --- | --- | --- |
| `kindMatchesValue` (`run-types/src/mocking/mockInvalid.ts`) | `false` | throws `RunTypes: unknown kind N in kindMatchesValue. Rebuild with a matching @mionjs/devtools + RunTypes version.` | Silently wrong: `negativeForUnion` returned a candidate "no member accepts" that the unknown member may accept, so `createMockDataFn(..., {invalid: true})` could return a valid value. Its other use, picking the arm a value came from (`memberForValue` in `collect`), throws too: an invalid mock of a union holding an unknown kind now always fails, where the valid mock already failed whenever it picked that arm. |
| `mockVisitor` (`mockType.ts`) | throws "not yet supported by the mock walker" | same throw, mismatch text | Already loud; the old text read as a missing feature. Known kinds on the shared line (`typeParameter`, `infer`, `ref`) keep the old text. |
| `literalValueVisitor` (`drizzle-orm/src/fromType.ts`) | throws "is not a literal type (kind N)" | `<where>: unknown kind N, align @mionjs/drizzle-orm with @mionjs/run-types and @mionjs/devtools` | Already loud; the old text blamed the user's column type. Its local kind list, or run-types, can lag the resolver. Known non-literals keep the old text. |
| `childMatchVisitor` (`childMatch.ts`) | throws a sampling error | kept | Loud, or a union falls through to a sibling arm: harmless. |
| `negativeFor` (`mockInvalid.ts`) | `typeofInverse(value)` | kept | Reached only when a hook or format mock pre-answers the node; a value of another type is a fair invalid guess. |
| `headerNamesVisitor` (`core/src/runtypes/mionAdapter.ts`) | `undefined` | kept | Correct for any kind that is not a HeadersSubset class or a union. It runs at router start and client load; the rest of core runs on Go-compiled fns, so a throw would break a working app. |
| `describeVisitor` (guide example) | `/* kind N */` | kept | A printer: a placeholder is a fair answer. |
| 13 test oracles (`packages/run-types/test/fuzz/`, `jsonSchemaOutput.proto.ts`) | per walk | kept | No unknown kind reaches them at run time. |

The fuzz generator's own `TypeShape` walks are not RunType kinds (built in the same process): out of scope.
The rule line in root `AGENTS.md` now says the `default` keeps a fallback right for any kind, else throws the
version-mismatch error.

### Tests

- `packages/run-types/test/suites/mocking/mockInvalidDistribution.test.ts`, "a kind no case lists": `mockRunType`,
  `negativeFor` on a union with a kind-999 member and `collectInvalidTargets` through such a union throw the
  mismatch error.
- `packages/drizzle-orm/test/fromType.spec.ts`: a kind-999 config member names the drizzle-orm mismatch.
- Each was seen failing first, except `collectInvalidTargets`, added in review to pin the arm-pick path.
  No existing expected value changed.
