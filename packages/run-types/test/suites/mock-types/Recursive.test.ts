import {describe, it} from 'vitest';
import {RECURSIVE} from './Recursive.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: types that loop', () => {
  for (const testCase of Object.values(RECURSIVE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
