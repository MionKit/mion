import {describe, it} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: counts, unique items and closed keys', () => {
  for (const testCase of Object.values(STRUCTURAL)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
