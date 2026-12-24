// Pure half of `miondevx core output-compare`, no side effects so the tests import it directly.
// The command (scripts/core/output-compare.mjs) only spawns and moves folders.

import {createHash} from 'node:crypto';
import {existsSync, readdirSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {join, relative} from 'node:path';
import ts from 'typescript';

const GB = 1024 ** 3;
export const WEIGHTS = {heavy: 7 * GB, light: 3 * GB};
const MEMORY_SHARE = 0.75;
// Characters shown on each side of the first changed byte: long enough to read, short on a one-line module.
export const WINDOW = 60;

// `goFixture`: its tsconfig sets no rootDir (an outDir without one fails TS5011) and it has no node_modules of its own.
export const PROGRAMS = {
  'run-types': {dir: 'packages/run-types', flags: ['--only-data-types=false']},
  'rpc-router': {dir: 'packages/rpc-router', flags: []},
  'rpc-client': {dir: 'packages/rpc-client', flags: ['--client-routes', 'fetch']},
  'go-fixtures': {dir: 'ts-go-runtypes/pkg/testfixtures', flags: [], goFixture: true},
  'go-atomic': {dir: 'ts-go-runtypes/pkg/testfixtures/atomic', flags: [], goFixture: true},
  'go-tuplelabels': {dir: 'ts-go-runtypes/pkg/testfixtures/tuplelabels', flags: [], goFixture: true},
  'go-unresolvedimport': {dir: 'ts-go-runtypes/pkg/testfixtures/unresolvedimport', flags: [], goFixture: true},
};

// `configRoot` is whose node_modules the generated tsconfig sits in: TypeScript resolves `types` from there upward.
export function programPaths(name) {
  const {dir, goFixture = false} = PROGRAMS[name];
  return {dir, tsconfig: `${dir}/tsconfig.json`, configRoot: goFixture ? '.' : dir, setRootDir: goFixture};
}

export const VARIANTS = {
  code: ['--emit-mode', 'code'],
  functions: ['--emit-mode', 'functions'],
  both: ['--emit-mode', 'both'],
  ts: ['--emit-mode', 'ts'],
  scriptc: ['--target', 'scriptc'],
  'both-fixed-tuples': ['--emit-mode', 'both', '--fixed-tuples'],
  'ts-fixed-tuples': ['--emit-mode', 'ts', '--fixed-tuples'],
  'code-inline-all-internal': ['--emit-mode', 'code', '--inline-mode', 'allInternal'],
  'code-number-typeof': ['--emit-mode', 'code', '--number-mode', 'typeof'],
  'code-all-modules': ['--emit-mode', 'code', '--module-mode', 'allModules'],
  'code-all-single': ['--emit-mode', 'code', '--module-mode', 'allSingle'],
};

// The one table to extend. `minFiles` is about 80% of the measured count: fewer means a broken run, never SAME.
// `warm` rows run a third time on the disk cache the head run filled.
const row = (program, variant, weight, minFiles, warm = false) => ({id: `${program}/${variant}`, program, variant, weight, minFiles, warm});
// The Go fixtures are tiny, so their floors sit just above what a run without the marker dist writes.
export const MATRIX = [
  row('run-types', 'ts', 'heavy', 8900, true),
  row('run-types', 'scriptc', 'heavy', 8000),
  row('run-types', 'ts-fixed-tuples', 'heavy', 8800),
  row('run-types', 'code', 'light', 7100, true),
  row('run-types', 'functions', 'light', 7100),
  row('run-types', 'both', 'light', 7100),
  row('run-types', 'both-fixed-tuples', 'light', 7100),
  row('run-types', 'code-inline-all-internal', 'light', 6800),
  row('run-types', 'code-number-typeof', 'light', 7200),
  row('run-types', 'code-all-modules', 'light', 12900),
  row('run-types', 'code-all-single', 'light', 1100),
  row('rpc-router', 'code', 'light', 1380),
  row('rpc-router', 'functions', 'light', 1380),
  row('rpc-router', 'both', 'light', 1380),
  row('rpc-router', 'ts', 'light', 1550),
  row('rpc-router', 'scriptc', 'light', 1340),
  row('rpc-client', 'code', 'light', 1230),
  row('rpc-client', 'functions', 'light', 1230),
  row('rpc-client', 'both', 'light', 1230),
  row('rpc-client', 'ts', 'light', 1370, true),
  row('rpc-client', 'scriptc', 'light', 1190),
  row('go-fixtures', 'code', 'light', 18),
  row('go-fixtures', 'ts', 'light', 18),
  row('go-atomic', 'code', 'light', 7),
  row('go-atomic', 'ts', 'light', 7),
  row('go-tuplelabels', 'code', 'light', 11),
  row('go-tuplelabels', 'ts', 'light', 11),
  row('go-unresolvedimport', 'code', 'light', 8),
  row('go-unresolvedimport', 'ts', 'light', 8),
];

export const QUICK = ['run-types/code', 'run-types/ts'];

export function selectRows(matrix, {quick = false, variants = []} = {}) {
  const wanted = variants.length ? variants : quick ? QUICK : null;
  if (!wanted) return matrix;
  const unknown = wanted.filter((id) => !matrix.some((entry) => entry.id === id));
  if (unknown.length) throw new Error(`unknown variant ${unknown.join(', ')} (see --list)`);
  return matrix.filter((entry) => wanted.includes(entry.id));
}

export function compileArgs(entry, {cwd, tsconfig, genDir, jsRuntime}) {
  const program = PROGRAMS[entry.program];
  return ['compile', '--cwd', cwd, '--tsconfig', tsconfig, '--gen-dir', genDir, '--pattern-sample-count', '0', '--js-runtime', jsRuntime, ...program.flags, ...VARIANTS[entry.variant]];
}

// Only emit settings: modes and options stay on the command line so the program's own plugin block keeps applying.
export function generatedTsconfig({extendsPath, outDir, rootDir}) {
  const compilerOptions = {noEmit: false, outDir};
  if (rootDir) compilerOptions.rootDir = rootDir;
  return {extends: extendsPath, compilerOptions};
}

export function listFiles(dir) {
  if (!existsSync(dir)) return [];
  const files = readdirSync(dir, {recursive: true, withFileTypes: true})
    .filter((entry) => entry.isFile())
    .map((entry) => relative(dir, join(entry.parentPath, entry.name)).split('\\').join('/'));
  return files.sort();
}

const lineAndColumn = (bytes, index) => {
  let line = 1;
  let lineStart = 0;
  for (let i = 0; i < index; i++) {
    if (bytes[i] === 0x0a) {
      line++;
      lineStart = i + 1;
    }
  }
  return {line, column: index - lineStart + 1};
};

const excerpt = (bytes, index) => bytes.subarray(Math.max(0, index - WINDOW), index + WINDOW).toString('utf8').split('\n').join('⏎');

function firstDifference(base, head) {
  if (base.equals(head)) return null;
  const length = Math.min(base.length, head.length);
  let index = 0;
  while (index < length && base[index] === head[index]) index++;
  return {...lineAndColumn(base, index), base: excerpt(base, index), head: excerpt(head, index)};
}

export function compareTrees(baseDir, headDir) {
  // A missing side would compare as an empty tree and pass.
  for (const dir of [baseDir, headDir]) if (!existsSync(dir)) throw new Error(`missing result folder ${dir}`);
  const baseFiles = listFiles(baseDir);
  const headFiles = new Set(listFiles(headDir));
  const differences = [];
  for (const path of baseFiles) {
    if (!headFiles.has(path)) {
      differences.push({path, kind: 'only-base'});
      continue;
    }
    headFiles.delete(path);
    const change = firstDifference(readFileSync(join(baseDir, path)), readFileSync(join(headDir, path)));
    if (change) differences.push({path, kind: 'changed', ...change});
  }
  for (const path of headFiles) differences.push({path, kind: 'only-head'});
  return differences.sort((left, right) => (left.path < right.path ? -1 : left.path > right.path ? 1 : 0));
}

// Every parameter of a generated .ts, asked of the output itself: `_x` exactly when nothing in its function reads it.
// SAME cannot show this for output that changes on purpose, and `_v` over a body that says `v` does not run.
export function wrongUnderscores(text) {
  const wrong = [];
  let count = 0;
  const frames = [];
  const read = (name) => {
    for (let at = frames.length - 1; at >= 0; at--) {
      const param = frames[at].find((candidate) => candidate.name === name || candidate.name === `_${name}`);
      if (param) return void (param.isRead = true);
    }
  };
  const visit = (node) => {
    if (ts.isTypeNode(node)) return;
    if (ts.isIdentifier(node)) {
      if (!isDeclaredName(node)) read(node.text);
      return;
    }
    if (!ts.isFunctionLike(node) || !node.body) return void ts.forEachChild(node, visit);
    const params = node.parameters.filter((param) => ts.isIdentifier(param.name)).map((param) => ({name: param.name.text, isRead: false}));
    frames.push(params);
    ts.forEachChild(node, visit);
    frames.pop();
    count += params.length;
    for (const {name, isRead} of params) if (isRead === name.startsWith('_')) wrong.push(isRead ? `${name} is read` : `${name} is never read`);
  };
  visit(ts.createSourceFile('generated.ts', text, ts.ScriptTarget.Latest, true));
  return {count, wrong};
}

// The `x` of `a.x`, `{x: 1}`, `const x` or a parameter; `{x}` alone reads it.
const isDeclaredName = (node) =>
  (node.parent.name === node && !ts.isShorthandPropertyAssignment(node.parent)) || node.parent.propertyName === node;

// A run that wrote next to nothing is broken (a bad generated config, a missing marker dist), never a pass.
export function floorProblem(entry, {genFiles, outFiles}) {
  if (genFiles === 0) return `${entry.id}: the gen dir is empty`;
  if (outFiles === 0) return `${entry.id}: the out dir is empty`;
  const total = genFiles + outFiles;
  if (total < entry.minFiles) return `${entry.id}: ${total} files, under its floor of ${entry.minFiles}`;
  return null;
}

// Tree ids of the resolver inputs at the base ref plus what no input file records (ldflags, Go, platform, tsgolint).
export function baseBinaryKey({treeIds, identity}) {
  const hash = createHash('sha256');
  for (const [path, id] of treeIds) hash.update(`${path}\0${id}\0`);
  for (const item of identity) hash.update(`\x01${item}`);
  return hash.digest('hex').slice(0, 16);
}

export const memoryBudget = (totalMemory) => totalMemory * MEMORY_SHARE;

export function canStart({running, weight, budget, cap}) {
  if (running.length === 0) return true;
  if (running.length >= cap) return false;
  return running.reduce((sum, next) => sum + next, 0) + weight <= budget;
}

function isAlive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code === 'EPERM';
  }
}

// The base links this checkout's patched tsgolint, so it must pin the same commit.
export function tsgolintProblem(pinned, here) {
  if (pinned === here) return null;
  return `base pins tsgolint ${pinned.slice(0, 7)}, this checkout ${here.slice(0, 7)}: pick a base after the bump`;
}

// Same for mion's own typescript-go patches, compared by git tree id: the base links this checkout's applied set.
export function mionPatchesProblem(pinned, here) {
  if (pinned === here) return null;
  return `base has other ts-go-runtypes/patches (${pinned.slice(0, 7)}, this checkout ${here.slice(0, 7)}): pick a base that has these patches`;
}

// Keeps the one in use plus the newest others, `kept` in all.
export function binariesToPrune(binaries, current, kept) {
  return binaries
    .filter((binary) => binary.name !== current)
    .sort((newer, older) => older.time - newer.time)
    .slice(kept - 1)
    .map((binary) => binary.name);
}

// Heavy rows first, so they never wait behind a stream of light ones.
// After a failure nothing new starts; the running rows finish, then the first failure is thrown, or the one `worse` picks.
export async function runPool(rows, {budget, cap, worse = (first) => first}, runOne) {
  const pending = [...rows].sort((first, second) => WEIGHTS[second.weight] - WEIGHTS[first.weight]);
  const running = new Map();
  const results = new Map();
  let failure = null;
  while ((pending.length || running.size) && !failure) {
    const weights = [...running.values()].map((entry) => WEIGHTS[entry.weight]);
    const at = pending.findIndex((entry) => canStart({running: weights, weight: WEIGHTS[entry.weight], budget, cap}));
    if (at === -1) {
      await Promise.race(running.keys());
      continue;
    }
    const entry = pending.splice(at, 1)[0];
    const task = runOne(entry)
      .then(
        (result) => results.set(entry.id, result),
        (err) => (failure = failure ? worse(failure, err) : err),
      )
      .finally(() => running.delete(task));
    running.set(task, entry);
  }
  await Promise.all(running.keys());
  if (failure) throw failure;
  return results;
}

// A lock left by a dead process is cleared and taken.
export function acquireLock(path, {pid = process.pid, alive = isAlive} = {}) {
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      writeFileSync(path, JSON.stringify({pid, started: new Date().toISOString()}), {flag: 'wx'});
      return {acquired: true};
    } catch (err) {
      if (err.code !== 'EEXIST') throw err;
    }
    let holder = 0;
    try {
      holder = JSON.parse(readFileSync(path, 'utf8')).pid;
    } catch {
      // Unreadable: left half written by a killed run.
    }
    if (holder && alive(holder)) return {acquired: false, holder};
    rmSync(path, {force: true});
  }
  return {acquired: false, holder: 0};
}

// A tool error never gets here (exit 2).
export function verdict({ran, total, differences, selfCheck = false, wrong = 0}) {
  const changedRuns = new Set(differences.map((difference) => difference.run));
  if (differences.length) return {exitCode: 1, line: `DIFFERENT: ${differences.length} files in ${changedRuns.size} of ${ran} runs`};
  if (wrong) return {exitCode: 1, line: `WRONG: ${wrong} parameters whose \`_\` does not say whether they are read`};
  if (selfCheck) return {exitCode: 0, line: `SAME (self-check: head against head, ${ran} of ${total} runs)`};
  if (ran < total) return {exitCode: 0, line: `SAME (partial: ${ran} of ${total} runs)`};
  return {exitCode: 0, line: `SAME: ${ran} runs`};
}
