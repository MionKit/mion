import {defineConfig} from 'vitest/config';
import {resolve} from 'path';
import {mionVitePlugin} from '@mionjs/devtools/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

// vitest.config.ts's params wire suite with client and server built with fixedTuples on, in their own program and genDir.
export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  environments: {__vitest__: {resolve: {conditions: ['source']}}},
  plugins: [
    mionVitePlugin({
      tsConfig: resolve(__dirname, 'tsconfig.fixedTuples.json'),
      runTypes: {genDir: resolve(__dirname, '.mion-fixed-tuples'), fixedTuples: true},
      client: {routes: 'fetch'},
    }),
  ],
  test: {
    name: 'client-fixed-tuples',
    globals: true,
    environment: 'node',
    include: ['test/tupleWire.spec.ts'],
    provide: {fixedTuples: true},
    globalSetup: ['./globalSetup.fixedTuples.ts', genDirSweep()],
    maxWorkers: 1,
    testTimeout: 30000,
  },
});
