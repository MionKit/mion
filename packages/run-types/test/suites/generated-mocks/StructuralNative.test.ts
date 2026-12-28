import {describe, it} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: counts, unique items and closed keys without await', () => {
  for (const testCase of Object.values(STRUCTURAL)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
