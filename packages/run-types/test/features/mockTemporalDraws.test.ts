// The draws of the Temporal mocks, pinned: the walker and generated functions run the same registered helpers.

import {describe, expect, it} from 'vitest';
import {MockRandom} from '@mionjs/run-types/mocking';
import {mockTemporal} from '../../src/mocking/mockTemporal.ts';
import {RunTypeSubKind} from '../../src/go-generated/runTypeKind.generated.ts';

const PINNED: Record<string, string[]> = {
  Instant: [
    '1996-02-25T16:02:21.624Z | 2096-07-26T19:11:25.563Z > 0.19954722630791366',
    '2069-09-24T19:11:00.438Z | 2075-09-17T05:40:46.414Z > 0.5008966233581305',
    '2032-02-11T00:46:59.645Z | 2058-01-16T13:30:40.05Z > 0.5981040478218347',
  ],
  PlainDate: [
    '1996-12-06 | 2008-12-23 > 0.34374208888038993',
    '2069-10-15 | 2050-07-01 > 0.6428529745899141',
    '2032-09-17 | 2011-07-02 > 0.07244535814970732',
  ],
  PlainTime: [
    '04:58:11 | 07:55:47 > 0.34374208888038993',
    '18:48:30 | 14:31:01 > 0.6428529745899141',
    '11:40:35 | 07:31:02 > 0.07244535814970732',
  ],
  PlainDateTime: [
    '1996-12-06T07:55:47 | 2014-01-14T14:17:07 > 0.7496121705044061',
    '2069-10-15T14:31:01 | 2053-11-21T09:49:01 > 0.017789018340408802',
    '2032-09-17T07:31:02 | 1979-05-22T22:42:23 > 0.6437271134927869',
  ],
  ZonedDateTime: [
    '1996-12-06T07:55:47+00:00[UTC] | 2014-01-14T14:17:07+00:00[UTC] > 0.7496121705044061',
    '2069-10-15T14:31:01+00:00[UTC] | 2053-11-21T09:49:01+00:00[UTC] > 0.017789018340408802',
    '2032-09-17T07:31:02+00:00[UTC] | 1979-05-22T22:42:23+00:00[UTC] > 0.6437271134927869',
  ],
  PlainYearMonth: [
    '1996-12 | 2008-12 > 0.34374208888038993',
    '2069-10 | 2050-07 > 0.6428529745899141',
    '2032-09 | 2011-07 > 0.07244535814970732',
  ],
  PlainMonthDay: [
    '12-06 | 12-23 > 0.34374208888038993',
    '10-15 | 07-01 > 0.6428529745899141',
    '09-17 | 07-02 > 0.07244535814970732',
  ],
  Duration: [
    'P1Y11M5DT7H55M47S | P2Y13DT14H17M7S > 0.7496121705044061',
    'P4Y9M14DT14H31M1S | P3Y10M20DT9H49M1S > 0.017789018340408802',
    'P2Y8M16DT7H31M2S | P4M21DT22H42M23S > 0.6437271134927869',
  ],
};

describe('mocks of the Temporal types', () => {
  for (const [name, pinned] of Object.entries(PINNED)) {
    it(name, () => {
      const subKind = RunTypeSubKind[`temporal${name}` as keyof typeof RunTypeSubKind];
      const drawn = [1, 2, 42].map((seed) => {
        const random = new MockRandom(seed);
        const values = [1, 2].map(() => String(mockTemporal(subKind, undefined, random)));
        return `${values.join(' | ')} > ${random.float()}`;
      });
      expect(drawn).toEqual(pinned);
    });
  }

  it('without Temporal in the runtime, the message names the polyfill', () => {
    const {Temporal: kept} = globalThis;
    Reflect.deleteProperty(globalThis, 'Temporal');
    try {
      expect(() => mockTemporal(RunTypeSubKind.temporalPlainDate, undefined, new MockRandom(1))).toThrow(
        '[mion] Temporal is not available in this runtime. Temporal ships natively in Node 26+ / modern browsers; ' +
          "on older runtimes install a polyfill (e.g. `globalThis.Temporal = require('temporal-polyfill').Temporal`)."
      );
    } finally {
      Object.defineProperty(globalThis, 'Temporal', {value: kept, configurable: true, writable: true});
    }
  });
});
