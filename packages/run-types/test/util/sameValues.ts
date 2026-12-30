// Proves a generated mock function and the mock walker give the same values from the same draws.

import type {RunType} from '../../src/runtypes/types.ts';
import type {GeneratedMockFn, MockOptions} from '../../src/mocking/mockTypes.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {userMocksOf} from '../../src/mocking/mockRegistry.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {isTemporalInstance} from './equalsHelpers.ts';

interface SameValuesReport {
  title: string;
  /** False when the type has no generated mock: nothing was compared. */
  generated: boolean;
  seeds: number;
  calls: number;
  draws: number;
  /** The calls where both sides threw, and those where the mock or a promise of it passed the depth limit. */
  throws: number;
  pastLimit: number;
  /** The calls where a promise of the mock rejected. */
  rejects: number;
  /** The first difference no allowed entry matches. */
  difference?: string;
  line: string;
}

interface SameValuesInput {
  title: string;
  seeds: readonly number[];
  /** Calls in a row on one random source, so state a call leaves behind shows in the next. */
  calls?: number;
  options?: Partial<MockOptions>;
  /** The user's own `values`, for both sides. */
  values?: unknown;
}

interface AllowedDifference {
  /** The kinds of type it is about. */
  about: string;
  reason: string;
  matches: (title: string, difference: string) => boolean;
}

/** Differences the owner accepted. */
const ALLOWED_DIFFERENCES: AllowedDifference[] = [];

const usedAllowances = new Set<AllowedDifference>();

/** Allowed differences no comparison of this test file matched: they no longer exist, so the entry must go. */
export function staleAllowedDifferences(allowed: readonly AllowedDifference[] = ALLOWED_DIFFERENCES): AllowedDifference[] {
  return allowed.filter((entry) => !usedAllowances.has(entry));
}

/** A seeded source whose every draw is logged: seeded, all of MockRandom goes through `float`. */
export class RecordingRandom extends MockRandom {
  readonly log: number[] = [];

  override float(): number {
    const drawn = super.float();
    this.log.push(drawn);
    return drawn;
  }
}

export type MockSide = (random: MockRandom, options: MockOptions) => unknown;

/** Compares the walker with the type's `mk` function, called directly: whether createMockDataFn picks it is not checked. */
export async function checkSameValues(runType: RunType, input: SameValuesInput): Promise<SameValuesReport> {
  // Through `unknown`: scriptc cannot cast the entry's function type to this one directly.
  const generatedFn: unknown = getRTUtils().findRTForType('mk', runType.id)?.fn;
  const fn = generatedFn as GeneratedMockFn | undefined;
  if (!fn) {
    const {title} = input;
    return {
      title,
      generated: false,
      seeds: 0,
      calls: 0,
      draws: 0,
      throws: 0,
      rejects: 0,
      pastLimit: 0,
      line: `walk  ${title}: no generated mock`,
    };
  }
  const walker: MockSide = (random, mock) =>
    mockRunType(runType, {mock: {...mock, random}, part: input.values, path: 'values'}, []);
  const generated: MockSide = (random, mock) =>
    fn({r: random, o: {...mock, random}, d: defaultMockOptions, f: userMocksOf(input.values), itemLevel: 0}, input.values);
  return compareSides(walker, generated, input);
}

export async function compareSides(
  walker: MockSide,
  generated: MockSide,
  {title, seeds, calls = 5, options}: SameValuesInput,
  allowed: readonly AllowedDifference[] = ALLOWED_DIFFERENCES
): Promise<SameValuesReport> {
  let draws = 0;
  let throws = 0;
  let rejects = 0;
  let pastLimit = 0;
  for (const seed of seeds) {
    let walkerRandom = new RecordingRandom(seed);
    let generatedRandom = new RecordingRandom(seed);
    for (let call = 1; call <= calls; call++) {
      const drawsBefore = walkerRandom.log.length;
      const expected = await outcome(walker, walkerRandom, {...defaultMockOptions, ...options});
      const actual = await outcome(generated, generatedRandom, {...defaultMockOptions, ...options});
      if (hasRejected(expected)) {
        rejects++;
        // The delayed promises beside the one that failed still draw, in the same order on both sides.
        await new Promise((resolve) => setTimeout(resolve, ORPHAN_WAIT_MS));
      }
      const found = differenceOf(expected, actual) ?? drawDifference(walkerRandom.log, generatedRandom.log, drawsBefore);
      draws += walkerRandom.log.length - drawsBefore;
      if ('thrown' in expected) throws++;
      if (isPastLimit(expected)) pastLimit++;
      if (!found) {
        // The delayed promises of a mock that failed still draw, at no fixed time.
        if ('thrown' in expected || hasRejected(expected))
          [walkerRandom, generatedRandom] = [0, 0].map(() => new RecordingRandom(seed + call));
        continue;
      }
      const allowance = allowed.find((entry) => entry.matches(title, found));
      if (allowance) {
        usedAllowances.add(allowance);
        // The sources may be out of step now.
        break;
      }
      const difference = `seed ${seed}, call ${call}, ${found}`;
      return {
        title,
        generated: true,
        seeds: seeds.length,
        calls,
        draws,
        throws,
        rejects,
        pastLimit,
        difference,
        line: `DIFF  ${title}: ${difference}`,
      };
    }
  }
  const line = `same  ${title}: ${seeds.length} seeds x ${calls} calls, ${draws} draws`;
  return {title, generated: true, seeds: seeds.length, calls, draws, throws, rejects, pastLimit, line};
}

const ORPHANS = [
  'Mock is disabled for non-serializable types.',
  'Cannot mock never type.',
  'maxMockRecursion',
  'Cannot mock a structural format',
  'Cannot mock a uniqueItems',
];

/** A mock that throws leaves delayed promises nobody can catch. Vitest reports none while this listens. */
export function ignoreOrphanRejections(): void {
  process.on('unhandledRejection', (reason) => {
    if (!(reason instanceof Error && ORPHANS.some((text) => reason.message.includes(text)))) throw reason;
  });
}

type Outcome = {value: unknown; settled: Settled} | {thrown: string};

const ORPHAN_WAIT_MS = 5;

function hasRejected(side: Outcome): boolean {
  return 'settled' in side && [...side.settled.values()].some(({end}) => end === 'rejects with');
}

function isPastLimit(side: Outcome): boolean {
  const failures = 'thrown' in side ? [side.thrown] : [...side.settled.values()].map(({result}) => result);
  return failures.some((failure) => {
    const message = failure instanceof Error ? failure.message : failure;
    return typeof message === 'string' && message.includes('maxMockRecursion');
  });
}

/** How each promise of a value ended, and as which one. */
type Settled = Map<object, {position: number; end: 'resolves to' | 'rejects with'; result: unknown}>;

async function outcome(side: MockSide, random: MockRandom, options: MockOptions): Promise<Outcome> {
  try {
    const value = side(random, options);
    return {value, settled: await settledPromises(value)};
  } catch (error) {
    return {thrown: error instanceof Error ? error.message : String(error)};
  }
}

/** Waits for every promise in value, and in what those settle with. */
async function settledPromises(value: unknown): Promise<Settled> {
  const settled: Settled = new Map();
  const seen = new Set<object>();
  const waits: Promise<void>[] = [];
  const visit = (node: unknown): void => {
    if (typeof node !== 'object' || node === null || seen.has(node)) return;
    seen.add(node);
    if (node instanceof Promise) {
      const end = (how: 'resolves to' | 'rejects with') => (result: unknown) => {
        settled.set(node, {position: settled.size, end: how, result});
        visit(result);
      };
      waits.push(node.then(end('resolves to'), end('rejects with')));
    } else if (node instanceof Map || node instanceof Set) {
      for (const entry of node instanceof Map ? [...node].flat() : node) visit(entry);
    } else if (!ArrayBuffer.isView(node)) {
      for (const key of Reflect.ownKeys(node)) visit(Reflect.get(node, key));
    }
  };
  visit(value);
  for (let i = 0; i < waits.length; i++) await waits[i];
  return settled;
}

function differenceOf(expected: Outcome, actual: Outcome): string | undefined {
  if ('thrown' in expected || 'thrown' in actual) {
    const [walker, generated] = [expected, actual].map((side) =>
      'thrown' in side ? `throw ${show(side.thrown)}` : show(side.value)
    );
    const same = 'thrown' in expected && 'thrown' in actual && expected.thrown === actual.thrown;
    return same ? undefined : `at $: walker ${walker}, generated ${generated}`;
  }
  const settled: Settled = new Map([...expected.settled, ...actual.settled]);
  return valueDifference(expected.value, actual.value, '$', {partners: new Map(), taken: new Set(), settled});
}

function drawDifference(walker: readonly number[], generated: readonly number[], from: number): string | undefined {
  for (let i = from; i < Math.max(walker.length, generated.length); i++) {
    if (walker[i] === generated[i]) continue;
    return `draw ${i + 1}: walker ${walker[i] ?? 'none'}, generated ${generated[i] ?? 'none'} (values equal)`;
  }
  return undefined;
}

/** The objects already met; `taken` holds the generated ones. */
interface SeenPairs {
  partners: Map<object, object>;
  taken: Set<object>;
  settled: Settled;
}

/** The first difference between two values, strict: key order, holes, `-0`, shared references and cycles count. */
function valueDifference(walker: unknown, generated: unknown, at: string, seen: SeenPairs): string | undefined {
  const differs = () => `at ${at}: walker ${show(walker)}, generated ${show(generated)}`;
  if (typeof walker === 'symbol' && typeof generated === 'symbol') {
    return walker.description === generated.description ? undefined : differs();
  }
  if (typeof walker !== 'object' || typeof generated !== 'object' || walker === null || generated === null) {
    // One function or symbol from the options' pools is the same value on both sides.
    if (Object.is(walker, generated)) return undefined;
    if (typeof walker === 'function' && typeof generated === 'function') {
      if (!isEmptyFunction(walker) || !isEmptyFunction(generated)) return `at ${at}: cannot compare two functions`;
      return walker.name === generated.name
        ? undefined
        : `at ${at}: walker function "${walker.name}", generated "${generated.name}"`;
    }
    return differs();
  }
  const partner = seen.partners.get(walker);
  if (partner) return partner === generated ? undefined : `at ${at}: walker and generated share references differently`;
  if (seen.taken.has(generated)) return `at ${at}: walker and generated share references differently`;
  seen.partners.set(walker, generated);
  seen.taken.add(generated);
  if (walker === generated) return undefined;
  if (walker.constructor !== generated.constructor) return differs();
  if (walker instanceof Date && generated instanceof Date) {
    if (!Object.is(walker.getTime(), generated.getTime())) return differs();
  } else if (walker instanceof Map && generated instanceof Map) {
    const entries = valueDifference([...walker].flat(), [...generated].flat(), `${at}<entries>`, seen);
    if (entries) return entries;
  } else if (walker instanceof Set && generated instanceof Set) {
    const entries = valueDifference([...walker], [...generated], `${at}<entries>`, seen);
    if (entries) return entries;
  } else if (Array.isArray(walker) && Array.isArray(generated)) {
    if (walker.length !== generated.length) return `at ${at}.length: walker ${walker.length}, generated ${generated.length}`;
  } else if (walker instanceof Promise && generated instanceof Promise) {
    const [first, second] = [seen.settled.get(walker), seen.settled.get(generated)];
    if (!first || !second) return `at ${at}: a promise nobody waited for`;
    if (first.position !== second.position) {
      return `at ${at}: walker settles as number ${first.position + 1}, generated as number ${second.position + 1}`;
    }
    if (first.end !== second.end) {
      return `at ${at}: walker ${first.end} ${show(first.result)}, generated ${second.end} ${show(second.result)}`;
    }
    const result = valueDifference(first.result, second.result, `${at}<settled>`, seen);
    if (result) return result;
  } else if (textOfBuiltin(walker) !== undefined) {
    if (textOfBuiltin(walker) !== textOfBuiltin(generated)) return differs();
  } else if (bytesOf(walker)) {
    if (String(bytesOf(walker)) !== String(bytesOf(generated))) return differs();
  } else if (walker instanceof Error) {
    if (String(walker) !== String(generated)) return differs();
  } else if (Object.prototype.toString.call(walker) !== '[object Object]') {
    return `at ${at}: cannot compare two ${Object.prototype.toString.call(walker)}`;
  }
  return keysDifference(walker, generated, at, seen) ?? gettersDifference(walker, generated, at, seen);
}

/** The text that holds all of the value; the constructors are compared before. */
function textOfBuiltin(value: object): string | undefined {
  if (value instanceof RegExp || value instanceof URL) return String(value);
  return isTemporalInstance(value) ? String(value) : undefined;
}

function bytesOf(value: object): Uint8Array | undefined {
  if (ArrayBuffer.isView(value)) return new Uint8Array(value.buffer, value.byteOffset, value.byteLength);
  const isBuffer = value instanceof ArrayBuffer || value instanceof SharedArrayBuffer;
  return isBuffer ? new Uint8Array(value) : undefined;
}

/** A class instance: a `#private` value shows only through its getters. */
function gettersDifference(walker: object, generated: object, at: string, seen: SeenPairs): string | undefined {
  if (Object.prototype.toString.call(walker) !== '[object Object]') return undefined;
  for (let proto = Object.getPrototypeOf(walker); proto && proto !== Object.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const [name, {get}] of Object.entries(Object.getOwnPropertyDescriptors(proto))) {
      if (!get) continue;
      const found = valueDifference(get.call(walker), get.call(generated), `${at}.${name}`, seen);
      if (found) return found;
    }
  }
  return undefined;
}

/** The shape of every mocked method or function. */
function isEmptyFunction(fn: Function): boolean {
  return fn.length === 0 && fn() === undefined;
}

function keysDifference(walker: object, generated: object, at: string, seen: SeenPairs): string | undefined {
  const walkerKeys = Reflect.ownKeys(walker);
  const generatedKeys = Reflect.ownKeys(generated);
  // One by one: joined names lose where a key ends, and a symbol from a string.
  const sameKey = (key: PropertyKey, i: number) =>
    typeof key === typeof generatedKeys[i] && String(key) === String(generatedKeys[i]);
  if (walkerKeys.length !== generatedKeys.length || !walkerKeys.every(sameKey)) {
    const [walkerNames, generatedNames] = [walkerKeys, generatedKeys].map((keys) =>
      keys.map((key) => (typeof key === 'symbol' ? String(key) : show(key))).join(', ')
    );
    return `at ${at}: walker keys [${walkerNames}], generated keys [${generatedNames}]`;
  }
  for (const [i, key] of walkerKeys.entries()) {
    // Where the constructor ran, which is never the same place.
    if (key === 'stack' && walker instanceof Error) continue;
    const found = valueDifference(
      Reflect.get(walker, key),
      Reflect.get(generated, generatedKeys[i]),
      `${at}.${String(key)}`,
      seen
    );
    if (found) return found;
  }
  return undefined;
}

function show(value: unknown): string {
  if (Object.is(value, -0)) return '-0';
  if (typeof value === 'bigint') return `${value}n`;
  if (typeof value === 'string') return JSON.stringify(value);
  if (typeof value !== 'object' || value === null) return String(value);
  if (value instanceof Date) return `Date ${value.getTime()}`;
  const text = textOfBuiltin(value) ?? bytesOf(value)?.join(', ') ?? (value instanceof Error ? value.message : undefined);
  if (text !== undefined) return `${value.constructor.name} ${text}`;
  return `${value.constructor?.name ?? 'object'} {${Reflect.ownKeys(value).map(String).join(', ')}}`;
}
