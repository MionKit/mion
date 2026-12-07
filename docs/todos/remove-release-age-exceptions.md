---
type: chore
spec: full-plan
status: ready
created: 2026-11-08
---

# Remove expired release-age exceptions and fix website image scripts

## Problem

1. Every `pnpm install` refuses versions younger than 30 days (`minimumReleaseAge: 43200`). A 2026-11-08 security
   round added temporary exact-version exceptions and overrides across seven `pnpm-workspace.yaml` files, plus older
   expired exceptions in the root file. The wait date (2026-11-26) has passed.
2. `container/website/_deps/package.json` still passes `--extends docus` in `start`, `dev`, `build`, and `generate`
   (overriding the shared layer's extends list) and points `check-links` at the old `scripts/check-links.mts` path.
   `container/website/playwright.config.ts` still starts its server with `npm run dev`.

Combining both changes into one PR rebuilds and pushes the 3GB website image only once. Keep every edit minimal.

## Plan

1. **Verify 30-day age first**:
   - Check the newest excepted versions with `npm view <pkg> time --json` to confirm all Dependabot-added versions
     are older than 30 days.
2. **Clean the seven `pnpm-workspace.yaml` files**:
   - Root `pnpm-workspace.yaml`:
     - **KEEP** `'scriptc'` and `'@scriptc/*'` (dev-only beta compiler that follows latest releases).
     - Remove all `# security fix (Dependabot), added 2026-11-08` entries (`vitest@4.1.12`, `@vitest/*`, `fast-uri`,
       `body-parser`, `qs`) and the expired `unplugin`, `@types/node`, `@rolldown/binding-*`, and `@rollup/rollup-*`
       lists with their comment blocks.
     - Check `'tinypool@<2.1.2': '2.1.2'` override: drop if `oxfmt` now resolves `>=2.1.2` on its own; otherwise keep
       with a one-line reason and remove the Dependabot marker.
   - `container/website/_deps/pnpm-workspace.yaml`:
     - Remove the `minimumReleaseAgeExclude` Dependabot block.
     - Check the three `overrides` (`@ai-sdk/provider-utils`, `vue`, `ws`): drop any the parent now resolves on its
       own; keep any still needed with a one-line reason and no Dependabot marker.
   - `container/benchmarks/_deps/pnpm-workspace.yaml` and `container/mion-bench/_deps/pnpm-workspace.yaml`:
     - Remove the `minimumReleaseAgeExclude` Dependabot block (`zod@4.6.6`).
   - `container/pre-publish-e2e/_deps/pnpm-workspace.yaml`, `container/pre-publish-e2e/_deps-mion/pnpm-workspace.yaml`,
     and `container/drizzle-e2e/shared/_deps-common/pnpm-workspace.yaml`:
     - **KEEP** `'@mionjs/*'` (local verdaccio packages are always freshly published).
     - Remove all `# security fix (Dependabot)` entries (`next@16.4.1`, `@next/*`, `vitest@4.1.12`, `@vitest/*`).
   - Leave no trace comments about removed entries.
3. **Fix website image scripts (same website image rebuild)**:
   - `container/website/_deps/package.json`:
     - Drop `--extends docus` from `start`, `dev`, `build`, and `generate`.
     - Change `check-links` to `node site-layers/shared/scripts/check-links.mts`.
   - `container/website/playwright.config.ts`:
     - Update `webServer.command` from `npm run dev` to `pnpm run dev`.
   - `container/website/AGENTS.md`:
     - Re-add `dev`, `dev:fresh`, and `build` under "In-container scripts".
4. **Verify and push affected images**:
   - Run `pnpm install` on the root and verify lockfile / `pnpm run lint`.
   - Log in with `podman login "$GHCR_REGISTRY" -u "$GHCR_USER" --password-stdin <<< "$GHCR_PAT"`.
   - Rebuild and push each affected container image (`pnpm miondevx container push <image>`), verify `pnpm run dev`
     inside the website container serves the site with its layers, and verify `pnpm miondevx website dev` pulls
     without rebuilding.
   - Check `SETUP.md` still reads accurately.

## Done when

- Only `'scriptc'`, `'@scriptc/*'`, and the three `'@mionjs/*'` entries remain in `minimumReleaseAgeExclude`.
- No `security fix (Dependabot)` marker remains anywhere.
- Website image scripts work without `--extends docus` and `check-links` points to `site-layers/shared/scripts/check-links.mts`.
- Affected container images are rebuilt and pushed to GHCR; `pnpm install`, `pnpm run lint`, and CI are green.
