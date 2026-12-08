import {defineConfig} from 'vite';
import runtypes from '@mionjs/devtools/runtypes/vite';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const binary = process.env.MION_BINARY ?? path.join(here, 'bin', 'mion');

// The runtypes plugin spawns the Go binary, rewrites each literal
// `createValidateFn<T>()` call site in cases.ts, and emits the per-entry virtual
// modules — so unlike the other competitors this build IS the plugin.
export default defineConfig({
  plugins: [runtypes({binary, cwd: here, tsconfig: 'tsconfig.json'})],
  build: {
    ssr: true,
    outDir: 'dist',
    target: 'node22',
    minify: false,
    emptyOutDir: true,
    rollupOptions: {
      input: {run: path.join(here, 'main.ts'), parse: path.join(here, 'parseMain.ts')},
      output: {entryFileNames: '[name].mjs', format: 'esm'},
    },
  },
});
