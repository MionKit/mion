// Mirrors shared/harness/measure.ts and parseRunner.ts without new Function.
import {performance} from 'node:perf_hooks';

type BenchTypedValidator<T> = (value: T) => boolean;
type BenchUnknownValidator = (value: unknown) => boolean;
type BenchParseFn<In = unknown, Out = unknown> = (value: In) => Out;
type BenchEncodeFn<V = unknown> = (value: V) => string | undefined;
type BenchDecodeFn<V = unknown> = (text: string) => V;

interface BenchMetricBase {
  status: 'ok' | 'fail' | 'errored' | 'not-supported';
  detail: string | null;
}

interface BenchMetricResult extends BenchMetricBase {
  validOpsSec: number;
  invalidOpsSec: number;
  mixedOpsSec: number;
}

interface BenchSerializationMetricResult extends BenchMetricBase {
  encOpsSec: number;
  decOpsSec: number;
  bytes: number;
}

interface BenchConfig {
  timeMs: number;
  noTiming: boolean;
  caseFilter: string;
}

const CALLS_PER_CLOCK_READ = 1000;
let sinkAccepted = 0;
let sinkTextLen = 0;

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

function matchesFilter(key: string, config: BenchConfig): boolean {
  return !config.caseFilter || key.toLowerCase().includes(config.caseFilter);
}

function notSupportedResult(detail: string | null = null): BenchMetricResult {
  return {status: 'not-supported', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail};
}

function erroredResult(detail: string): BenchMetricResult {
  return {status: 'errored', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail};
}

function checkTypedValidator<T>(validator: BenchTypedValidator<T>, samples: readonly T[], want: boolean): number {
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

function checkUnknownValidator<T>(validator: BenchUnknownValidator, samples: readonly T[], want: boolean): number {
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

function interleaveTyped<T>(valid: readonly T[], invalid: readonly T[]): T[] {
  const out: T[] = [];
  const max = valid.length > invalid.length ? valid.length : invalid.length;
  for (let i = 0; i < max; i++) {
    if (i < valid.length) out.push(valid[i]);
    if (i < invalid.length) out.push(invalid[i]);
  }
  return out;
}

function benchTypedOps<T>(validator: BenchTypedValidator<T>, samples: readonly T[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let accepted = 0;
  for (let i = 0; i < 1000; i++) {
    for (let j = 0; j < len; j++) {
      if (validator(samples[j]) === true) accepted++;
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        if (validator(samples[j]) === true) accepted++;
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkAccepted += accepted;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

function benchUnknownOps<T>(validator: BenchUnknownValidator, samples: readonly T[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let accepted = 0;
  for (let i = 0; i < 1000; i++) {
    for (let j = 0; j < len; j++) {
      if (validator(samples[j]) === true) accepted++;
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        if (validator(samples[j]) === true) accepted++;
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkAccepted += accepted;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

function measureTypedMetric<T>(
  builder: (() => BenchTypedValidator<T>) | null,
  validSamples: readonly T[],
  invalidSamples: readonly T[],
  sampleErr: string | null,
  config: BenchConfig
): BenchMetricResult {
  if (builder === null) return notSupportedResult();
  if (sampleErr !== null) return erroredResult(sampleErr);
  if (validSamples.length === 0 && invalidSamples.length === 0) return notSupportedResult('the case has no samples');
  let validator: BenchTypedValidator<T>;
  try {
    validator = builder();
  } catch (err) {
    return erroredResult(err instanceof Error ? err.message : String(err));
  }
  const badValid = checkTypedValidator(validator, validSamples, true);
  if (badValid >= 0) return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `valid[${badValid}] rejected`};
  const badInvalid = checkTypedValidator(validator, invalidSamples, false);
  if (badInvalid >= 0) {
    return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `invalid[${badInvalid}] accepted`};
  }
  const mixedSamples = validSamples.length > 0 && invalidSamples.length > 0 ? interleaveTyped(validSamples, invalidSamples) : [];
  return {
    status: 'ok',
    validOpsSec: config.noTiming ? 0 : benchTypedOps(validator, validSamples, config.timeMs),
    invalidOpsSec: config.noTiming ? 0 : benchTypedOps(validator, invalidSamples, config.timeMs),
    mixedOpsSec: config.noTiming || mixedSamples.length === 0 ? 0 : benchTypedOps(validator, mixedSamples, config.timeMs),
    detail: null,
  };
}

function measureUnknownMetric<T>(
  builder: (() => BenchUnknownValidator) | null,
  validSamples: readonly T[],
  invalidSamples: readonly T[],
  sampleErr: string | null,
  config: BenchConfig
): BenchMetricResult {
  if (builder === null) return notSupportedResult();
  if (sampleErr !== null) return erroredResult(sampleErr);
  if (validSamples.length === 0 && invalidSamples.length === 0) return notSupportedResult('the case has no samples');
  let validator: BenchUnknownValidator;
  try {
    validator = builder();
  } catch (err) {
    return erroredResult(err instanceof Error ? err.message : String(err));
  }
  const badValid = checkUnknownValidator(validator, validSamples, true);
  if (badValid >= 0) return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `valid[${badValid}] rejected`};
  const badInvalid = checkUnknownValidator(validator, invalidSamples, false);
  if (badInvalid >= 0) {
    return {status: 'fail', validOpsSec: 0, invalidOpsSec: 0, mixedOpsSec: 0, detail: `invalid[${badInvalid}] accepted`};
  }
  const mixedSamples = validSamples.length > 0 && invalidSamples.length > 0 ? interleaveTyped(validSamples, invalidSamples) : [];
  return {
    status: 'ok',
    validOpsSec: config.noTiming ? 0 : benchUnknownOps(validator, validSamples, config.timeMs),
    invalidOpsSec: config.noTiming ? 0 : benchUnknownOps(validator, invalidSamples, config.timeMs),
    mixedOpsSec: config.noTiming || mixedSamples.length === 0 ? 0 : benchUnknownOps(validator, mixedSamples, config.timeMs),
    detail: null,
  };
}

export function runTypedValidationCase<T>(
  key: string,
  group: string,
  name: string,
  getSamples: () => {valid: readonly T[]; invalid: readonly T[]},
  buildTyped: () => BenchTypedValidator<T>,
  buildTypedErrors: () => BenchTypedValidator<T>,
  buildUnknown: () => BenchUnknownValidator,
  buildUnknownErrors: () => BenchUnknownValidator,
  config: BenchConfig
): void {
  if (!matchesFilter(key, config)) return;
  let validSamples: readonly T[] = [];
  let invalidSamples: readonly T[] = [];
  let sampleErr: string | null = null;
  try {
    const samples = getSamples();
    validSamples = samples.valid;
    invalidSamples = samples.invalid;
  } catch (err) {
    sampleErr = `getSamples threw: ${err instanceof Error ? err.message : String(err)}`;
  }
  const typedValidate = measureTypedMetric(buildTyped, validSamples, invalidSamples, sampleErr, config);
  const typedErrors = measureTypedMetric(buildTypedErrors, validSamples, invalidSamples, sampleErr, config);
  const unknownValidate = measureUnknownMetric(buildUnknown, validSamples, invalidSamples, sampleErr, config);
  const unknownErrors = measureUnknownMetric(buildUnknownErrors, validSamples, invalidSamples, sampleErr, config);
  console.log(
    `@@scriptc-bench\t${JSON.stringify({
      key,
      group,
      name,
      typed: {validate: typedValidate, validationErrors: typedErrors},
      unknown: {validate: unknownValidate, validationErrors: unknownErrors},
    })}`
  );
}

function benchParseOps<In, Out>(fn: BenchParseFn<In, Out>, samples: readonly In[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let ok = 0;
  for (let i = 0; i < 1000; i++) {
    for (let j = 0; j < len; j++) {
      try {
        if (fn(samples[j]) !== undefined) ok++;
      } catch {
        // expected on invalid samples
      }
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        try {
          if (fn(samples[j]) !== undefined) ok++;
        } catch {
          // expected on invalid samples
        }
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkAccepted += ok;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

export function runParseCase<In, Out>(
  key: string,
  group: string,
  name: string,
  getSamples: () => {valid: readonly In[]; invalid: readonly In[]},
  verifyDecoded: ((decoded: Out, index: number) => boolean) | undefined,
  build: (() => BenchParseFn<In, Out>) | null,
  config: BenchConfig
): void {
  if (!matchesFilter(key, config)) return;
  let metric: BenchMetricResult;
  if (build === null) {
    metric = notSupportedResult();
  } else {
    let fn: BenchParseFn<In, Out> | null = null;
    let buildErr: string | null = null;
    try {
      fn = build();
    } catch (err) {
      buildErr = err instanceof Error ? err.message : String(err);
    }
    if (buildErr !== null || fn === null) {
      metric = erroredResult(buildErr ?? 'builder returned null');
    } else {
      let validSamples: readonly In[] = [];
      let invalidSamples: readonly In[] = [];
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

function utf8ByteLength(text: string): number {
  let bytes = 0;
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if (code < 0x80) bytes += 1;
    else if (code < 0x800) bytes += 2;
    else if (code >= 0xd800 && code <= 0xdbff && i + 1 < text.length) {
      const next = text.charCodeAt(i + 1);
      if (next >= 0xdc00 && next <= 0xdfff) {
        bytes += 4;
        i++;
      } else {
        bytes += 3;
      }
    } else bytes += 3;
  }
  return bytes;
}

function benchEncodeOps<V>(encode: BenchEncodeFn<V>, samples: readonly V[], timeMs: number): number {
  const len = samples.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let totalLen = 0;
  for (let i = 0; i < 500; i++) {
    for (let j = 0; j < len; j++) {
      const wire = encode(samples[j]);
      if (wire !== undefined) totalLen += wire.length;
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        const wire = encode(samples[j]);
        if (wire !== undefined) totalLen += wire.length;
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkTextLen += totalLen;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

function benchDecodeOps<V>(decode: BenchDecodeFn<V>, wires: readonly string[], timeMs: number): number {
  const len = wires.length;
  if (len === 0) return 0;
  const reps = Math.max(1, Math.ceil(CALLS_PER_CLOCK_READ / len));
  let ok = 0;
  for (let i = 0; i < 500; i++) {
    for (let j = 0; j < len; j++) {
      if (decode(wires[j]) !== undefined) ok++;
    }
  }
  let calls = 0;
  const start = performance.now();
  while (performance.now() - start < timeMs) {
    for (let r = 0; r < reps; r++) {
      for (let j = 0; j < len; j++) {
        if (decode(wires[j]) !== undefined) ok++;
      }
    }
    calls += reps * len;
  }
  const elapsed = performance.now() - start;
  sinkAccepted += ok;
  return calls / (Math.max(elapsed, 1e-6) / 1000);
}

export function runSerializationCase<Enc, Dec>(
  key: string,
  group: string,
  name: string,
  getValues: () => readonly Enc[],
  buildEncode: (() => BenchEncodeFn<Enc>) | null,
  buildDecode: (() => BenchDecodeFn<Dec>) | null,
  config: BenchConfig
): void {
  if (!matchesFilter(key, config)) return;
  let metric: BenchSerializationMetricResult;
  if (buildEncode === null || buildDecode === null) {
    metric = {status: 'not-supported', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: null};
  } else {
    let encode: BenchEncodeFn<Enc> | null = null;
    let decode: BenchDecodeFn<Dec> | null = null;
    let errMsg: string | null = null;
    try {
      encode = buildEncode();
      decode = buildDecode();
    } catch (err) {
      errMsg = err instanceof Error ? err.message : String(err);
    }
    if (errMsg !== null || encode === null || decode === null) {
      metric = {status: 'errored', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: errMsg ?? 'builder returned null'};
    } else {
      let values: readonly Enc[] = [];
      try {
        values = getValues();
      } catch (err) {
        errMsg = `getValues threw: ${err instanceof Error ? err.message : String(err)}`;
      }
      if (errMsg !== null) {
        metric = {status: 'errored', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: errMsg};
      } else {
        const survivingValues: Enc[] = [];
        const wires: string[] = [];
        let lastErr: string | null = null;
        for (let i = 0; i < values.length; i++) {
          try {
            const wire = encode(values[i]);
            if (typeof wire !== 'string') continue;
            decode(wire);
            survivingValues.push(values[i]);
            wires.push(wire);
          } catch (err) {
            if (lastErr === null) lastErr = err instanceof Error ? err.message : String(err);
          }
        }
        if (survivingValues.length === 0) {
          metric =
            lastErr !== null
              ? {status: 'errored', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: lastErr}
              : {status: 'not-supported', encOpsSec: 0, decOpsSec: 0, bytes: 0, detail: 'no surviving samples'};
        } else {
          metric = {
            status: 'ok',
            encOpsSec: config.noTiming ? 0 : benchEncodeOps(encode, survivingValues, config.timeMs),
            decOpsSec: config.noTiming ? 0 : benchDecodeOps(decode, wires, config.timeMs),
            bytes: utf8ByteLength(wires[0]),
            detail: null,
          };
        }
      }
    }
  }
  console.log(`@@scriptc-bench\t${JSON.stringify({key, group, name, serialization: metric})}`);
}

export function keepSinksAlive(): number {
  return sinkAccepted + sinkTextLen;
}
