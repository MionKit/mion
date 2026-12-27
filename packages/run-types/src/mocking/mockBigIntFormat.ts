// Mock for the bigint format family: called with the FormatAnnotation only when the runtype is branded, and an
// `undefined` return defers to the kind-default `mockBigInt`.
// Ports the reference BigIntRunTypeFormat._mock (bigIntFormat.runtype.ts:155-187).
// Bigint params arrive on the wire as STRINGS (tsgo's TypeToString, e.g. "9223372036854775807n").
import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import {registerBuiltinMock} from './mockRegistry.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';

const mockBigIntFormat = (annotation: FormatAnnotation, random: MockRandom = nativeMockRandom): unknown => {
  if (annotation.name !== 'bigintFormat') return undefined;
  return mockBigIntParams(annotation.params ?? {}, random);
};

registerBuiltinMock(RunTypeKind.bigint, mockBigIntFormat);

const MIN_SAFE = BigInt(Number.MIN_SAFE_INTEGER);
const MAX_SAFE = BigInt(Number.MAX_SAFE_INTEGER);

// As wide as the default range, for a one-sided bound past its other end.
const DEFAULT_WIDTH = 199998n;

function mockBigIntParams(params: Record<string, unknown>, random: MockRandom): bigint {
  const hasMin = params.min !== undefined || params.gt !== undefined;
  const hasMax = params.max !== undefined || params.lt !== undefined;
  let min = params.min !== undefined ? toBig(params.min) : -99999n;
  let max = params.max !== undefined ? toBig(params.max) : 99999n;

  const above = params.gt !== undefined ? toBig(params.gt) + 1n : min;
  if (params.min === undefined || above > min) min = above;
  const below = params.lt !== undefined ? toBig(params.lt) - 1n : max;
  if (params.max === undefined || below < max) max = below;

  if (min > max) {
    if (!hasMax) max = min + DEFAULT_WIDTH;
    else if (!hasMin) min = max - DEFAULT_WIDTH;
  }

  const result = drawBetween(min, max, random);

  if (params.multipleOf !== undefined) {
    const multipleOf = toBig(params.multipleOf);
    const snapped = (result / multipleOf) * multipleOf;
    // Snapping can leave the bounds.
    const isInside = (value: bigint): boolean => (!hasMin || value >= min) && (!hasMax || value <= max);
    if (isInside(snapped)) return snapped;
    return [snapped + multipleOf, snapped - multipleOf].find(isInside) ?? snapped;
  }
  return result;
}

// One draw either way, spread over the whole range.
function drawBetween(min: bigint, max: bigint, random: MockRandom): bigint {
  if (min >= MIN_SAFE && max <= MAX_SAFE) return BigInt(random.int(Number(min), Number(max)));
  const fraction = BigInt(Math.floor(random.float() * 2 ** 53));
  return min > max ? min : min + (fraction * (max - min + 1n)) / 2n ** 53n;
}

// toBig coerces a wire param to a bigint: the string wire form has its trailing `n` stripped, a meta object is unwrapped.
function toBig(value: unknown): bigint {
  if (typeof value === 'bigint') return value;
  if (typeof value === 'number') return BigInt(Math.trunc(value));
  if (value !== null && typeof value === 'object' && 'val' in value) return toBig((value as {val: unknown}).val);
  return BigInt(String(value).replace(/n$/, ''));
}
