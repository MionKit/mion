import {defineConfig} from 'vitest/config';
import {resolve} from 'path';
import {mionVitePlugin} from '@mionjs/devtools/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

// The HTTP fuzz suite built with fixedTuples on, in its own program and genDir: its tuple lane sends the full forms.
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
    name: 'test-router-fuzz-fixed-tuples',
    globals: true,
    environment: 'node',
    include: ['test/fuzz/security/httpFuzz.integration.test.ts'],
    provide: {fixedTuples: true},
    globalSetup: [genDirSweep()],
  },
});
