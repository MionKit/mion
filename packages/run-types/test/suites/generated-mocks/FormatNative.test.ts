import {describe, it} from 'vitest';
import {FORMAT_STRING, FORMAT_NUMBER, FORMAT_BIGINT, FORMAT_NESTED} from './Format.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: value formats without await', () => {
  for (const testCase of [
    ...Object.values(FORMAT_STRING),
    ...Object.values(FORMAT_NUMBER),
    ...Object.values(FORMAT_BIGINT),
    ...Object.values(FORMAT_NESTED),
  ]) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
