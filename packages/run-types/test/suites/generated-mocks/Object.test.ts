import {describe, it} from 'vitest';
import {OBJECT} from './Object.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: objects', () => {
  for (const testCase of Object.values(OBJECT)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
