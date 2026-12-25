import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {describe, expect, it} from 'vitest';
import {BIN, hasBinary} from '../../../devtools/test/helpers/inline.ts';

const TOO_MANY = 'RangeError: Too many validation errors in a value nested this deep';
const PACKAGE_ROOT = path.resolve(__dirname, '../..');

const TSCONFIG = {
  compilerOptions: {
    target: 'ES2023',
    module: 'nodenext',
    moduleResolution: 'nodenext',
    strict: true,
    skipLibCheck: true,
    types: [],
    rootDir: 'src',
    outDir: 'out',
  },
  include: ['src'],
};

const PROGRAM = `import {createGetValidationErrorsFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
interface Loop {count: number; name: TF.String<{maxLength: 2}>; next: Loop}
const sample: Loop = {count: 1, name: 'a', next: undefined as unknown as Loop};
const forms: Record<string, (value: any) => unknown[]> = {
  plain: createGetValidationErrorsFn<Loop>(),
  reflection: createGetValidationErrorsFn(sample),
  checkUnknowns: createGetValidationErrorsFn<Loop>(undefined, {checkUnknowns: true}),
  checkUnionUnknowns: createGetValidationErrorsFn<Loop>(undefined, {checkUnionUnknowns: true}),
  numberMode: createGetValidationErrorsFn<Loop>(undefined, {numberMode: 'typeof'}),
  typedInput: createGetValidationErrorsFn<Loop>(undefined, {typedInput: true}),
  rejectCircularRefs: createGetValidationErrorsFn<Loop>(undefined, {rejectCircularRefs: true}),
};
const value: any = {count: 'x', name: 'long'};
value.next = value;
const answers: Record<string, string> = {};
for (const [form, getErrors] of Object.entries(forms)) {
  try {
    answers[form] = getErrors(value).length + ' error';
  } catch (err) {
    answers[form] = String(err);
  }
}
(globalThis as any).console.log(JSON.stringify(answers));
`;

describe.skipIf(!hasBinary())('the errors of a cyclic value in a small process', () => {
  // A dead process cannot be caught in the test's own, and running out of heap is what this guards.
  it('every form answers instead of running out of memory', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-cyclic-errors-'));
    try {
      const scope = path.join(dir, 'node_modules', '@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
      fs.mkdirSync(path.join(dir, 'src'));
      fs.writeFileSync(path.join(dir, 'package.json'), '{"type":"module"}');
      fs.writeFileSync(path.join(dir, 'tsconfig.json'), JSON.stringify(TSCONFIG));
      fs.writeFileSync(path.join(dir, 'src/main.ts'), PROGRAM);
      const compile = spawnSync(BIN, ['compile', '--tsconfig', 'tsconfig.json', '--gen-dir', 'src/.mion'], {
        cwd: dir,
        encoding: 'utf8',
        timeout: 60_000,
      });
      expect(compile.status, compile.stderr + compile.stdout).toBe(0);
      const run = spawnSync(process.execPath, ['--max-old-space-size=64', 'out/main.js'], {
        cwd: dir,
        encoding: 'utf8',
        timeout: 60_000,
      });
      expect(run.status, run.stderr.slice(-2000)).toBe(0);
      expect(JSON.parse(run.stdout)).toEqual({
        plain: TOO_MANY,
        reflection: TOO_MANY,
        checkUnknowns: TOO_MANY,
        checkUnionUnknowns: TOO_MANY,
        numberMode: TOO_MANY,
        typedInput: TOO_MANY,
        rejectCircularRefs: '1 error',
      });
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
