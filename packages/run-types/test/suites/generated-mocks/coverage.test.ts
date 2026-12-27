import {describe, expect, it} from 'vitest';
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {FormattedArray, Lowercase} from '@mionjs/run-types/formats';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {KIND_NAMES} from '../../util/kindRows.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import {comparePublicMock} from '../../util/generatedMockAsserts.ts';
import {GENERATED_MOCKS} from './index.ts';
import type {MockShape} from '../../util/generatedMockCase.ts';

type Hidden = {a: symbol} | string;
type HiddenOnly = symbol | (() => void);
interface MapLoop {
  kids: Map<string, MapLoop>;
}
interface SetLoop {
  kids?: Set<SetLoop>;
}
class ClassLoop {
  constructor(public next?: ClassLoop) {}
}
type Few = FormattedArray<string[], {maxItems: 2}>;

const WALKER = 'mocks on the walker: no generated code yet';
const INSIDE = 'never a root: mocked inside its parent';

const UNCOVERED: Partial<Record<RunTypeKindName, string>> = {
  object: WALKER,
  regexp: WALKER,
  promise: WALKER,
  class: WALKER,
  intersection: 'the build turns it into an object, a union, its base type or never',
  function: WALKER,
  method: INSIDE,
  methodSignature: INSIDE,
  callSignature: INSIDE,
  property: INSIDE,
  propertySignature: INSIDE,
  indexSignature: INSIDE,
  parameter: INSIDE,
  tupleMember: INSIDE,
  rest: INSIDE,
  enumMember: INSIDE,
  typeParameter: 'refused by the build',
  infer: 'refused by the build',
  ref: 'resolved before any mock reads it',
};

describe('generated mocks: coverage', () => {
  it('every kind has a case, or a reason', () => {
    const covered = new Set(Object.values(GENERATED_MOCKS).flatMap((group) => Object.values(group).map((entry) => entry.kind)));
    for (const name of KIND_NAMES) {
      expect(covered.has(name) !== name in UNCOVERED, `${name} needs a case or a reason, not both`).toBe(true);
    }
  });

  it('an unset entry by name falls back to the general probability', () => {
    const optionalPropertyProbability = {nick: undefined} as unknown as Record<string, number>;
    const value = {} as {nick?: string};
    for (const mock of [createMockDataFn<{nick?: string}>(), createMockDataFn(value)]) {
      for (let seed = 1; seed <= 5; seed++) {
        expect(mock({mock: {seed, optionalProbability: 0, optionalPropertyProbability}})).toEqual({nick: undefined});
        expect(mock({mock: {seed, optionalProbability: 1, optionalPropertyProbability}}).nick).toBeTypeOf('string');
      }
    }
  });

  it('a type with no generated code yet has no generated mock, and still mocks', async () => {
    const text = 'x' as Lowercase;
    const texts = ['x'] as Lowercase[];
    const mapLoop = {kids: new Map()} as MapLoop;
    const setLoop = {} as SetLoop;
    const classLoop = new ClassLoop();
    const few = ['x'] as Few;
    const dated = [{a: new Date(0)}] as {a: Date}[];
    const walked: MockShape[] = [
      {mock: createMockDataFn<Lowercase>(), runType: getRunType<Lowercase>()},
      {mock: createMockDataFn(text), runType: getRunType(text)},
      {mock: createMockDataFn<{a: Date}[]>(), runType: getRunType<{a: Date}[]>()},
      {mock: createMockDataFn(dated), runType: getRunType(dated)},
      // A list or object that holds one on the walker or a rule is on the walker as a whole.
      {mock: createMockDataFn<Lowercase[]>(), runType: getRunType<Lowercase[]>()},
      {mock: createMockDataFn(texts), runType: getRunType(texts)},
      {mock: createMockDataFn<MapLoop>(), runType: getRunType<MapLoop>()},
      {mock: createMockDataFn(mapLoop), runType: getRunType(mapLoop)},
      {mock: createMockDataFn<SetLoop>(), runType: getRunType<SetLoop>()},
      {mock: createMockDataFn(setLoop), runType: getRunType(setLoop)},
      {mock: createMockDataFn<ClassLoop>(), runType: getRunType<ClassLoop>()},
      {mock: createMockDataFn(classLoop), runType: getRunType(classLoop)},
      {mock: createMockDataFn<Few>(), runType: getRunType<Few>()},
      {mock: createMockDataFn(few), runType: getRunType(few)},
    ];
    for (const {mock, runType} of walked) {
      const report = await checkSameValues(runType, {title: 'walked', seeds: [1]});
      expect(report.generated).toBe(false);
      expect(mock({mock: {seed: 1}})).toEqual(mock({mock: {seed: 1}}));
    }
  });

  it('a union with an arm its data type lacks has no generated mock, whatever the options', async () => {
    const hidden = 'x' as Hidden;
    const holder = {p: 'x'} as {p?: Hidden};
    const hiddenOnly = Symbol('x') as HiddenOnly;
    const walked: MockShape[] = [
      {mock: createMockDataFn<Hidden>(), runType: getRunType<Hidden>()},
      {mock: createMockDataFn(hidden), runType: getRunType(hidden)},
      {mock: createMockDataFn<{p?: Hidden}>(), runType: getRunType<{p?: Hidden}>()},
      {mock: createMockDataFn(holder), runType: getRunType(holder)},
      {mock: createMockDataFn<HiddenOnly>(), runType: getRunType<HiddenOnly>()},
      {mock: createMockDataFn(hiddenOnly), runType: getRunType(hiddenOnly)},
    ];
    for (const [index, shape] of walked.entries()) {
      expect((await checkSameValues(shape.runType, {title: 'walked', seeds: [1]})).generated, `row ${index}`).toBe(false);
      for (const nonDataTypes of [false, true]) {
        for (const unionIndex of [undefined, 0, 1]) {
          const title = `row ${index}, nonDataTypes ${nonDataTypes}, unionIndex ${unionIndex}`;
          const report = await comparePublicMock(shape, title, {nonDataTypes, unionIndex});
          expect(report.difference, title).toBeUndefined();
        }
      }
    }
  });
});
