// The mock functions an app registers, ONE per ReflectionKind: all string formats share one, a switch on the format name.
// A generated mock asks here before it draws a value with a format.

import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockCall, MockOptions, UserMocks} from './mockTypes.ts';
import type {StringParams} from '../formats/string/stringFormats.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockFromGenerator} from './generators/index.ts';
import {contextOf, refusalsOf} from './mockValues.ts';

/** Base mock value for a format-branded runtype; return `undefined` to defer to the built-in mock.
 *  The value-transform (lowercase/trim) is applied after this returns.
 *  Draw every value from `random`, not `Math.random`, so a custom fn stays reproducible under a `seed`.
 *  `options` is the generation's option bag, for the few formats with a mock knob (`testCreditCards`).
 *  Both are optional for backward compatibility: an existing `(annotation) => …` fn still satisfies the type. **/
export type MockFormatFn = (annotation: FormatAnnotation, random?: MockRandom, options?: MockOptions) => unknown;

const registry = new Map<number, MockFormatFn>();

/** `MockCall.f`: one object, the same for every call without `values`. **/
export const userMocks: UserMocks = {
  format: undefined,
  rewrite,
  generator: mockWithUserGenerator,
  context: contextOf,
  ...refusalsOf(undefined),
};

/** The function answers for every format of its kind, and leaves a value to the format's own draw by returning `undefined`. **/
export function registerMockingFunction(kind: RunTypeKindValue, fn: MockFormatFn): void {
  registry.set(kind as number, fn);
  userMocks.format = mockWithUserFormat;
}

/** The functions of one call, which name what they refuse by its place in `values`. **/
export function userMocksOf(values: unknown): UserMocks {
  return values === undefined ? userMocks : {...userMocks, ...refusalsOf(values)};
}

function mockWithUserFormat<T>(call: MockCall, id: string): T | undefined {
  const runType = getRTUtils().getRunType(id);
  if (!runType?.formatAnnotation) return undefined;
  return registry.get(runType.kind as number)?.(runType.formatAnnotation, call.r, call.o) as T | undefined;
}

// The 3-char hash in a compiled key folds the binary version, so the lookup goes by the Go family tag, never by a key.
const FORMAT_TRANSFORM_FAMILY = 'fmt';

function rewrite<T>(value: T, id: string): T {
  const entry = getRTUtils().findRTForType(FORMAT_TRANSFORM_FAMILY, id);
  if (!entry || entry.isNoop || !entry.fn) return value;
  const fn: unknown = entry.fn;
  return (fn as (value: unknown) => unknown)(value) as T;
}

// The params come from the node, so the generator gets the whole object, params the build does not know included.
function mockWithUserGenerator(name: string, id: string, random: MockRandom, part?: string): string {
  const params = getRTUtils().getRunType(id)?.formatAnnotation?.params ?? {};
  return mockFromGenerator(name, (part === undefined ? params : params[part]) as StringParams, random);
}
