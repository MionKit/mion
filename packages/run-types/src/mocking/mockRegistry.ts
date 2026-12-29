// ONE built-in and ONE registered mock function per ReflectionKind (all string formats share one, a switch on the
// format name); the mock walker asks here before the kind-default mock.

import type {FormatAnnotation} from '../runtypes/formatAnnotation.ts';
import type {RunTypeKindValue} from '../go-generated/runTypeKind.generated.ts';
import type {MockRandom} from './mockRandom.ts';
import type {MockCall, MockOptions, UserMocks} from './mockTypes.ts';
import type {StringParams} from '../formats/string/stringFormats.ts';
import {getRTUtils} from '../runtypes/rtUtils.ts';
import {mockFromGenerator} from './generators/index.ts';
import {contextOf, refusalsOf} from './mockValues.ts';

/** Base mock value for a format-branded runtype; return `undefined` to defer to the built-in mock.
 *  The value-transform (lowercase/trim) is applied by the mock walker after this returns.
 *  Draw every value from `random`, not `Math.random`, so a custom fn stays reproducible under a `seed`.
 *  `options` is the generation's option bag, for the few formats with a mock knob (`testCreditCards`).
 *  Both are optional for backward compatibility: an existing `(annotation) => …` fn still satisfies the type. **/
export type MockFormatFn = (annotation: FormatAnnotation, random?: MockRandom, options?: MockOptions) => unknown;

const registry = new Map<number, MockFormatFn>();
const builtins = new Map<number, MockFormatFn>();

/** `MockCall.f`: one object, the same for every call without `values`. **/
export const userMocks: UserMocks = {
  format: undefined,
  rewrite,
  generator: mockWithUserGenerator,
  context: contextOf,
  ...refusalsOf(undefined),
};

/** A registered function runs before the built-in one of its kind, and defers to it by returning `undefined`. **/
export function registerMockingFunction(kind: RunTypeKindValue, fn: MockFormatFn): void {
  registry.set(kind as number, fn);
  userMocks.format = mockWithUserFormat;
}

/** The built-in format mocks call this once per kind at module load. **/
export function registerBuiltinMock(kind: RunTypeKindValue, fn: MockFormatFn): void {
  builtins.set(kind as number, fn);
}

/** The value of a node with a format, `undefined` when the kind's own mock makes it. **/
export function mockFormat(
  kind: RunTypeKindValue,
  annotation: FormatAnnotation,
  random: MockRandom,
  options: MockOptions
): unknown {
  const mocked = registry.get(kind as number)?.(annotation, random, options);
  return mocked === undefined ? builtins.get(kind as number)?.(annotation, random, options) : mocked;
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

// The params come from the node, so the generator gets the very object the walker hands it.
function mockWithUserGenerator(name: string, id: string, random: MockRandom, part?: string): string {
  const params = getRTUtils().getRunType(id)?.formatAnnotation?.params ?? {};
  return mockFromGenerator(name, (part === undefined ? params : params[part]) as StringParams, random);
}
