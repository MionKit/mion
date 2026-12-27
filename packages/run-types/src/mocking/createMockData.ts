// Public surface for the mock-value generator, kept out of `createRTFunctions.ts` so bundlers can drop the whole
// mock subtree from bundles that don't reference `createMockDataFn`.
// Mock has no per-type RT cache: the walker reads `runTypesCache` and generates values at runtime.

import {getRTUtils, runTypeIdOf} from '../runtypes/rtUtils.ts';
import {entryTupleKey, initFromTuple, isEntryTuple} from '../runtypes/entryTuple.ts';
// Registered with the mock subtree: type-only formats imports get elided, and format mocks then fail validation.
// package.json `sideEffects` must list these bare imports or a production bundler drops them.
import './mockStringFormat.ts';
import './mockNumberFormat.ts';
import './mockBigIntFormat.ts';
import type {RunType} from '../runtypes/types.ts';
import type {CompTimeHints, InjectRunTypeId} from '../index.ts';
import {mockRunType} from './mockType.ts';
import {mockRunTypeInvalid} from './mockInvalid.ts';
import {MockRandom, nativeMockRandom} from './mockRandom.ts';
import {defaultMockOptions} from './constants.mock.ts';
import type {MockOptions, MockTypeFn, RunTypeMockOptions, ResolvedMockOptions, DeepPartial} from './mockTypes.ts';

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
  // The walker returns `unknown`; only the public MockTypeFn<T> type names `DataOnly<T>`.
  return ((callOpts: DeepPartial<RunTypeMockOptions> | undefined): unknown => {
    const merged = mergeMockOptions(factoryOpts, callOpts);
    const mockOpts = merged.mock;
    // Stored on `merged` so deferred Promise resolvers share it; fresh per call so a seed repeats the same value.
    mockOpts.random = mockOpts.seed === undefined ? nativeMockRandom : new MockRandom(mockOpts.seed);
    if (mockOpts.invalid) return mockRunTypeInvalid(runType, merged, []);
    return mockRunType(runType, merged, []);
  }) as MockTypeFn<T>;
}

// An interface, not a function type: scriptc calls an inline `createMockDataFn<T>()()` statically only through one.
interface CreateMockDataFn {
  <T>(runType: RunType<T>, options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectRunTypeId<T>): MockTypeFn<T>;
  <T>(val?: T, options?: CompTimeHints<RunTypeMockOptions<T>>, id?: InjectRunTypeId<T>): MockTypeFn<T>;
}

/** Returns a mock-value generator for `T`; each call produces a fresh value that passes `validate<T>`.
 *  Options merge: call < factory < defaults. Takes a value-first schema (`createMockDataFn(rt)`) or the value/static form.
 *  Throws if the Vite plugin isn't active (no `id` injected).
 *  The build READS a literal `mock.seed` from the `CompTimeHints` slot (reproducible pattern mockSample pools) but never
 *  validates it, so a dynamic options bag stays legal and simply keeps the build-time knobs invisible. **/
export const createMockDataFn: CreateMockDataFn = createMockDataFnImpl as never;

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

/** Checks a bag and the slot bags below it, whether the mocked type reads them or not. **/
function checkProbabilities(bag: Partial<MockOptions> | undefined, seen = new Set<Partial<MockOptions>>()): void {
  // A slot list may have empty places, and a bag may hold itself.
  if (!bag || seen.has(bag)) return;
  seen.add(bag);
  checkProbability('optionalProbability', bag.optionalProbability);
  for (const probability of Object.values(bag.optionalPropertyProbability ?? {})) {
    checkProbability('optionalProbability', probability);
  }
  checkProbability('invalidLeafProbability', bag.invalidLeafProbability);
  for (const slot of [...(bag.tupleOptions ?? []), ...(bag.paramsOptions ?? [])]) checkProbabilities(slot, seen);
}

function checkProbability(name: string, probability: number | undefined): void {
  if (probability === undefined || (probability >= 0 && probability <= 1)) return;
  throw new Error(`${name} must be between 0 and 1`);
}
