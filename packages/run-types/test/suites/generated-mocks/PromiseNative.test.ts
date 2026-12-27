import {describe, it} from 'vitest';
import {PROMISE} from './Promise.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: promises without await', () => {
  for (const testCase of Object.values(PROMISE)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
