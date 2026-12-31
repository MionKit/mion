// Public surface for the mock-value generator, kept out of `createRTFunctions.ts` so bundlers can drop the whole
// mock subtree from bundles that don't reference `createMockDataFn`.
// Runs the `mk` function the build made for the type; `invalid` then breaks the finished mock (breakMock.ts).

import {getRTUtils, runTypeIdOf} from '../runtypes/rtUtils.ts';
import {entryTupleKey, initFromTuple, isEntryTuple} from '../runtypes/entryTuple.ts';
import type {RunType} from '../runtypes/types.ts';
import type {CompTimeHints, InjectTypeFnArgs} from '../index.ts';
import {breakMock, wrongKind} from './breakMock.ts';
import type {MockCheck} from './breakMock.ts';
import {getFnHash} from '../fnHash.ts';
import {MockRandom, nativeMockRandom} from './mockRandom.ts';
import {checkCount, impossibleError, readValues} from './mockValues.ts';
import {DEFAULT_LEAF_PROBABILITY, defaultMockOptions} from './constants.mock.ts';
import {userMocksOf} from './mockRegistry.ts';
import type {MockFn, MockOptions, MockTypeFn, RunTypeMockOptions, ResolvedMockOptions, DeepPartial} from './mockTypes.ts';

function createMockDataFnImpl<T>(valOrSchema?: T | RunType<T>, options?: RunTypeMockOptions<T>, id?: unknown): MockTypeFn<T> {
  const injectedId = injectedIdOf(id);
  const passedId = runTypeIdOf(valOrSchema);
  const effectiveId = passedId ?? injectedId;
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
  // Through `unknown`: a direct cast is one more untyped function under scriptc.
  const generatedFn: unknown = utils.findRTForType('mk', effectiveId)?.fn;
  if (!generatedFn) throw missingMock(runType, passedId !== undefined);
  const generated = generatedFn as MockFn;
  const factoryOpts = mergeMockOptions(defaultResolvedOptions, options as DeepPartial<RunTypeMockOptions> | undefined);
  // Both answer `unknown`; only the public MockTypeFn<T> type names `DataOnly<T>`.
  return ((callOpts: DeepPartial<RunTypeMockOptions> | undefined): unknown => {
    const merged = mergeMockOptions(factoryOpts, callOpts);
    const mockOpts = merged.mock;
    // Fresh per call, so a seed repeats the same value.
    const random = mockOpts.seed === undefined ? nativeMockRandom : new MockRandom(mockOpts.seed);
    if (isImpossible(runType)) throw impossibleError(runType.kind as number);
    const mock = generated(
      {r: random, o: mockOpts, d: defaultMockOptions, f: userMocksOf(merged.part), itemLevel: 0},
      merged.part
    );
    if (!mockOpts.invalid) return mock;
    const accepts = validatorOf(effectiveId, injectedId);
    if (!accepts) return wrongKind(mock);
    return breakMock(mock, accepts, mockOpts.invalidLeafProbability ?? DEFAULT_LEAF_PROBABILITY, random);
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

/** An entry of the type alone tells how its mock is asked for: a run type passed in, or only its injected id. **/
function missingMock(runType: RunType, isPassed: boolean): Error {
  const name = typeof runType.typeName === 'string' ? runType.typeName : runType.id;
  const fix = isPassed
    ? 'Its type is only known at run time here: call `createMockDataFn` where the type is written, and pass the mock function on.'
    : "In a helper, declare `id?: InjectTypeFnArgs<T, 'mock'>`, not `InjectRunTypeId<T>`.";
  return new Error(`No mock function was compiled for type '${name}'. ${fix}`);
}

/** No value can satisfy the type, its rules included: the build marks its node. **/
function isImpossible(runType: RunType): boolean {
  if (!Array.isArray(runType.flags)) return false;
  for (const flag of runType.flags as unknown[]) if (typeof flag === 'string' && flag === 'impossible') return true;
  return false;
}

/** None for a type the build saw only as `injectedId`: a run type passed in brings no validator. **/
function validatorOf(typeId: string, injectedId?: string): MockCheck | undefined {
  const family = getFnHash('validate') + '_';
  // Through `unknown`: a direct cast is one more untyped function under scriptc.
  const validate: unknown = getRTUtils().getRT(family + typeId)?.fn;
  if (validate) return validate as MockCheck;
  if (injectedId !== undefined && injectedId !== typeId && getRTUtils().getRT(family + injectedId)) return undefined;
  throw new Error(
    "`invalid: true` needs the type's validator, which a build with `target: 'scriptc'` leaves out: run it on Node."
  );
}

/** The id the build injected: a plain id, or the runtype's entry, registered here before its key is read. **/
function injectedIdOf(id: unknown): string | undefined {
  if (typeof id === 'string') return id;
  if (!isEntryTuple(id)) return undefined;
  initFromTuple(id);
  return entryTupleKey(id);
}

const defaultResolvedOptions: ResolvedMockOptions = {mock: defaultMockOptions};

/** Shallow merge of the `mock` slot over `base`: a given pool replaces the other, and `undefined` counts as left out. **/
function mergeMockOptions(base: ResolvedMockOptions, opts: DeepPartial<RunTypeMockOptions> | undefined): ResolvedMockOptions {
  const optsMock = opts?.mock as Partial<MockOptions> | undefined;
  const mock = {...base.mock, ...optsMock};
  if (optsMock) {
    // Not a function of its own: scriptc would count one more untyped one.
    const from = base.mock as unknown as Record<string, unknown>;
    const merged = mock as unknown as Record<string, unknown>;
    for (const name of Object.keys(merged)) if (merged[name] === undefined) merged[name] = from[name];
    checkOptions(mock);
  }
  const values = opts?.values === undefined ? base.part : readValues(opts.values);
  // `{}` names nothing.
  const part = typeof values === 'object' && values !== null && Object.keys(values).length === 0 ? undefined : values;
  return {mock, part};
}

/** Checks even slot bags the type never reads. A minimum above a default maximum (not in the bag) throws only at the draw. **/
function checkOptions(mock: MockOptions): void {
  checkSlotBags([mock], new Set<MockOptions>());
}

function checkSlotBags(slots: MockOptions[] | undefined, seen: Set<MockOptions>): void {
  for (const slot of slots ?? []) {
    // A slot list may have empty places, and a bag may hold itself.
    if (!slot || seen.has(slot)) continue;
    seen.add(slot);
    checkBag(slot);
    checkSlotBags(slot.tupleOptions, seen);
    checkSlotBags(slot.paramsOptions, seen);
  }
}

function checkBag(bag: MockOptions): void {
  checkProbability('optionalProbability', bag.optionalProbability);
  for (const probability of Object.values(bag.optionalPropertyProbability ?? {})) {
    checkProbability('optionalProbability', probability);
  }
  checkProbability('invalidLeafProbability', bag.invalidLeafProbability);
  checkFinite('minNumber', bag.minNumber);
  checkFinite('maxNumber', bag.maxNumber);
  checkFinite('maxMockRecursion', bag.maxMockRecursion);
  checkFinite('seed', bag.seed);
  checkDate('minDate', bag.minDate);
  checkDate('maxDate', bag.maxDate);
  checkRange('minNumber', bag.minNumber, 'maxNumber', bag.maxNumber);
  checkRange('minDate', bag.minDate, 'maxDate', bag.maxDate);
  checkCount('stringLength', bag.stringLength);
  checkCount('maxRandomStringLength', bag.maxRandomStringLength);
  checkCount('arrayLength', bag.arrayLength);
  checkCount('maxRandomItemsLength', bag.maxRandomItemsLength);
  checkCount('enumIndex', bag.enumIndex);
  // Only a mocked union knows how many types it has.
  if (bag.unionIndex !== undefined && !Number.isFinite(bag.unionIndex))
    throw new Error('unionIndex must be between 0 and the number of types in the union.');
}

function checkFinite(name: string, value: number | undefined): void {
  if (value === undefined || Number.isFinite(value)) return;
  throw new Error(`${name} must be a finite number, got ${value}.`);
}

/** A finite timestamp can still be past the last date there is. **/
function checkDate(name: string, limit: number | Date | undefined): void {
  if (limit === undefined || !Number.isNaN(new Date(msOf(limit)).getTime())) return;
  throw new Error(`${name} must be a valid date or timestamp, got ${msOf(limit)}.`);
}

function checkProbability(name: string, probability: number | undefined): void {
  if (probability === undefined || (probability >= 0 && probability <= 1)) return;
  throw new Error(`${name} must be between 0 and 1`);
}

function checkRange(minName: string, min: number | Date | undefined, maxName: string, max: number | Date | undefined): void {
  if (min === undefined || max === undefined || !(msOf(min) > msOf(max))) return;
  throw new Error(`${minName} cannot be greater than ${maxName}`);
}

function msOf(limit: number | Date): number {
  return limit instanceof Date ? limit.getTime() : limit;
}
