// Seeded mock determinism fuzz: a random runtype mocked twice under one seed must be deep-equal, for every type.
// Calls `mockRunType` directly because createMockDataFn needs a plugin-injected id a runtime-built graph can't carry.
// Two more rules on `values`: the field it names holds exactly the answer, and a seed still repeats.
// The seeded path draws from its own PRNG, never the Math.random withSeededRandom swaps to replay the shape.

import {isDeepStrictEqual} from 'node:util';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {randomRunType} from '../core/runTypeGen.ts';
import {mockRunType} from '../../../src/mocking/mockType.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import type {ResolvedMockOptions} from '../../../src/mocking/mockTypes.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
// Side-effect: registers the per-kind format mock fns (uuid / number / bigint)
// so a runtype carrying a formatAnnotation resolves through the seeded path.
import '../../../src/formats/index.ts';
import {RunTypeKind, type RunTypeKindValue} from '../../../src/go-generated/runTypeKind.generated.ts';

/** Generate a mock for `runType` exactly as createMockDataFn would seed it: a
 *  fresh `MockRandom(seed)` on the options bag (native when `seed` is
 *  undefined). Small collection / string caps keep generations fast. **/
export function generateMock(runType: RunType, seed: number | undefined, optionalProbability = 0.5, values?: unknown): unknown {
  const random = seed === undefined ? undefined : new MockRandom(seed);
  const options: ResolvedMockOptions = {
    mock: {...defaultMockOptions, seed, random, optionalProbability, maxRandomItemsLength: 6, maxRandomStringLength: 12},
    part: values,
    path: 'values',
  };
  return mockRunType(runType, options, []);
}

export interface SeedViolation {
  mockSeed: number;
  iterSeed: number;
  message: string;
}

/** The do-it-twice oracle: two same-seed generations of the SAME runtype must
 *  be deep-equal (a fresh MockRandom(seed) each time, mirroring createMockDataFn's
 *  per-invocation reset). Returns a violation or null. **/
export function checkSeedDeterminism(runType: RunType, mockSeed: number, iterSeed: number): SeedViolation | null {
  if (!isDeepStrictEqual(generateMock(runType, mockSeed), generateMock(runType, mockSeed))) {
    return {mockSeed, iterSeed, message: 'two same-seed generations produced different values'};
  }
  return null;
}

/** No mock draws this value. **/
export const ANSWER = {answer: 'mine'};

/** Settings that name one random place in `runType`, and a check that a mock holds ANSWER there. **/
export function randomValues(runType: RunType): {values: unknown; holds: (mocked: unknown) => boolean} {
  const {children = [], child} = runType;
  const whole = {values: (): unknown => ANSWER, holds: (mocked: unknown): boolean => mocked === ANSWER};
  if (Math.random() >= 0.8) return whole;
  const kind = runType.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.objectLiteral:
    case RunTypeKind.tuple: {
      const index = Math.floor(Math.random() * children.length);
      const member = children[index];
      const isTuple = kind === RunTypeKind.tuple;
      const name = isTuple ? index : String(member.name);
      const inner = randomValues(member.child as RunType);
      return {
        values: isTuple ? children.map((_, at) => (at === index ? inner.values : undefined)) : {[name]: inner.values},
        holds: (mocked) => Object.hasOwn(mocked as object, name) && inner.holds((mocked as Record<string, unknown>)[name]),
      };
    }
    case RunTypeKind.array: {
      const inner = randomValues(child as RunType);
      const length = 1 + Math.floor(Math.random() * 4);
      const holds = (mocked: unknown) => (mocked as unknown[]).length === length && (mocked as unknown[]).every(inner.holds);
      return {values: {length, items: inner.values}, holds};
    }
    case RunTypeKind.never:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
    case RunTypeKind.void:
    case RunTypeKind.object:
    case RunTypeKind.string:
    case RunTypeKind.number:
    case RunTypeKind.boolean:
    case RunTypeKind.symbol:
    case RunTypeKind.bigint:
    case RunTypeKind.null:
    case RunTypeKind.undefined:
    case RunTypeKind.regexp:
    case RunTypeKind.literal:
    case RunTypeKind.templateLiteral:
    case RunTypeKind.property:
    case RunTypeKind.method:
    case RunTypeKind.function:
    case RunTypeKind.parameter:
    case RunTypeKind.promise:
    case RunTypeKind.ref:
    case RunTypeKind.class:
    case RunTypeKind.typeParameter:
    case RunTypeKind.enum:
    case RunTypeKind.union:
    case RunTypeKind.intersection:
    case RunTypeKind.tupleMember:
    case RunTypeKind.enumMember:
    case RunTypeKind.rest:
    case RunTypeKind.indexSignature:
    case RunTypeKind.propertySignature:
    case RunTypeKind.methodSignature:
    case RunTypeKind.infer:
    case RunTypeKind.callSignature:
      return whole;
    default:
      kind satisfies never;
      return whole;
  }
}

export function checkValuesRules(runType: RunType, mockSeed: number, iterSeed: number): SeedViolation | null {
  const {values, holds} = randomValues(runType);
  const mocked = generateMock(runType, mockSeed, 0.5, values);
  if (!holds(mocked)) return {mockSeed, iterSeed, message: 'the field that `values` names does not hold its answer'};
  if (isDeepStrictEqual(mocked, generateMock(runType, mockSeed, 0.5, values))) return null;
  return {mockSeed, iterSeed, message: 'two same-seed generations with `values` produced different values'};
}

export interface MockSeedReport {
  runs: number;
  iterations: number;
  seed: number;
  violations: SeedViolation[];
}

/** Run `iterations` reproducible iterations; each builds a random runtype and a
 *  random seed, then checks the determinism oracle. Pure data-in / report-out
 *  (seed carried through) so a finding replays via `withSeededRandom(iterSeed)`. **/
export function runMockSeedFuzz(options: {seed?: number; iterations?: number} = {}): MockSeedReport {
  const seed = options.seed ?? 0x5eed1234;
  const iterations = options.iterations ?? 300;
  const violations: SeedViolation[] = [];
  let runs = 0;
  for (let i = 0; i < iterations; i++) {
    const iterSeed = mixSeed(seed, 'mock-seed-determinism', i);
    withSeededRandom(iterSeed, () => {
      runs++;
      const runType = randomRunType(0);
      const mockSeed = 1 + Math.floor(Math.random() * 1_000_000);
      const violation = checkSeedDeterminism(runType, mockSeed, iterSeed);
      if (violation) violations.push(violation);
      const valuesViolation = checkValuesRules(runType, mockSeed, iterSeed);
      if (valuesViolation) violations.push(valuesViolation);
    });
  }
  return {runs, iterations, seed, violations};
}
