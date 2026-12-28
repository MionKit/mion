import {describe, it} from 'vitest';
import {
  STRUCTURAL_COLLECTION,
  STRUCTURAL_LIST,
  STRUCTURAL_LOOP,
  STRUCTURAL_OBJECT,
  STRUCTURAL_THROWS,
  STRUCTURAL_TUPLE,
} from './Structural.ts';
import {assertGeneratedMock} from '../../util/generatedMockAsserts.ts';

describe('generated mocks: counts, unique items and closed keys', () => {
  for (const testCase of [
    ...Object.values(STRUCTURAL_LIST),
    ...Object.values(STRUCTURAL_TUPLE),
    ...Object.values(STRUCTURAL_COLLECTION),
    ...Object.values(STRUCTURAL_OBJECT),
    ...Object.values(STRUCTURAL_THROWS),
    ...Object.values(STRUCTURAL_LOOP),
  ]) {
    it(testCase.title, () => assertGeneratedMock(testCase));
  }
});
