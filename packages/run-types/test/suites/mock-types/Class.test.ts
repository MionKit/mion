import {describe, it} from 'vitest';
import {CLASS} from './Class.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: classes', () => {
  for (const testCase of Object.values(CLASS)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
