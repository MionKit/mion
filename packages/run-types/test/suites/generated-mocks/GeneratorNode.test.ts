import {describe, it} from 'vitest';
import {REDRAWN_URL} from './GeneratorNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: URL formats with bounds', () => {
  for (const testCase of [...Object.values(REDRAWN_URL)]) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
