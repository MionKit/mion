import {describe, it} from 'vitest';
import {FORMAT_URL} from './FormatNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: URL formats', () => {
  for (const testCase of [...Object.values(FORMAT_URL)]) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
