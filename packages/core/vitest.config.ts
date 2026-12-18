import {defineConfig} from 'vitest/config';
import {resolve} from 'path';
import {mionVitePlugin} from '@mionjs/devtools/vite';
import {genDirSweep} from '../../scripts/lib/vitest-clean-gendir.ts';

export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    // Needed by src/runtypes/* specs + the errors.ts class-serializer registration call site:
    // the @mionjs/devtools plugin injects the marker payloads at build time.
    // Strict, with nothing downgraded: the adapter's pure-fn helpers moved onto the
    // untracked runtime-key APIs, so they no longer trip the scanner and this
    // package has no marker-comptime-arg-forbidden-construct/purefn-not-inline left to stand down.
    mionVitePlugin({
      tsConfig: resolve(__dirname, 'tsconfig.json'),
    }),
  ],
  test: {
    name: 'core',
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
  },
});
