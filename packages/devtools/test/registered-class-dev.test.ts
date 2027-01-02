// A class that extends a built-in needs a serializer, which another file can add or remove while the dev server runs.
import fs from 'node:fs';
import path from 'node:path';
import {createLogger, createServer} from 'vite';
import {expect, it, vi} from 'vitest';
import {mionVitePlugin} from '../src/vite/index.ts';
import {BIN, createMarkerProject, hasBinary} from './helpers/inline.ts';

const REGISTRATION = `import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {Meeting} from './meeting';
registerClassSerializer<Meeting, string>(Meeting, {serialize: (meeting) => meeting.label, deserialize: () => new Meeting()});
`;

it.skipIf(!hasBinary())(
  'reports a class that extends Date until another file registers it',
  async () => {
    const dir = createMarkerProject('mion-registered-class-dev-');
    const file = (name: string) => path.join(dir, 'src', name);
    fs.mkdirSync(path.join(dir, 'src'));
    fs.writeFileSync(file('meeting.ts'), "export class Meeting extends Date {label = 'hi'}\n");
    fs.writeFileSync(file('register.ts'), 'export {};\n');
    fs.writeFileSync(
      file('uses.ts'),
      `import {createJsonEncoderFn} from '@mionjs/run-types';
import type {Meeting} from './meeting';
export const toJson = createJsonEncoderFn<{meeting: Meeting}>();
`
    );
    const customLogger = createLogger('silent');
    const warn = vi.spyOn(customLogger, 'warn');
    const vite = await createServer({
      root: dir,
      configFile: false,
      customLogger,
      // `edit` sends the event, once.
      server: {middlewareMode: true, watch: null},
      plugins: mionVitePlugin({tsConfig: path.join(dir, 'tsconfig.json'), runTypes: {binary: BIN}}),
    });
    const isReported = async () => {
      vite.moduleGraph.invalidateAll();
      await vite.transformRequest('/src/uses.ts', {ssr: true});
      return warn.mock.calls.some(([message]) => message.includes('data-object-joined-with-builtin'));
    };
    const edit = (content: string) => {
      warn.mockClear();
      fs.writeFileSync(file('register.ts'), content);
      vite.watcher.emit('change', file('register.ts'));
    };
    try {
      expect(await isReported()).toBe(true);
      edit(REGISTRATION);
      await new Promise((resolve) => setTimeout(resolve, 1500));
      expect(await isReported()).toBe(false);
      edit('export {};\n');
      await vi.waitFor(async () => expect(await isReported()).toBe(true), {timeout: 20_000, interval: 200});
    } finally {
      await vite.close();
      fs.rmSync(dir, {recursive: true, force: true});
    }
  },
  120_000
);
