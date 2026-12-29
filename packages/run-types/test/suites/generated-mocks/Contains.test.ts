import {describe, it} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: contains', () => {
  for (const testCase of Object.values(CONTAINS)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
