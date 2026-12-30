import {describe, it} from 'vitest';
import {FORMAT_TEMPORAL, FORMAT_TEMPORAL_NESTED} from './FormatTemporal.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: Temporal formats', () => {
  for (const testCase of [...Object.values(FORMAT_TEMPORAL), ...Object.values(FORMAT_TEMPORAL_NESTED)]) {
    it(testCase.title, () => assertMock(testCase));
  }
});
