import {describe, it} from 'vitest';
import {CLASS} from './Class.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: classes without await', () => {
  for (const testCase of Object.values(CLASS)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
