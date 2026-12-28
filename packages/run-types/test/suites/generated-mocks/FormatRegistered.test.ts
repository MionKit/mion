import {afterEach, describe, expect, it, vi} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import type {RunType} from '@mionjs/run-types';
import {createMockDataFn, registerMockingFunction} from '@mionjs/run-types/mocking';
import type {MockFormatFn} from '../../../src/mocking/mockRegistry.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import {FORMAT_BIGINT, FORMAT_NESTED, FORMAT_NUMBER, FORMAT_STRING} from './Format.ts';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {FORMAT_URL} from './FormatNode.ts';
import {FORMAT_TEMPORAL, FORMAT_TEMPORAL_NESTED} from './FormatTemporal.ts';
import {GENERATOR_NESTED, GENERATOR_STRING, REDRAWN_STRING, SAMPLING_UNION} from './Generator.ts';
import {REDRAWN_URL} from './GeneratorNode.ts';

const CASES: GeneratedMockCase[] = [
  FORMAT_STRING,
  FORMAT_NUMBER,
  FORMAT_BIGINT,
  FORMAT_NESTED,
  FORMAT_URL,
  FORMAT_DATE,
  FORMAT_DATE_NESTED,
  FORMAT_TEMPORAL,
  FORMAT_TEMPORAL_NESTED,
  GENERATOR_STRING,
  GENERATOR_NESTED,
  REDRAWN_STRING,
  REDRAWN_URL,
  SAMPLING_UNION,
].flatMap((group) => Object.values(group));
const KINDS = [RunTypeKind.string, RunTypeKind.number, RunTypeKind.bigint, RunTypeKind.class];

const registerAll = (fnOf: (kind: number) => MockFormatFn) => KINDS.forEach((kind) => registerMockingFunction(kind, fnOf(kind)));
const deferAll = () => registerAll(() => () => undefined);

interface Pet {
  name: TF.Lowercase<{maxLength: 40}>;
  id: TF.UUIDv4;
  age: TF.Number<{min: 1; max: 9}>;
}

describe('generated mocks: value formats with a registered function', () => {
  afterEach(() => {
    deferAll();
    vi.unstubAllGlobals();
  });

  const compareAll = async () => {
    for (const testCase of CASES) {
      for (const {runType} of [testCase.static(), testCase.value()]) {
        const report = await checkSameValues(runType as RunType, {title: testCase.title, seeds: [1, 2, 3], calls: 3});
        expect(report.generated, testCase.title).toBe(true);
        expect(report.difference, testCase.title).toBeUndefined();
      }
    }
  };

  it('its answer is the value, and undefined leaves the draw to the format', async () => {
    const answers: Record<number, (n: number) => unknown> = {
      [RunTypeKind.string]: (n) => `Mine-${n}`,
      [RunTypeKind.number]: (n) => n,
      [RunTypeKind.bigint]: (n) => BigInt(n),
      [RunTypeKind.class]: (n) => new URL(`https://mine-${n}.example`),
    };
    let answered = 0;
    registerAll((kind) => (annotation, random) => {
      const n = random!.int(0, 9);
      if (n < 5) return undefined;
      answered++;
      return answers[kind]!(n);
    });
    await compareAll();
    expect(answered).toBeGreaterThan(1000);
  });

  it('it gets the same annotation, random source and options', async () => {
    const asked: unknown[][] = [];
    registerAll(() => (annotation, random, options) => void asked.push([annotation, random!.float(), options]));
    const runType = FORMAT_NESTED.object!.static().runType as RunType;
    await checkSameValues(runType, {title: 'asked', seeds: [4], calls: 1, options: {optionalProbability: 0}});
    const half = asked.length / 2;
    expect(half).toBeGreaterThan(3);
    const withoutRandom = (calls: unknown[][]) =>
      calls.map(([annotation, float, options]) => [annotation, float, {...(options as object), random: undefined}]);
    expect(withoutRandom(asked.slice(half))).toEqual(withoutRandom(asked.slice(0, half)));
    asked.slice(half).forEach(([annotation], i) => expect(annotation).toBe(asked[i]![0]));
  });

  it('registered after the mock was made, it counts at once, and the rewrite applies to its answer', () => {
    const pet = {name: 'a', id: 'b', age: 1} as Pet;
    const mocks = [createMockDataFn<Pet>(), createMockDataFn(pet)];
    const before = mocks.map((mock) => mock({mock: {seed: 3}}));
    registerMockingFunction(RunTypeKind.string, ({name}) => `Own ${name}`);
    for (const mock of mocks) expect(mock({mock: {seed: 3}})).toMatchObject({name: 'own stringformat', id: 'Own uuid'});
    deferAll();
    expect(mocks.map((mock) => mock({mock: {seed: 3}}))).toEqual(before);
  });

  it('null is an answer', async () => {
    registerMockingFunction(RunTypeKind.number, () => null);
    const mock = createMockDataFn<Pet>();
    expect(mock({mock: {seed: 1}}).age).toBeNull();
    const runType = FORMAT_NUMBER[Object.keys(FORMAT_NUMBER)[0]!]!.static().runType as RunType;
    expect((await checkSameValues(runType, {title: 'null', seeds: [1]})).difference).toBeUndefined();
  });

  it('a uuid with no seed is random, with or without crypto.randomUUID', () => {
    const uuid = 'xx' as TF.UUIDv4;
    const own = '00000000-0000-4000-8000-000000000000';
    for (const mock of [createMockDataFn<TF.UUIDv4>(), createMockDataFn(uuid)]) {
      expect(mock()).toMatch(/^[\da-f]{8}-[\da-f]{4}-4[\da-f]{3}-[89ab][\da-f]{3}-[\da-f]{12}$/);
      vi.stubGlobal('crypto', {randomUUID: () => own});
      expect(mock()).toBe(own);
      vi.stubGlobal('crypto', {});
      expect(mock()).toMatch(/^[\da-f]{8}-[\da-f]{4}-4[\da-f]{3}-[89ab][\da-f]{3}-[\da-f]{12}$/);
      expect(mock()).not.toBe(mock());
      vi.unstubAllGlobals();
    }
  });
});
