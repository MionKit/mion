// `core behaviour-compare`: generate functions for the same random types with the base `mion` (built from the
// merge-base) and the head `mion` (mion-bin/mion), run both on the same values and fail on any other answer.
// Pure logic in scripts/lib/behaviour-compare.mjs, the types and values in packages/run-types/test/fuzz/behaviour/.
import {spawn} from 'node:child_process';
import {appendFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs';
import {availableParallelism, tmpdir, totalmem} from 'node:os';
import {join, relative} from 'node:path';
import {parseArgs} from 'node:util';
import ts from 'typescript';
import {ALL_SITES} from '../../packages/run-types/test/fuzz/core/fnSites.ts';
import {hashString} from '../../packages/run-types/test/fuzz/core/seededRng.ts';
import {planCorpus, writeCorpus} from '../../packages/run-types/test/fuzz/behaviour/corpus.ts';
import {
  VARIANT_NAMES,
  compareDigests,
  compileArgs,
  countCalls,
  describeDifferences,
  explainType,
  floorProblem,
  hasFixedTuples,
  moduleExtension,
  parseDigests,
  selectVariants,
  verdict,
} from '../lib/behaviour-compare.mjs';
import {lookup} from '../lib/devx-registry.mjs';
import {REPO_ROOT} from '../lib/env.mjs';
import {BinaryError, CACHE, NoBaseError, buildBase, copyHead, lockCache, mergeBase} from '../lib/mion-binaries.mjs';
import {CliError} from '../lib/proc.mjs';

const DEFAULT_BASE = 'origin/main';
const DEFAULT_SEED = 'mion';
const DEFAULT_TYPES = 150;
const RUNNER = join(REPO_ROOT, 'packages/run-types/test/fuzz/behaviour/runSide.ts');
const REPORT = join(CACHE, 'behaviour-report.txt');
const SITE_IDS = ALL_SITES.map(({id}) => id);

const COMPILE_TIMEOUT = 10 * 60_000;
const RUN_TIMEOUT = 20 * 60_000;
// One variant compiles and runs both sides at once.
const PROCESSES_PER_VARIANT = 2;
const MEMORY_PER_PROCESS = 2 * 1024 ** 3;
const HEAP_MB = 1536;
// A walk around a cycle ends when the stack is full, and what it builds grows on the way: a small stack ends it sooner.
const STACK_KB = 250;
const MAX_EXPLAINED = 40;
const SHOWN = 10;
const MAX_INVALID_SHARE = 0.1;
// GitHub refuses a job summary over 1 MB.
const MAX_SUMMARY = 900_000;

// Killed with the tool, so no orphan keeps a core busy.
const children = new Set();
const killChildren = () => {
  for (const child of children) child.kill('SIGKILL');
};

// Exit 2: nothing compared can be trusted. Exit 1 stays DIFFERENT.
class ToolError extends CliError {
  constructor(message) {
    super(`behaviour-compare: TOOL ERROR: ${message}`, 2);
  }
}

/** The base side of the compare broke, so there is nothing to hold the head against. */
class BaseError extends ToolError {}

const sideError = ({name}, message) => new (name === 'base' ? BaseError : ToolError)(`${name}: ${message}`);

function run(command, args, {env = {}, timeout}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {cwd: REPO_ROOT, env: {...process.env, ...env}, stdio: ['ignore', 'pipe', 'pipe'], timeout, killSignal: 'SIGKILL'});
    children.add(child);
    const chunks = [];
    for (const stream of [child.stdout, child.stderr]) stream.on('data', (chunk) => chunks.push(chunk));
    child.on('error', reject);
    child.on('close', (code, signal) => {
      children.delete(child);
      resolve({code, signal, log: Buffer.concat(chunks).toString('utf8')});
    });
  });
}

// A crash of the engine ends in a native stack trace, which would push its message out.
const NATIVE_FRAME = /^\s*\d+: 0x/;
const tail = (log) => log.split('\n').filter((line) => line.trim() && !NATIVE_FRAME.test(line)).slice(-12).join('\n');

// ── one side of one variant ─────────────────────────────────────────────────

// Node strips types but runs no `enum`, and the compiler writes the corpus module itself back as TypeScript.
function stripModules(dir, ids) {
  for (const id of ids) {
    const file = join(dir, `${id}.ts`);
    const compilerOptions = {module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ESNext};
    writeFileSync(file, ts.transpileModule(readFileSync(file, 'utf8'), {compilerOptions}).outputText);
  }
}

async function compile(corpus, variant, side) {
  const dir = sideDir(corpus, variant, side);
  mkdirSync(join(dir, 'cache'), {recursive: true});
  const tsconfig = join(dir, 'tsconfig.json');
  const src = join(corpus.dir, 'src');
  writeFileSync(tsconfig, JSON.stringify({extends: join(corpus.dir, 'tsconfig.json'), compilerOptions: {outDir: join(dir, 'out'), rootDir: src}, include: [src]}));
  const args = compileArgs(variant, {cwd: corpus.dir, tsconfig, genDir: join(dir, 'gen'), jsRuntime: process.execPath});
  const {code, signal, log} = await run(side.bin, args, {env: {MION_CACHE_DIR: join(dir, 'cache')}, timeout: COMPILE_TIMEOUT});
  // Exit 1 is normal: many random types hold something mion reports as an error.
  if (signal || code > 1) throw sideError(side, `compiling ${variant} ended with ${signal ?? `exit code ${code}`}\n${tail(log)}`);
  const extension = `.${moduleExtension(variant)}`;
  const written = existsSync(join(dir, 'out')) ? readdirSync(join(dir, 'out')) : [];
  const missing = corpus.ids.filter((id) => !written.includes(`${id}${extension}`));
  if (missing.length) throw sideError(side, `compiling ${variant} wrote no module for ${missing.length} types, first ${missing[0]}\n${tail(log)}`);
  if (extension === '.ts') stripModules(join(dir, 'out'), corpus.ids);
  await side.edit?.(dir, variant);
}

const sideDir = (corpus, variant, side) => join(corpus.dir, 'run', variant, side.name);

async function callFunctions(corpus, variant, side, detail) {
  const dir = sideDir(corpus, variant, side);
  const current = join(dir, 'current');
  const digests = join(dir, detail ? 'detail.jsonl' : 'digests.jsonl');
  const job = {
    types: corpus.types,
    modules: join(dir, 'out'),
    extension: moduleExtension(variant),
    digests,
    current,
    detail,
    seed: corpus.seed,
    fixedTuples: hasFixedTuples(variant),
  };
  const jobPath = join(dir, 'job.json');
  writeFileSync(jobPath, JSON.stringify(job));
  const {code, signal, log} = await run(process.execPath, [`--max-old-space-size=${HEAP_MB}`, `--stack-size=${STACK_KB}`, RUNNER, jobPath], {timeout: RUN_TIMEOUT});
  if (code !== 0) {
    const at = existsSync(current) ? readFileSync(current, 'utf8') : 'the start';
    throw sideError(side, `running ${variant} ended with ${signal ?? `exit code ${code}`} at ${at}\n${tail(log)}`);
  }
  return parseDigests(readFileSync(digests, 'utf8'));
}

// ── one variant ─────────────────────────────────────────────────────────────

const seconds = (started) => Math.round((Date.now() - started) / 1000);

async function readDetail(corpus, variant, sides, ids) {
  const texts = (side) => join(sideDir(corpus, variant, side), 'texts');
  await Promise.all(sides.map((side) => callFunctions(corpus, variant, side, {ids, texts: texts(side)})));
  return ids.map((id) => {
    const [base, head] = sides.map((side) => JSON.parse(readFileSync(join(texts(side), `${id}.json`), 'utf8')));
    return {type: id, sites: explainType(base, head)};
  });
}

/** Compares one variant and adds what differs to `found`: type, then function, then its variants and first example. */
async function compareVariant(corpus, variant, sides, found) {
  let started = Date.now();
  // Both settle before a failure leaves here, so nothing writes into a folder that is being removed.
  await settle(sides.map((side) => compile(corpus, variant, side)));
  const compiled = seconds(started);
  started = Date.now();
  const digests = await settle(sides.map((side) => callFunctions(corpus, variant, side)));
  const ran = seconds(started);
  const differing = compareDigests(...digests);
  const note = (type, site, example) => {
    const sites = found.get(type) ?? new Map();
    found.set(type, sites);
    const entry = sites.get(site) ?? {site, variants: [], example};
    sites.set(site, entry);
    entry.example ??= example;
    if (!entry.variants.includes(variant)) entry.variants.push(variant);
  };
  const explained = (id) => [...(found.get(id)?.values() ?? [])].some(({example}) => example);
  const explain = differing.filter(({type}) => !explained(type)).slice(0, Math.max(0, MAX_EXPLAINED - found.size));
  for (const {type, sites} of differing) for (const site of sites) note(type, site);
  if (explain.length) {
    const detail = await readDetail(corpus, variant, sides, explain.map(({type}) => type));
    for (const {type, sites} of detail) {
      if (!sites.length) throw new ToolError(`${type} in ${variant} answered differently, then the same when run again: something in it is random`);
      for (const example of sites) note(type, example.site, example);
    }
  }
  if (!differing.length && !corpus.partial) {
    digests.forEach((side, at) => {
      const problem = floorProblem(side, SITE_IDS);
      if (problem) throw sideError(sides[at], `${variant}: ${problem}`);
    });
  }
  const calls = countCalls(digests[1]);
  const result = differing.length ? `${differing.length} types differ` : 'same';
  console.log(`  ${variant.padEnd(26)} ${result.padEnd(18)} ${String(calls).padStart(9)} calls  (compile ${compiled}s, run ${ran}s)`);
  if (!corpus.keep) rmSync(join(corpus.dir, 'run', variant), {recursive: true, force: true});
  return calls;
}

async function settle(tasks) {
  const results = await Promise.allSettled(tasks);
  const failed = results.filter(({status}) => status === 'rejected').map(({reason}) => reason);
  // A head problem is the one to fix, so it wins over a base one.
  if (failed.length) throw failed.find((err) => !(err instanceof BaseError)) ?? failed[0];
  return results.map(({value}) => value);
}

async function runPool(items, size, runOne) {
  const pending = [...items];
  const results = [];
  let failed = false;
  const worker = async () => {
    while (pending.length && !failed) {
      try {
        results.push(await runOne(pending.shift()));
      } catch (err) {
        failed = true;
        throw err;
      }
    }
  };
  await settle(Array.from({length: Math.min(size, items.length)}, worker));
  return results;
}

// ── the whole run ───────────────────────────────────────────────────────────

const poolSize = (jobs) => {
  const processes = Math.min(availableParallelism(), jobs ?? Infinity, Math.floor((totalmem() * 0.75) / MEMORY_PER_PROCESS));
  return Math.max(1, Math.floor(processes / PROCESSES_PER_VARIANT));
};

function prepareCorpus(dir, {seed, types, only}) {
  const planned = planCorpus(hashString(seed), types);
  const unknown = only.filter((wanted) => !planned.some(({id}) => id === wanted));
  if (unknown.length) throw usageError(`no type ${unknown.join(', ')} in a corpus of ${types} types`);
  const wanted = only.length ? planned.filter(({id}) => only.includes(id)) : planned;
  const {kept, invalid} = writeCorpus(dir, wanted);
  if (invalid.size > planned.length * MAX_INVALID_SHARE || !kept.length) {
    const [[id, error]] = invalid;
    throw new ToolError(`TypeScript refuses ${invalid.size} of ${wanted.length} random types, first ${id}: ${error}`);
  }
  const path = join(dir, 'types.json');
  writeFileSync(path, JSON.stringify(kept));
  return {dir, seed: hashString(seed), types: path, kept, ids: kept.map(({id}) => id), partial: only.length > 0};
}

/** `sides` is [base, head], each `{name, bin, edit}`; `edit(dir, variant)` may change a side's compiled output. */
export async function compareBehaviour({sides, variants = VARIANT_NAMES, seed = DEFAULT_SEED, types = DEFAULT_TYPES, only = [], jobs, keep = false, accepted = false, selfCheck = false}) {
  // Not under node_modules: Node runs no TypeScript there.
  const dir = mkdtempSync(join(tmpdir(), 'mion-behaviour-'));
  const cleanUp = () => {
    if (!keep) rmSync(dir, {recursive: true, force: true});
  };
  // A Ctrl-C exits without the `finally`.
  process.on('exit', cleanUp);
  try {
    const corpus = {...prepareCorpus(dir, {seed, types, only}), keep};
    console.log(`   ${corpus.ids.length} types, seed ${seed}${keep ? `, kept in ${dir}` : ''}`);
    const found = new Map();
    const calls = await runPool(variants, poolSize(jobs), (variant) => compareVariant(corpus, variant, sides, found));
    const differences = corpus.kept
      .filter(({id}) => found.has(id))
      .map(({id, preset, source}) => ({type: id, preset, source, sites: [...found.get(id).values()]}));
    const total = calls.reduce((sum, count) => sum + count, 0);
    return {differences, ...verdict({differences, variants: variants.length, types: corpus.ids.length, calls: total, selfCheck, accepted})};
  } finally {
    process.off('exit', cleanUp);
    cleanUp();
  }
}

function writeSummary(path, line, details) {
  const cut = details.length > MAX_SUMMARY ? `${details.slice(0, MAX_SUMMARY)}\n… the rest is in the report file` : details;
  // Four backticks: a generated type may hold a template literal, never this.
  appendFileSync(path, `### behaviour-compare\n\n${line}\n${cut ? `\n\`\`\`\`text\n${cut}\n\`\`\`\`\n` : ''}`);
}

// A user mistake, not a tool bug: one line, no stack, still exit 2.
const usageError = (message) => {
  const flags = lookup('core', 'behaviour-compare').flags.map(([spec]) => spec);
  return new CliError(`behaviour-compare: ${message}. Flags: ${flags.join(', ')}`, 2);
};

function readFlags(argv) {
  let values;
  try {
    ({values} = parseArgs({
      args: argv,
      options: {
        base: {type: 'string', default: DEFAULT_BASE},
        variant: {type: 'string', multiple: true, default: []},
        seed: {type: 'string', default: DEFAULT_SEED},
        types: {type: 'string', default: String(DEFAULT_TYPES)},
        type: {type: 'string', multiple: true, default: []},
        jobs: {type: 'string'},
        'self-check': {type: 'boolean', default: false},
        'accept-differences': {type: 'boolean', default: false},
        summary: {type: 'string'},
        keep: {type: 'boolean', default: false},
        list: {type: 'boolean', default: false},
      },
    }));
    selectVariants(values.variant);
  } catch (err) {
    throw usageError(err.message);
  }
  for (const flag of ['types', 'jobs']) {
    if (values[flag] === undefined) continue;
    const count = Number(values[flag]);
    if (!Number.isInteger(count) || count < 1) throw usageError(`--${flag} needs a positive whole number, got ${values[flag]}`);
    values[flag] = count;
  }
  return values;
}

function prepareSides(values) {
  const headBin = copyHead(join(CACHE, 'bin/head-behaviour/mion'));
  if (values['self-check']) {
    console.log('behaviour-compare: self-check, head against head = working tree');
    return [
      {name: 'head', bin: headBin},
      {name: 'again', bin: headBin},
    ];
  }
  const base = mergeBase(values.base);
  console.log(`behaviour-compare: base ${base.slice(0, 7)} (merge-base with ${values.base}), head = working tree`);
  const release = lockCache();
  try {
    return [
      {name: 'base', bin: buildBase(base)},
      {name: 'head', bin: headBin},
    ];
  } finally {
    release();
  }
}

async function main(argv) {
  const values = readFlags(argv);
  if (values.list) return console.log(VARIANT_NAMES.map((name) => `  ${name}`).join('\n'));
  for (const signal of ['SIGINT', 'SIGTERM'])
    process.on(signal, () => {
      killChildren();
      process.exit(130);
    });
  const accepted = values['accept-differences'];
  try {
    const sides = prepareSides(values);
    const {differences, exitCode, line} = await compareBehaviour({
      sides,
      variants: selectVariants(values.variant),
      seed: values.seed,
      types: values.types,
      only: values.type,
      jobs: values.jobs,
      keep: values.keep,
      selfCheck: values['self-check'],
      accepted,
    });
    const names = sides.map(({name}) => name);
    if (differences.length) {
      writeFileSync(REPORT, `${line}\n\n${describeDifferences(differences, names)}`);
      console.log(`\n${describeDifferences(differences, names, SHOWN)}`);
      console.log(`One type again: pnpm miondevx core behaviour-compare --seed ${values.seed} --types ${values.types} --type ${differences[0].type}`);
      console.log(`${line}. Full report: ${relative(REPO_ROOT, REPORT)}`);
    } else {
      console.log(line);
    }
    if (values.summary) writeSummary(values.summary, line, describeDifferences(differences, names));
    return exitCode;
  } catch (err) {
    const noBase = err instanceof NoBaseError || err instanceof BaseError;
    if (!noBase || !accepted) throw err;
    const line = `NOT COMPARED: ${err.message}. Accepted: the change is meant`;
    console.log(line);
    if (values.summary) writeSummary(values.summary, line, '');
    return 0;
  }
}

if (import.meta.main) {
  try {
    process.exitCode = (await main(process.argv.slice(2))) ?? 0;
  } catch (err) {
    killChildren();
    // A bug must not exit 1, which reads as DIFFERENT.
    const known = err instanceof CliError ? err.message : `behaviour-compare: TOOL ERROR: ${err instanceof BinaryError ? err.message : err.stack}`;
    console.error(known);
    process.exitCode = 2;
  }
}
