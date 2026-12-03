import {configDefaults, defineConfig} from 'vitest/config';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';
import runtypesPlugin from '@mionjs/devtools/runtypes/vite';

const HERE = fileURLToPath(new URL('.', import.meta.url));
const PACKAGE_ROOT = resolve(HERE);
const REPO_ROOT = resolve(HERE, '../..');

// The feature tests over an emitMode static build: plain typed functions, no registry. tsconfig.static.json is the
// program the build compiles; its `exclude` lists, with a reason each, the files a static build refuses, and the
// same files are left out of the run. Own genDir: the projects run side by side and each prunes the others'.
const STATIC_TSCONFIG = resolve(HERE, 'tsconfig.static.json');
const refused: string[] = ts.readConfigFile(STATIC_TSCONFIG, (file) => ts.sys.readFile(file)).config.exclude;

export default defineConfig({
  resolve: {conditions: ['source']},
  ssr: {resolve: {conditions: ['source']}},
  plugins: [
    runtypesPlugin({
      binary: resolve(REPO_ROOT, 'mion-bin/mion'),
      cwd: PACKAGE_ROOT,
      tsconfig: 'tsconfig.static.json',
      genDir: '.mion-static',
      emitMode: 'static',
    }),
  ],
  test: {
    name: 'runtypes-static',
    globals: true,
    environment: 'node',
    include: ['test/features/**/*.test.ts'],
    exclude: [...configDefaults.exclude, ...refused],
    testTimeout: 30000,
    hookTimeout: 30000,
    setupFiles: ['./test/support/setup.ts'],
    globalSetup: ['../../scripts/lib/vitest-clean-gendir.ts'],
  },
});
