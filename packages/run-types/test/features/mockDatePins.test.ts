import {describe, expect, it} from 'vitest';
import {FORMAT_DATE, FORMAT_DATE_TIME, FORMAT_NATIVE_DATE, FORMAT_TIME} from '../suites/generated-mocks/FormatDate.ts';
import {DATE_PINS} from '../util/mockDatePins.ts';
import {pinOf} from '../util/mockFormatPins.ts';

describe('the seeded values of each date and time format', () => {
  for (const [name, testCase] of Object.entries({...FORMAT_DATE, ...FORMAT_TIME, ...FORMAT_DATE_TIME, ...FORMAT_NATIVE_DATE})) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(DATE_PINS[name]);
      for (const options of testCase.options ?? []) {
        expect(pinOf(testCase, options)).toBe(DATE_PINS[`${name} ${Object.keys(options).join()}`]);
      }
    });
  }
});
