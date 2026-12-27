import {configDefaults, defineConfig} from 'vitest/config';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import runtypesPlugin from '@mionjs/devtools/runtypes/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

const HERE = fileURLToPath(new URL('.', import.meta.url));
const PACKAGE_ROOT = resolve(HERE);
const REPO_ROOT = resolve(HERE, '../..');

// The feature suite over typed `.ts` modules, so a typed factory diverging from the `runtypes` project fails there too.
// Own genDir: the two projects run side by side and each prunes the other's modules.
export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    runtypesPlugin({
      binary: resolve(REPO_ROOT, 'mion-bin/mion'),
      cwd: PACKAGE_ROOT,
      tsconfig: 'tsconfig.json',
      genDir: '.mion-ts',
      emitMode: 'ts',
      // The suites hold non-data members on purpose, to test how they are skipped.
      onlyDataTypes: false,
    }),
  ],
  test: {
    name: 'runtypes-ts',
    provide: {emitsTypes: true},
    globals: true,
    environment: 'node',
    // The suites `pnpm miondevx core scriptc-suites` also runs as scriptc binaries.
    include: [
      'test/features/**/*.test.ts',
      'test/suites/validation/Atomic.test.ts',
      'test/suites/validation/Array.test.ts',
      'test/suites/validation/Object.test.ts',
      'test/suites/validation/Tuple.test.ts',
      'test/suites/validation/Circular.test.ts',
      'test/suites/validation/Union.test.ts',
      'test/suites/validation/Utility.test.ts',
      'test/suites/validation/TypeMappings.test.ts',
      'test/suites/validation/TemplateLiteral.test.ts',
      'test/suites/validation/Native.test.ts',
      'test/suites/validation/Realworld.test.ts',
      'test/suites/validation/DateTime.test.ts',
      'test/suites/strict-validation/Strict.test.ts',
      'test/suites/validation/CircularGuard.test.ts',
      'test/suites/validation/CircularGuardModes.test.ts',
      'test/suites/parse/Array.test.ts',
      'test/suites/parse/Atomic.test.ts',
      'test/suites/parse/CircularGuard.test.ts',
      'test/suites/parse/DateTime.test.ts',
      'test/suites/parse/Iterables.test.ts',
      'test/suites/parse/JsonParse.test.ts',
      'test/suites/parse/Object.test.ts',
      'test/suites/parse/Plumbing.test.ts',
      'test/suites/parse/Records.test.ts',
      'test/suites/parse/Recursive.test.ts',
      'test/suites/parse/Strategies.test.ts',
      'test/suites/parse/TemplateLiteral.test.ts',
      'test/suites/parse/Tuple.test.ts',
      'test/suites/parse/Union.test.ts',
      'test/suites/parse/WrongShape.test.ts',
      'test/suites/serialization/**/*.test.ts',
      'test/suites/format-validation/**/*.test.ts',
      'test/suites/format-transform/**/*.test.ts',
      'test/suites/format-serialization/**/*.test.ts',
      'test/suites/cloning/**/*.test.ts',
      'test/suites/overrides/**/*.test.ts',
      'test/suites/id-integrity/**/*.test.ts',
      'test/suites/value-first-define/**/*.test.ts',
      'test/suites/mocking/**/*.test.ts',
      'test/suites/generated-mocks/**/*.test.ts',
    ],
    // the fixed-length tuple suite runs in vitest.fixedTuples.config.ts, built with fixedTuples on
    exclude: [...configDefaults.exclude, 'test/features/tupleFixedLengthWire.test.ts'],
    testTimeout: 30000,
    hookTimeout: 30000,
    setupFiles: ['./test/support/setup.ts'],
    globalSetup: [genDirSweep()],
  },
});
