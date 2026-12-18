import {defineConfig} from 'vitest/config';
import {resolve} from 'path';
import {mionVitePlugin} from '@mionjs/devtools/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

// vitest.config.ts's params wire suites built with fixedTuples on, in their own program and genDir.
export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    mionVitePlugin({
      tsConfig: resolve(__dirname, 'tsconfig.fixedTuples.json'),
      runTypes: {genDir: resolve(__dirname, '.mion-fixed-tuples'), fixedTuples: true},
    }),
  ],
  test: {
    name: 'router-fixed-tuples',
    globals: true,
    environment: 'node',
    include: [
      'test/dispatch.spec.ts',
      'test/batches.spec.ts',
      'test/maxBodySize.spec.ts',
      'test/middlewares/fetchMetadata.spec.ts',
      'test/middlewares/syncRoutes.spec.ts',
    ],
    provide: {fixedTuples: true},
    globalSetup: [genDirSweep()],
  },
});
