import {describe, it} from 'vitest';
import {OBJECT_NODE} from './ObjectNode.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: objects a native build refuses', () => {
  for (const testCase of Object.values(OBJECT_NODE)) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
