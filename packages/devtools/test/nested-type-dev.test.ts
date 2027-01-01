// type-deps-invalidation.test.ts on a real vite dev server, past the first edit: the resolver knows every type by then.
import fs from 'node:fs';
import path from 'node:path';
import {createLogger, createServer, type ViteDevServer} from 'vite';
import {afterAll, beforeAll, describe, expect, it, vi} from 'vitest';
import {mionVitePlugin} from '../src/vite/index.ts';
import {BIN, createMarkerProject, hasBinary} from './helpers/inline.ts';

const register = hasBinary() ? describe : describe.skip;

// Own files and own key per position, so none follows because another one did.
const POSITIONS: Record<string, string> = {
  property: '{size: Size}',
  twoLevels: 'Outer',
  union: '{u: Size | string}',
  rootUnion: 'Size | null',
  list: 'Size[]',
  generic: 'Box<Size>',
  extendsBase: '{c: Child}',
  mapValue: 'Map<string, Size>',
};
const names = Object.keys(POSITIONS);

const sizeTs = (name: string, type: string) => `export interface Size {n: ${type}; ${name}: 1}\n`;
const middleTs = (name: string) => `import type {Size} from './size_${name}';
export interface Middle {size: Size}
export interface Outer {middle: Middle}
export interface Box<T> {value: T}
export interface Child extends Size {child: true}
`;
const markedTs = (type: string) =>
  `import {getRunTypeId} from '@mionjs/run-types';\nexport const id = getRunTypeId<${type}>();\n`;
const usesTs = (name: string) => `import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import type {Size} from './size_${name}';
import type {Box, Child, Outer} from './middle_${name}';
export type Target = ${POSITIONS[name]};
export const check = createValidateFn<Target>();
declare const value: Target;
export const byValue = getRunTypeId(value);
export const byType = getRunTypeId<Target>();
`;

register('a vite dev server follows an edit of a nested type', () => {
  let dir = '';
  let vite: ViteDevServer;
  const file = (name: string) => path.join(dir, 'src', name);
  const idsOf = async (name: string) =>
    (await vite.transformRequest(`/src/${name}.ts`, {ssr: true}))?.code.match(/__rt_\w+/g)?.join();
  /** Polls until no file has its ids of `before`; returns those that still do. */
  const unchanged = async (before: Record<string, string | undefined>) => {
    const stale = new Set(Object.keys(before));
    const deadline = Date.now() + 20_000;
    while (stale.size > 0 && Date.now() < deadline) {
      for (const name of stale) {
        const ids = await idsOf(name);
        if (ids && ids !== before[name]) stale.delete(name);
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    return [...stale];
  };
  const edit = (name: string, content: string) => {
    fs.writeFileSync(file(name), content);
    vite.watcher.emit('change', file(name));
  };

  beforeAll(async () => {
    dir = createMarkerProject('mion-nested-type-dev-');
    fs.mkdirSync(path.join(dir, 'src'));
    fs.writeFileSync(file('marked.ts'), markedTs('{marked: 1}'));
    fs.writeFileSync(file('still.ts'), markedTs("import('./size_list').Size"));
    for (const name of names) {
      fs.writeFileSync(file(`size_${name}.ts`), sizeTs(name, 'number'));
      fs.writeFileSync(file(`middle_${name}.ts`), middleTs(name));
      fs.writeFileSync(file(`uses_${name}.ts`), usesTs(name));
    }
    vite = await createServer({
      root: dir,
      configFile: false,
      customLogger: createLogger('silent'),
      // `edit` sends the event. The real watcher sends it again, later, in the middle of the next step.
      server: {middlewareMode: true, watch: null},
      plugins: mionVitePlugin({tsConfig: path.join(dir, 'tsconfig.json'), runTypes: {binary: BIN}}),
    });
  }, 120_000);

  afterAll(async () => {
    await vite?.close();
    fs.rmSync(dir, {recursive: true, force: true});
  });

  it('after an edit of another file', async () => {
    const before: Record<string, string | undefined> = {};
    for (const name of names) before[`uses_${name}`] = await idsOf(`uses_${name}`);
    const marked = await idsOf('marked');

    edit('marked.ts', markedTs('{marked: 2}'));
    expect(await unchanged({marked})).toEqual([]);
    vite.moduleGraph.invalidateAll();
    for (const name of Object.keys(before)) expect(await idsOf(name), name).toBe(before[name]);

    for (const name of names) edit(`size_${name}.ts`, sizeTs(name, 'string'));
    expect(await unchanged(before)).toEqual([]);
  }, 120_000);

  it('forgets a file that left the chain, and survives its deletion', async () => {
    const withSize = await idsOf('uses_list');
    edit('uses_list.ts', markedTs('{plain: 1}'));
    expect(await unchanged({uses_list: withSize})).toEqual([]);
    const plain = await idsOf('uses_list');

    const still = await idsOf('still');
    const invalidated = vi.spyOn(vite.environments.ssr.moduleGraph, 'invalidateModule');
    edit('size_list.ts', sizeTs('list', 'boolean'));
    expect(await unchanged({still})).toEqual([]);
    const rebuilt = invalidated.mock.calls.map(([module]) => module.file);
    invalidated.mockRestore();
    expect(rebuilt).toContain(file('still.ts'));
    expect(rebuilt).not.toContain(file('uses_list.ts'));

    for (const name of ['still.ts', 'size_list.ts', 'middle_list.ts']) {
      fs.rmSync(file(name));
      vite.watcher.emit('unlink', file(name));
    }
    const marked = await idsOf('marked');
    edit('marked.ts', markedTs('{marked: 3}'));
    expect(await unchanged({marked})).toEqual([]);
    vite.moduleGraph.invalidateAll();
    expect(await idsOf('uses_list')).toBe(plain);
  }, 120_000);
});
