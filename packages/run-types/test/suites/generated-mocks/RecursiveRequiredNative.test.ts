import {describe, it} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that must loop, without await', () => {
  for (const testCase of Object.values(RECURSIVE_REQUIRED)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
