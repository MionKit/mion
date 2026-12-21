// `miondevx core output-compare` end to end, on the smallest Go fixture.
import {afterAll, describe, expect, it} from 'vitest';
import {spawnSync} from 'node:child_process';
import {readFileSync, rmSync, writeFileSync} from 'node:fs';
import {dirname, join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
// @ts-expect-error untyped .mjs
import {compareTrees, listFiles} from '../../../scripts/lib/output-compare.mjs';
// @ts-expect-error untyped .mjs
import {resultDir} from '../../../scripts/core/output-compare.mjs';

const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../../..');
const VARIANT = 'go-atomic/code';

const outputCompare = (...args: string[]) =>
  spawnSync(process.execPath, ['scripts/core/output-compare.mjs', ...args], {cwd: REPO_ROOT, encoding: 'utf8'});

// Set only when this file's own run held the lock: never touch the results of a compare running beside it.
let ownRun = false;
afterAll(() => {
  if (ownRun) for (const side of ['head', 'again']) rmSync(resultDir(side, VARIANT), {recursive: true, force: true});
});

describe('output-compare command', () => {
  it('renders a fixture twice and finds it the same', () => {
    const run = outputCompare('--self-check', '--variant', VARIANT, '--keep');
    // A real compare holds the lock on this checkout: this test cannot run beside it.
    expect(run.stderr).not.toContain('already running');
    ownRun = true;
    expect(run.status, run.stdout + run.stderr).toBe(0);
    expect(run.stdout).toContain('SAME (self-check: head against head, 1 of');
    expect(listFiles(resultDir('head', VARIANT)).length).toBeGreaterThan(0);
  });

  it('finds one flipped byte at its line and column', ({skip}) => {
    if (!ownRun) skip('the self-check run did not complete');
    const file = join(resultDir('again', VARIANT), 'out/string.js');
    const bytes = readFileSync(file);
    const at = bytes.indexOf(0x0a) + 1;
    bytes[at] = bytes[at] === 0x5f ? 0x2d : 0x5f;
    writeFileSync(file, bytes);
    expect(compareTrees(resultDir('head', VARIANT), resultDir('again', VARIANT))).toEqual([
      expect.objectContaining({path: 'out/string.js', kind: 'changed', line: 2, column: 1}),
    ]);
  });

  it('exits 2 on a usage problem, never 1, which means DIFFERENT', () => {
    const run = outputCompare('--variant', 'go-atomic/nope');
    expect(run.status).toBe(2);
    expect(run.stderr).toContain('unknown variant go-atomic/nope');
    expect(run.stderr).not.toContain('TOOL ERROR');
  });

  it.each([{args: ['--help']}, {args: ['stray']}, {args: ['--jobs']}, {args: ['--jobs', '0']}])(
    '$args is one usage line naming the flags, no stack trace, exit 2',
    ({args}) => {
      const run = outputCompare(...args);
      expect(run.status).toBe(2);
      expect(run.stdout).toBe('');
      expect(run.stderr.trim().split('\n')).toEqual([
        expect.stringMatching(/^output-compare: .+\. Flags: --base <base>, --quick, .*--list$/),
      ]);
    }
  );
});
