// Shared by scriptc-suites.mjs and scriptc-bench.mjs.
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

// Compares a `scriptc build --strict --print diagnostics` result with a pin of error findings per scriptc code. A
// grouped finding names its function count first ("27 functions compile to ..."); a finding without one counts as 1.
// `partial` (a filtered build) only fails above the pin.
export function strictPinProblem(pin, build, partial = false) {
  let envelope;
  try {
    envelope = JSON.parse(build.stdout);
  } catch {
    return `scriptc build printed no diagnostics envelope (exit ${build.status})\n${build.stdout}${build.stderr}`;
  }
  const counts = {};
  for (const finding of envelope.diagnostics ?? []) {
    if (finding.severity !== 'error') continue;
    const functions = Number(/^(\d+) functions? /.exec(finding.message)?.[1] ?? 1);
    counts[finding.code] = (counts[finding.code] ?? 0) + functions;
  }
  const codes = [...new Set([...Object.keys(pin), ...Object.keys(counts)])].sort();
  const above = codes.filter((code) => (counts[code] ?? 0) > (pin[code] ?? 0));
  const below = codes.filter((code) => (counts[code] ?? 0) < (pin[code] ?? 0));
  const found = JSON.stringify(counts);
  if (above.length) {
    const details = (envelope.diagnostics ?? []).map((finding) => `${finding.code} ${finding.file}:${finding.line}: ${finding.message}`);
    return `strict build reports more than its pin (${above.join(', ')}): found ${found}\n${details.join('\n')}`;
  }
  if (below.length && !partial) return `strict build reports fewer findings than its pin (${below.join(', ')}): lower the pin to ${found}`;
  return undefined;
}
