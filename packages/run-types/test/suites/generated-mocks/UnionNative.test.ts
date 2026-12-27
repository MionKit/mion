import {describe, it} from 'vitest';
import {UNION} from './Union.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: unions without await', () => {
  for (const testCase of Object.values(UNION)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
