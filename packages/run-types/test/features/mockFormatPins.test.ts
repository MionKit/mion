import {describe, expect, it} from 'vitest';
import {FORMAT_BIGINT, FORMAT_NUMBER, FORMAT_STRING} from '../suites/generated-mocks/Format.ts';
import {FORMAT_DATE} from '../suites/generated-mocks/FormatDate.ts';
import {DATE_PINS} from '../util/mockDatePins.ts';
import {FORMAT_PINS, pinOf} from '../util/mockFormatPins.ts';

const PINS = {...FORMAT_PINS, ...DATE_PINS};

describe('the seeded values of each format', () => {
  for (const [name, testCase] of Object.entries({...FORMAT_STRING, ...FORMAT_NUMBER, ...FORMAT_BIGINT, ...FORMAT_DATE})) {
    it(testCase.title, () => {
      expect(pinOf(testCase, {})).toBe(PINS[name]);
      for (const options of testCase.options ?? []) {
        expect(pinOf(testCase, options)).toBe(PINS[`${name} ${Object.keys(options).join()}`]);
      }
    });
  }
});
