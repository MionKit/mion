// `core output-compare`: render the corpus with the base `mion` (built from the merge-base) and the head `mion`
// (mion-bin/mion), same inputs, and compare every output byte. Pure logic in scripts/lib/output-compare.mjs.
import {spawn, spawnSync} from 'node:child_process';
import {chmodSync, copyFileSync, existsSync, mkdirSync, readdirSync, renameSync, rmSync, statSync, symlinkSync, writeFileSync, appendFileSync} from 'node:fs';
import {availableParallelism, totalmem} from 'node:os';
import {dirname, join, relative} from 'node:path';
import {parseArgs} from 'node:util';
import {REPO_ROOT} from '../lib/env.mjs';
import {
  MATRIX,
  PROGRAMS,
  WEIGHTS,
  acquireLock,
  baseBinaryKey,
  canStart,
  compareTrees,
  compileArgs,
  floorProblem,
  generatedTsconfig,
  listFiles,
  memoryBudget,
  selectRows,
  verdict,
} from '../lib/output-compare.mjs';
import {CliError, capture} from '../lib/proc.mjs';
import {TSGOLINT, tsgolintCommit} from '../lib/tsgolint.mjs';
import {RESOLVER_INPUTS, goIdentity, goVersionLdflags} from './build.mjs';

const DEFAULT_BASE = 'origin/main';
export const CACHE = join(REPO_ROOT, 'node_modules/.cache/mion-compare');
const HEAD_BIN = join(REPO_ROOT, 'mion-bin/mion');
const KEPT_BINARIES = 3;
const SHOWN = 10;

export const resultDir = (side, id) => join(CACHE, 'results', side, id);
const renderDir = (entry) => join(REPO_ROOT, PROGRAMS[entry.program].configRoot, 'node_modules/.cache/mion-compare/run', entry.id);
// One path for every side, so a cache path the resolver might print cannot differ; emptied before each cold run.
const diskCacheDir = (entry) => join(REPO_ROOT, PROGRAMS[entry.program].configRoot, 'node_modules/.cache/mion-compare/disk-cache', entry.id);

// Exit 2: nothing compared can be trusted. Exit 1 stays DIFFERENT.
class ToolError extends CliError {
  constructor(message) {
    super(`output-compare: TOOL ERROR: ${message}`, 2);
  }
}

const git = (args) => {
  const result = capture('git', args);
  if (result.status !== 0) throw new ToolError(`git ${args.join(' ')} failed: ${result.stderr.trim()}`);
  return result.stdout.trim();
};

function listMatrix() {
  for (const entry of MATRIX) console.log(`  ${entry.id.padEnd(40)} ${entry.weight.padEnd(6)} floor ${String(entry.minFiles).padStart(6)}${entry.warm ? '  warm' : ''}`);
  console.log(`${MATRIX.length} runs, ${MATRIX.filter((entry) => entry.warm).length} warm`);
}

// ── binaries ────────────────────────────────────────────────────────────────

// Copied once: a sibling session may rebuild mion-bin/mion while the runs go.
function copyHead() {
  if (!existsSync(HEAD_BIN)) throw new ToolError(`${relative(REPO_ROOT, HEAD_BIN)} is missing: run \`pnpm miondevx core build\``);
  const target = join(CACHE, 'bin/head/mion');
  mkdirSync(dirname(target), {recursive: true});
  copyFileSync(HEAD_BIN, target);
  chmodSync(target, 0o755);
  return target;
}

// The base links this checkout's patched tsgolint, so it must pin the same commit.
function checkTsgolint(base) {
  const pinned = git(['rev-parse', `${base}:ts-go-runtypes/third_party/tsgolint`]);
  const here = tsgolintCommit();
  if (pinned !== here) throw new ToolError(`base pins tsgolint ${pinned.slice(0, 7)}, this checkout ${here.slice(0, 7)}: pick a base after the bump`);
}

function treeId(base, path) {
  const result = capture('git', ['rev-parse', `${base}:${path}`]);
  return result.status === 0 ? result.stdout.trim() : 'missing';
}

// Same ldflags as the head build, so a version.json bump between base and head moves no type id.
function buildBase(base) {
  checkTsgolint(base);
  const ldflags = goVersionLdflags();
  const treeIds = RESOLVER_INPUTS.map((path) => [path, treeId(base, path)]);
  const key = baseBinaryKey({treeIds, identity: [ldflags, ...goIdentity()]});
  const bin = join(CACHE, 'bin', key, 'mion');
  if (existsSync(bin)) {
    console.log(`   base binary ${key} (cached)`);
    return bin;
  }
  // One stable folder: Go's build cache keys on it, so the next base rebuilds only what changed.
  const src = join(CACHE, 'base-src');
  const goRoot = join(src, 'ts-go-runtypes');
  rmSync(goRoot, {recursive: true, force: true});
  mkdirSync(src, {recursive: true});
  const present = treeIds.filter(([, id]) => id !== 'missing').map(([path]) => path);
  const archive = spawnSync('git', ['archive', '--format=tar', base, '--', ...present], {cwd: REPO_ROOT, maxBuffer: 1024 ** 3});
  if (archive.status !== 0) throw new ToolError(`git archive ${base} failed: ${archive.stderr}`);
  const untar = spawnSync('tar', ['-x', '-C', src], {input: archive.stdout});
  if (untar.status !== 0) throw new ToolError(`extracting the base tree failed: ${untar.stderr}`);
  mkdirSync(join(goRoot, 'third_party'), {recursive: true});
  symlinkSync(TSGOLINT, join(goRoot, 'third_party/tsgolint'));
  console.log(`   building base binary ${key} (minutes on a cold Go cache)...`);
  const started = Date.now();
  const tmp = `${bin}.tmp`;
  mkdirSync(dirname(bin), {recursive: true});
  const build = spawnSync('go', ['build', '-buildvcs=false', '-ldflags', ldflags, '-o', tmp, './cmd/mion'], {cwd: goRoot, stdio: 'inherit'});
  if (build.status !== 0) throw new ToolError('building the base binary failed');
  renameSync(tmp, bin);
  console.log(`   built in ${Math.round((Date.now() - started) / 1000)} s`);
  pruneBinaries(key);
  return bin;
}

function pruneBinaries(keep) {
  const dir = join(CACHE, 'bin');
  const keys = readdirSync(dir)
    .filter((name) => name !== 'head' && name !== keep)
    .map((name) => ({name, time: statSync(join(dir, name)).mtimeMs}))
    .sort((a, b) => b.time - a.time);
  for (const {name} of keys.slice(KEPT_BINARIES - 1)) rmSync(join(dir, name), {recursive: true, force: true});
}

// ── runs ────────────────────────────────────────────────────────────────────

function spawnCompile(bin, args, env) {
  return new Promise((resolve, reject) => {
    const child = spawn(bin, args, {cwd: REPO_ROOT, env: {...process.env, ...env}, stdio: ['ignore', 'pipe', 'pipe']});
    const stdout = [];
    const stderr = [];
    child.stdout.on('data', (chunk) => stdout.push(chunk));
    child.stderr.on('data', (chunk) => stderr.push(chunk));
    child.on('error', reject);
    child.on('close', (code, signal) => resolve({code, signal, log: Buffer.concat([...stdout, ...stderr])}));
  });
}

// One compile at the program's fixed location, then moved to results/<side>/<id>.
async function render(entry, side, bin, {warm = false} = {}) {
  const program = PROGRAMS[entry.program];
  const dir = renderDir(entry);
  const diskCache = diskCacheDir(entry);
  rmSync(dir, {recursive: true, force: true});
  if (!warm) rmSync(diskCache, {recursive: true, force: true});
  mkdirSync(dir, {recursive: true});
  mkdirSync(diskCache, {recursive: true});
  const tsconfig = join(dir, 'tsconfig.json');
  const config = generatedTsconfig({
    extendsPath: relative(dir, join(REPO_ROOT, program.tsconfig)),
    outDir: './out',
    rootDir: program.setRootDir ? relative(dir, join(REPO_ROOT, program.dir)) : undefined,
  });
  writeFileSync(tsconfig, `${JSON.stringify(config, null, 2)}\n`);
  const args = compileArgs(entry, {cwd: join(REPO_ROOT, program.dir), tsconfig, genDir: join(dir, 'gen'), jsRuntime: process.execPath});
  const started = Date.now();
  const {code, signal, log} = await spawnCompile(bin, args, {MION_CACHE_DIR: diskCache});
  const seconds = Math.round((Date.now() - started) / 1000);
  if (signal) throw new ToolError(`${side} ${entry.id} was killed by ${signal} (out of memory? lower --jobs)`);
  writeFileSync(join(dir, 'compile.log'), log);
  writeFileSync(join(dir, 'exit-code'), `${code}\n`);
  const problem = floorProblem(entry, {genFiles: listFiles(join(dir, 'gen')).length, outFiles: listFiles(join(dir, 'out')).length});
  if (problem) throw new ToolError(`${side} ${problem}. Log: ${relative(REPO_ROOT, join(dir, 'compile.log'))}`);
  const target = resultDir(side, entry.id);
  rmSync(target, {recursive: true, force: true});
  mkdirSync(dirname(target), {recursive: true});
  renameSync(dir, target);
  return seconds;
}

// One row: base, head, then warm on head's filled disk cache. Sequential: they share the render location.
async function runRow(entry, {sides, baseBin, headBin, warm}) {
  const times = {};
  times[sides[0]] = await render(entry, sides[0], baseBin);
  times[sides[1]] = await render(entry, sides[1], headBin);
  if (warm && entry.warm) times.warm = await render(entry, 'warm', headBin, {warm: true});
  return times;
}

// A memory semaphore over the rows: heavy rows first so they never wait behind a stream of light ones.
async function runPool(rows, jobs, runOne) {
  const budget = memoryBudget(totalmem());
  const cap = Math.max(1, Math.min(availableParallelism(), jobs ?? Infinity));
  const pending = [...rows].sort((a, b) => WEIGHTS[b.weight] - WEIGHTS[a.weight]);
  const running = new Map();
  const results = new Map();
  let failure = null;
  while ((pending.length || running.size) && !failure) {
    const weights = [...running.values()].map((entry) => WEIGHTS[entry.weight]);
    const at = pending.findIndex((entry) => canStart({running: weights, weight: WEIGHTS[entry.weight], budget, cap}));
    if (at !== -1) {
      const entry = pending.splice(at, 1)[0];
      const task = runOne(entry)
        .then(
          (times) => results.set(entry.id, times),
          (err) => (failure ??= err),
        )
        .finally(() => running.delete(task));
      running.set(task, entry);
      continue;
    }
    await Promise.race(running.keys());
  }
  await Promise.all(running.keys());
  if (failure) throw failure;
  return results;
}

// ── report ──────────────────────────────────────────────────────────────────

function writeDiff(pairs) {
  const report = join(CACHE, 'report.diff');
  writeFileSync(report, '');
  for (const [from, to] of pairs) {
    const diff = spawnSync('git', ['diff', '--no-index', '--no-color', from, to], {maxBuffer: 1024 ** 3});
    appendFileSync(report, diff.stdout);
  }
  return report;
}

function printDifferences(differences) {
  for (const difference of differences.slice(0, SHOWN)) {
    if (difference.kind !== 'changed') {
      console.log(`  ${difference.run}  ${difference.path}  ${difference.kind === 'only-base' ? 'only in base' : 'only in head'}`);
      continue;
    }
    console.log(`  ${difference.run}  ${difference.path}  line ${difference.line}, col ${difference.column}`);
    console.log(`    base: …${difference.base}…`);
    console.log(`    head: …${difference.head}…`);
  }
  if (differences.length > SHOWN) console.log(`  … ${differences.length - SHOWN} more`);
}

async function main(argv) {
  const {values} = parseArgs({
    args: argv,
    options: {
      base: {type: 'string', default: DEFAULT_BASE},
      quick: {type: 'boolean', default: false},
      variant: {type: 'string', multiple: true, default: []},
      'no-warm': {type: 'boolean', default: false},
      jobs: {type: 'string'},
      'self-check': {type: 'boolean', default: false},
      keep: {type: 'boolean', default: false},
      list: {type: 'boolean', default: false},
    },
  });
  if (values.list) return listMatrix();
  const jobs = values.jobs === undefined ? undefined : Number(values.jobs);
  if (jobs !== undefined && !(Number.isInteger(jobs) && jobs > 0)) throw new ToolError(`--jobs needs a positive whole number, got ${values.jobs}`);
  let rows;
  try {
    rows = selectRows(MATRIX, {quick: values.quick, variants: values.variant});
  } catch (err) {
    throw new ToolError(err.message);
  }
  const warm = !values['no-warm'] && !values.quick;
  const selfCheck = values['self-check'];

  mkdirSync(CACHE, {recursive: true});
  const lockPath = join(CACHE, 'lock');
  const lock = acquireLock(lockPath);
  if (!lock.acquired) throw new ToolError(`output-compare already running (pid ${lock.holder}) on this checkout`);
  const release = () => rmSync(lockPath, {force: true});
  process.on('exit', release);
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => process.exit(130));

  const headBin = copyHead();
  let baseBin = headBin;
  const sides = selfCheck ? ['head', 'again'] : ['base', 'head'];
  if (selfCheck) {
    console.log('output-compare: self-check, head against head = working tree');
  } else {
    const mergeBase = git(['merge-base', values.base, 'HEAD']);
    console.log(`output-compare: base ${mergeBase.slice(0, 7)} (merge-base with ${values.base}), head = working tree`);
    baseBin = buildBase(mergeBase);
  }
  rmSync(join(CACHE, 'results'), {recursive: true, force: true});

  const times = await runPool(rows, jobs, (entry) => runRow(entry, {sides, baseBin, headBin, warm}));

  const differences = [];
  const changedPairs = [];
  let ran = 0;
  const compare = (label, from, to) => {
    ran++;
    const found = compareTrees(from, to).map((difference) => ({...difference, run: label}));
    if (found.length) changedPairs.push([from, to]);
    differences.push(...found);
    return found.length;
  };
  for (const entry of MATRIX.filter((candidate) => rows.includes(candidate))) {
    const files = listFiles(resultDir(sides[1], entry.id)).length;
    const changed = compare(entry.id, resultDir(sides[0], entry.id), resultDir(sides[1], entry.id));
    const took = times.get(entry.id);
    const timing = Object.entries(took)
      .map(([side, seconds]) => `${side} ${seconds}s`)
      .join(', ');
    console.log(`  ${entry.id.padEnd(40)} ${String(files).padStart(6)} files  ${changed ? `${changed} differ` : 'same'}  (${timing})`);
    if (warm && entry.warm) {
      const warmChanged = compare(`warm ${entry.id}`, resultDir(sides[1], entry.id), resultDir('warm', entry.id));
      console.log(`  ${`warm ${entry.id}`.padEnd(40)} ${warmChanged ? `${warmChanged} differ from cold` : 'same as cold'}`);
    }
  }
  const total = MATRIX.length + MATRIX.filter((entry) => entry.warm).length;
  const result = verdict({ran, total, differences, selfCheck});
  if (differences.length) {
    const report = writeDiff(changedPairs);
    console.log(`${result.line}. Full diff: ${relative(REPO_ROOT, report)}`);
    printDifferences(differences);
  } else {
    console.log(result.line);
    if (!values.keep) rmSync(join(CACHE, 'results'), {recursive: true, force: true});
  }
  return result.exitCode;
}

if (import.meta.main) {
  try {
    process.exitCode = (await main(process.argv.slice(2))) ?? 0;
  } catch (err) {
    // A bug must not exit 1, which reads as DIFFERENT.
    console.error(err instanceof CliError ? err.message : `output-compare: TOOL ERROR: ${err.stack}`);
    process.exitCode = 2;
  }
}
