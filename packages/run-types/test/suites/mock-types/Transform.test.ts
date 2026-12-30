import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import {TRANSFORM} from './Transform.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: own rewrites', () => {
  for (const testCase of Object.values(TRANSFORM)) {
    it(testCase.title, () => assertMock(testCase));
  }

  it('each runs once, both call shapes', () => {
    type Text = TF.String<{maxLength: 958; mockSamples: ['ab']; transform: {replaceAll: {searchValue: 'b'; replaceValue: 'bb'}}}>;
    type Pair = {text: Text; list: Text[]} & TF.FormatBrand<'onePair', {k: 1}>;
    const pair = {text: 'ab', list: ['ab']} as unknown as Pair;
    for (const mock of [createMockDataFn<Pair>(), createMockDataFn(pair)]) {
      expect(mock({mock: {arrayLength: 1}})).toEqual({text: 'abb', list: ['abb']});
    }
  });
});
