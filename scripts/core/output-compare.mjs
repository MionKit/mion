// `core output-compare`: render the corpus with the base `mion` (built from the merge-base) and the head `mion`
// (mion-bin/mion), same inputs, and compare every output byte. Pure logic in scripts/lib/output-compare.mjs.
import {spawn, spawnSync} from 'node:child_process';
import {appendFileSync, mkdirSync, readFileSync, renameSync, rmdirSync, rmSync, writeFileSync} from 'node:fs';
import {availableParallelism, totalmem} from 'node:os';
import {dirname, join, relative} from 'node:path';
import {parseArgs} from 'node:util';
import {REPO_ROOT} from '../lib/env.mjs';
import {
  MATRIX,
  compareTrees,
  compileArgs,
  floorProblem,
  generatedTsconfig,
  listFiles,
  memoryBudget,
  programPaths,
  runPool,
  selectRows,
  verdict,
  wrongUnderscores,
} from '../lib/output-compare.mjs';
import {lookup} from '../lib/devx-registry.mjs';
import {BinaryError, CACHE, buildBase, copyHead, lockCache, mergeBase} from '../lib/mion-binaries.mjs';
import {CliError} from '../lib/proc.mjs';

const DEFAULT_BASE = 'origin/main';
const SHOWN = 10;

export const resultDir = (side, id) => join(CACHE, 'results', side, id);
const scratchRoot = (entry) => join(REPO_ROOT, programPaths(entry.program).configRoot, 'node_modules/.cache/mion-compare');
const renderDir = (entry) => join(scratchRoot(entry), 'run', entry.id);
// One path for every side, so a cache path the resolver might print cannot differ; emptied before each cold run.
const diskCacheDir = (entry) => join(scratchRoot(entry), 'disk-cache', entry.id);
// Killed with the tool, so no orphan compile keeps writing into a render folder the next run empties.
const children = new Set();

// Exit 2: nothing compared can be trusted. Exit 1 stays DIFFERENT.
class ToolError extends CliError {
  constructor(message) {
    super(`output-compare: TOOL ERROR: ${message}`, 2);
  }
}

function listMatrix() {
  for (const entry of MATRIX) console.log(`  ${entry.id.padEnd(40)} ${entry.weight.padEnd(6)} floor ${String(entry.minFiles).padStart(6)}${entry.warm ? '  warm' : ''}`);
  console.log(`${MATRIX.length} runs, ${MATRIX.filter((entry) => entry.warm).length} warm`);
}

// ── runs ────────────────────────────────────────────────────────────────────

function spawnCompile(bin, args, env) {
  return new Promise((resolve, reject) => {
    const child = spawn(bin, args, {cwd: REPO_ROOT, env: {...process.env, ...env}, stdio: ['ignore', 'pipe', 'pipe']});
    children.add(child);
    const stdout = [];
    const stderr = [];
    child.stdout.on('data', (chunk) => stdout.push(chunk));
    child.stderr.on('data', (chunk) => stderr.push(chunk));
    child.on('error', reject);
    child.on('close', (code, signal) => {
      children.delete(child);
      resolve({code, signal, log: Buffer.concat([...stdout, ...stderr])});
    });
  });
}

async function render(entry, side, bin, {warm = false} = {}) {
  const program = programPaths(entry.program);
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

// Sequential: base, head and warm share the render location.
async function runRow(entry, {sides, baseBin, headBin, warm}) {
  const times = {};
  times[sides[0]] = await render(entry, sides[0], baseBin);
  times[sides[1]] = await render(entry, sides[1], headBin);
  if (warm && entry.warm) times.warm = await render(entry, 'warm', headBin, {warm: true});
  dropScratch(entry);
  return times;
}

// A failed row keeps its scratch for the log path it printed; a finished one leaves no folder in the program.
function dropScratch(entry) {
  rmSync(diskCacheDir(entry), {recursive: true, force: true});
  const root = scratchRoot(entry);
  for (const dir of [dirname(renderDir(entry)), dirname(diskCacheDir(entry)), join(root, 'run'), join(root, 'disk-cache'), root]) {
    if (dir === CACHE) continue;
    try {
      rmdirSync(dir);
    } catch {
      // not empty: another row of this program is still running
    }
  }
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
      console.log(`  ${difference.run}  ${difference.path}  only in ${difference.kind === 'only-base' ? difference.left : difference.right}`);
      continue;
    }
    console.log(`  ${difference.run}  ${difference.path}  line ${difference.line}, col ${difference.column}`);
    console.log(`    ${difference.left}: …${difference.base}…`);
    console.log(`    ${difference.right}: …${difference.head}…`);
  }
  if (differences.length > SHOWN) console.log(`  … ${differences.length - SHOWN} more`);
}

function checkUnderscores(rows, side) {
  let files = 0;
  let params = 0;
  const wrong = [];
  for (const entry of rows) {
    const dir = join(resultDir(side, entry.id), 'gen');
    for (const path of listFiles(dir)) {
      if (!path.endsWith('.ts') || path.endsWith('.d.ts')) continue;
      const checked = wrongUnderscores(readFileSync(join(dir, path), 'utf8'));
      files++;
      params += checked.count;
      wrong.push(...checked.wrong.map((problem) => `${entry.id}  ${path}  ${problem}`));
    }
  }
  console.log(`  parameters: ${params} in ${files} typed files, ${wrong.length} with a wrong \`_\``);
  for (const line of wrong.slice(0, SHOWN)) console.log(`  ${line}`);
  return wrong.length;
}

// A user mistake, not a tool bug: one line, no stack, still exit 2.
const usageError = (message) => {
  const flags = lookup('core', 'output-compare').flags.map(([spec]) => spec);
  return new CliError(`output-compare: ${message}. Flags: ${flags.join(', ')}`, 2);
};

async function main(argv) {
  let values;
  try {
    ({values} = parseArgs({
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
    }));
  } catch (err) {
    throw usageError(err.message);
  }
  if (values.list) return listMatrix();
  const jobs = values.jobs === undefined ? undefined : Number(values.jobs);
  if (jobs !== undefined && !(Number.isInteger(jobs) && jobs > 0)) throw usageError(`--jobs needs a positive whole number, got ${values.jobs}`);
  let rows;
  try {
    rows = selectRows(MATRIX, {quick: values.quick, variants: values.variant});
  } catch (err) {
    throw usageError(err.message);
  }
  const warm = !values['no-warm'] && !values.quick;
  const selfCheck = values['self-check'];

  lockCache();
  for (const signal of ['SIGINT', 'SIGTERM'])
    process.on(signal, () => {
      for (const child of children) child.kill('SIGKILL');
      process.exit(130);
    });

  const headBin = copyHead(join(CACHE, 'bin/head/mion'));
  let baseBin = headBin;
  const sides = selfCheck ? ['head', 'again'] : ['base', 'head'];
  if (selfCheck) {
    console.log('output-compare: self-check, head against head = working tree');
  } else {
    const base = mergeBase(values.base);
    console.log(`output-compare: base ${base.slice(0, 7)} (merge-base with ${values.base}), head = working tree`);
    baseBin = buildBase(base);
  }
  rmSync(join(CACHE, 'results'), {recursive: true, force: true});

  const cap = Math.max(1, Math.min(availableParallelism(), jobs ?? Infinity));
  const times = await runPool(rows, {budget: memoryBudget(totalmem()), cap}, (entry) => runRow(entry, {sides, baseBin, headBin, warm}));

  const differences = [];
  const changedPairs = [];
  let ran = 0;
  const compare = (label, [left, right], id) => {
    const from = resultDir(left, id);
    const to = resultDir(right, id);
    ran++;
    let found;
    try {
      found = compareTrees(from, to).map((difference) => ({...difference, run: label, left, right}));
    } catch (err) {
      throw new ToolError(err.message);
    }
    if (found.length) changedPairs.push([from, to]);
    differences.push(...found);
    return found.length;
  };
  for (const entry of rows) {
    const files = listFiles(resultDir(sides[1], entry.id)).length;
    const changed = compare(entry.id, sides, entry.id);
    const took = times.get(entry.id);
    const timing = Object.entries(took)
      .map(([side, seconds]) => `${side} ${seconds}s`)
      .join(', ');
    console.log(`  ${entry.id.padEnd(40)} ${String(files).padStart(6)} files  ${changed ? `${changed} differ` : 'same'}  (${timing})`);
    if (warm && entry.warm) {
      const warmChanged = compare(`warm ${entry.id}`, [sides[1], 'warm'], entry.id);
      console.log(`  ${`warm ${entry.id}`.padEnd(40)} ${warmChanged ? `${warmChanged} differ from cold` : 'same as cold'}`);
    }
  }
  const wrong = checkUnderscores(rows, sides[1]);
  const total = MATRIX.length + MATRIX.filter((entry) => entry.warm).length;
  const result = verdict({ran, total, differences, selfCheck, wrong});
  if (differences.length) {
    const report = writeDiff(changedPairs);
    console.log(`${result.line}. Full diff: ${relative(REPO_ROOT, report)}`);
    printDifferences(differences);
  } else {
    console.log(result.line);
    if (!values.keep && !wrong) rmSync(join(CACHE, 'results'), {recursive: true, force: true});
  }
  return result.exitCode;
}

if (import.meta.main) {
  try {
    process.exitCode = (await main(process.argv.slice(2))) ?? 0;
  } catch (err) {
    // A bug must not exit 1, which reads as DIFFERENT.
    console.error(err instanceof CliError ? err.message : `output-compare: TOOL ERROR: ${err instanceof BinaryError ? err.message : err.stack}`);
    process.exitCode = 2;
  }
}
