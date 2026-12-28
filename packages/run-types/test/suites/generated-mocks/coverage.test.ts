import {describe, expect, it} from 'vitest';
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {FormattedArray, StringDate} from '@mionjs/run-types/formats';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {KIND_NAMES} from '../../util/kindRows.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import {GENERATED_MOCKS} from './index.ts';
import type {MockShape} from '../../util/generatedMockCase.ts';

type Few = FormattedArray<string[], {maxItems: 2}>;

const INSIDE = 'never a root: mocked inside its parent';

const UNCOVERED: Partial<Record<RunTypeKindName, string>> = {
  intersection: 'the build turns it into an object, a union, its base type or never',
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
    const text = 'x' as StringDate;
    const texts = ['x'] as StringDate[];
    const few = ['x'] as Few;
    const nested = [{a: 'x'}] as {a: StringDate}[];
    const walked: MockShape[] = [
      {mock: createMockDataFn<StringDate>(), runType: getRunType<StringDate>()},
      {mock: createMockDataFn(text), runType: getRunType(text)},
      {mock: createMockDataFn<{a: StringDate}[]>(), runType: getRunType<{a: StringDate}[]>()},
      {mock: createMockDataFn(nested), runType: getRunType(nested)},
      // A list or object that holds one on the walker or a rule is on the walker as a whole.
      {mock: createMockDataFn<StringDate[]>(), runType: getRunType<StringDate[]>()},
      {mock: createMockDataFn(texts), runType: getRunType(texts)},
      {mock: createMockDataFn<Few>(), runType: getRunType<Few>()},
      {mock: createMockDataFn(few), runType: getRunType(few)},
    ];
    for (const {mock, runType} of walked) {
      const report = await checkSameValues(runType, {title: 'walked', seeds: [1]});
      expect(report.generated).toBe(false);
      expect(mock({mock: {seed: 1}})).toEqual(mock({mock: {seed: 1}}));
    }
  });
});
