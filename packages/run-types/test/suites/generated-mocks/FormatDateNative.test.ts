import {describe, it} from 'vitest';
import {FORMAT_DATE, FORMAT_TIME, FORMAT_DATE_TIME, FORMAT_NATIVE_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: date and time formats without await', () => {
  for (const testCase of [
    ...Object.values(FORMAT_DATE),
    ...Object.values(FORMAT_TIME),
    ...Object.values(FORMAT_DATE_TIME),
    ...Object.values(FORMAT_NATIVE_DATE),
    ...Object.values(FORMAT_DATE_NESTED),
  ]) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
