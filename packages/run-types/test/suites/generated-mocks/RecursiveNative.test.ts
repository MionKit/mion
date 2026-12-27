import {describe, it} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: types that loop, without await', () => {
  for (const testCase of Object.values(RECURSIVE)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
