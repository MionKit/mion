// Shared scriptc CLI bootstrap and parallel process helpers for scriptc-suites and scriptc-bench.
import {execFile, execFileSync, spawnSync} from 'node:child_process';
import path from 'node:path';
import {REPO_ROOT} from './env.mjs';

export const SCRIPTC_BIN = path.join(REPO_ROOT, 'node_modules/.bin/scriptc');

export function execAsync(file, args, options) {
  return new Promise((resolve) => {
    execFile(file, args, options, (error, stdout, stderr) => {
      resolve({
        status: error ? (typeof error.code === 'number' ? error.code : 1) : 0,
        stdout: stdout ?? '',
        stderr: stderr || error?.message || '',
      });
    });
  });
}

export async function runPool(items, concurrency, fn) {
  let next = 0;
  const workers = Array.from({length: Math.min(items.length, Math.max(1, concurrency))}, async () => {
    while (next < items.length) {
      const item = items[next++];
      await fn(item);
    }
  });
  await Promise.all(workers);
}

// pnpm 11's ignoreScripts leaves scriptc's native compiler uninstalled until rebuilt once.
export function ensureScriptc() {
  const probe = spawnSync(SCRIPTC_BIN, ['--version'], {encoding: 'utf8'});
  if (probe.status === 0) return probe.stdout.trim();
  console.log('-> scriptc: installing its native compiler (pnpm rebuild scriptc)');
  execFileSync('pnpm', ['rebuild', 'scriptc'], {cwd: REPO_ROOT, stdio: 'inherit'});
  const retry = spawnSync(SCRIPTC_BIN, ['--version'], {encoding: 'utf8'});
  if (retry.status !== 0) throw new Error(`scriptc unavailable: ${retry.stderr || retry.stdout}`);
  return retry.stdout.trim();
}
