import {describe, it} from 'vitest';
import {UNION} from './Union.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: unions', () => {
  for (const testCase of Object.values(UNION)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
