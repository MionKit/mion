import {describe, it} from 'vitest';
import {TUPLE} from './Tuple.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: tuples', () => {
  for (const testCase of Object.values(TUPLE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
