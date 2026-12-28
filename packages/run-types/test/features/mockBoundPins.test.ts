import {describe, expect, it} from 'vitest';
import {
  STRUCTURAL_COLLECTION,
  STRUCTURAL_LIST,
  STRUCTURAL_LOOP,
  STRUCTURAL_OBJECT,
  STRUCTURAL_THROWS,
  STRUCTURAL_TUPLE,
} from '../suites/generated-mocks/Structural.ts';
import {BOUND_PINS} from '../util/mockBoundPins.ts';
import {redrawPinOf} from '../util/mockRedrawPins.ts';

describe('the seeded values of counts, unique items and closed keys', () => {
  for (const [name, testCase] of Object.entries({
    ...STRUCTURAL_LIST,
    ...STRUCTURAL_TUPLE,
    ...STRUCTURAL_COLLECTION,
    ...STRUCTURAL_OBJECT,
    ...STRUCTURAL_THROWS,
    ...STRUCTURAL_LOOP,
  })) {
    it(testCase.title, () => expect(redrawPinOf(testCase)).toBe(BOUND_PINS[name]));
  }
});
