import {defineConfig} from 'vitest/config';
import {fileURLToPath} from 'node:url';

// Run only by `pnpm run test:build-gate`, never the root `projects`: the test can replace mion-bin/mion, and a resolver
// another project started before the swap would write cache ids the others disagree with.
export default defineConfig({
  test: {
    name: 'devtools-build-gate',
    root: fileURLToPath(new URL('.', import.meta.url)),
    include: ['test/build-gate.test.ts'],
  },
});
