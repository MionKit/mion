import {describe, expect, it} from 'vitest';
import {GENERATOR_STRING, GENERATOR_NESTED, REDRAWN_STRING, SAMPLING_UNION} from '../suites/generated-mocks/Generator.ts';
import {REDRAW_PINS, redrawPinOf} from '../util/mockRedrawPins.ts';

describe('the seeded values of generators, redraws and sampling failures', () => {
  for (const [name, testCase] of Object.entries({
    ...GENERATOR_STRING,
    ...GENERATOR_NESTED,
    ...REDRAWN_STRING,
    ...SAMPLING_UNION,
  })) {
    it(testCase.title, () => expect(redrawPinOf(testCase)).toBe(REDRAW_PINS[name]));
  }
});
