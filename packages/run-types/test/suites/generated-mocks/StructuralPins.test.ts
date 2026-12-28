import {describe, expect, it} from 'vitest';
import {STRUCTURAL} from './Structural.ts';
import {BOUND_PINS} from '../../util/mockBoundPins.ts';
import {redrawPinOf} from '../../util/mockRedrawPins.ts';

describe('the seeded values of counts, unique items and closed keys', () => {
  for (const [name, testCase] of Object.entries(STRUCTURAL)) {
    it(testCase.title, () => expect(redrawPinOf(testCase)).toBe(BOUND_PINS[name]));
  }
});
