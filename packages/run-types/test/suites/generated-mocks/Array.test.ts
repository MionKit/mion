import {describe, it} from 'vitest';
import {ARRAY} from './Array.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: arrays', () => {
  for (const testCase of Object.values(ARRAY)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
