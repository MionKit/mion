// Per-competitor run loop for the `parse` benchmark suite.
// Measures valid wire inputs (decode + validate) and invalid wire inputs (fail-fast
// reject) separately. Mutating parsers run against fresh cloned pools built off the
// clock so in-place mutation never corrupts later calls.

import {mkdirSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {performance} from 'node:perf_hooks';
import {iterateParseCases} from '../parse-cases/index.ts';
import type {SharedCase} from '../cases/types.ts';
import {NOT_SUPPORTED, type ParseCaseEntry, type ParseCompetitorModule, type ParseFn} from './parseTypes.ts';
import {
  bumpSummary,
  currentRuntime,
  errored,
  notSupported,
  type CaseResult,
  type CompetitorResult,
  type MetricResult,
  type MetricSummary,
} from './result.ts';

const CALLS_PER_CLOCK_READ = 1000;
const MUTATE_POOL_CAP = 20_000;
const sink = {last: undefined as unknown};
let loopId = 0;

interface ParseCaseResult extends Pick<CaseResult, 'key' | 'group' | 'name'> {
  parse: MetricResult;
}

interface ParseCompetitorResult extends Pick<CompetitorResult, 'competitor' | 'generatedAt' | 'runtime' | 'env'> {
  slug: string;
  cases: ParseCaseResult[];
  summary: Pick<CompetitorResult['summary'], 'total' | 'fail' | 'errored'> & {parse: MetricSummary};
}

/** Deep-clone plain JSON wire values (primitives, arrays, plain objects). */
function cloneWire(value: unknown): unknown {
  if (value === null || typeof value !== 'object') return value;
  if (Array.isArray(value)) return value.map(cloneWire);
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value as Record<string, unknown>)) out[k] = cloneWire(v);
  return out;
}

function normalize(entry: ParseCaseEntry | undefined): {build: (() => ParseFn) | null; mutates: boolean} {
  if (entry === NOT_SUPPORTED || entry === undefined) return {build: null, mutates: false};
  if (typeof entry === 'function') return {build: entry, mutates: false};
  return {build: entry.build, mutates: entry.mutates};
}

/** Time a non-mutating parse function on a stream (valid or invalid).
 *  Each call compiles a fresh loop so V8 feedback never goes megamorphic across cases. */
function benchParseNonMutating(fn: ParseFn, samples: unknown[], timeMs: number): number {
  if (samples.length === 0) return 0;
  const make = new Function(
    'performance',
    'sink',
    'timeMs',
    'callsPerRead',
    `const run = function (fn, sample) { try { return fn(sample); } catch { return 0; } };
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
  return make(performance, sink, timeMs, CALLS_PER_CLOCK_READ)(fn, samples);
}

/** Time a mutating parse function using fresh cloned wire pools built off the clock. */
function benchParseMutating(fn: ParseFn, samples: unknown[], timeMs: number): number {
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

  let batch = Math.min(MUTATE_POOL_CAP, Math.max(200, samples.length * 100));
  let warmed = 0;
  while (warmed < Math.min(20, timeMs)) {
    const elapsed = timePool(fn, makePool(batch));
    warmed += elapsed;
    if (elapsed < 4 && batch < MUTATE_POOL_CAP) {
      batch = Math.min(MUTATE_POOL_CAP, Math.ceil(batch * Math.min(5, 4 / Math.max(elapsed, 0.05))));
    }
  }

  let totalCalls = 0;
  let totalMs = 0;
  while (totalMs < timeMs) {
    const pool = makePool(batch);
    totalMs += timePool(fn, pool);
    totalCalls += pool.length;
  }
  return totalCalls / (Math.max(totalMs, 1e-6) / 1000);
}

const failed = (detail: string): MetricResult => ({status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail});

export function runParseCompetitor(mod: ParseCompetitorModule): ParseCompetitorResult {
  const noTiming = process.env.MION_VALIDATION_BENCH_NO_TIMING === '1';
  const timeMs = Number(process.env.MION_VALIDATION_BENCH_TIME_MS ?? 50);
  const caseFilter = (process.env.MION_VALIDATION_BENCH_CASE ?? '').toLowerCase();

  const cases: ParseCaseResult[] = [];
  const summary: MetricSummary = {ok: 0, fail: 0, errored: 0, notSupported: 0};
  let total = 0;

  for (const iterated of iterateParseCases()) {
    if (caseFilter && !iterated.key.toLowerCase().includes(caseFilter)) continue;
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
        let samples: ReturnType<SharedCase['getSamples']> | null = null;
        try {
          samples = iterated.case.getSamples();
        } catch (err) {
          metric = errored(`getSamples threw: ${err instanceof Error ? err.message : String(err)}`);
        }

        if (samples !== null) {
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
            metric = {
              status: 'ok',
              validOpsSec: noTiming ? 0 : norm.mutates ? benchParseMutating(fn, samples.valid, timeMs) : benchParseNonMutating(fn, samples.valid, timeMs),
              invalidOpsSec: noTiming ? 0 : norm.mutates ? benchParseMutating(fn, samples.invalid, timeMs) : benchParseNonMutating(fn, samples.invalid, timeMs),
              mixedOpsSec: 0,
              detail: null,
            };
          }
        }
      }
    }

    bumpSummary(summary, metric!.status);
    cases.push({key: iterated.key, group: iterated.group, name: iterated.name, parse: metric!});
  }

  return {
    competitor: mod.name,
    slug: mod.slug,
    generatedAt: new Date().toISOString(),
    runtime: currentRuntime(),
    env: {node: process.version, timeMs, noTiming},
    cases,
    summary: {total, parse: summary, fail: summary.fail, errored: summary.errored},
  };
}

const fmtOps = (ops: number): string => (ops ? `${Math.round(ops).toLocaleString('en-US')}/s` : '-');

export function writeParseResult(result: ParseCompetitorResult): void {
  const caseFilter = process.env.MION_VALIDATION_BENCH_CASE;
  if (caseFilter) {
    console.log(`\n[MION_VALIDATION_BENCH_CASE=${caseFilter}] ${result.competitor} (parse) - ${result.cases.length} case(s); results JSON not written`);
    for (const caseResult of result.cases) {
      const metric = caseResult.parse;
      console.log(`  ${caseResult.key}: ${metric.status}${metric.detail ? ` (${metric.detail})` : ''}  valid ${fmtOps(metric.validOpsSec)}  invalid ${fmtOps(metric.invalidOpsSec)}`);
    }
    return;
  }
  const resultsDir = process.env.MION_VALIDATION_BENCH_RESULTS_DIR ?? path.resolve(process.cwd(), '..', '..', 'results');
  const outDir = path.join(resultsDir, 'parse');
  mkdirSync(outDir, {recursive: true});
  writeFileSync(path.join(outDir, `${result.slug}.json`), JSON.stringify(result, null, 2) + '\n');
}
