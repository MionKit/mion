import {describe, it} from 'vitest';
import {TUPLE} from './Tuple.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: tuples', () => {
  for (const testCase of Object.values(TUPLE)) {
    it(testCase.title, () => assertMock(testCase));
  }
});
