import {describe, it} from 'vitest';
import {PROMISE} from './Promise.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: promises', () => {
  for (const testCase of Object.values(PROMISE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
