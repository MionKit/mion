import {describe, expect, it} from 'vitest';
import {FORMAT_TEMPORAL} from '../suites/generated-mocks/FormatTemporal.ts';
import {TEMPORAL_PINS} from '../util/mockDatePins.ts';
import {pinOf} from '../util/mockFormatPins.ts';

describe('the seeded values of each Temporal format', () => {
  for (const [name, testCase] of Object.entries(FORMAT_TEMPORAL)) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(TEMPORAL_PINS[name]);
    });
  }
});
