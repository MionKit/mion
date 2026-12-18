import {defineConfig} from 'vitest/config';
import {resolve} from 'path';
import {mionVitePlugin} from '@mionjs/devtools/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    mionVitePlugin({
      tsConfig: resolve(__dirname, 'tsconfig.json'),
    }),
  ],
  test: {
    name: 'drizzle-sqlite',
    globals: true,
    environment: 'node',
    include: ['test/**/*.spec.ts'],
    // Vitest's 10 s default is not enough: the convert round trip builds a consumer tree and runs the CLI, 6 s alone.
    testTimeout: 60000,
    hookTimeout: 60000,
    // teardown-only: removes the .mion genDir the runtypes transform writes during the run
    globalSetup: [genDirSweep()],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html'],
      include: ['src/**'],
    },
  },
});
