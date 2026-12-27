// Proves a generated mock function and the mock walker give the same values from the same draws.

import type {RunType} from '../../src/runtypes/types.ts';
import type {GeneratedMockFn, MockOptions} from '../../src/mocking/mockTypes.ts';
import {MockRandom} from '../../src/mocking/mockRandom.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';

interface SameValuesReport {
  title: string;
  /** False when the type has no generated mock: nothing was compared. */
  generated: boolean;
  seeds: number;
  calls: number;
  draws: number;
  /** The calls where both sides threw, and those of them at the depth limit. */
  throws: number;
  pastLimit: number;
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
  const fn = getRTUtils().findRTForType('mk', runType.id)?.fn as GeneratedMockFn | undefined;
  if (!fn) {
    const {title} = input;
    return {
      title,
      generated: false,
      seeds: 0,
      calls: 0,
      draws: 0,
      throws: 0,
      pastLimit: 0,
      line: `walk  ${title}: no generated mock`,
    };
  }
  const walker: MockSide = (random, mock) => mockRunType(runType, {mock: {...mock, random}}, []);
  const generated: MockSide = (random, mock) => fn({r: random, o: {...mock, random}, d: defaultMockOptions, itemLevel: 0});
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
  let pastLimit = 0;
  for (const seed of seeds) {
    const walkerRandom = new RecordingRandom(seed);
    const generatedRandom = new RecordingRandom(seed);
    for (let call = 1; call <= calls; call++) {
      const drawsBefore = walkerRandom.log.length;
      const expected = await outcome(walker, walkerRandom, {...defaultMockOptions, ...options});
      const actual = await outcome(generated, generatedRandom, {...defaultMockOptions, ...options});
      const found = differenceOf(expected, actual) ?? drawDifference(walkerRandom.log, generatedRandom.log, drawsBefore);
      if ('thrown' in expected) throws++;
      if ('thrown' in expected && expected.thrown.includes('maxMockRecursion')) pastLimit++;
      if (!found) continue;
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
        pastLimit,
        difference,
        line: `DIFF  ${title}: ${difference}`,
      };
    }
    draws += walkerRandom.log.length;
  }
  const line = `same  ${title}: ${seeds.length} seeds x ${calls} calls, ${draws} draws`;
  return {title, generated: true, seeds: seeds.length, calls, draws, throws, pastLimit, line};
}

type Outcome = {value: unknown} | {thrown: string};

async function outcome(side: MockSide, random: MockRandom, options: MockOptions): Promise<Outcome> {
  try {
    return {value: side(random, options)};
  } catch (error) {
    return {thrown: error instanceof Error ? error.message : String(error)};
  }
}

function differenceOf(expected: Outcome, actual: Outcome): string | undefined {
  if ('thrown' in expected || 'thrown' in actual) {
    const [walker, generated] = [expected, actual].map((side) =>
      'thrown' in side ? `throw ${show(side.thrown)}` : show(side.value)
    );
    const same = 'thrown' in expected && 'thrown' in actual && expected.thrown === actual.thrown;
    return same ? undefined : `at $: walker ${walker}, generated ${generated}`;
  }
  return valueDifference(expected.value, actual.value, '$', {partners: new Map(), taken: new Set()});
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
      return isEmptyFunction(walker) && isEmptyFunction(generated) ? undefined : `at ${at}: cannot compare two functions`;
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
  } else if (Object.prototype.toString.call(walker) !== '[object Object]') {
    return `at ${at}: cannot compare two ${Object.prototype.toString.call(walker)}`;
  }
  return keysDifference(walker, generated, at, seen);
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
  return `${value.constructor?.name ?? 'object'} {${Reflect.ownKeys(value).map(String).join(', ')}}`;
}
