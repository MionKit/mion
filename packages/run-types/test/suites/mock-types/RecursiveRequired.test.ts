import {describe, it} from 'vitest';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: types that must loop', () => {
  for (const testCase of Object.values(RECURSIVE_REQUIRED)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
