import {describe, it} from 'vitest';
import {PROMISE} from './Promise.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: promises', () => {
  for (const testCase of Object.values(PROMISE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
