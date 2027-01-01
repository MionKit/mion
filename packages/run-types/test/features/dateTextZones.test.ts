// A date text without an offset is UTC on every machine, as the limits of a type are.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonParseFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

class Meeting {
  at: Date = new Date(0);
}
type Places = {
  at: Date;
  maybe?: Date;
  list: Date[];
  pair: [Date, string];
  byKey: Map<string, Date>;
  days: Set<Date>;
  byName: Record<string, Date>;
  either: Date | number;
  meeting: Meeting;
};

const LOCAL = '2020-01-01T10:00:00';
const MOMENT = Date.UTC(2020, 0, 1, 10);
const at = new Date(MOMENT);
const meeting = new Meeting();
meeting.at = at;
const places: Places = {
  at,
  maybe: at,
  list: [at],
  pair: [at, 'x'],
  byKey: new Map([['a', at]]),
  days: new Set([at]),
  byName: {a: at},
  either: at,
  meeting,
};
const placesText = `{"at":"${LOCAL}","maybe":"${LOCAL}","list":["${LOCAL}"],"pair":["${LOCAL}","x"],"byKey":[["a","${LOCAL}"]],"days":["${LOCAL}"],"byName":{"a":"${LOCAL}"},"either":"${LOCAL}","meeting":{"at":"${LOCAL}"}}`;

function inEachZone(check: (zone: string) => void): void {
  const hostZone = process.env.TZ;
  try {
    for (const zone of ['America/New_York', 'Asia/Tokyo', 'UTC']) {
      process.env.TZ = zone;
      // The machine itself reads it in its own zone.
      expect(new Date(LOCAL).getTime() === MOMENT, zone).toBe(zone === 'UTC');
      check(zone);
    }
  } finally {
    if (hostZone === undefined) delete process.env.TZ;
    else process.env.TZ = hostZone;
  }
}

/** What every road reads `text` as: a moment, or NaN. **/
function readByEach(text: string): number[] {
  const json = JSON.stringify(text);
  return [
    createJsonDecoderFn<Date>()(json),
    createJsonDecoderFn<Date>(undefined, {strategy: 'mutate'})(json),
    createJsonDecoderFn<Date>(undefined, {strategy: 'compact'})(json),
    createJsonDecoderFn(at)(json),
    createRestoreFromJsonFn<Date>()(text),
    createRestoreFromJsonFn<Date>(undefined, {strategy: 'mutate'})(text),
    createRestoreFromJsonFn<Date>(undefined, {strategy: 'compact'})(text),
    createRestoreFromJsonFn(at)(text),
  ].map((date) => date.getTime());
}

function parseByEach(text: string): number[] {
  const json = JSON.stringify(text);
  return [
    createParseFn<Date>()(text),
    createParseFn<Date>(undefined, {strategy: 'mutate'})(text),
    createParseFn<Date>(undefined, {strategy: 'compact'})(text),
    createParseFn(at)(text),
    createJsonParseFn<Date>()(json),
    createJsonParseFn<Date>(undefined, {strategy: 'mutate'})(json),
    createJsonParseFn<Date>(undefined, {strategy: 'compact'})(json),
    createJsonParseFn(at)(json),
  ].map((date) => date.getTime());
}

describe('a date text in JSON', () => {
  it('is UTC without an offset, in every function and both call shapes', () => {
    inEachZone((zone) => {
      for (const text of [LOCAL, '2020-01-01T10:00', '2020-01-01T10:00:00.000', '2020-01-01 10:00', '2020-01-01t10:00:00']) {
        expect([...readByEach(text), ...parseByEach(text)], `${zone} ${text}`).toEqual(Array(16).fill(MOMENT));
      }
      expect(readByEach('+002020-01-01T10:00:00'), zone).toEqual(Array(8).fill(MOMENT));
    });
  });

  it('keeps its own offset, and a date alone stays UTC', () => {
    inEachZone((zone) => {
      for (const text of ['2020-01-01T10:00:00Z', '2020-01-01T05:00:00-05:00', '2020-01-01T19:00:00.000+09:00']) {
        expect([...readByEach(text), ...parseByEach(text)], `${zone} ${text}`).toEqual(Array(16).fill(MOMENT));
      }
      expect(readByEach('2020-01-01'), zone).toEqual(Array(8).fill(Date.UTC(2020, 0, 1)));
    });
  });

  it('is UTC wherever the date sits', () => {
    inEachZone((zone) => {
      expect(createJsonDecoderFn<Places>()(placesText), zone).toEqual(places);
      expect(createJsonDecoderFn(places)(placesText), zone).toEqual(places);
      expect(createJsonDecoderFn<Places>(undefined, {strategy: 'mutate'})(placesText), zone).toEqual(places);
      expect(createRestoreFromJsonFn<Places>()(JSON.parse(placesText)), zone).toEqual(places);
      expect(createJsonParseFn<Places>()(placesText), zone).toEqual(places);
      expect(createJsonParseFn(places)(placesText), zone).toEqual(places);
      expect(createParseFn<Places>(undefined, {strategy: 'mutate'})(JSON.parse(placesText)), zone).toEqual(places);
    });
  });

  it('agrees with a limit written the same way', () => {
    type Slot = TF.Date<{min: '2020-01-01T10:00:00'; max: '2020-01-01T10:00:00'}>;
    inEachZone((zone) => {
      const json = JSON.stringify(LOCAL);
      expect(createJsonParseFn<Slot>()(json).getTime(), zone).toBe(MOMENT);
      expect(createValidateFn<Slot>()(createJsonDecoderFn<Slot>()(json)), zone).toBe(true);
      expect(createGetValidationErrorsFn<Slot>()(createParseFn<Slot>()(LOCAL)), zone).toEqual([]);
    });
  });

  it('reads a text with no time in the zone of the machine, as before', () => {
    inEachZone((zone) => {
      for (const text of ['Jan 1 2020', '2020 5', '2020-01 5']) {
        expect(readByEach(text), `${zone} ${text}`).toEqual(Array(8).fill(new Date(text).getTime()));
      }
    });
  });

  it('reads what is no date text as before', () => {
    for (const text of ['x', '', '2020-01-01T', '2020-02-30T25:00', '2020-01-01T10:00:00 x']) {
      expect(readByEach(text), text).toEqual(Array(8).fill(NaN));
      expect(() => createParseFn<Date>()(text), text).toThrow();
    }
  });

  it('leaves what is no text for the check, in a field', () => {
    type Loose = {at: Date; either: Date | number | null; list: (Date | boolean)[]};
    const read = {at: 5, either: null, list: [true, false]};
    expect(createRestoreFromJsonFn<Loose>()({...read})).toEqual(read);
    expect(createRestoreFromJsonFn<Loose>(undefined, {strategy: 'mutate'})({...read})).toEqual(read);
  });

  it('leaves what is no text for the check, at the root', () => {
    for (const value of [null, 5, true, undefined, [], {}]) {
      expect(createRestoreFromJsonFn<Date>()(value), String(value)).toEqual(value);
      expect(createRestoreFromJsonFn<Date>(undefined, {strategy: 'compact'})(value), String(value)).toEqual(value);
    }
  });

  it('keeps a Date as it is', () => {
    expect(createRestoreFromJsonFn<Date>()(at)).toBe(at);
  });
});
