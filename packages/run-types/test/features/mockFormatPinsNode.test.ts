import {describe, expect, it} from 'vitest';
import {FORMAT_URL} from '../suites/generated-mocks/FormatNode.ts';
import {FORMAT_PINS, pinOf} from '../util/mockFormatPins.ts';

describe('the seeded values of each URL format', () => {
  for (const [name, testCase] of Object.entries(FORMAT_URL)) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(FORMAT_PINS[name]);
      for (const options of testCase.options ?? []) {
        expect(pinOf(testCase, options)).toBe(FORMAT_PINS[`${name} ${Object.keys(options).join()}`]);
      }
    });
  }
});
