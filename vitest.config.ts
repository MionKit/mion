import {defineConfig} from 'vitest/config';
import {genDirSweep} from './scripts/lib/vitest-clean-gendir.ts';

// Root vitest config — the 6 runtypes projects + the 19 mion-side projects run from
// one root, and this list is the SINGLE SOURCE OF TRUTH for which projects exist:
// `test:ci` batches them with --project filters (scripts/core/test-batches.mjs), and
// `pnpm run check:test-batches` fails if a project added here belongs to no batch.
// Each package's own vitest.config.ts is loaded as a project via `test.projects`
// below (Vitest 4 removed the standalone `vitest.workspace.ts` file, project
// definitions must live inline in the root config now). Loading them as projects is what makes
// their plugins (notably @mionjs/devtools installed in
// ts-runtypes/vitest.config.ts) actually apply at test time.
//
// The Go binary at mion-bin/mion is built by the root `pretest`
// script (see package.json) — it MUST be in place before vitest boots,
// because @mionjs/devtools spawns it from its `configResolved`
// hook, which fires during project initialization (before
// any vitest globalSetup would run). Don't add a globalSetup-based
// rebuild here; it would be too late for the already-spawned child.
//
// The `source` resolve conditions come from the mion side (its packages
// resolve each other's source without a build); the mion package configs also
// set them locally, so this is belt-and-braces.
export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  test: {
    projects: [
      // ── runtypes side ──
      'packages/run-types/vitest.config.ts',
      // The feature suite over typed `.ts` cache modules (emitMode 'ts').
      'packages/run-types/vitest.ts-emit.config.ts',
      // The tuple wire suites built with fixedTuples on.
      'packages/run-types/vitest.fixedTuples.config.ts',
      'packages/devtools/vitest.core.config.ts',
      // The playground engine suite (relocated from the dissolved
      // runtypes-playground package) — a standalone project co-located under
      // ts-runtypes/test/playground, excluded from the marker project above.
      'packages/run-types/test/playground/vitest.config.ts',
      // Go-resolver JS sidecar: pure unit tests, no binary.
      'packages/private-go-be-sidecar/vitest.config.ts',
      // Mock-format-registry regression: its own project so the test file's
      // runtime import graph stays free of formats value imports (the marker
      // project above excludes it — import-graph isolation is the repro).
      'packages/run-types/test/mock-format-isolation/vitest.config.ts',
      // ── mion side ──
      'packages/core/vitest.config.ts',
      // The adapter suite built with fixedTuples on.
      'packages/core/vitest.fixedTuples.config.ts',
      'packages/rpc-router/vitest.config.ts',
      // The params wire suites built with fixedTuples on.
      'packages/rpc-router/vitest.fixedTuples.config.ts',
      'packages/rpc-client/vitest.config.ts',
      // The client's bundled lane: metadata bundled at the call sites.
      'packages/rpc-client/vitest.bundled.config.ts',
      // The params wire suite against a server built with fixedTuples on.
      'packages/rpc-client/vitest.fixedTuples.config.ts',
      'packages/platform-aws/vitest.config.ts',
      'packages/platform-gcloud/vitest.config.ts',
      'packages/platform-node/vitest.config.ts',
      'packages/devtools/vitest.config.ts',
      'packages/drizzle-orm-pg-core/vitest.config.ts',
      'packages/drizzle-orm/vitest.config.ts',
      'packages/drizzle-orm-mysql-core/vitest.config.ts',
      'packages/drizzle-orm-sqlite-core/vitest.config.ts',
      'packages/platform-vercel/vitest.config.ts',
      'packages/platform-uws/vitest.config.ts',
      'packages/bin-uws/vitest.config.ts',
      'packages/platform-cloudflare/vitest.config.ts',
      // Own package: sechttp needs router, node adapter and test-server, and hosting it in any one closes a cycle.
      'packages/private-test-router-fuzz/vitest.config.ts',
      // The HTTP fuzz suite built with fixedTuples on.
      'packages/private-test-router-fuzz/vitest.fixedTuples.config.ts',
      // Model-pipeline type-instantiation budgets: in-process compile measurement, no plugins.
      'packages/private-type-budget/vitest.config.ts',
      // Reference app: slim drizzle tables through routes to a typed client, plus their type cost.
      'packages/private-drizzle-example-app/vitest.config.ts',
    ],
    // Teardown-only sweep removing every .mion genDir under packages/ after the
    // run. Belt-and-braces with each project's own teardown, and the only cleanup
    // that fires on FILTERED runs (`vitest run <pattern>`): initializing a project
    // boots its runtypes resolver and writes its genDir even when none of its tests
    // run, and per-project teardowns only fire for projects that ran — while the
    // root project's globalSetup initializes on every run.
    globalSetup: [genDirSweep()],
    // Coverage is a root-level (cross-project) concern. Vitest 4 removed
    // `coverage.all`; the report now defaults to covered files only, so the
    // explicit `include` below is what keeps whole-source coverage.
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html'],
      include: ['packages/*/src/**'],
    },
  },
});
