import {describe, it} from 'vitest';
import {CLASS} from './Class.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: classes', () => {
  for (const testCase of Object.values(CLASS)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
