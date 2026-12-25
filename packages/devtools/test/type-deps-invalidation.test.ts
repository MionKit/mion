// End-to-end cover for the stale-rewrite fix, against the REAL resolver binary.
//
// The bug: a marker's compiled fn is injected when the USING module is
// transformed. The type it reflects lives in another file, imported as a type —
// which is erased, so the bundler has no edge from the user to the type file.
// Editing the type invalidates nothing, and the host keeps serving a validator
// for the OLD shape. It does not error; it accepts data the current type
// rejects, which is the failure mode most likely to be blamed on something else.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type {UnpluginContextMeta} from 'unplugin';
import {unplugin} from '../src/core/unplugin.ts';
import {BIN, hasBinary, type TestPlugin} from './helpers/inline.ts';

const REPO_ROOT = path.resolve(__dirname, '../../..');
const MARKER_PKG = path.resolve(REPO_ROOT, 'packages/run-types');

const TSCONFIG = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler",
    "strict": true, "skipLibCheck": true, "noEmit": true
  },
  "include": ["src"]
}
`;

// uses.ts reflects a type from models.ts through a TYPE-ONLY import (erased).
// unrelated.ts reflects a type from its own file, so a models.ts edit must not
// touch it — that is what separates this from the coarse "invalidate
// everything" fallback.
function writeProject(root: string): void {
  fs.mkdirSync(path.join(root, 'src'), {recursive: true});
  fs.writeFileSync(path.join(root, 'tsconfig.json'), TSCONFIG);
  fs.writeFileSync(path.join(root, 'src/models.ts'), `export interface Signup { email: string; age: number }\n`);
  fs.writeFileSync(
    path.join(root, 'src/uses.ts'),
    `import {getRunTypeId} from '@mionjs/run-types';
import type {Signup} from './models';
export const staticId = getRunTypeId<Signup>();
`
  );
  fs.writeFileSync(
    path.join(root, 'src/unrelated.ts'),
    `import {getRunTypeId} from '@mionjs/run-types';
interface Local { flag: boolean }
export const staticId = getRunTypeId<Local>();
`
  );
  const scope = path.join(root, 'node_modules/@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(MARKER_PKG, path.join(scope, 'run-types'), 'dir');
}

/** The injected cache-module binding a rewrite passes into the call site. */
function injectedId(code: string | undefined): string {
  const match = /__rt_(\w+)/.exec(code ?? '');
  if (!match) throw new Error(`no injected binding in:\n${code}`);
  return match[1];
}

describe('@mionjs/devtools / type-dependency invalidation', () => {
  const register = hasBinary() ? it : it.skip;

  register(
    'reports the declaring file, re-injects on a type edit, and leaves unrelated files alone',
    async () => {
      const root = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-type-deps-'));
      writeProject(root);
      const reported: string[][] = [];

      const raw = unplugin.raw(
        {
          binary: BIN,
          cwd: root,
          tsconfig: 'tsconfig.json',
          genDir: '.mion',
          detachResolver: true,
          onSiteFilesChanged: (siteFiles) => reported.push(siteFiles),
        },
        {framework: 'webpack', versions: {}} as UnpluginContextMeta
      );
      const plugin = (Array.isArray(raw) ? raw[0] : raw) as TestPlugin;

      // unplugin's `addWatchFile` is the one call that declares a dependency edge to every bundler.
      const watched: string[] = [];
      const ctx = {
        warn: () => {},
        error: (message: unknown) => {
          throw new Error(String(message));
        },
        addWatchFile: (file: string) => watched.push(file),
      };

      const uses = path.join(root, 'src/uses.ts');
      const unrelated = path.join(root, 'src/unrelated.ts');
      const models = path.join(root, 'src/models.ts');

      try {
        await plugin.buildStart?.call(ctx);

        const firstUses = await plugin.transform?.call(ctx, fs.readFileSync(uses, 'utf8'), uses);
        const firstId = injectedId(firstUses?.code);

        // The edge no bundler can see: the type-only import of models.ts is erased.
        expect(watched.map((file) => path.basename(file))).toContain('models.ts');

        watched.length = 0;
        const firstUnrelated = await plugin.transform?.call(ctx, fs.readFileSync(unrelated, 'utf8'), unrelated);
        const firstUnrelatedId = injectedId(firstUnrelated?.code);
        // A type declared in the reflecting file itself: no cross-file edge.
        expect(watched.map((file) => path.basename(file))).not.toContain('models.ts');

        // The fn id follows the type's structure, so uses.ts goes stale though no bundler edge links it to models.ts.
        const edited = fs.readFileSync(models, 'utf8').replace('age: number', 'age: number; country: string');
        fs.writeFileSync(models, edited);
        const stale = await plugin.rtHotUpdate?.(ctx, [{file: models, content: edited}]);

        expect(stale?.map((file) => path.basename(file))).toContain('uses.ts');
        expect(stale?.map((file) => path.basename(file))).not.toContain('unrelated.ts');

        // A host with virtual site files (a Vue `<script>` as `Comp.vue.ts`) maps them back itself, so it gets the set.
        expect(reported.length).toBe(1);
        expect(reported[0].map((file) => path.basename(file))).toContain('uses.ts');

        // uses.ts is untouched, yet its id must change and its generated module must check the new property.
        const secondUses = await plugin.transform?.call(ctx, fs.readFileSync(uses, 'utf8'), uses);
        const secondId = injectedId(secondUses?.code);
        expect(secondId).not.toBe(firstId);

        const generated = (fs.readdirSync(path.join(root, '.mion/types'), {recursive: true}) as string[])
          .filter((name) => name.endsWith('.js'))
          .map((name) => fs.readFileSync(path.join(root, '.mion/types', name), 'utf8'))
          .join('\n');
        expect(generated).toContain('country');

        // Precision, not just correctness: a type edit must not change a file that does not depend on it.
        const secondUnrelated = await plugin.transform?.call(ctx, fs.readFileSync(unrelated, 'utf8'), unrelated);
        expect(injectedId(secondUnrelated?.code)).toBe(firstUnrelatedId);
      } finally {
        plugin.buildEnd?.call(ctx);
        fs.rmSync(root, {recursive: true, force: true});
      }
    },
    120_000
  );

  register(
    'an ambient .d.ts type is declared as a dependency',
    async () => {
      // The case behind the Next adapter's invariant 7: with no import edge at all, only the resolver can report the type.
      const root = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-type-deps-ambient-'));
      fs.mkdirSync(path.join(root, 'src'), {recursive: true});
      fs.writeFileSync(path.join(root, 'tsconfig.json'), TSCONFIG);
      fs.writeFileSync(path.join(root, 'src/ambient.d.ts'), `declare interface Ambient { id: number }\n`);
      fs.writeFileSync(
        path.join(root, 'src/uses.ts'),
        `import {getRunTypeId} from '@mionjs/run-types';
export const staticId = getRunTypeId<Ambient>();
`
      );
      const scope = path.join(root, 'node_modules/@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(MARKER_PKG, path.join(scope, 'run-types'), 'dir');

      const raw = unplugin.raw({binary: BIN, cwd: root, tsconfig: 'tsconfig.json', genDir: '.mion', detachResolver: true}, {
        framework: 'webpack',
        versions: {},
      } as UnpluginContextMeta);
      const plugin = (Array.isArray(raw) ? raw[0] : raw) as TestPlugin;
      const watched: string[] = [];
      const ctx = {
        warn: () => {},
        error: (message: unknown) => {
          throw new Error(String(message));
        },
        addWatchFile: (file: string) => watched.push(file),
      };

      try {
        await plugin.buildStart?.call(ctx);
        const uses = path.join(root, 'src/uses.ts');
        await plugin.transform?.call(ctx, fs.readFileSync(uses, 'utf8'), uses);
        expect(watched.map((file) => path.basename(file))).toContain('ambient.d.ts');
      } finally {
        plugin.buildEnd?.call(ctx);
        fs.rmSync(root, {recursive: true, force: true});
      }
    },
    120_000
  );

  register(
    'never declares a virtual source as a bundler dependency',
    async () => {
      // A type declared in a Vue `<script>` is a dep on `Comp.vue.ts`, a path that exists nowhere on disk.
      // Vite's dev addWatchFile records it as an import, so the request would fail with "Failed to resolve import".
      const root = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-type-deps-virtual-'));
      fs.mkdirSync(path.join(root, 'src'), {recursive: true});
      fs.writeFileSync(path.join(root, 'tsconfig.json'), TSCONFIG);
      // A real in-program site, so the resolver has something to scan first.
      fs.writeFileSync(
        path.join(root, 'src/seed.ts'),
        `import {getRunTypeId} from '@mionjs/run-types';\nexport const seed = getRunTypeId<{seeded: boolean}>();\n`
      );
      const scope = path.join(root, 'node_modules/@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(MARKER_PKG, path.join(scope, 'run-types'), 'dir');

      const raw = unplugin.raw({binary: BIN, cwd: root, tsconfig: 'tsconfig.json', genDir: '.mion', detachResolver: true}, {
        framework: 'webpack',
        versions: {},
      } as UnpluginContextMeta);
      const plugin = (Array.isArray(raw) ? raw[0] : raw) as TestPlugin;
      const watched: string[] = [];
      const ctx = {
        warn: () => {},
        error: (message: unknown) => {
          throw new Error(String(message));
        },
        addWatchFile: (file: string) => watched.push(file),
      };

      // No file is behind this path, and the script declares the very type its own marker call reflects.
      const virtualPath = path.join(root, 'src/Comp.vue.ts');
      const script = `import {getRunTypeId} from '@mionjs/run-types';
interface Local { inVirtual: string }
export const staticId = getRunTypeId<Local>();
`;

      try {
        await plugin.buildStart?.call(ctx);
        await plugin.rtHotUpdate?.(ctx, [{file: virtualPath, content: script}]);
        const result = await plugin.transform?.call(ctx, script, virtualPath);
        expect(result?.code).toContain('__rt_');
        expect(watched).not.toContain(virtualPath);
        for (const file of watched) expect(fs.existsSync(file)).toBe(true);
      } finally {
        plugin.buildEnd?.call(ctx);
        fs.rmSync(root, {recursive: true, force: true});
      }
    },
    120_000
  );
});
