---
type: docs
spec: full-plan
status: ready
created: 2026-11-08
---

# Rewrite the batch docs page as a GraphQL alternative

## Problem

`container/website/content/01.rpc/04.client/03.batch.md` explains mechanics but not why batching matters. Batching is
one of mion's strongest features and the page should lead with it plainly:

- A strongly typed, fast alternative to GraphQL: compose existing routes in one request with no schema, resolvers, or
  query language.
- Client-side query planning: the client picks which routes run, in what order, and how one route's output feeds the next.
- `inputFrom()` mappers are written in the client but run on the server in the same request (no extra round trip),
  copied into the server at build time.
- Only compiled batches can run, so callers cannot trigger arbitrary route combinations on the server.

Edits to the existing page have not improved it, so rewrite it from scratch. Keep the scope strictly to docs,
examples, and the two cards (no compiler or runtime code changes).

## Plan

1. **Study then draft from scratch**:
   - Empty `container/website/content/01.rpc/04.client/03.batch.md` first.
   - Spawn a fresh subagent to study the batch feature end to end (`packages/rpc-client/src/batch.ts`,
     `ts-go-runtypes/pkg/compiler/requestbatch/`, `packages/rpc-router/src/batches.ts`) and write the new page from
     scratch (do not edit the old text).
2. **Page structure and rules**:
   - Open with the why: GraphQL alternative, client-side query planning, and `inputFrom()` mappers running on the server.
   - Merge "Why Only Compiled Batches Run" and "Writing a Batch the Build Can Read" into one section titled
     **"Why batch requests need compilation"**.
   - Keep examples focused on users / orders routes only. Replace any `sayHello`, `sumTwo`, `hello-sum*`, or `utils`
     batch examples under `packages/private-examples/src/client/`.
   - Show reusing a batch list in plain terms (`as const` vs plain array) without exposing internal tuple/compiler jargon.
   - Keep every accurate technical fact from the current page (limits, errors, ids, runtime choices/unions, middleware,
     JSON round-trip).
3. **Animated cards (`tools/code-card/`)**:
   - Rework the existing `rpc-batch-compiled` card for the compilation section:
     - Syntax-highlighted code examples.
     - Show the compiled batch plan (routes in order, `inputFrom` mappings) and mapper code moving into the server.
     - Animate routes + middleware merging into one execution chain once per batch id on first request (matching
       `getBatchExecutionChain` in `packages/rpc-router/src/batches.ts`).
   - Add one new animated flow card showing: client composes routes + mappers -> build compiles plan -> one HTTP
     request carries only the batch id -> server runs routes and feeds mapper output into the next.
   - Export both cards to the website.
4. **Verify rendered site**:
   - Run the docs site (`dev --agent`, `website-browser` skill) and inspect the rendered batch page and both cards.
   - Run the `docs-simplifier` pass on every touched page and example, committed on its own.

## Done when

- `container/website/content/01.rpc/04.client/03.batch.md` is rewritten from scratch by a fresh subagent, leading with
  the GraphQL alternative story and using only users / orders examples.
- One "Why batch requests need compilation" section includes the reworked `rpc-batch-compiled` card.
- The new animated overall-flow card is exported and rendered on the page.
- Site verified in browser, `docs-simplifier` committed, `pnpm run lint` and CI green.
