import {describe, it} from 'vitest';
import {FORMAT_TEMPORAL, FORMAT_TEMPORAL_NESTED} from './FormatTemporal.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: Temporal formats', () => {
  for (const testCase of [...Object.values(FORMAT_TEMPORAL), ...Object.values(FORMAT_TEMPORAL_NESTED)]) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
