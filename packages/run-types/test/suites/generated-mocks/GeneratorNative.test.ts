import {describe, it} from 'vitest';
import {GENERATOR_STRING, REDRAWN_STRING, GENERATOR_NESTED, SAMPLING_UNION} from './Generator.ts';
import {assertGeneratedMockNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: generators and sampling failures without await', () => {
  for (const testCase of [
    ...Object.values(GENERATOR_STRING),
    ...Object.values(REDRAWN_STRING),
    ...Object.values(GENERATOR_NESTED),
    ...Object.values(SAMPLING_UNION),
  ]) {
    it(testCase.title, () => assertGeneratedMockNative(testCase));
  }
});
