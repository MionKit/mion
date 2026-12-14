// execAsync (scripts/lib/scriptc.mjs) names the signal that killed a native binary, so a crash is not read as `exit 1`.
import {describe, expect, it} from 'vitest';
// @ts-expect-error untyped .mjs
import {execAsync} from '../../../scripts/lib/scriptc.mjs';

const run = (code: string) => execAsync(process.execPath, ['-e', code], {encoding: 'utf8'});

describe('execAsync', () => {
  it('reports the signal that killed the child', async () => {
    const result = await run("process.kill(process.pid, 'SIGTERM')");
    expect(result.signal).toBe('SIGTERM');
  });

  it('reports no signal on a plain exit', async () => {
    const result = await run('process.exit(3)');
    expect(result).toMatchObject({status: 3, signal: null});
  });
});
