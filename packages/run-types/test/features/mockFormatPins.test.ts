import {describe, expect, it} from 'vitest';
import {FORMAT_BIGINT, FORMAT_NUMBER, FORMAT_STRING} from '../suites/generated-mocks/Format.ts';
import {FORMAT_PINS, pinOf} from '../util/mockFormatPins.ts';

describe('the seeded values of each format', () => {
  for (const [name, testCase] of Object.entries({...FORMAT_STRING, ...FORMAT_NUMBER, ...FORMAT_BIGINT})) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(FORMAT_PINS[name]);
      for (const options of testCase.options ?? []) {
        expect(pinOf(testCase, options)).toBe(FORMAT_PINS[`${name} ${Object.keys(options).join()}`]);
      }
    });
  }
});
