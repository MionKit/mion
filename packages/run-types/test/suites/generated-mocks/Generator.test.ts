import {describe, it} from 'vitest';
import {GENERATOR_STRING, REDRAWN_STRING, GENERATOR_NESTED, SAMPLING_UNION} from './Generator.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: generators and sampling failures', () => {
  for (const testCase of [
    ...Object.values(GENERATOR_STRING),
    ...Object.values(REDRAWN_STRING),
    ...Object.values(GENERATOR_NESTED),
    ...Object.values(SAMPLING_UNION),
  ]) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
