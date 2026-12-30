import {describe, it} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: counts, unique items and closed keys', () => {
  for (const testCase of Object.values(STRUCTURAL)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
