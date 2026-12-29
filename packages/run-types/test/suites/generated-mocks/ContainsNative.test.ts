import {describe, it} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: contains without await', () => {
  for (const testCase of Object.values(CONTAINS)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
