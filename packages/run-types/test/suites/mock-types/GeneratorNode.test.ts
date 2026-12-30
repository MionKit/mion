import {describe, it} from 'vitest';
import {REDRAWN_URL} from './GeneratorNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: URL formats with bounds', () => {
  for (const testCase of [...Object.values(REDRAWN_URL)]) {
    it(testCase.title, () => assertMock(testCase));
  }
});
