import {describe, expect, it} from 'vitest';
import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {FormattedArray, Lowercase} from '@mionjs/run-types/formats';
import type {RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {KIND_NAMES} from '../../util/kindRows.ts';
import {checkSameValues} from '../../util/sameValues.ts';
import {GENERATED_MOCKS} from './index.ts';
import type {MockShape} from '../../util/generatedMockCase.ts';

type Loop = [number, Loop?];
type Few = FormattedArray<string[], {maxItems: 2}>;

const WALKER = 'mocks on the walker: no generated code yet';
const INSIDE = 'never a root: mocked inside its parent';

const UNCOVERED: Partial<Record<RunTypeKindName, string>> = {
  object: WALKER,
  regexp: WALKER,
  promise: WALKER,
  class: WALKER,
  union: WALKER,
  intersection: WALKER,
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
    const texts = ['x'] as Lowercase[];
    const loop = [1] as Loop;
    const few = ['x'] as Few;
    const walked: MockShape[] = [
      {mock: createMockDataFn<Lowercase>(), runType: getRunType<Lowercase>()},
      {mock: createMockDataFn(text), runType: getRunType(text)},
      {mock: createMockDataFn<{a: string}[]>(), runType: getRunType<{a: string}[]>()},
      {mock: createMockDataFn([{a: 'x'}] as {a: string}[]), runType: getRunType([{a: 'x'}] as {a: string}[])},
      // A list with an item on the walker, a loop or a rule is on the walker as a whole.
      {mock: createMockDataFn<Lowercase[]>(), runType: getRunType<Lowercase[]>()},
      {mock: createMockDataFn(texts), runType: getRunType(texts)},
      {mock: createMockDataFn<Loop>(), runType: getRunType<Loop>()},
      {mock: createMockDataFn(loop), runType: getRunType(loop)},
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
