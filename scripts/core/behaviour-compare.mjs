// `core behaviour-compare`: generate functions for the same random types with the base `mion` (built from the
// merge-base) and the head `mion` (mion-bin/mion), run both on the same values and fail on any other answer.
// Pure logic in scripts/lib/behaviour-compare.mjs, the types and values in packages/run-types/test/fuzz/behaviour/.
import {appendFileSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs';
import {availableParallelism, tmpdir, totalmem} from 'node:os';
import {join, relative} from 'node:path';
import {parseArgs} from 'node:util';
import ts from 'typescript';
import {ALL_SITES} from '../../packages/run-types/test/fuzz/core/fnSites.ts';
import {hashString} from '../../packages/run-types/test/fuzz/core/seededRng.ts';
import {planCorpus, writeCorpus} from '../../packages/run-types/test/fuzz/behaviour/corpus.ts';
import {
  VARIANT_NAMES,
  brokenProblem,
  compareDigests,
  compileArgs,
  countCalls,
  describeDifferences,
  explainType,
  floorProblem,
  hasFixedTuples,
  mocklessNote,
  moduleExtension,
  parseDigests,
  selectVariants,
  variantsAtOnce,
  verdict,
} from '../lib/behaviour-compare.mjs';
import {lookup} from '../lib/devx-registry.mjs';
import {REPO_ROOT} from '../lib/env.mjs';
import {memoryBudget, runPool} from '../lib/output-compare.mjs';
import {BinaryError, CACHE, NoBaseError, buildBase, copyHead, lockCache, mergeBase} from '../lib/mion-binaries.mjs';
import {CliError, killLogged, spawnLogged} from '../lib/proc.mjs';

const DEFAULT_BASE = 'origin/main';
const DEFAULT_SEED = 'mion';
const DEFAULT_TYPES = 150;
const RUNNER = join(REPO_ROOT, 'packages/run-types/test/fuzz/behaviour/runSide.ts');
const REPORT = join(CACHE, 'behaviour-report.txt');
const SITE_IDS = ALL_SITES.map(({id}) => id);

const COMPILE_TIMEOUT = 10 * 60_000;
const RUN_TIMEOUT = 20 * 60_000;
const HEAP_MB = 1536;
const MAX_EXPLAINED = 40;
const SHOWN = 10;
const MAX_INVALID_SHARE = 0.1;
// GitHub refuses a job summary over 1 MB.
const MAX_SUMMARY = 900_000;

// Exit 2: nothing compared can be trusted. Exit 1 stays DIFFERENT.
class ToolError extends CliError {
  constructor(message) {
    super(`behaviour-compare: TOOL ERROR: ${message}`, 2);
  }
}

// A base that does not work leaves nothing to compare with, which `--accept-differences` lets pass.
const sideError = ({name}, message) => (name === 'base' ? new NoBaseError(`base: ${message}`) : new ToolError(`${name}: ${message}`));

// A head problem is the one to fix, so it wins over a base one.
const worse = (first, next) => (first instanceof NoBaseError ? next : first);

// An engine crash ends in a native stack trace, which would push its message out.
const NATIVE_FRAME = /^\s*\d+: 0x/;
const tail = (log) => log.toString('utf8').split('\n').filter((line) => line.trim() && !NATIVE_FRAME.test(line)).slice(-12).join('\n');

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
  const {code, signal, log} = await spawnLogged(side.bin, args, {env: {MION_CACHE_DIR: join(dir, 'cache')}, timeout: COMPILE_TIMEOUT});
  // Exit 1 is normal: many random types hold something mion reports as an error.
  if (signal || code > 1) throw sideError(side, `compiling ${variant} ended with ${signal ?? `exit code ${code}`}\n${tail(log)}`);
  const extension = `.${moduleExtension(variant)}`;
  const written = existsSync(join(dir, 'out')) ? readdirSync(join(dir, 'out')) : [];
  const missing = corpus.ids.filter((id) => !written.includes(`${id}${extension}`));
  if (missing.length) throw sideError(side, `compiling ${variant} wrote no module for ${missing.length} types, first ${missing[0]}\n${tail(log)}`);
  if (extension === '.ts') stripModules(join(dir, 'out'), corpus.ids);
  side.edit?.(dir);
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
  const {code, signal, log} = await spawnLogged(process.execPath, [`--max-old-space-size=${HEAP_MB}`, RUNNER, jobPath], {timeout: RUN_TIMEOUT});
  if (code !== 0) {
    const end = log.includes('heap out of memory') ? `used more than ${HEAP_MB} MB of memory` : `ended with ${signal ?? `exit code ${code}`}`;
    throw sideError(side, `running ${variant} ${end} at ${existsSync(current) ? describeType(corpus, readFileSync(current, 'utf8')) : 'the start'}\n${tail(log)}`);
  }
  return parseDigests(readFileSync(digests, 'utf8'));
}

const replayCommand = (seed, types, id) => `One type again: pnpm miondevx core behaviour-compare --seed ${seed} --types ${types} --type ${id}`;

const describeType = (corpus, id) => `${id}\n${corpus.kept.find((type) => type.id === id).source}\n${corpus.replay(id)}`;

// ── one variant ─────────────────────────────────────────────────────────────

const seconds = (started) => Math.round((Date.now() - started) / 1000);

async function readDetail(corpus, variant, sides, ids) {
  const texts = (side) => join(sideDir(corpus, variant, side), 'texts');
  await settle(sides.map((side) => callFunctions(corpus, variant, side, {ids, texts: texts(side)})));
  return ids.map((id) => {
    const [base, head] = sides.map((side) => JSON.parse(readFileSync(join(texts(side), `${id}.json`), 'utf8')));
    return {type: id, sites: explainType(base, head)};
  });
}

/** Fills `found` (type, then function, then its variants and first example) and `explained` (types shown in full). */
async function compareVariant(corpus, variant, sides, shared) {
  const {found, explained} = shared;
  let started = Date.now();
  // Both settle before a failure leaves here, so nothing writes into a folder that is being removed.
  await settle(sides.map((side) => compile(corpus, variant, side)));
  const compiled = seconds(started);
  started = Date.now();
  const digests = await settle(sides.map((side) => callFunctions(corpus, variant, side)));
  const ran = seconds(started);
  const differing = compareDigests(...digests);
  // The head first and always: no label may let a broken head pass, nor hide it behind a base that broke the same way.
  for (const at of differing.length ? [1] : [1, 0]) {
    const problem = brokenProblem(digests[at]) ?? (corpus.partial ? null : floorProblem(digests[at], SITE_IDS));
    if (problem) throw sideError(sides[at], `${variant}: ${problem}`);
  }
  const note = (type, site, example) => {
    const sites = found.get(type) ?? new Map();
    found.set(type, sites);
    const entry = sites.get(site) ?? {site, variants: [], example};
    sites.set(site, entry);
    entry.example ??= example;
    if (!entry.variants.includes(variant)) entry.variants.push(variant);
  };
  const explain = differing.filter(({type}) => !explained.has(type)).slice(0, MAX_EXPLAINED - explained.size);
  for (const {type} of explain) explained.add(type);
  for (const {type, sites} of differing) for (const site of sites) note(type, site);
  if (explain.length) {
    const detail = await readDetail(corpus, variant, sides, explain.map(({type}) => type));
    for (const {type, sites} of detail) {
      if (!sites.length) throw new ToolError(`${type} in ${variant} answered differently, then the same when run again: something in it is random`);
      for (const example of sites) note(type, example.site, example);
    }
  }
  const calls = countCalls(digests[1]);
  shared.mockless ??= mocklessNote(digests[1]);
  const result = differing.length ? `${differing.length} types differ` : 'same';
  console.log(`  ${variant.padEnd(26)} ${result.padEnd(18)} ${String(calls).padStart(9)} calls  (compile ${compiled}s, run ${ran}s)`);
  if (!corpus.keep) rmSync(join(corpus.dir, 'run', variant), {recursive: true, force: true});
  return calls;
}

async function settle(tasks) {
  const results = await Promise.allSettled(tasks);
  const failed = results.filter(({status}) => status === 'rejected').map(({reason}) => reason);
  if (failed.length) throw failed.reduce(worse);
  return results.map(({value}) => value);
}

// ── the whole run ───────────────────────────────────────────────────────────

function prepareCorpus(dir, {seed, types, only}) {
  const planned = planCorpus(hashString(seed), types);
  const unknown = only.filter((wanted) => !planned.some(({id}) => id === wanted));
  if (unknown.length) throw usageError(`no type ${unknown.join(', ')} in a corpus of ${types} types`);
  const wanted = only.length ? planned.filter(({id}) => only.includes(id)) : planned;
  const {kept, invalid} = writeCorpus(dir, wanted);
  if (invalid.size > wanted.length * MAX_INVALID_SHARE) {
    const [[id, error]] = invalid;
    throw new ToolError(`TypeScript refuses ${invalid.size} of ${wanted.length} types, first ${id}: ${error}`);
  }
  const path = join(dir, 'types.json');
  writeFileSync(path, JSON.stringify(kept));
  return {dir, seed: hashString(seed), types: path, kept, refused: invalid.size, ids: kept.map(({id}) => id), partial: only.length > 0};
}

/** A side is `{name, bin, edit}`; `edit(dir)` may change its compiled output. */
export async function compareBehaviour({base, head, accepted = false, ...options}) {
  const {variants, seed = DEFAULT_SEED, types, only = [], jobs, keep = false} = options;
  const sides = base ? [base, head] : [head, {...head, name: 'again'}];
  // Not under node_modules: Node runs no TypeScript there.
  return inTempDir(keep, async (dir) => {
    const corpus = {...prepareCorpus(dir, {seed, types, only}), keep, replay: (id) => replayCommand(seed, types, id)};
    const refused = corpus.refused ? ` (${corpus.refused} more refused by TypeScript)` : '';
    console.log(`   ${corpus.ids.length} types${refused}, seed ${seed}${keep ? `, kept in ${dir}` : ''}`);
    const shared = {found: new Map(), explained: new Set()};
    const cap = variantsAtOnce({cores: availableParallelism(), memory: memoryBudget(totalmem()), jobs});
    const rows = variants.map((id) => ({id, weight: 'light'}));
    const calls = await runPool(rows, {budget: Infinity, cap, worse}, ({id}) => compareVariant(corpus, id, sides, shared));
    if (shared.mockless) console.log(`   ${shared.mockless}`);
    const differences = corpus.kept
      .filter(({id}) => shared.found.has(id))
      .map(({id, preset, source}) => ({type: id, preset, source, sites: [...shared.found.get(id).values()]}));
    const total = [...calls.values()].reduce((sum, count) => sum + count, 0);
    const names = sides.map(({name}) => name);
    return {differences, names, ...verdict({differences, variants: variants.length, types: corpus.ids.length, calls: total, selfCheck: !base, accepted})};
  });
}

/** With `accepted`, a broken base passes once the head proved itself alone. `findBase` answers nothing for a self-check. */
export async function checkBehaviour({findBase, head, accepted, ...options}) {
  try {
    return await compareBehaviour({base: findBase(), head, accepted, ...options});
  } catch (err) {
    if (!accepted || !(err instanceof NoBaseError)) throw err;
    console.log(`No base to compare with: ${err.message}. The head runs against itself.`);
    const result = await compareBehaviour({head, ...options});
    return {...result, line: `NOT COMPARED: ${err.message}. Accepted: the change is meant. The head alone: ${result.line}`};
  }
}

/** The exit handler removes the folder when a Ctrl-C skips the `finally`. */
async function inTempDir(keep, use) {
  const dir = mkdtempSync(join(tmpdir(), 'mion-behaviour-'));
  const cleanUp = () => {
    if (!keep) rmSync(dir, {recursive: true, force: true});
  };
  process.on('exit', cleanUp);
  try {
    return await use(dir);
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

/** The base binary, copied while the lock holds: a later run on this checkout may prune the cached one. */
function findBase(ref, target) {
  const base = mergeBase(ref);
  console.log(`behaviour-compare: base ${base.slice(0, 7)} (merge-base with ${ref}), head = working tree`);
  const release = lockCache();
  try {
    copyFileSync(buildBase(base), target);
  } finally {
    release();
  }
  return {name: 'base', bin: target};
}

const messageOf = (err) => (err instanceof CliError ? err.message : `behaviour-compare: TOOL ERROR: ${err instanceof BinaryError ? err.message : err.stack}`);

async function main(argv) {
  const values = readFlags(argv);
  if (values.list) return console.log(VARIANT_NAMES.map((name) => `  ${name}`).join('\n'));
  for (const signal of ['SIGINT', 'SIGTERM'])
    process.on(signal, () => {
      killLogged();
      process.exit(130);
    });
  rmSync(REPORT, {force: true});
  const summarize = (line, details = '') => values.summary && writeSummary(values.summary, line, details);
  let result;
  try {
    result = await inTempDir(false, (binaries) => {
      const head = {name: 'head', bin: copyHead(join(binaries, 'head'))};
      if (values['self-check']) console.log('behaviour-compare: self-check, head against head = working tree');
      return checkBehaviour({
        findBase: () => (values['self-check'] ? undefined : findBase(values.base, join(binaries, 'base'))),
        head,
        accepted: values['accept-differences'],
        variants: selectVariants(values.variant),
        seed: values.seed,
        types: values.types,
        only: values.type,
        jobs: values.jobs,
        keep: values.keep,
      });
    });
  } catch (err) {
    summarize(messageOf(err));
    throw err;
  }
  const {differences, names, exitCode, line} = result;
  if (differences.length) {
    writeFileSync(REPORT, `${line}\n\n${describeDifferences(differences, names)}`);
    console.log(`\n${describeDifferences(differences, names, SHOWN)}`);
    console.log(replayCommand(values.seed, values.types, differences[0].type));
    console.log(`${line}. Full report: ${relative(REPO_ROOT, REPORT)}`);
  } else {
    console.log(line);
  }
  summarize(line, describeDifferences(differences, names));
  return exitCode;
}

if (import.meta.main) {
  try {
    process.exitCode = (await main(process.argv.slice(2))) ?? 0;
  } catch (err) {
    killLogged();
    // A bug must not exit 1, which reads as DIFFERENT.
    console.error(messageOf(err));
    process.exitCode = 2;
  }
}
