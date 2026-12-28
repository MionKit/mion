import {describe, expect, it} from 'vitest';
import {REDRAWN_URL} from '../suites/generated-mocks/GeneratorNode.ts';
import {REDRAW_PINS, redrawPinOf} from '../util/mockRedrawPins.ts';

describe('the seeded values of URL formats with bounds', () => {
  for (const [name, testCase] of Object.entries(REDRAWN_URL)) {
    it(testCase.title, () => expect(redrawPinOf(testCase)).toBe(REDRAW_PINS[name]));
  }
});
