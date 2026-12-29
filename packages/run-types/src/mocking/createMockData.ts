// Public surface for the mock-value generator, kept out of `createRTFunctions.ts` so bundlers can drop the whole
// mock subtree from bundles that don't reference `createMockDataFn`.
// A type with an `mk` entry runs its generated function; the walker (mockType.ts) mocks the rest, and any call with a hook.
// `invalid` breaks the finished mock (breakMock.ts), whichever made it.

import {getRTUtils, runTypeIdOf} from '../runtypes/rtUtils.ts';
import {entryTupleKey, initFromTuple, isEntryTuple} from '../runtypes/entryTuple.ts';
// Registered with the mock subtree: type-only formats imports get elided, and format mocks then fail validation.
// package.json `sideEffects` must list these bare imports or a production bundler drops them.
import './mockStringFormat.ts';
import './mockNumberFormat.ts';
import './mockBigIntFormat.ts';
import type {RunType} from '../runtypes/types.ts';
import type {CompTimeHints, InjectTypeFnArgs} from '../index.ts';
import {mockRunType} from './mockType.ts';
import {breakMock, wrongKind} from './breakMock.ts';
import type {MockCheck} from './breakMock.ts';
import {getFnHash} from '../fnHash.ts';
import {MockRandom, nativeMockRandom} from './mockRandom.ts';
import {DEFAULT_LEAF_PROBABILITY, defaultMockOptions} from './constants.mock.ts';
import {userMocks} from './mockRegistry.ts';
import type {
  GeneratedMockFn,
  MockOptions,
  MockTypeFn,
  RunTypeMockOptions,
  ResolvedMockOptions,
  DeepPartial,
} from './mockTypes.ts';

function createMockDataFnImpl<T>(valOrSchema?: T | RunType<T>, options?: RunTypeMockOptions<T>, id?: unknown): MockTypeFn<T> {
  const injectedId = injectedIdOf(id);
  const effectiveId = runTypeIdOf(valOrSchema) ?? injectedId;
  if (effectiveId === undefined) {
    throw new Error(
      'createMockDataFn(): no id injected. @mionjs/devtools must be active for createMockDataFn to resolve the runtype graph.'
    );
  }
  const utils = getRTUtils();
  const runType = utils.getRunType(effectiveId);
  if (!runType) {
    throw new Error(
      `createMockDataFn(): no RunType entry for "${effectiveId}" in rtUtils. The build pipeline didn't emit a cache entry for that runtype.`
    );
  }
  const factoryOpts = mergeMockOptions(defaultResolvedOptions, options as DeepPartial<RunTypeMockOptions> | undefined);
  // Through `unknown`: a direct cast is one more untyped function under scriptc.
  const generatedFn: unknown = utils.findRTForType('mk', effectiveId)?.fn;
  const generated = generatedFn as GeneratedMockFn | undefined;
  // Both answer `unknown`; only the public MockTypeFn<T> type names `DataOnly<T>`.
  return ((callOpts: DeepPartial<RunTypeMockOptions> | undefined): unknown => {
    const merged = mergeMockOptions(factoryOpts, callOpts);
    const mockOpts = merged.mock;
    // Stored on `merged` so deferred Promise resolvers share it; fresh per call so a seed repeats the same value.
    mockOpts.random = mockOpts.seed === undefined ? nativeMockRandom : new MockRandom(mockOpts.seed);
    const mock =
      generated && !merged.hook
        ? generated({r: mockOpts.random, o: mockOpts, d: defaultMockOptions, f: userMocks, itemLevel: 0})
        : mockRunType(runType, merged, []);
    if (!mockOpts.invalid) return mock;
    const accepts = validatorOf(effectiveId);
    if (!accepts) return wrongKind(mock);
    return breakMock(mock, accepts, mockOpts.invalidLeafProbability ?? DEFAULT_LEAF_PROBABILITY, mockOpts.random);
  }) as MockTypeFn<T>;
}

// An interface, not a function type: scriptc calls an inline `createMockDataFn<T>()()` statically only through one.
interface CreateMockDataFn {
  <T>(runType: RunType<T>, options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectTypeFnArgs<T, 'mock'>): MockTypeFn<T>;
  <T>(val?: T, options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectTypeFnArgs<T, 'mock'>): MockTypeFn<T>;
}

/** Returns a mock-value generator for `T`; each call produces a fresh value that passes `validate<T>`.
 *  Options merge: call < factory < defaults. Takes a value-first schema (`createMockDataFn(rt)`) or the value/static form.
 *  Throws if the Vite plugin isn't active (no `id` injected).
 *  The build READS a literal `mock.seed` from the `CompTimeHints` slot (reproducible pattern mockSample pools) but never
 *  validates it, so a dynamic options bag stays legal and simply keeps the build-time knobs invisible. **/
export const createMockDataFn: CreateMockDataFn = createMockDataFnImpl as never;

/** None for a type that is never data (a symbol, a function, a promise), whose validator throws when it is built, and in a
 *  build for scriptc that validates the type nowhere. **/
function validatorOf(typeId: string): MockCheck | undefined {
  try {
    // Through `unknown`: a direct cast is one more untyped function under scriptc.
    const validate: unknown = getRTUtils().getRT(getFnHash('validate') + '_' + typeId)?.fn;
    return validate as MockCheck | undefined;
  } catch {
    return undefined;
  }
}

/** The id the build injected: a plain id, or the runtype's entry, registered here before its key is read. **/
function injectedIdOf(id: unknown): string | undefined {
  if (typeof id === 'string') return id;
  if (!isEntryTuple(id)) return undefined;
  initFromTuple(id);
  return entryTupleKey(id);
}

const defaultResolvedOptions: ResolvedMockOptions = {mock: defaultMockOptions};

/** Shallow merge of the `mock` slot over `base`, so nested pool arrays are replaced when supplied, never merged.
 *  A `hook` seeds `hookCursor` from its `root`. **/
function mergeMockOptions(base: ResolvedMockOptions, opts: DeepPartial<RunTypeMockOptions> | undefined): ResolvedMockOptions {
  const optsMock = opts?.mock as Partial<MockOptions> | undefined;
  checkProbabilities(optsMock);
  const result: ResolvedMockOptions = {mock: {...base.mock, ...optsMock}};
  const hook = opts?.hook ?? base.hook;
  if (hook !== undefined) {
    result.hook = hook;
    result.hookCursor = hook.root;
  }
  return result;
}

/** Checks the slot bags too, whether the mocked type reads them or not. **/
function checkProbabilities(mock: Partial<MockOptions> | undefined): void {
  if (!mock) return;
  checkOwnProbabilities(mock.optionalProbability, mock.optionalPropertyProbability, mock.invalidLeafProbability);
  const seen = new Set<MockOptions>();
  checkSlotBags(mock.tupleOptions, seen);
  checkSlotBags(mock.paramsOptions, seen);
}

function checkSlotBags(slots: MockOptions[] | undefined, seen: Set<MockOptions>): void {
  for (const slot of slots ?? []) {
    // A slot list may have empty places, and a bag may hold itself.
    if (!slot || seen.has(slot)) continue;
    seen.add(slot);
    checkOwnProbabilities(slot.optionalProbability, slot.optionalPropertyProbability, slot.invalidLeafProbability);
    checkSlotBags(slot.tupleOptions, seen);
    checkSlotBags(slot.paramsOptions, seen);
  }
}

function checkOwnProbabilities(
  optional: number | undefined,
  byName: MockOptions['optionalPropertyProbability'],
  invalidLeaf: number | undefined
): void {
  checkProbability('optionalProbability', optional);
  for (const probability of Object.values(byName ?? {})) checkProbability('optionalProbability', probability);
  checkProbability('invalidLeafProbability', invalidLeaf);
}

function checkProbability(name: string, probability: number | undefined): void {
  if (probability === undefined || (probability >= 0 && probability <= 1)) return;
  throw new Error(`${name} must be between 0 and 1`);
}
