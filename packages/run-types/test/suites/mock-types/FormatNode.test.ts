import {describe, it} from 'vitest';
import {FORMAT_URL} from './FormatNode.ts';
import {assertMock} from '../../util/mockCaseAsserts.ts';

describe('mocks: URL formats', () => {
  for (const testCase of [...Object.values(FORMAT_URL)]) {
    it(testCase.title, () => assertMock(testCase));
  }
});
