import {describe, expect, it} from 'vitest';
import {FORMAT_URL} from '../suites/generated-mocks/FormatNode.ts';
import {FORMAT_TEMPORAL} from '../suites/generated-mocks/FormatTemporal.ts';
import {TEMPORAL_PINS} from '../util/mockDatePins.ts';
import {FORMAT_PINS, pinOf} from '../util/mockFormatPins.ts';

const PINS = {...FORMAT_PINS, ...TEMPORAL_PINS};

describe('the seeded values of each URL and Temporal format', () => {
  for (const [name, testCase] of Object.entries({...FORMAT_URL, ...FORMAT_TEMPORAL})) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(PINS[name]);
      for (const options of testCase.options ?? []) {
        expect(pinOf(testCase, options)).toBe(PINS[`${name} ${Object.keys(options).join()}`]);
      }
    });
  }
});
