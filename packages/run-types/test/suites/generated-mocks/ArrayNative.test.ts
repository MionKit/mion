import {describe, it} from 'vitest';
import {ARRAY} from './Array.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: arrays without await', () => {
  for (const testCase of Object.values(ARRAY)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
