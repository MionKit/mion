import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {describe, expect, it} from 'vitest';
import {BIN, hasBinary} from '../../../devtools/test/helpers/inline.ts';
import {strictestTypeCheck} from '../../../devtools/test/helpers/typedEmit.ts';
import * as pureFnIds from '../../src/runtypes/pure-fn-ids.generated.ts';

const PACKAGE_ROOT = path.resolve(__dirname, '../..');

// The fuzz lane only checks the built-ins its random types reach; this checks every one.
describe.skipIf(!hasBinary())('typed pure-function modules', () => {
  it('every built-in ships a typed module that type-checks under the strictest tsconfig', () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-typed-pure-fns-'));
    try {
      const scope = path.join(dir, 'node_modules', '@mionjs');
      fs.mkdirSync(scope, {recursive: true});
      fs.symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
      const tsconfig = {
        extends: path.join(PACKAGE_ROOT, 'tsconfig.json'),
        compilerOptions: {
          noEmit: false,
          rootDir: PACKAGE_ROOT,
          outDir: path.join(dir, 'out'),
          typeRoots: [path.resolve(PACKAGE_ROOT, '../../node_modules/@types')],
        },
        include: [path.join(PACKAGE_ROOT, 'src/**/*')],
        exclude: [path.join(PACKAGE_ROOT, 'node_modules'), path.join(PACKAGE_ROOT, 'dist')],
      };
      fs.writeFileSync(path.join(dir, 'tsconfig.json'), JSON.stringify(tsconfig));
      const genDir = path.join(dir, 'gen');
      const compile = spawnSync(
        BIN,
        [
          'compile',
          '--tsconfig',
          path.join(dir, 'tsconfig.json'),
          '--emit-mode',
          'ts',
          '--target',
          'scriptc',
          '--gen-dir',
          genDir,
        ],
        {
          cwd: PACKAGE_ROOT,
          encoding: 'utf8',
        }
      );
      expect(compile.status, compile.stderr).toBe(0);
      const modules = fs.readdirSync(path.join(genDir, 'types/pf/_rt'));
      const builtins = Object.entries(pureFnIds).filter(([name]) => name.endsWith('Id'));
      expect(modules.length).toBe(builtins.length);
      // The modules import their types from run-types' own src, which tsc then checks too: only the modules must pass.
      // An error is its `file.ts(line,col):` line plus its indented lines; any other output fails the test too.
      const output = strictestTypeCheck(dir, ['gen/types/pf/**/*.ts']);
      const errors = output.split(/\n(?=\S)/).filter((error) => error.trim() && !/^(?!gen\/)\S+\.ts\(\d+,\d+\): /.test(error));
      expect(errors.join('\n')).toBe('');
    } finally {
      fs.rmSync(dir, {recursive: true, force: true});
    }
  });
});
