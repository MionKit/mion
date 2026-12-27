// Mock for the number format family: the walker calls it with the FormatAnnotation only when the runtype is
// branded, and an `undefined` return defers to the kind-default `mockNumber`.
// Ports the reference NumberRunTypeFormat._mock (numberFormat.runtype.ts:193-232).
import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import {registerBuiltinMock} from './mockRegistry.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import type {NumberParams} from '../formats/numberFormats.ts';
import {isMultipleOf} from './isMultipleOf.ts';

const mockNumberFormat = (annotation: FormatAnnotation, random: MockRandom = nativeMockRandom): unknown => {
  if (annotation.name !== 'numberFormat') return undefined;
  // isCurrency is presentation metadata, so a Currency mock is the same constraint-respecting draw.
  return mockNumberParams((annotation.params ?? {}) as NumberParams, random);
};

registerBuiltinMock(RunTypeKind.number, mockNumberFormat);

// Returns a number satisfying every constraint, so the mock round-trips through validate; mirrors the reference _mock.
function mockNumberParams(params: NumberParams, random: MockRandom): number {
  let min = params.min !== undefined ? numVal(params.min) : -99999;
  let max = params.max !== undefined ? numVal(params.max) : 99999;

  if (params.gt !== undefined) {
    const epsilon = params.float ? 0.01 : 1;
    min = Math.max(min, numVal(params.gt) + epsilon);
  }
  if (params.lt !== undefined) {
    const epsilon = params.float ? 0.01 : 1;
    max = Math.min(max, numVal(params.lt) - epsilon);
  }

  if (params.integer) {
    min = Math.ceil(min);
    max = Math.floor(max);
  }
  if (min > max && params.multipleOf === undefined) ({min, max} = uncrossRange(min, max, params));
  let result = params.integer ? random.int(min, max) : min + random.float() * (max - min);

  if (params.multipleOf !== undefined) {
    const tolerance = params.multipleOfTolerance !== undefined ? numVal(params.multipleOfTolerance) : undefined;
    result = multipleInBounds(result, params, numVal(params.multipleOf), tolerance);
  }
  return result;
}

// As wide as the default range, for a bound past its other end.
const DEFAULT_WIDTH = 199998;

// Crossed edges alone are not wrong: `{gt: 5; lt: 6}` draws from 6 down to 5, all valid, and a right mock must not move.
// Only a span that leaves the limits is replaced, by the one between them. No value fits: it stays as it was.
function uncrossRange(min: number, max: number, params: NumberParams): {min: number; max: number} {
  const {integer} = params;
  const from = limitOr(params.min, -Infinity);
  const above = limitOr(params.gt, -Infinity);
  const to = limitOr(params.max, Infinity);
  const below = limitOr(params.lt, Infinity);
  let low = integer ? Math.max(Math.ceil(from), Math.floor(above) + 1) : Math.max(from, above);
  let high = integer ? Math.min(Math.floor(to), Math.ceil(below) - 1) : Math.min(to, below);
  // `random.int` never reaches max when the edges are crossed.
  if ((integer ? max + 1 : max) >= low && min <= high) return {min, max};
  // The bound itself as width: next to 1e22 the default one is lost in rounding.
  if (high === Infinity) high = Math.min(low + Math.max(DEFAULT_WIDTH, Math.abs(low)), Number.MAX_VALUE);
  else if (low === -Infinity) low = Math.max(high - Math.max(DEFAULT_WIDTH, Math.abs(high)), -Number.MAX_VALUE);
  if (low > high) return {min, max};
  // 1% in from each edge, so an exclusive one is never drawn.
  const inset = integer ? 0 : (high - low) / 100;
  return {min: low + inset, max: high - inset};
}

// A fractional divisor does not multiply back exactly (`75 * 0.0001` is 0.007500000000000001); 15 digits clear it.
// isMultipleOf is the validator's rule, the walk down covers a divisor one rounding misses, 0 is a multiple of all.
function snapToMultiple(value: number, multipleOf: number, tolerance: number | undefined): number {
  const quotient = Math.floor(value / multipleOf);
  if (Number.isInteger(multipleOf)) return quotient * multipleOf;
  for (let step = 0; step < 4; step++) {
    const candidate = Number(((quotient - step) * multipleOf).toPrecision(15));
    if (isMultipleOf(candidate, multipleOf, tolerance)) return candidate;
  }
  return 0;
}

// Snapping can leave the bounds.
function multipleInBounds(value: number, params: NumberParams, multipleOf: number, tolerance: number | undefined): number {
  const snapped = snapToMultiple(value, multipleOf, tolerance);
  const min = limitOr(params.min, -Infinity);
  const gt = limitOr(params.gt, -Infinity);
  const max = limitOr(params.max, Infinity);
  const lt = limitOr(params.lt, Infinity);
  const isInside = (candidate: number): boolean => candidate >= min && candidate > gt && candidate <= max && candidate < lt;
  if (isInside(snapped)) return snapped;
  const isWhole = Number.isInteger(multipleOf);
  const nearest = (start: number, direction: 1 | -1): number | undefined => {
    for (let step = 0; step < 4; step++) {
      const product = (start + step * direction) * multipleOf;
      // `+ 0` turns -0 into 0.
      const candidate = (isWhole ? product : Number(product.toPrecision(15))) + 0;
      if (isInside(candidate) && isMultipleOf(candidate, multipleOf, tolerance)) return candidate;
    }
    return undefined;
  };
  return (
    nearest(Math.floor(Math.max(min, gt) / multipleOf), 1) ?? nearest(Math.ceil(Math.min(max, lt) / multipleOf), -1) ?? snapped
  );
}

function limitOr(param: unknown, open: number): number {
  return param === undefined ? open : numVal(param);
}

// numVal unwraps the `{val, …}` paramVal form: NumberParams is plain `number`, but the wire may carry a meta object.
function numVal(value: unknown): number {
  if (typeof value === 'number') return value;
  if (value !== null && typeof value === 'object' && 'val' in value) return numVal((value as {val: unknown}).val);
  return Number(value);
}
