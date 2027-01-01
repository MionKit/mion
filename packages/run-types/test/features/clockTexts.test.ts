import {expect, it} from 'vitest';
import '@mionjs/run-types/formats';
import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {
  dateStrToMs,
  isDateString_YMD,
  isTimeString_HHmm,
  isTimeString_HHmmss,
  isTimeString_ISO,
  isTimeString_ISO_TZ,
  timeStrToMs,
} from '../../src/formats/datetime/dateTime-pure-fns.ts';
// Shared with clock_texts_test.go beside it, which reads each text as a limit.
import rows from '../../../../ts-go-runtypes/pkg/cachegen/typefunctions/formats/datetime/testdata/clock_texts.json' with {type: 'json'};

const utils = getRTUtils();
type IsText = (text: string) => boolean;
type ToMs = (text: string, layout: string) => number;
const isDate = utils.getPureFn(isDateString_YMD) as IsText;
const dateMs = utils.getPureFn(dateStrToMs) as ToMs;
const timeMs = utils.getPureFn(timeStrToMs) as ToMs;
const isTime: Record<string, IsText> = {
  ISO: utils.getPureFn(isTimeString_ISO_TZ) as IsText,
  'HH:mm:ss[.mmm]TZ': utils.getPureFn(isTimeString_ISO_TZ) as IsText,
  'HH:mm:ss[.mmm]': utils.getPureFn(isTimeString_ISO) as IsText,
  'HH:mm:ss': utils.getPureFn(isTimeString_HHmmss) as IsText,
  'HH:mm': utils.getPureFn(isTimeString_HHmm) as IsText,
};

/** As the built check reads a value; null when the layout refuses it. */
function readValue(kind: string, layout: string, text: string): number | null {
  if (kind === 'time') return isTime[layout]!(text) ? timeMs(text, layout) : null;
  const [date, time] = [text.substring(0, 10), text.substring(11)];
  // An empty layout is an hour-first time beside a date.
  return isDate(date) && isTime[layout]!(time) ? dateMs(date, 'ISO') + timeMs(time, '') : null;
}

it('a value reads as the shared table says', () => {
  expect(rows.length).toBeGreaterThan(0);
  expect(rows.map((row) => [row.text, readValue(row.kind, row.layout, row.text)])).toEqual(
    rows.map((row) => [row.text, row.value])
  );
});

it('a value and a limit of one text are the same moment', () => {
  const both = rows.filter((row) => row.value !== null && row.limit !== null);
  expect(both.length).toBeGreaterThan(50);
  expect(both.filter((row) => row.value !== row.limit)).toEqual([]);
});
