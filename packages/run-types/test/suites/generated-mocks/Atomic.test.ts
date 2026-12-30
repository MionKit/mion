import {describe, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: atomic types', () => {
  for (const testCase of Object.values(ATOMIC)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
