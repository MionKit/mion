import {describe, it} from 'vitest';
import {OBJECT} from './Object.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: objects without await', () => {
  for (const testCase of Object.values(OBJECT)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
