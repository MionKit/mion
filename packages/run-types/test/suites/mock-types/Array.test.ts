import {describe, it} from 'vitest';
import {ARRAY} from './Array.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: arrays', () => {
  for (const testCase of Object.values(ARRAY)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
