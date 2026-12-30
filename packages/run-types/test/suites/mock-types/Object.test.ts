import {describe, it} from 'vitest';
import {OBJECT} from './Object.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: objects', () => {
  for (const testCase of Object.values(OBJECT)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
