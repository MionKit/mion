// `miondevx release binaries` argument handling.
import {spawnSync} from 'node:child_process';
import path from 'node:path';
import {describe, expect, it} from 'vitest';

const REPO_ROOT = path.resolve(__dirname, '../../..');

describe('release binaries arguments', () => {
  it('an unknown argument is one usage line naming it, no stack trace, exit 2', () => {
    const run = spawnSync(process.execPath, ['scripts/release/build-binaries.mjs', '--nope'], {cwd: REPO_ROOT, encoding: 'utf8'});
    expect(run.status).toBe(2);
    expect(run.stderr.trim().split('\n')).toEqual([expect.stringContaining("'--nope'")]);
  });
});
