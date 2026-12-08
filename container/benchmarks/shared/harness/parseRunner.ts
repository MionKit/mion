// Per-competitor run loop for the `parse` benchmark suite.
// Measures valid wire inputs (decode + validate) and invalid wire inputs (fail-fast
// reject) separately, plus interleaved mixed throughput. Mutating parsers run against
// fresh cloned pools built off the clock so in-place mutation never corrupts later calls.

import {mkdirSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {performance} from 'node:perf_hooks';
import {iterateParseCases} from '../parse-cases/index.ts';
import {NOT_SUPPORTED, type ParseCaseEntry, type ParseCompetitorModule, type ParseFn} from './parseTypes.ts';
import {currentRuntime, type CaseStatus, type MetricResult, type MetricSummary, type Runtime} from './result.ts';

const NO_TIMING = process.env.MION_VALIDATION_BENCH_NO_TIMING === '1';
const TIME_MS = Number(process.env.MION_VALIDATION_BENCH_TIME_MS ?? 50);
const ROUND = process.env.MION_VALIDATION_BENCH_ROUND ? Number(process.env.MION_VALIDATION_BENCH_ROUND) : undefined;
const CASE_FILTER = (process.env.MION_VALIDATION_BENCH_CASE ?? '').toLowerCase();
const RESULTS_DIR = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.resolve(process.cwd(), '..', '..', 'results');

const CALLS_PER_CLOCK_READ = 1000;
const MUTATE_POOL_CAP = 20_000;
const sink = {last: undefined as unknown};
let loopId = 0;

export interface ParseCaseResult {
  key: string;
  group: string;
  name: string;
  parse: MetricResult;
}

export interface ParseCompetitorResult {
  competitor: string;
  slug: string;
  generatedAt: string;
  runtime: Runtime;
  env: {node: string; timeMs: number; noTiming: boolean; round?: number; rounds?: number};
  cases: ParseCaseResult[];
  summary: {
    total: number;
    parse: MetricSummary;
    fail: number;
    errored: number;
  };
}

/** Deep-clone plain JSON wire values (primitives, arrays, plain objects). */
function cloneWire<T>(value: T): T {
  if (value === null || typeof value !== 'object') return value;
  if (Array.isArray(value)) return value.map(cloneWire) as unknown as T;
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value as Record<string, unknown>)) out[k] = cloneWire(v);
  return out as T;
}

function normalize(entry: ParseCaseEntry | undefined): {build: (() => ParseFn) | null; mutates: boolean} {
  if (entry === NOT_SUPPORTED || entry === undefined) return {build: null, mutates: false};
  if (typeof entry === 'function') return {build: entry, mutates: false};
  return {build: entry.build, mutates: Boolean(entry.mutates)};
}

function interleave(valid: unknown[], invalid: unknown[]): unknown[] {
  const out: unknown[] = [];
  const max = Math.max(valid.length, invalid.length);
  for (let i = 0; i < max; i++) {
    if (i < valid.length) out.push(valid[i]);
    if (i < invalid.length) out.push(invalid[i]);
  }
  return out;
}

/** Time a non-mutating parse function on a stream (valid, invalid, or mixed).
 *  Each call compiles a fresh loop so V8 feedback never goes megamorphic across cases. */
function benchParseNonMutating(fn: ParseFn, samples: unknown[], expectThrow: boolean): number {
  if (samples.length === 0) return 0;
  const body = expectThrow
    ? `const run = function (fn, sample) { try { fn(sample); return 0; } catch { return 1; } };`
    : `const run = function (fn, sample) { try { return fn(sample); } catch { return 0; } };`;
  const make = new Function(
    'performance',
    'sink',
    'timeMs',
    'callsPerRead',
    `${body}
return function benchParse(fn, samples) {
  const reps = Math.max(1, Math.ceil(callsPerRead / samples.length));
  let last;
  for (let i = 0; i < 1000; i++) for (let j = 0; j < samples.length; j++) last = run(fn, samples[j]);
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) for (let j = 0; j < samples.length; j++) last = run(fn, samples[j]);
    calls += reps * samples.length;
  }
  const elapsed = performance.now() - start;
  sink.last = last;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
};
//parse-loop ${loopId++}`
  ) as (perf: typeof performance, out: typeof sink, timeMs: number, callsPerRead: number) => (fn: ParseFn, samples: unknown[]) => number;
  return make(performance, sink, TIME_MS, CALLS_PER_CLOCK_READ)(fn, samples);
}

/** Time a mutating parse function using fresh cloned wire pools built off the clock. */
function benchParseMutating(fn: ParseFn, samples: unknown[]): number {
  if (samples.length === 0) return 0;
  const make = new Function(
    'performance',
    'sink',
    `return function timePool(fn, pool) {
  let last;
  const start = performance.now();
  for (let i = 0; i < pool.length; i++) {
    try { last = fn(pool[i]); } catch { last = 0; }
  }
  const elapsed = performance.now() - start;
  sink.last = last;
  return elapsed;
};
//parse-mutate-loop ${loopId++}`
  ) as (perf: typeof performance, out: typeof sink) => (fn: ParseFn, pool: unknown[]) => number;
  const timePool = make(performance, sink);

  const makePool = (count: number): unknown[] => {
    const pool = new Array<unknown>(count);
    for (let i = 0; i < count; i++) pool[i] = cloneWire(samples[i % samples.length]);
    return pool;
  };

  // Warm up and grow pool size until one pass takes at least ~4 ms (capped to keep memory small).
  let batch = Math.min(MUTATE_POOL_CAP, Math.max(200, samples.length * 100));
  let warmed = 0;
  while (warmed < Math.min(20, TIME_MS)) {
    const elapsed = timePool(fn, makePool(batch));
    warmed += elapsed;
    if (elapsed < 4 && batch < MUTATE_POOL_CAP) {
      batch = Math.min(MUTATE_POOL_CAP, Math.ceil(batch * Math.min(5, 4 / Math.max(elapsed, 0.05))));
    }
  }

  let totalCalls = 0;
  let totalMs = 0;
  while (totalMs < TIME_MS) {
    const pool = makePool(batch);
    totalMs += timePool(fn, pool);
    totalCalls += pool.length;
  }
  return totalCalls / (Math.max(totalMs, 1e-6) / 1000);
}

const notSupported = (): MetricResult => ({status: 'not-supported', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: null});
const errored = (detail: string): MetricResult => ({status: 'errored', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail});
const failed = (detail: string): MetricResult => ({status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail});

function bump(sum: MetricSummary, status: CaseStatus): void {
  if (status === 'ok') sum.ok++;
  else if (status === 'fail') sum.fail++;
  else if (status === 'errored') sum.errored++;
  else sum.notSupported++;
}

export function runParseCompetitor(mod: ParseCompetitorModule): ParseCompetitorResult {
  const cases: ParseCaseResult[] = [];
  const summary: MetricSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  let total = 0;

  for (const iterated of iterateParseCases()) {
    if (CASE_FILTER && !iterated.key.toLowerCase().includes(CASE_FILTER)) continue;
    total++;
    const norm = normalize(mod.cases[iterated.key]);
    let metric: MetricResult;

    if (norm.build === null) {
      metric = notSupported();
    } else {
      let fn: ParseFn | null = null;
      try {
        fn = norm.build();
      } catch (err) {
        metric = errored(err instanceof Error ? err.message : String(err));
      }

      if (fn !== null) {
        let samples: {valid: unknown[]; invalid: unknown[]} | null = null;
        try {
          samples = iterated.case.getSamples();
        } catch (err) {
          metric = errored(`getSamples threw: ${err instanceof Error ? err.message : String(err)}`);
        }

        if (samples !== null) {
          // Verify valid samples succeed (and pass verifyDecoded if supplied) on fresh clones.
          let bad: string | null = null;
          for (let i = 0; i < samples.valid.length; i++) {
            try {
              const out = fn(cloneWire(samples.valid[i]));
              if (iterated.case.verifyDecoded && !iterated.case.verifyDecoded(out, i)) {
                bad = `valid[${i}] decoded value failed verifyDecoded`;
                break;
              }
            } catch (err) {
              bad = `valid[${i}] threw: ${err instanceof Error ? err.message : String(err)}`;
              break;
            }
          }
          // Verify invalid samples throw.
          if (bad === null) {
            for (let i = 0; i < samples.invalid.length; i++) {
              let accepted = false;
              try {
                fn(cloneWire(samples.invalid[i]));
                accepted = true;
              } catch {
                // Expected rejection.
              }
              if (accepted) {
                bad = `invalid[${i}] was accepted instead of throwing`;
                break;
              }
            }
          }

          if (bad !== null) {
            metric = failed(bad);
          } else {
            const mixed = interleave(samples.valid, samples.invalid);
            metric = {
              status: 'ok',
              validOpsSec: NO_TIMING ? 0 : norm.mutates ? benchParseMutating(fn, samples.valid) : benchParseNonMutating(fn, samples.valid, false),
              invalidOpsSec: NO_TIMING ? 0 : norm.mutates ? benchParseMutating(fn, samples.invalid) : benchParseNonMutating(fn, samples.invalid, true),
              mixedOpsSec: NO_TIMING || mixed.length === 0 ? 0 : norm.mutates ? benchParseMutating(fn, mixed) : benchParseNonMutating(fn, mixed, false),
              detail: null,
            };
          }
        }
      }
    }

    bump(summary, metric!.status);
    cases.push({key: iterated.key, group: iterated.group, name: iterated.name, parse: metric!});
  }

  return {
    competitor: mod.name,
    slug: mod.slug,
    generatedAt: new Date().toISOString(),
    runtime: currentRuntime(),
    env: {node: process.version, timeMs: TIME_MS, noTiming: NO_TIMING, ...(ROUND ? {round: ROUND} : {})},
    cases,
    summary: {total, parse: summary, fail: summary.fail, errored: summary.errored},
  };
}

const fmtOps = (n: number): string => (n ? `${Math.round(n).toLocaleString('en-US')}/s` : '-');

export function writeParseResult(result: ParseCompetitorResult): void {
  if (CASE_FILTER) {
    console.log(`\n[MION_VALIDATION_BENCH_CASE=${CASE_FILTER}] ${result.competitor} (parse) - ${result.cases.length} case(s); results JSON not written`);
    for (const c of result.cases) {
      const m = c.parse;
      console.log(`  ${c.key}: ${m.status}${m.detail ? ` (${m.detail})` : ''}  valid ${fmtOps(m.validOpsSec)}  invalid ${fmtOps(m.invalidOpsSec)}  mixed ${fmtOps(m.mixedOpsSec)}`);
    }
    return;
  }
  const baseDir = path.join(RESULTS_DIR, 'parse');
  const outDir = result.env.round ? path.join(baseDir, 'rounds') : baseDir;
  mkdirSync(outDir, {recursive: true});
  const file = result.env.round ? `${result.slug}.r${result.env.round}.json` : `${result.slug}.json`;
  writeFileSync(path.join(outDir, file), JSON.stringify(result, null, 2) + '\n');
}
