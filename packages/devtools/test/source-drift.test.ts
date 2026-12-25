// A file another plugin edited before mion sees it: only that file changes, the rest of the project stays compiled.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import type {UnpluginContextMeta} from 'unplugin';
import {unplugin} from '../src/core/unplugin.ts';
import {BIN, createMarkerProject, hasBinary} from './helpers/inline.ts';

const register = hasBinary() ? it : it.skip;

const TSCONFIG = JSON.stringify({
  compilerOptions: {target: 'ES2022', module: 'ESNext', moduleResolution: 'bundler', strict: true, skipLibCheck: true, types: []},
  include: ['src'],
});

const STATIC_SOURCE = `import {getRunTypeId} from '@mionjs/run-types';
import type {Account} from './models';
export const accountId = getRunTypeId<Account>();
`;
const REFLECT_SOURCE = `import {getRunTypeId} from '@mionjs/run-types';
import type {Account} from './models';
const account: Account = {id: 1, label: 'a'};
export const accountId = getRunTypeId(account);
`;
const FILES: Record<string, string> = {
  'src/models.ts': `export interface Account {id: number; label: string}
export interface Invoice {id: number; total: number}
`,
  'src/invoice.ts': `import {getRunTypeId} from '@mionjs/run-types';
import type {Invoice} from './models';
export const invoiceId = getRunTypeId<Invoice>();
`,
  'src/static.ts': STATIC_SOURCE,
  'src/reflect.ts': REFLECT_SOURCE,
  // Outside the tsconfig's include: nothing here may ever be generated.
  'test/outside.ts': `import {getRunTypeId} from '@mionjs/run-types';
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const outsideId = getRunTypeId<{onlyInTests: string}>();
export const outsideFn = registerPureFnFactory(function () {
  return function _f(x: number) { return x + 41; };
});
`,
};
const DRIFT = '// added by an earlier plugin\n';

interface TestPlugin {
  buildStart: (this: unknown) => Promise<void>;
  buildEnd: (this: unknown) => void;
  transform: (this: unknown, code: string, id: string) => Promise<{code: string} | null>;
  rtHotUpdate: (ctx: unknown, updates: {file: string; content?: string}[]) => Promise<string[]>;
}

interface Project {
  plugin: TestPlugin;
  ctx: unknown;
  root: string;
  read: (file: string) => string;
  write: (file: string, content: string) => void;
  transform: (file: string, code?: string) => Promise<string | undefined>;
  modules: () => string[];
}

async function withProject(run: (project: Project) => Promise<void>): Promise<void> {
  const root = createMarkerProject('rt-source-drift-');
  const write = (file: string, content: string): void => {
    fs.mkdirSync(path.dirname(path.join(root, file)), {recursive: true});
    fs.writeFileSync(path.join(root, file), content);
  };
  write('tsconfig.json', TSCONFIG);
  write('package.json', '{"name": "drift-app", "type": "module"}');
  for (const [file, content] of Object.entries(FILES)) write(file, content);
  const read = (file: string): string => fs.readFileSync(path.join(root, file), 'utf8');

  const raw = unplugin.raw({binary: BIN, cwd: root, tsconfig: 'tsconfig.json', genDir: '.mion'}, {
    framework: 'webpack',
    versions: {},
  } as UnpluginContextMeta);
  const plugin = (Array.isArray(raw) ? raw[0] : raw) as unknown as TestPlugin;
  const ctx = {
    warn: () => {},
    error: (message: unknown) => {
      throw new Error(String(message));
    },
  };
  const transform = async (file: string, code = read(file)): Promise<string | undefined> =>
    (await plugin.transform.call(ctx, code, path.join(root, file)))?.code;
  const modules = (): string[] =>
    (fs.readdirSync(path.join(root, '.mion/types'), {recursive: true}) as string[]).filter((name) => name.endsWith('.js')).sort();

  try {
    await plugin.buildStart.call(ctx);
    await run({plugin, ctx, root, read, write, transform, modules});
  } finally {
    plugin.buildEnd.call(ctx);
    fs.rmSync(root, {recursive: true, force: true});
  }
}

const staticId = (code?: string): string | undefined => code?.match(/getRunTypeId<Account>\(undefined, (__rt_\w+)\)/)?.[1];
const reflectId = (code?: string): string | undefined => code?.match(/getRunTypeId\(account, (__rt_\w+)\)/)?.[1];
const invoiceId = (code?: string): string | undefined => code?.match(/getRunTypeId<Invoice>\(undefined, (__rt_\w+)\)/)?.[1];

describe('@mionjs/devtools / a drifted source keeps the rest of the program', () => {
  register('static getRunTypeId<T>(): the other files still transform and keep their modules', async () => {
    await withProject(async ({transform, modules}) => {
      const before = modules();
      const drifted = await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      expect(drifted).toContain(DRIFT);
      expect(staticId(drifted)).toBeDefined();
      expect(invoiceId(await transform('src/invoice.ts'))).toBeDefined();
      expect(reflectId(await transform('src/reflect.ts'))).toBe(staticId(drifted));
      expect(modules()).toEqual(before);
    });
  });

  register('reflect getRunTypeId(value): the other files still transform and keep their modules', async () => {
    await withProject(async ({transform, modules}) => {
      const before = modules();
      const drifted = await transform('src/reflect.ts', DRIFT + REFLECT_SOURCE);
      expect(drifted).toContain(DRIFT);
      expect(reflectId(drifted)).toBeDefined();
      expect(invoiceId(await transform('src/invoice.ts'))).toBeDefined();
      expect(staticId(await transform('src/static.ts'))).toBe(reflectId(drifted));
      expect(modules()).toEqual(before);
    });
  });

  register('a drift that adds a type generates it, and nothing outside the include', async () => {
    await withProject(async ({root, transform, modules}) => {
      const before = modules();
      const code = await transform('src/static.ts', `${STATIC_SOURCE}export const extra = getRunTypeId<{extra: boolean}>();\n`);
      const binding = code?.match(/getRunTypeId<\{extra: boolean\}>\(undefined, (__rt_\w+)\)/)?.[1];
      expect(binding).toBeDefined();
      const generated = modules().map((name) => fs.readFileSync(path.join(root, '.mion/types', name), 'utf8'));
      expect(generated.some((text) => text.includes(binding!))).toBe(true);
      expect(generated.some((text) => text.includes('onlyInTests'))).toBe(false);
      expect(modules()).toEqual(expect.arrayContaining(before));
      expect(modules().filter((name) => name.startsWith('pf'))).toEqual([]);
    });
  });

  register('two files drifting at once both keep their own text', async () => {
    await withProject(async ({transform}) => {
      const [first, second] = await Promise.all([
        transform('src/static.ts', DRIFT + STATIC_SOURCE),
        transform('src/reflect.ts', DRIFT + REFLECT_SOURCE),
      ]);
      expect(first).toContain(DRIFT);
      expect(second).toContain(DRIFT);
      expect(staticId(first)).toBeDefined();
      expect(reflectId(second)).toBe(staticId(first));
      // Again, on the settled program: the second upload must not have put the first file back.
      expect(await transform('src/static.ts', DRIFT + STATIC_SOURCE)).toBe(first);
      expect(await transform('src/reflect.ts', DRIFT + REFLECT_SOURCE)).toBe(second);
    });
  });

  register('an edit generates nothing for a file outside the include', async () => {
    await withProject(async ({plugin, ctx, root, write, transform, modules}) => {
      const before = modules();
      write('src/static.ts', DRIFT + STATIC_SOURCE);
      await plugin.rtHotUpdate(ctx, [{file: path.join(root, 'src/static.ts'), content: DRIFT + STATIC_SOURCE}]);
      expect(modules()).toEqual(before);
      expect(invoiceId(await transform('src/invoice.ts'))).toBeDefined();
    });
  });

  register('a file created during the session joins the program', async () => {
    await withProject(async ({plugin, ctx, root, write, transform}) => {
      write('src/created.ts', STATIC_SOURCE);
      await plugin.rtHotUpdate(ctx, [{file: path.join(root, 'src/created.ts'), content: STATIC_SOURCE}]);
      expect(staticId(await transform('src/created.ts'))).toBeDefined();
      await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      expect(staticId(await transform('src/created.ts'))).toBeDefined();
    });
  });

  register('a file deleted from disk does not block a drifted one', async () => {
    await withProject(async ({root, transform}) => {
      fs.rmSync(path.join(root, 'src/invoice.ts'));
      expect(staticId(await transform('src/static.ts', DRIFT + STATIC_SOURCE))).toBeDefined();
      expect(reflectId(await transform('src/reflect.ts'))).toBeDefined();
    });
  });

  register('a new build after an edit reads the project from disk again', async () => {
    await withProject(async ({plugin, ctx, root, read, write, transform}) => {
      const models = read('src/models.ts');
      await plugin.rtHotUpdate(ctx, [{file: path.join(root, 'src/models.ts'), content: models}]);
      const first = await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      plugin.buildEnd.call(ctx);
      write('src/models.ts', models.replace('label: string', 'label: string; nickname: string'));
      await plugin.buildStart.call(ctx);
      const second = await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      expect(staticId(second)).toBeDefined();
      expect(staticId(second)).not.toBe(staticId(first));
    });
  });
});

describe('@mionjs/devtools / a marker call an earlier plugin added is rewritten', () => {
  const registerAdded = (title: string, source: string, idOf: (code?: string) => string | undefined): void =>
    register(title, async () => {
      await withProject(async ({plugin, ctx, write, transform}) => {
        plugin.buildEnd.call(ctx);
        write('src/plain.ts', 'export const nothing = 1;\n');
        await plugin.buildStart.call(ctx);
        expect(idOf(await transform('src/plain.ts', source))).toBeDefined();
      });
    });
  registerAdded('static getRunTypeId<T>()', STATIC_SOURCE, staticId);
  registerAdded('reflect getRunTypeId(value)', REFLECT_SOURCE, reflectId);
});
