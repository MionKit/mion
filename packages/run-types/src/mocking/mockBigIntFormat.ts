// Mock for the bigint format family: called with the FormatAnnotation only when the runtype is branded, and an
// `undefined` return defers to the kind-default `mockBigInt`.
// Ports the reference BigIntRunTypeFormat._mock (bigIntFormat.runtype.ts:155-187).
// Bigint params arrive on the wire as STRINGS (tsgo's TypeToString, e.g. "9223372036854775807n").
import {RunTypeKind} from '../go-generated/runTypeKind.generated.ts';
import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import {registerBuiltinMock} from './mockRegistry.ts';
import {nativeMockRandom} from './mockRandom.ts';
import type {MockRandom} from './mockRandom.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockBigintMultiple, mockBigintRange} from './mockFormatDraws-pure-fns.ts';
import type {BigintMultiple, BigintRangeDraw} from './mockFormatDraws-pure-fns.ts';

const mockBigIntFormat = (annotation: FormatAnnotation, random: MockRandom = nativeMockRandom): unknown => {
  if (annotation.name !== 'bigintFormat') return undefined;
  return mockBigIntParams(annotation.params ?? {}, random);
};

registerBuiltinMock(RunTypeKind.bigint, mockBigIntFormat);

// As wide as the default range, for a one-sided bound past its other end.
const DEFAULT_WIDTH = 199998n;

function mockBigIntParams(params: Record<string, unknown>, random: MockRandom): bigint {
  const hasMin = params.min !== undefined || params.gt !== undefined;
  const hasMax = params.max !== undefined || params.lt !== undefined;
  let min = params.min !== undefined ? toBig(params.min) : -99999n;
  let max = params.max !== undefined ? toBig(params.max) : 99999n;

  if (params.gt !== undefined && (params.min === undefined || toBig(params.gt) >= min)) min = toBig(params.gt) + 1n;
  if (params.lt !== undefined && (params.max === undefined || toBig(params.lt) <= max)) max = toBig(params.lt) - 1n;

  if (min > max) {
    if (!hasMax) max = min + DEFAULT_WIDTH;
    else if (!hasMin) min = max - DEFAULT_WIDTH;
  }

  const drawn = (getRTUtils().getPureFn(mockBigintRange) as BigintRangeDraw)(random, min, max);
  if (params.multipleOf === undefined) return drawn;
  const multiple = getRTUtils().getPureFn(mockBigintMultiple) as BigintMultiple;
  return multiple(drawn, toBig(params.multipleOf), hasMin ? min : undefined, hasMax ? max : undefined);
}

// toBig coerces a wire param to a bigint: the string wire form has its trailing `n` stripped, a meta object is unwrapped.
function toBig(value: unknown): bigint {
  if (typeof value === 'bigint') return value;
  if (typeof value === 'number') return BigInt(Math.trunc(value));
  if (value !== null && typeof value === 'object' && 'val' in value) return toBig((value as {val: unknown}).val);
  return BigInt(String(value).replace(/n$/, ''));
}
