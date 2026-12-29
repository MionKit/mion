import {describe, expect, it} from 'vitest';
import {getRunTypeId, overrideValidate} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {RULES_NODE} from './RulesNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';
import {runTypeOf} from '../../util/generatedMockCase.ts';
import {checkSameValues} from '../../util/sameValues.ts';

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
  it('puts it in the list (static)', async () => {
    expect(createMockDataFn<TextList>()()).toContain(5);
    const report = await checkSameValues(runTypeOf(getRunTypeId<TextList>()), {title: 'any text', seeds: [1, 2, 3, 4]});
    expect([report.difference, report.generated]).toEqual([undefined, true]);
  });

  it('puts it in the list (value)', async () => {
    const list = [] as unknown as TextList;
    expect(createMockDataFn(list)()).toContain(5);
    const report = await checkSameValues(runTypeOf(getRunTypeId(list)), {title: 'any text', seeds: [1, 2, 3, 4]});
    expect([report.difference, report.generated]).toEqual([undefined, true]);
  });
});
