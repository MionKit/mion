import {describe, expect, it} from 'vitest';
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {Lowercase} from '@mionjs/run-types/formats';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {KIND_NAMES} from '../../util/kindRows.ts';
import {checkSameValues, staleAllowedDifferences} from '../../util/sameValues.ts';
import {GENERATED_MOCKS} from './index.ts';
import type {MockShape} from './types.ts';

const WALKER = 'mocks on the walker: no generated code yet';
const INSIDE = 'never a root: mocked inside its parent';

const UNCOVERED: Partial<Record<RunTypeKindName, string>> = {
  object: WALKER,
  regexp: WALKER,
  promise: WALKER,
  class: WALKER,
  union: WALKER,
  intersection: WALKER,
  array: WALKER,
  tuple: WALKER,
  objectLiteral: WALKER,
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

  it('a type with no generated code yet has no generated mock, and still mocks', async () => {
    const text = 'x' as Lowercase;
    const walked: MockShape[] = [
      {mock: createMockDataFn<Lowercase>(), runType: getRunType<Lowercase>()},
      {mock: createMockDataFn(text), runType: getRunType(text)},
      {mock: createMockDataFn<string[]>(), runType: getRunType<string[]>()},
      {mock: createMockDataFn(['x'] as string[]), runType: getRunType(['x'] as string[])},
    ];
    for (const {mock, runType} of walked) {
      const report = await checkSameValues(runType, {title: 'walked', seeds: [1]});
      expect(report.generated).toBe(false);
      expect(mock({mock: {seed: 1}})).toEqual(mock({mock: {seed: 1}}));
    }
  });

  it('no allowed difference is stale', () => {
    expect(staleAllowedDifferences()).toEqual([]);
  });
});
