import {describe, it} from 'vitest';
import {UNION} from './Union.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: unions', () => {
  for (const testCase of Object.values(UNION)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
