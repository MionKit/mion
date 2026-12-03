// One shared set of large numbers and bigints for every validate, serialize and clone suite. Each sample states its
// verdict per bounded format: 'ok', or the first format error the validator reports for it.

import type {FormatErrorExpectation} from './format-validation/types.ts';

type Verdict = 'ok' | 'integer' | 'max' | 'min';

export type NumberFormatName = 'integer' | 'float' | 'int8' | 'uint8' | 'int16' | 'uint16' | 'int32' | 'uint32';
export type BigintFormatName = 'int64' | 'uint64';

const NUMBER_FORMATS: readonly NumberFormatName[] = ['integer', 'float', 'int8', 'uint8', 'int16', 'uint16', 'int32', 'uint32'];
const NUMBER_BOUNDS: Record<NumberFormatName, {min?: number; max?: number}> = {
  integer: {},
  float: {},
  int8: {min: -128, max: 127},
  uint8: {min: 0, max: 255},
  int16: {min: -32768, max: 32767},
  uint16: {min: 0, max: 65535},
  int32: {min: -2147483648, max: 2147483647},
  uint32: {min: 0, max: 4294967295},
};

interface NumberSample {
  label: string;
  value: number;
  /** Verdicts in NUMBER_FORMATS order. **/
  verdicts: readonly Verdict[];
}

// prettier-ignore
const NUMBER_SAMPLES: readonly NumberSample[] = [
  //                                                          integer  float  int8   uint8  int16  uint16 int32  uint32
  {label: 'MAX_SAFE_INTEGER', value: Number.MAX_SAFE_INTEGER, verdicts: ['ok', 'ok', 'max', 'max', 'max', 'max', 'max', 'max']},
  {label: 'MIN_SAFE_INTEGER', value: Number.MIN_SAFE_INTEGER, verdicts: ['ok', 'ok', 'min', 'min', 'min', 'min', 'min', 'min']},
  {label: '2 ** 53', value: 2 ** 53, verdicts: ['ok', 'ok', 'max', 'max', 'max', 'max', 'max', 'max']},
  // Rounds to 2 ** 53 the moment it is written: a number past 2 ** 53 is never exact.
  {label: '2 ** 53 + 1', value: 2 ** 53 + 1, verdicts: ['ok', 'ok', 'max', 'max', 'max', 'max', 'max', 'max']},
  {label: '1e21', value: 1e21, verdicts: ['ok', 'ok', 'max', 'max', 'max', 'max', 'max', 'max']},
  {label: 'MAX_VALUE', value: Number.MAX_VALUE, verdicts: ['ok', 'ok', 'max', 'max', 'max', 'max', 'max', 'max']},
  {label: 'MIN_VALUE', value: Number.MIN_VALUE, verdicts: ['integer', 'ok', 'integer', 'integer', 'integer', 'integer', 'integer', 'integer']},
  {label: '-0', value: -0, verdicts: ['ok', 'ok', 'ok', 'ok', 'ok', 'ok', 'ok', 'ok']},
  {label: 'large float', value: 123456789.125, verdicts: ['integer', 'ok', 'integer', 'integer', 'integer', 'integer', 'integer', 'integer']},
];

const BIGINT_BOUNDS: Record<BigintFormatName, {min: bigint; max: bigint}> = {
  int64: {min: -(2n ** 63n), max: 2n ** 63n - 1n},
  uint64: {min: 0n, max: 2n ** 64n - 1n},
};

interface BigintSample {
  value: bigint;
  int64: Verdict;
  uint64: Verdict;
}

const POSITIVE_BIGINTS: readonly BigintSample[] = [
  {value: 2n ** 53n - 1n, int64: 'ok', uint64: 'ok'},
  {value: 2n ** 53n, int64: 'ok', uint64: 'ok'},
  {value: 2n ** 53n + 1n, int64: 'ok', uint64: 'ok'},
  {value: 2n ** 63n - 1n, int64: 'ok', uint64: 'ok'},
  {value: 2n ** 63n, int64: 'max', uint64: 'ok'},
  {value: 2n ** 64n, int64: 'max', uint64: 'max'},
  {value: 123456789012345678901234567890n, int64: 'max', uint64: 'max'},
];

const NEGATIVE_BIGINTS: readonly BigintSample[] = [
  {value: -(2n ** 53n - 1n), int64: 'ok', uint64: 'min'},
  {value: -(2n ** 53n), int64: 'ok', uint64: 'min'},
  {value: -(2n ** 53n + 1n), int64: 'ok', uint64: 'min'},
  {value: -(2n ** 63n - 1n), int64: 'ok', uint64: 'min'},
  {value: -(2n ** 63n), int64: 'ok', uint64: 'min'},
  {value: -(2n ** 64n), int64: 'min', uint64: 'min'},
  {value: -123456789012345678901234567890n, int64: 'min', uint64: 'min'},
];

const BIGINT_SAMPLES: readonly BigintSample[] = [...POSITIVE_BIGINTS, ...NEGATIVE_BIGINTS];

/** Every large number sample. **/
export const LARGE_NUMBERS: readonly number[] = NUMBER_SAMPLES.map((sample) => sample.value);

/** Every large bigint sample, the negatives included. **/
export const LARGE_BIGINTS: readonly bigint[] = BIGINT_SAMPLES.map((sample) => sample.value);

export interface FormatSamples<T> {
  valid: T[];
  invalid: T[];
  /** Index-parallel to `invalid`. **/
  errors: FormatErrorExpectation[];
}

function numberError(format: NumberFormatName, verdict: Exclude<Verdict, 'ok'>): FormatErrorExpectation {
  if (verdict === 'integer') return {name: 'numberFormat', val: true, formatPathTail: 'integer'};
  return {name: 'numberFormat', val: NUMBER_BOUNDS[format][verdict], formatPathTail: verdict};
}

/** The number samples split by their verdict for one format. **/
export function largeNumberFormatSamples(format: NumberFormatName): FormatSamples<number> {
  const column = NUMBER_FORMATS.indexOf(format);
  const out: FormatSamples<number> = {valid: [], invalid: [], errors: []};
  for (const sample of NUMBER_SAMPLES) {
    const verdict = sample.verdicts[column];
    if (verdict === 'ok') {
      out.valid.push(sample.value);
    } else {
      out.invalid.push(sample.value);
      out.errors.push(numberError(format, verdict));
    }
  }
  return out;
}

/** The bigint samples split by their verdict for one format. **/
export function largeBigintFormatSamples(format: BigintFormatName): FormatSamples<bigint> {
  const out: FormatSamples<bigint> = {valid: [], invalid: [], errors: []};
  for (const sample of BIGINT_SAMPLES) {
    const verdict = sample[format];
    if (verdict === 'ok') {
      out.valid.push(sample.value);
    } else if (verdict === 'max' || verdict === 'min') {
      out.invalid.push(sample.value);
      out.errors.push({name: 'bigintFormat', val: BIGINT_BOUNDS[format][verdict], formatPathTail: verdict});
    }
  }
  return out;
}

/** Round trip test data: `base`, then one value per sample built by `wrap`. JSON writes `-0` as `0`. **/
export function withLargeNumbers<T>(
  base: readonly T[],
  wrap: (n: number) => T,
  samples: readonly number[] = LARGE_NUMBERS
): {values: T[]; deserializedValues: T[]} {
  return {
    values: [...base, ...samples.map(wrap)],
    deserializedValues: [...base, ...samples.map((n) => wrap(Object.is(n, -0) ? 0 : n))],
  };
}

/** Round trip test data: `base`, then one value per large bigint built by `wrap`. **/
export function withLargeBigints<T>(
  base: readonly T[],
  wrap: (n: bigint) => T,
  samples: readonly bigint[] = LARGE_BIGINTS
): {values: T[]} {
  return {values: [...base, ...samples.map(wrap)]};
}
