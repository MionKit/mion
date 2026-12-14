import {defineConfig} from 'vitest/config';
import {fileURLToPath} from 'node:url';

// build-gate.test.ts alone, run by `pnpm run test:build-gate`. Not in the root `projects` list: the test can replace
// mion-bin/mion, and a resolver another project started before the swap then writes cache ids the others disagree with.
export default defineConfig({
  test: {
    name: 'devtools-build-gate',
    root: fileURLToPath(new URL('.', import.meta.url)),
    environment: 'node',
    include: ['test/build-gate.test.ts'],
    // Each case runs real `go build`s.
    testTimeout: 60000,
    hookTimeout: 60000,
  },
});
