---
type: docs
spec: guidelines
status: done
created: 2026-12-09
---

# Dedicated RunTypes `scriptc` guide page and `/runtypes` home page update

## Intent

Give `scriptc` native compilation its own dedicated guide page under the RunTypes subsite explaining how to use it,
how RunTypes guarantees the `scriptc` fast path, and every proven `scriptc` limit/gotcha. Update the "Built for
compiled TypeScript" section and card on the `/runtypes` home page to make `scriptc` the first-class citizen and
link straight to the new page.

## Direction

### 1. New dedicated `scriptc` guide page
- Add `container/website/content/02.runtypes/02.guide/06.native-scriptc.md` (slot `06` sits cleanly right after
  `05.parse.md` and before `07.mocking.md`).
- Cover:
  1. **How to use it:** `mion compile --target scriptc` (or `target: 'scriptc'` in `tsconfig.json` / `@mionjs/devtools`)
     followed by `scriptc build`, with a small compilable example under `packages/private-examples/src/guide/`.
  2. **How it works:** typed `.mion/types/` modules, value type modules (`t/T_<id>`), wire type modules (`w/W_<id>`),
     and fixed-length tuples (`fixedTuples: true`).
  3. **How RunTypes guarantees the `scriptc` fast path:**
     - Typed `JSON.stringify(v)` on `W_<id>` and typed `JSON.parse(s) as W_<id>` (with `TypeError` fallback to plain
       `JSON.parse(s)` so invalid inputs keep identical error semantics).
     - Single-pass typed object construction (`const r0: T_<id> = { ...required }`, then optional fields) in `clone`
       strategy instead of creating an empty `{}` and mutating fields dynamically.
     - Compile-time guardrails under `--target scriptc`: rejects `strategy: 'mutate'` (`marker-scriptc-mutate-strategy`)
       and `any` / `unknown` in user types (`marker-scriptc-any-or-unknown`), while keeping `unknown` on generated
       ingress boundaries (`validate`, `parse`).
     - Why `createParseFn` / `createJsonParseFn` (`clone`) is recommended over `createRestoreFromJsonFn` or
       type-predicate narrowing alone (explaining that `parse` builds the native struct in one pass, and passing a
       validated value across a typed function boundary converts it to a native struct).
  4. **Gotchas and `scriptc 0.5.1` limits:** consolidate the full proven list currently in `04.configuration.md`
     (variable-size / optional tuples, `Temporal`, `Record<string, T>` index signatures, classes/serializers/private
     fields/auto-accessors, `URL`/`Int8Array`/`Set<void>`/`Object.defineProperty`/`Object.isFrozen`/`new Function`,
     branded `Set`/`Map` and 4+ branded format limit in one binary, `mutate`, wrong-shape `restoreFromJson`, deeply
     recursive / circular `parse`).
- Trim the `Building with scriptc` / `Native Build Limits` section in
  `container/website/content/02.runtypes/01.introduction/04.configuration.md` down to a concise summary linking to the
  new page, and update links in `container/website/content/01.rpc/07.devtools/03.cli.md` (and the `scriptc` benchmarks
  page if present).

### 2. Animated `scriptc` fast-path card
- Add a new animated code card in `tools/code-card/` (built with the `card` skill / `pnpm miondevx card` and embedded
  on `06.native-scriptc.md`) illustrating how RunTypes code generation guarantees the `scriptc` native fast path,
  updating a step title as each animation step advances:
  - Input JSON string -> `JSON.parse(s) as W_<id>` (typed wire struct) -> single-pass typed object build
    `const r0: T_<id> = { ... }` -> typed `JSON.stringify(w)` on `W_<id>` (zero dynamic `any` fallback on the
    happy path).

### 3. Update `/runtypes` home page "Built for compiled TypeScript" section and animate its card
- Update `container/website/content/02.runtypes/01.introduction/01.about-mion-runtypes.md` and turn the companion
  card (`tools/code-card/cards/jit-wall.vue` + regenerated
  `container/website/site-layers/shared/app/data/cards/jit-wall.html` via the `card` skill / `pnpm miondevx card`)
  into an **animated card**:
  - Keep the same contrast (JIT wall vs RunTypes), animated in two clear steps with a title shown for each step:
    first animate the JIT section, then animate the RunTypes section.
  - Make **`scriptc`** the main first-class citizen of the "Built for compiled TypeScript" section (backed by the
    full native test suite and `--target scriptc`), with a direct link to the new `scriptc` guide page.
  - Mention **Porffor, Perry, and Bun** clearly as targets that ship or bundle a JS runtime / plain JS execution
    (not full ahead-of-time typed-struct compilers like `scriptc`), so integration should be straightforward, though
    not yet tested by Mion's CI.

### 4. Verification & review
- Follow `container/website/AGENTS.md`, `.agents/docs/website-writing.md`, and the `card` skill for both the new
  fast-path animated card and the animated `jit-wall.vue` update.
- Run `docs-simplifier` (and `comments-simplifier` if code/card files changed) in fresh subagents, each committed on
  its own.
- Run `website-links` Vitest, `pnpm run lint`, `pnpm run check-format`, and attach the `website` CI label on the PR.

## Out of scope

- Changing Go emitter behavior or adding new `scriptc` compiler features.
- Benchmarking Porffor, Perry, or Bun native binaries.

## Done when

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md` exists and covers usage, how it works, fast
  path guarantees, and all proven `scriptc 0.5.1` gotchas.
- A new animated `scriptc` fast-path card (showing typed `JSON.parse` / single-pass object clone / typed
  `JSON.stringify`) is generated via `pnpm miondevx card` and embedded on the new page.
- `/runtypes` home page (`01.about-mion-runtypes.md`) makes `scriptc` the main citizen, links to the new page, and
  notes Porffor/Perry/Bun as expected-easy but untested; `jit-wall` is an animated two-step card (JIT section first,
  then RunTypes section, with a title on each step).
- `04.configuration.md` and `03.cli.md` link cleanly to the new page with no broken links.
- `docs-simplifier` pass committed, `website` CI lane, `pnpm run lint`, and `pnpm run check-format` are green.

## Plan: scriptc guide page, fast-path card, and /runtypes home page update (approved 2026-12-10)

- **New guide page + example**: `container/website/content/02.runtypes/02.guide/06.native-scriptc.md` + `packages/private-examples/src/guide/native-scriptc.ts`, covering usage (`--target scriptc` / `target: 'scriptc'` + `scriptc build`), typed `.mion/types/` output (`t/T_<id>`, `w/W_<id>`, `fixedTuples: true`), how RunTypes guarantees the `scriptc` fast path (typed `JSON.stringify`, typed `JSON.parse(s) as W_<id>` with `TypeError` fallback, single-pass `const r0: T_<id> = { ... }` in `clone`, compile-time guardrails `marker-scriptc-mutate-strategy` and `marker-scriptc-any-or-unknown`, why `createParseFn` / `createJsonParseFn` is recommended), and the consolidated `scriptc 0.5.1` gotchas/limits.
- **Animated `scriptc-fast-path` card**: `tools/code-card/components/CardScriptcFastPath.vue` + `tools/code-card/cards/scriptc-fast-path.vue` (4-step `CardLoop` updating a step title as each stage advances), shot + exported via `pnpm miondevx card`, embedded on `06.native-scriptc.md`.
- **`/runtypes` home page + animated `jit-wall` card**: update `01.about-mion-runtypes.md` to make `scriptc` the first-class citizen linking to `/runtypes/guide/native-scriptc`, noting Porffor/Perry/Bun as expected-easy but untested; update `tools/code-card/cards/jit-wall.vue` by extending `CardLanes.vue` + `CardLane.vue` with a 2-step `CardLoop` mode animating JIT first then RunTypes with a title for each step, re-shot + re-exported.
- **Cross-links**: trim `04.configuration.md` (`Building with scriptc` / `Native Build Limits`) to a concise summary linking to `/runtypes/guide/native-scriptc`, and update links in `03.cli.md` and `08.scriptc.md`.
- **Tests & verification**: `pnpm miondevx card test` (including new component tests), single-worker Vitest (`website-links`, `repo-contracts`), `pnpm run lint`, `pnpm run check-format`, `pnpm run check:tree`, `review-pr`, `docs-simplifier` + `comments-simplifier`, `git mv` to `docs/done/`, PR with `website` label + green CI.

