import {describe, expect, it} from 'vitest';
import {overrideValidate} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {RULES_NODE} from './RulesNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

type AnyText = TF.String<{maxLength: 7413}>;
type TextList = TF.FormattedArray<AnyText[], {contains: 5}>;
overrideValidate<AnyText>((value): value is AnyText => value !== undefined);

describe('generated mocks: rules on types scriptc refuses in a test file', () => {
  for (const testCase of Object.values(RULES_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});

// A binary cannot hold a number in a list of texts.
describe('generated mocks: a validator of the user that takes a value of another kind', () => {
  it('puts it in the list', () => {
    const list = [] as unknown as TextList;
    for (const mock of [createMockDataFn<TextList>(), createMockDataFn(list)])
      for (let seed = 1; seed <= 4; seed++) expect(mock({mock: {seed}})).toContain(5);
  });
});
