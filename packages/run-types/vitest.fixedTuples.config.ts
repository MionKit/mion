import {defineConfig} from 'vitest/config';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import runtypesPlugin from '@mionjs/devtools/runtypes/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

const PACKAGE_ROOT = resolve(fileURLToPath(new URL('.', import.meta.url)));
const REPO_ROOT = resolve(PACKAGE_ROOT, '../..');

// vitest.config.ts's tuple wire suites built with fixedTuples on, in their own program and genDir.
export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    runtypesPlugin({
      binary: resolve(REPO_ROOT, 'mion-bin/mion'),
      cwd: PACKAGE_ROOT,
      tsconfig: 'tsconfig.fixedTuples.json',
      genDir: resolve(PACKAGE_ROOT, '.mion-fixed-tuples'),
      emitMode: 'both',
      fixedTuples: true,
      // The suites hold non-data members on purpose, to test how they are skipped.
      onlyDataTypes: false,
    }),
  ],
  test: {
    name: 'runtypes-fixed-tuples',
    globals: true,
    environment: 'node',
    include: [
      'test/features/tupleFixedLengthWire.test.ts',
      'test/features/jsonShapeWire.test.ts',
      'test/features/tupleWireModes.test.ts',
      'test/features/optionalTupleSlot.test.ts',
      'test/features/jsonSchemaDialectSpec.test.ts',
      'test/features/jsonSchemaTupleAgreement.test.ts',
      'test/features/jsonDecodeArrayGuard.test.ts',
      'test/suites/serialization/OptionalUnionEncoding.test.ts',
      'test/suites/parse/Tuple.test.ts',
    ],
    provide: {fixedTuples: true},
    testTimeout: 30000,
    hookTimeout: 30000,
    setupFiles: ['./test/support/setup.ts'],
    globalSetup: [genDirSweep()],
  },
});
