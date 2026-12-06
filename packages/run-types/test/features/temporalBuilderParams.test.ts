// A params-less temporal builder call gets its injected entry in the first slot: it must read it as the entry, not as
// the format params (an entry is an object too, an array in the JS emit modes), and return the real runtype.
import {describe, expect, it} from 'vitest';
import {getRunTypeId} from '@mionjs/run-types';
import * as TFT from '@mionjs/run-types/formats/temporal';

describe('temporal builders', () => {
  it('resolve a params-less call to the type-first runtype', () => {
    expect(TFT.instant().id).toBe(getRunTypeId<Temporal.Instant>());
    expect(TFT.plainDate().id).toBe(getRunTypeId<Temporal.PlainDate>());
    expect(TFT.zonedDateTime().id).toBe(getRunTypeId<Temporal.ZonedDateTime>());
  });

  it('keep the params of a call that passes them', () => {
    expect(TFT.instant({min: '2020-01-01T00:00:00Z'}).formatAnnotation?.params).toEqual({min: '2020-01-01T00:00:00Z'});
  });
});
