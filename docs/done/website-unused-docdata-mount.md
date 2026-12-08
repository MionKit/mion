---
type: chore
spec: full-plan
status: ready
created: 2026-11-14
---

# Website container: remove unused `.docdata` mount

## Problem

`scripts/website/site.mjs` mounts `<repo>/.docdata` read-only at `/app/.docdata` and sets `MION_DOCDATA` in the
container. The only code that reads `MION_DOCDATA` is `DOCDATA_DIR` in
`container/website/site-layers/shared/server/utils/repo-root.ts`, and nothing imports `DOCDATA_DIR`. The site gets
its benchmark data from `public/bench-data` on the host instead.

Keep the change minimal: remove only the dead website-container `.docdata` plumbing. Keep host-side `.docdata`
handling (`MION_VALIDATION_BENCH_DOCDATA`, `MION_BENCH_DOCDATA`, `scripts/website/bench-data/`, `scripts/core/clean.mjs`).

## Plan

1. `container/website/site-layers/shared/server/utils/repo-root.ts`:
   - Remove `DOCDATA_DIR` and its comment.
2. `scripts/website/site.mjs`:
   - Remove `docdataDir` from config, the `mkdirSync(cfg.docdataDir)` / `-v ...:/app/.docdata:ro` mount, and `-e MION_DOCDATA=/app/.docdata`.
3. `scripts/lib/env.mjs` and `.env.sample`:
   - Remove `MION_WEBSITE_DOCDATA` and `MION_DOCDATA` entries.
4. `packages/devtools/test/website-layer-contracts.test.ts`:
   - Remove `docdataDir` from the two `cfg` fixtures and drop the stray `.docdata` assertion that only existed for that mount.
5. Docs cleanup (a removed thing leaves no trace):
   - `SETUP.md`: update the `.docdata/` section so it describes host-side benchmark output copied to `public/bench-data` with no mention of `MION_DOCDATA`, `/app/.docdata`, or `MION_WEBSITE_DOCDATA`.
   - `container/website/CONTAINER.md`: remove the `MION_WEBSITE_DOCDATA` row.
   - `container/benchmarks/README.md`: remove the `MION_DOCDATA` / container mount mention.
6. Verify:
   - `rg "DOCDATA_DIR|MION_DOCDATA|MION_WEBSITE_DOCDATA|/app/\.docdata" scripts/ container/ packages/ SETUP.md .env.sample` returns no hits.
   - `pnpm run lint` and devtools tests pass.

## Done when

- Dead website-container `.docdata` mount, env vars, export, and doc lines are gone with no trace.
- Host-side `.docdata` scripts remain intact.
- `pnpm run lint` and devtools tests pass.
