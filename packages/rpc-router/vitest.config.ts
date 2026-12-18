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
    name: 'router',
    globals: true,
    environment: 'node',
    include: ['test/**/*.spec.ts'],
    // teardown-only: removes the .mion genDir the runtypes transform writes during the run
    globalSetup: [genDirSweep()],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html'],
      include: ['src/**'],
    },
    // No MION_TEST_SERVER_AUTO_START here: importing the test-server module never starts a server,
    // the var is the opt-in for the lanes that DO want one.
  },
});
