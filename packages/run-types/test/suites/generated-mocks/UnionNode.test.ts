import {describe, expect, it} from 'vitest';
import {UNION_NODE} from './UnionNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: unions no value fits', () => {
  for (const testCase of Object.values(UNION_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }

  it('only arms no value fits: the text of the throw', () => {
    for (const shape of ['static', 'value'] as const) {
      const {mock} = UNION_NODE.impossible[shape]();
      for (const unionIndex of [undefined, 0, 1])
        expect(() => mock({mock: {seed: 1, unionIndex}})).toThrow('Cannot mock never type.');
      const range = 'unionIndex must be between 0 and the number of types in the union.';
      expect(() => mock({mock: {seed: 1, unionIndex: 2}})).toThrow(range);
    }
  });
});
