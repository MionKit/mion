import {describe, it} from 'vitest';
import {RECORD} from './Record.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: records', () => {
  for (const testCase of Object.values(RECORD)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
