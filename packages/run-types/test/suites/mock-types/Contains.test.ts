import {describe, it} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: contains', () => {
  for (const testCase of Object.values(CONTAINS)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
