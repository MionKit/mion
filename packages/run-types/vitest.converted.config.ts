import {defineConfig} from 'vitest/config';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import runtypesPlugin from '@mionjs/devtools/runtypes/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

// The CONVERTED-SUITES project: the same suite tree rewritten into the value forms by `mion convert`, running
// against the same assertions. Deliberately NOT in the root config's `projects` list, since the trees it runs
// (test/converted-<target>/) are generated and gitignored; `pnpm miondevx core converted-suites` generates them,
// runs vitest with THIS config and deletes them again, and is the only thing that ever loads this file.
// Everything else mirrors the marker project so a failure here means the CONVERSION changed behaviour, not the
// config. The one difference is the tsconfig: the converted trees are excluded from tsconfig.json so the
// ordinary lanes never see them, and named by tsconfig.converted.json instead.
const HERE = fileURLToPath(new URL('.', import.meta.url));
const PACKAGE_ROOT = resolve(HERE);
const REPO_ROOT = resolve(HERE, '../..');

export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    runtypesPlugin({
      binary: resolve(REPO_ROOT, 'mion-bin/mion'),
      cwd: PACKAGE_ROOT,
      tsconfig: 'tsconfig.converted.json',
      emitMode: 'both',
      // The suites hold non-data members on purpose, to test how they are skipped.
      onlyDataTypes: false,
      // The ONE code this generated tree cannot annotate. Everything else the
      // suites stand down rides along in the comment `mion convert` copies with
      // the source. Four cloning/Unions.ts cases write their union across
      // several lines, and convert collapses the whole type argument onto one,
      // which drops the comment that was inside it. Naming the code here is the
      // only place left to say it; the hand-written tree names nothing.
      downgradeErrors: ['unknown-keys-object-union'],
    }),
  ],
  test: {
    name: 'converted-suites',
    globals: true,
    environment: 'node',
    // Explicit: loaded via `--config` from the repo root (not as a project),
    // vitest would otherwise resolve `include` against the repo root.
    root: PACKAGE_ROOT,
    include: ['test/converted-*/**/*.test.ts'],
    // The digests are of the types as written: a builder can order a union's arms another way, and `TF.number()` stands for
    // `TF.Number<{}>`, so a seed gives another value.
    exclude: ['**/node_modules/**', 'test/converted-*/mock-types/{digests,*Native}.test.ts'],
    testTimeout: 30000,
    hookTimeout: 30000,
    // Holds a lease on `.mion`, so another vitest run finishing beside this one does not delete it.
    globalSetup: [genDirSweep()],
    setupFiles: ['./test/support/setup.ts'],
  },
});
