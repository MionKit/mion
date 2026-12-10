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

const POOL_SIZE = 1024;
const MAX_CLONE_WALL_MULTIPLIER = 12;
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

function cloneWire(value: unknown): unknown {
  if (value === null || typeof value !== 'object') return value;
  if (Array.isArray(value)) return value.map(cloneWire);
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(value as Record<string, unknown>)) out[k] = cloneWire(v);
  return out;
}

function wireEqual(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true;
  if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false;
  if (Object.getPrototypeOf(a) !== Object.getPrototypeOf(b)) return false;
  if (Array.isArray(a)) {
    if (!Array.isArray(b) || a.length !== b.length) return false;
    for (let i = 0; i < a.length; i++) if (!wireEqual(a[i], b[i])) return false;
    return true;
  }
  const recA = a as Record<string, unknown>;
  const recB = b as Record<string, unknown>;
  const keysA = Object.keys(recA);
  const keysB = Object.keys(recB);
  if (keysA.length !== keysB.length) return false;
  for (let i = 0; i < keysA.length; i++) {
    const key = keysA[i]!;
    if (!Object.hasOwn(recB, key) || !wireEqual(recA[key], recB[key])) return false;
  }
  return true;
}

function normalize(entry: ParseCaseEntry | undefined): {build: (() => ParseFn) | null; mutates: boolean} {
  if (entry === NOT_SUPPORTED || entry === undefined) return {build: null, mutates: false};
  if (typeof entry === 'function') return {build: entry, mutates: false};
  return {build: entry.build, mutates: entry.mutates};
}

/**
 * Times both mutating and non-mutating parsers over the same fixed pool size so cache footprint and
 * loop overhead stay identical across strategies. Mutating parsers get a freshly cloned pool off the
 * clock before each batch when any sample is an object.
 */
function benchParse(fn: ParseFn, samples: unknown[], timeMs: number, mutates: boolean): number {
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
//parse-pool-loop ${loopId++}`
  ) as (perf: typeof performance, out: typeof sink) => (fn: ParseFn, pool: unknown[]) => number;
  const timePool = make(performance, sink);

  const needsFreshPool = mutates && samples.some((sample) => sample !== null && typeof sample === 'object');
  const makePool = (): unknown[] => {
    const pool = new Array<unknown>(POOL_SIZE);
    for (let i = 0; i < POOL_SIZE; i++) pool[i] = cloneWire(samples[i % samples.length]);
    return pool;
  };

  let pool = makePool();
  const warmupTargetMs = Math.min(15, timeMs);
  const warmupWallStart = performance.now();
  let warmedMs = 0;
  let warmupBatches = 0;
  while (warmupBatches < 2 || (warmedMs < warmupTargetMs && warmupBatches < 64 && performance.now() - warmupWallStart < 100)) {
    if (needsFreshPool && warmupBatches > 0) pool = makePool();
    warmedMs += timePool(fn, pool);
    warmupBatches++;
  }

  let totalCalls = 0;
  let totalMs = 0;
  const wallStart = performance.now();
  const maxWallMs = Math.max(250, timeMs * MAX_CLONE_WALL_MULTIPLIER);
  while (totalMs < timeMs && (totalCalls === 0 || performance.now() - wallStart < maxWallMs)) {
    if (needsFreshPool) pool = makePool();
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
              const input = cloneWire(samples.valid[i]);
              const out = fn(input);
              if (!norm.mutates && !wireEqual(input, samples.valid[i])) {
                bad = `valid[${i}] mutated input despite mutates: false`;
                break;
              }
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
              const input = cloneWire(samples.invalid[i]);
              try {
                fn(input);
                accepted = true;
              } catch {
                // Expected rejection.
              }
              if (accepted) {
                bad = `invalid[${i}] was accepted instead of throwing`;
                break;
              }
              if (!norm.mutates && !wireEqual(input, samples.invalid[i])) {
                bad = `invalid[${i}] mutated input despite mutates: false`;
                break;
              }
            }
          }

          if (bad !== null) {
            metric = failed(bad);
          } else {
            metric = {
              status: 'ok',
              validOpsSec: noTiming ? 0 : benchParse(fn, samples.valid, timeMs, norm.mutates),
              invalidOpsSec: noTiming ? 0 : benchParse(fn, samples.invalid, timeMs, norm.mutates),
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
