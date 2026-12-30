// Pure half of scripts/core/behaviour-compare.mjs: no side effects, so the tests import it directly.
import {INPUTS_ROW} from '../../packages/run-types/test/fuzz/core/fnSites.ts';
import {VARIANTS, WINDOW, selectRows} from './output-compare.mjs';

// scriptc output is a native library, not functions Node can call; its own test lane runs it.
export const VARIANT_NAMES = Object.keys(VARIANTS).filter((name) => name !== 'scriptc');

const ROWS = VARIANT_NAMES.map((id) => ({id}));
export const selectVariants = (wanted) => selectRows(ROWS, {variants: wanted}).map(({id}) => id);

export const hasFixedTuples = (variant) => VARIANTS[variant].includes('--fixed-tuples');
export const moduleExtension = (variant) => (VARIANTS[variant][1] === 'ts' ? 'ts' : 'js');

export function compileArgs(variant, {cwd, tsconfig, genDir, jsRuntime}) {
  return ['compile', '--cwd', cwd, '--tsconfig', tsconfig, '--gen-dir', genDir, '--js-runtime', jsRuntime, '--only-data-types=false', ...VARIANTS[variant]];
}

// One variant compiles and runs both sides at once, so it always takes two processes.
const PROCESSES_PER_VARIANT = 2;
const MEMORY_PER_PROCESS = 2 * 1024 ** 3;
export function variantsAtOnce({cores, memory, jobs = Infinity}) {
  return Math.max(1, Math.floor(Math.min(cores, jobs, memory / MEMORY_PER_PROCESS) / PROCESSES_PER_VARIANT));
}

export const parseDigests = (text) =>
  text
    .split('\n')
    .filter((line) => line !== '')
    .map((line) => JSON.parse(line));

const unionKeys = (left = {}, right = {}) => [...new Set([...Object.keys(left), ...Object.keys(right)])];

/** The types that answered differently, each with the functions it shows in. */
export function compareDigests(base, head) {
  const ids = (digests) => digests.map(({type}) => type).join(' ');
  if (ids(base) !== ids(head)) throw new Error('the two sides did not run the same types');
  return base.flatMap((left, at) => {
    const right = head[at];
    const sites = new Set();
    for (const stream of unionKeys(left.rows, right.rows)) {
      const differs = (site) => left.rows[stream]?.[site] !== right.rows[stream]?.[site];
      // Answers to other inputs say nothing.
      const changed = differs(INPUTS_ROW) ? [INPUTS_ROW] : unionKeys(left.rows[stream], right.rows[stream]).filter(differs);
      for (const site of changed) sites.add(site);
    }
    return sites.size ? [{type: left.type, sites: [...sites]}] : [];
  });
}

const MIN_CALLS_PER_TYPE = 1000;
const MIN_RETURNING_TYPES = 0.1;

/** The types whose module did not load or run, or null. */
export function brokenProblem(digests) {
  const broken = digests.filter((digest) => digest.broken !== undefined);
  return broken.length ? `${broken.length} types did not run, first ${broken[0].type}: ${broken[0].broken}` : null;
}

/** Some types have no mock at all; more than this and the run says little about mocks. */
const MAX_MOCKLESS_SHARE = 0.5;

/** Why the answers of a side prove nothing even when they match, or null. */
export function floorProblem(digests, siteIds) {
  const calls = countCalls(digests);
  if (calls < digests.length * MIN_CALLS_PER_TYPE) return `${calls} calls for ${digests.length} types, under ${MIN_CALLS_PER_TYPE} per type`;
  const silent = siteIds.filter((_, at) => digests.filter(({counts}) => counts.returned[at] > 0).length < digests.length * MIN_RETURNING_TYPES);
  if (silent.length) return `${silent.join(', ')} returned for fewer than ${MIN_RETURNING_TYPES * 100}% of the types`;
  const mockless = countMockless(digests);
  if (mockless > digests.length * MAX_MOCKLESS_SHARE) return `${mockless} of ${digests.length} types run without mocks, over ${MAX_MOCKLESS_SHARE * 100}%`;
  return null;
}

const countMockless = (digests) => digests.filter(({counts}) => counts.isMockless).length;

export const countCalls = (digests) => digests.reduce((sum, {counts}) => sum + counts.calls, 0);

/** The types compared without mocks, or null when every type has them. */
export function mocklessNote(digests) {
  const mockless = countMockless(digests);
  return mockless ? `${mockless} of ${digests.length} types run without mocks: DataOnly<T> still holds non-data there` : null;
}

/** Per function of one type: how many answers differ, and the first one with its input. */
export function explainType(baseRows, headRows) {
  const key = (stream, index, site) => `${stream}\0${index}\0${site}`;
  const toMap = (rows) => new Map(rows.map(([stream, index, site, text]) => [key(stream, index, site), text]));
  const left = toMap(baseRows);
  const right = toMap(headRows);
  const rows = new Map([...baseRows, ...headRows].map((row) => [key(row[0], row[1], row[2]), row]));
  const found = new Map();
  for (const [at, [stream, index, site]] of rows) {
    const base = left.get(at);
    const head = right.get(at);
    if (base === head) continue;
    const inputs = key(stream, index, INPUTS_ROW);
    // Two answers to two inputs say nothing; the input's own row reports them.
    if (site !== INPUTS_ROW && left.get(inputs) !== right.get(inputs)) continue;
    const known = found.get(site);
    if (known) known.count++;
    else found.set(site, {site, count: 1, stream, index, input: site === INPUTS_ROW ? undefined : left.get(inputs), base, head});
  }
  return [...found.values()];
}

/** The part of two texts around their first difference. */
export function excerpts(base = '(no answer)', head = '(no answer)') {
  let at = 0;
  while (at < base.length && base[at] === head[at]) at++;
  const cut = (text) => {
    const from = Math.max(0, at - WINDOW);
    const to = at + WINDOW;
    return `${from > 0 ? '…' : ''}${text.slice(from, to)}${to < text.length ? '…' : ''}`;
  };
  return {base: cut(base), head: cut(head)};
}

const MAX_INPUT = 300;
const shorten = (text) => (text.length > MAX_INPUT ? `${text.slice(0, MAX_INPUT)}…` : text);

function describeType({type, preset, source, sites}, [baseName, headName]) {
  const lines = [`${type} (${preset})`, ...source.trim().split('\n').map((line) => `    ${line}`)];
  for (const {site, variants, example} of sites) {
    lines.push(`  ${site}: differs in ${variants.join(', ')}`);
    if (!example) continue;
    const {base, head} = excerpts(example.base, example.head);
    lines.push(`    ${example.count} answers, first for ${example.stream} #${example.index}${example.input === undefined ? '' : `: ${shorten(example.input)}`}`);
    lines.push(`    ${baseName}: ${base}`, `    ${headName}: ${head}`);
  }
  return lines;
}

export const describeDifferences = (differences, sides, limit = Infinity) => {
  const lines = differences.slice(0, limit).flatMap((difference) => [...describeType(difference, sides), '']);
  if (differences.length > limit) lines.push(`… ${differences.length - limit} more types`);
  return lines.join('\n');
};

/** `accepted`: the change is meant, so the run lists it and passes. */
export function verdict({differences, variants, types, calls, selfCheck = false, accepted = false}) {
  const ran = `${types} types, ${variants} of ${VARIANT_NAMES.length} variants, ${calls} calls a side`;
  if (!differences.length) return {exitCode: 0, line: `SAME${selfCheck ? ' (self-check: head against head)' : ''}: ${ran}`};
  const line = `DIFFERENT: ${differences.length} of ${ran}`;
  return accepted ? {exitCode: 0, line: `${line}. Accepted: the change is meant`} : {exitCode: 1, line};
}
