import {describe, it} from 'vitest';
import {RECORD} from './Record.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: records', () => {
  for (const testCase of Object.values(RECORD)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
