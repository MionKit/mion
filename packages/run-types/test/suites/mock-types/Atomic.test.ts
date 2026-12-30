import {describe, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: atomic types', () => {
  for (const testCase of Object.values(ATOMIC)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
