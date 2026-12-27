import {describe, it} from 'vitest';
import {RECORD} from './Record.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: records without await', () => {
  for (const testCase of Object.values(RECORD)) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
