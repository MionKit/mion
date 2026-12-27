import {describe, it} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: types that must loop', () => {
  for (const testCase of Object.values(RECURSIVE_REQUIRED)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
