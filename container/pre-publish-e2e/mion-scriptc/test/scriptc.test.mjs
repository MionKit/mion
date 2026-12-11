// The published @mionjs/run-types builds as typed code: scriptc compiles the src .ts its scriptc conditions point at.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import {execFileSync, spawnSync} from 'node:child_process';
import {existsSync, rmSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const HERE = path.join(path.dirname(fileURLToPath(import.meta.url)), '..');
const APP = path.join(HERE, 'app');

test('a flat typed app builds strict against the installed packages and its binary runs', () => {
  rmSync(path.join(HERE, 'dist'), {recursive: true, force: true});
  rmSync(APP, {force: true});
  const compile = spawnSync('npx', ['mion', 'compile', '--target', 'scriptc', '--scriptc-entry', 'src/index.ts', '--scriptc-out', 'app'], {
    cwd: HERE,
    encoding: 'utf8',
  });
  const output = `${compile.stdout}${compile.stderr}`;
  assert.doesNotMatch(output, /internal-scriptc-runtime-error/, output);
  assert.equal(compile.status, 0, output);
  assert.ok(existsSync(APP), `no native binary written\n${output}`);
  assert.equal(execFileSync(APP, {encoding: 'utf8'}).trim(), 'true {"id":1,"name":"Ada"}');
});
