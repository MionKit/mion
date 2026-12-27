import {describe, it} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: types that loop', () => {
  for (const testCase of Object.values(RECURSIVE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
