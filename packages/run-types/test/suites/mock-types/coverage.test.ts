import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {KIND_NAMES} from '../../util/kindRows.ts';
import {MOCK_TYPE_CASES} from './index.ts';

type OddNames = {'': string; 'þ@a': number};

const INSIDE = 'never a root: mocked inside its parent';
const NO_DATA = 'no data, so it has no mock function: test/suites/mocking/mockNonData.test.ts';

const UNCOVERED: Partial<Record<RunTypeKindName, string>> = {
  never: NO_DATA,
  symbol: NO_DATA,
  regexp: NO_DATA,
  function: NO_DATA,
  promise: NO_DATA,
  intersection: 'the build turns it into an object, a union, its base type or never',
  method: NO_DATA,
  methodSignature: NO_DATA,
  callSignature: NO_DATA,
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

describe('mocks: coverage', () => {
  it('every kind has a case, or a reason', () => {
    const covered = new Set(Object.values(MOCK_TYPE_CASES).flatMap((group) => Object.values(group).map((entry) => entry.kind)));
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

  it('an empty name and one that starts with `þ@` are names like any other', () => {
    type Nested = {a: OddNames[]; b?: OddNames};
    type Indexed = {'': number; 'þ@a'?: number; [key: string]: number | undefined};
    type Counted = TF.FormattedObject<{'': string; 'þ@a'?: number; b?: number}, {maxProperties: 2}>;
    const odd = {'': 'x', 'þ@a': 1} as OddNames;
    const validates = [createValidateFn<Nested>(), createValidateFn<Indexed>(), createValidateFn<Counted>()];
    const mocks = [
      [createMockDataFn<Nested>(), createMockDataFn({a: [odd]} as Nested)],
      [createMockDataFn<Indexed>(), createMockDataFn({'': 1} as Indexed)],
      [createMockDataFn<Counted>(), createMockDataFn({'': 'x'} as Counted)],
    ];
    for (const [i, validate] of validates.entries())
      for (const mock of mocks[i]) for (let seed = 1; seed <= 10; seed++) expect(validate(mock({mock: {seed}}))).toBe(true);
    for (const mock of [createMockDataFn<OddNames>(), createMockDataFn(odd)]) {
      const value = mock({mock: {seed: 1}});
      expect(Object.keys(value)).toEqual(['', 'þ@a']);
      expect([typeof value[''], typeof value['þ@a']]).toEqual(['string', 'number']);
      const named = mock({mock: {seed: 1}, values: {'': () => 'mine', 'þ@a': () => 7}});
      expect(named).toEqual({'': 'mine', 'þ@a': 7});
    }
  });
});
