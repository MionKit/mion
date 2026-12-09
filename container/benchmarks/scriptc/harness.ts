// Native scriptc benchmark harness mirroring shared/harness/measure.ts and parseRunner.ts without new Function.
import {performance} from 'node:perf_hooks';

export type BenchValidator = (value: unknown) => boolean;
export type BenchParseFn = (value: unknown) => unknown;

export interface BenchMetricResult {
  status: 'ok' | 'fail' | 'errored' | 'not-supported';
  validOpsSec: number;
  invalidOpsSec: number;
  mixedOpsSec: number;
  detail: string | null;
}

export interface BenchConfig {
  timeMs: number;
  noTiming: boolean;
  caseFilter: string;
}

const CALLS_PER_CLOCK_READ = 1000;
let sinkAccepted = 0;
let sinkLast: unknown = undefined;

export function parseBenchConfig(): BenchConfig {
  let timeMs = 50;
  let noTiming = false;
  let caseFilter = '';
  const argv = process.argv;
  for (let i = 2; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--no-timing') noTiming = true;
    else if (arg === '--time-ms' && i + 1 < argv.length) timeMs = Number(argv[++i]);
    else if (arg === '--case' && i + 1 < argv.length) caseFilter = argv[++i].toLowerCase();
  }
  return {timeMs, noTiming, caseFilter};
}

export function matchesFilter(key: string, config: BenchConfig): boolean {
  return !config.caseFilter || key.toLowerCase().includes(config.caseFilter);
}

function notSupportedResult(detail: string | null = null): BenchMetricResult {
  return {status: 'not-supported', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail};
}

function erroredResult(detail: string): BenchMetricResult {
  return {status: 'errored', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail};
}

function checkValidator(validator: BenchValidator, samples: unknown[], want: boolean): number {
  for (let i = 0; i < samples.length; i++) {
    let result = false;
    try {
      result = validator(samples[i]) === true;
    } catch {
      result = false;
    }
    if (result !== want) return i;
  }
  return -1;
}

function interleave(valid: unknown[], invalid: unknown[]): unknown[] {
  const out: unknown[] = [];
  const max = valid.length > invalid.length ? valid.length : invalid.length;
  for (let i = 0; i < max; i++) {
    if (i < valid.length) out.push(valid[i]);
    if (i < invalid.length) out.push(invalid[i]);
  }
  return out;
}

function benchOps(validator: BenchValidator, samples: unknown[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let accepted = 0;
  for (let i = 0; i < 1000; i++) {
    for (let j = 0; j < len; j++) {
      try {
        if (validator(samples[j]) === true) accepted++;
      } catch {
        // thrown validator counts as rejected
      }
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        try {
          if (validator(samples[j]) === true) accepted++;
        } catch {
          // thrown validator counts as rejected
        }
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkAccepted += accepted;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

function measureValidationMetric(
  builder: (() => BenchValidator) | null,
  validSamples: unknown[],
  invalidSamples: unknown[],
  config: BenchConfig
): BenchMetricResult {
  if (builder === null) return notSupportedResult();
  if (validSamples.length === 0 && invalidSamples.length === 0) return notSupportedResult('the case has no samples');
  let validator: BenchValidator;
  try {
    validator = builder();
  } catch (err) {
    return erroredResult(err instanceof Error ? err.message : String(err));
  }
  const badValid = checkValidator(validator, validSamples, true);
  if (badValid >= 0) return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `valid[${badValid}] rejected`};
  const badInvalid = checkValidator(validator, invalidSamples, false);
  if (badInvalid >= 0) {
    return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `invalid[${badInvalid}] accepted`};
  }
  const mixedSamples = validSamples.length > 0 && invalidSamples.length > 0 ? interleave(validSamples, invalidSamples) : [];
  return {
    status: 'ok',
    validOpsSec: config.noTiming ? 0 : benchOps(validator, validSamples, config.timeMs),
    invalidOpsSec: config.noTiming ? 0 : benchOps(validator, invalidSamples, config.timeMs),
    mixedOpsSec: config.noTiming || mixedSamples.length === 0 ? 0 : benchOps(validator, mixedSamples, config.timeMs),
    detail: null,
  };
}

export function runValidationCase(
  key: string,
  suite: string,
  group: string,
  name: string,
  getSamples: () => {valid: unknown[]; invalid: unknown[]},
  build: (() => BenchValidator) | null,
  buildErrors: (() => BenchValidator) | null,
  config: BenchConfig
): void {
  if (!matchesFilter(key, config)) return;
  let validSamples: unknown[] = [];
  let invalidSamples: unknown[] = [];
  let sampleErr: string | null = null;
  try {
    const samples = getSamples();
    validSamples = samples.valid;
    invalidSamples = samples.invalid;
  } catch (err) {
    sampleErr = `getSamples threw: ${err instanceof Error ? err.message : String(err)}`;
  }
  const validate = sampleErr !== null ? erroredResult(sampleErr) : measureValidationMetric(build, validSamples, invalidSamples, config);
  const validationErrors =
    sampleErr !== null ? erroredResult(sampleErr) : measureValidationMetric(buildErrors, validSamples, invalidSamples, config);
  console.log(
    `@@scriptc-bench\t${JSON.stringify({key, suite, group, name, samplesOverridden: false, validate, validationErrors})}`
  );
}

function benchParseOps(fn: BenchParseFn, samples: unknown[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let last: unknown = undefined;
  for (let i = 0; i < 1000; i++) {
    for (let j = 0; j < len; j++) {
      try {
        last = fn(samples[j]);
      } catch {
        last = 0;
      }
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        try {
          last = fn(samples[j]);
        } catch {
          last = 0;
        }
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkLast = last;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

export function runParseCase(
  key: string,
  group: string,
  name: string,
  getSamples: () => {valid: unknown[]; invalid: unknown[]},
  verifyDecoded: ((decoded: unknown, index: number) => boolean) | undefined,
  build: (() => BenchParseFn) | null,
  config: BenchConfig
): void {
  if (!matchesFilter(key, config)) return;
  let metric: BenchMetricResult;
  if (build === null) {
    metric = notSupportedResult();
  } else {
    let fn: BenchParseFn | null = null;
    let buildErr: string | null = null;
    try {
      fn = build();
    } catch (err) {
      buildErr = err instanceof Error ? err.message : String(err);
    }
    if (buildErr !== null || fn === null) {
      metric = erroredResult(buildErr ?? 'builder returned null');
    } else {
      let validSamples: unknown[] = [];
      let invalidSamples: unknown[] = [];
      let sampleErr: string | null = null;
      try {
        const samples = getSamples();
        validSamples = samples.valid;
        invalidSamples = samples.invalid;
      } catch (err) {
        sampleErr = `getSamples threw: ${err instanceof Error ? err.message : String(err)}`;
      }
      if (sampleErr !== null) {
        metric = erroredResult(sampleErr);
      } else {
        let bad: string | null = null;
        for (let i = 0; i < validSamples.length; i++) {
          try {
            const decoded = fn(validSamples[i]);
            if (verifyDecoded !== undefined && !verifyDecoded(decoded, i)) {
              bad = `valid[${i}] decoded value failed verifyDecoded`;
              break;
            }
          } catch (err) {
            bad = `valid[${i}] threw: ${err instanceof Error ? err.message : String(err)}`;
            break;
          }
        }
        if (bad === null) {
          for (let i = 0; i < invalidSamples.length; i++) {
            let accepted = false;
            try {
              fn(invalidSamples[i]);
              accepted = true;
            } catch {
              // expected rejection
            }
            if (accepted) {
              bad = `invalid[${i}] was accepted instead of throwing`;
              break;
            }
          }
        }
        metric =
          bad !== null
            ? {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: bad}
            : {
                status: 'ok',
                validOpsSec: config.noTiming ? 0 : benchParseOps(fn, validSamples, config.timeMs),
                invalidOpsSec: config.noTiming ? 0 : benchParseOps(fn, invalidSamples, config.timeMs),
                mixedOpsSec: 0,
                detail: null,
              };
      }
    }
  }
  console.log(`@@scriptc-bench\t${JSON.stringify({key, group, name, parse: metric})}`);
}

export function keepSinksAlive(): number {
  return sinkAccepted + (sinkLast !== undefined ? 1 : 0);
}
