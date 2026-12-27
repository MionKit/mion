import {describe, expect, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';
import {mockRunType} from '../../../src/mocking/mockType.ts';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {staleAllowedDifferences} from '../../util/sameValues.ts';
import {rtNode} from '../../util/kindRows.ts';

describe('generated mocks: atomic types', () => {
  for (const testCase of Object.values(ATOMIC)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }

  // TypeScript folds a literal placeholder into the text, so only a hand-made node has one. The generated code is the
  // literal itself (the Go test of mock.go pins it).
  it('a literal placeholder gives the text the walker gives', () => {
    const placeholders = [1000000, -5, 1.5, 12n, 'x', true].map((literal) => ({kind: RunTypeKind.literal, literal}));
    const texts = ['', '|', '|', '|', '|', '|', ''];
    const node = rtNode(RunTypeKind.templateLiteral, {literal: {templateLiteral: {texts, placeholders}}});
    const generated = '' + 1e6 + '|' + -5 + '|' + 1.5 + '|' + 12n + '|' + 'x' + '|' + true;
    expect(mockRunType(node, {mock: defaultMockOptions}, [])).toBe(generated);
  });

  // Last, and in this file: an entry counts as used only once a case here matched it.
  it('no allowed difference is stale', () => {
    expect(staleAllowedDifferences()).toEqual([]);
  });
});
