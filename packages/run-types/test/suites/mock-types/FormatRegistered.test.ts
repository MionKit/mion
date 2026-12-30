import {afterEach, describe, expect, it, vi} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, MockRandom, registerMockingFunction} from '@mionjs/run-types/mocking';
import type {MockFormatFn} from '../../../src/mocking/mockRegistry.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import type {MockCase} from '../../util/mockCase.ts';
import {mockedText} from '../../util/mockCaseNativeAsserts.ts';
import {FORMAT_BIGINT, FORMAT_NESTED, FORMAT_NUMBER, FORMAT_STRING} from './Format.ts';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {FORMAT_URL} from './FormatNode.ts';
import {FORMAT_TEMPORAL, FORMAT_TEMPORAL_NESTED} from './FormatTemporal.ts';
import {GENERATOR_NESTED, GENERATOR_STRING, REDRAWN_STRING, SAMPLING_UNION} from './Generator.ts';
import {REDRAWN_URL} from './GeneratorNode.ts';

const CASES: MockCase[] = [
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
/** Plain types once converted to a builder, which asks nobody: mockDispatch.test.ts has them. */
const NO_RULES = new Set(['a number format', 'a bigint format', 'a plain URL format']);
const KINDS = [RunTypeKind.string, RunTypeKind.number, RunTypeKind.bigint, RunTypeKind.class];

const registerAll = (fnOf: (kind: number) => MockFormatFn) => KINDS.forEach((kind) => registerMockingFunction(kind, fnOf(kind)));
const deferAll = () => registerAll(() => () => undefined);

interface Pet {
  name: TF.Lowercase<{maxLength: 40}>;
  id: TF.UUIDv4;
  age: TF.Number<{min: 1; max: 9}>;
}

describe('mocks: value formats with a registered function', () => {
  afterEach(() => {
    deferAll();
    vi.unstubAllGlobals();
  });

  it('its answer is the value, and undefined leaves the draw to the format', () => {
    const answers: Record<number, unknown> = {
      [RunTypeKind.string]: 'mine-1',
      [RunTypeKind.number]: 1,
      [RunTypeKind.bigint]: 1n,
      [RunTypeKind.class]: new URL('https://mine-1.example'),
    };
    let asked = 0;
    for (const testCase of CASES) {
      for (const {mock} of [testCase.static(), testCase.value()]) {
        deferAll();
        const drawn = mockedText(() => mock({mock: {seed: 1}}));
        registerAll(() => () => void asked++);
        expect(
          mockedText(() => mock({mock: {seed: 1}})),
          testCase.title
        ).toBe(drawn);
        registerAll((kind) => () => answers[kind]);
        expect(
          mockedText(() => mock({mock: {seed: 1}})),
          testCase.title
        ).not.toMatch(/^throws/);
      }
    }
    expect(asked).toBeGreaterThan(CASES.length);
    registerAll((kind) => () => answers[kind]);
    for (const [group, kind] of [
      [FORMAT_NUMBER, RunTypeKind.number],
      [FORMAT_BIGINT, RunTypeKind.bigint],
      [FORMAT_URL, RunTypeKind.class],
    ] as const) {
      for (const {title, static: ofType} of Object.values(group)) {
        if (!NO_RULES.has(title)) expect(ofType().mock(), title).toBe(answers[kind]);
      }
    }
  });

  it('it gets the annotation, the random source and the options of the mock', () => {
    const asked: unknown[][] = [];
    registerAll(
      () =>
        (...given) =>
          void asked.push(given)
    );
    FORMAT_NESTED.object!.static().mock({mock: {seed: 4, optionalProbability: 0}});
    expect(asked.length).toBeGreaterThan(3);
    for (const [annotation, random, options] of asked) {
      expect(annotation).toMatchObject({name: expect.any(String)});
      expect(random).toBeInstanceOf(MockRandom);
      expect(options).toMatchObject({seed: 4, optionalProbability: 0});
    }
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

  it('null is an answer', () => {
    registerMockingFunction(RunTypeKind.number, () => null);
    const mock = createMockDataFn<Pet>();
    expect(mock({mock: {seed: 1}}).age).toBeNull();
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
