import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

// Round trips of types whose scriptc wire type is new; the strict scriptc suite checks the void and no-data encoders.
describe('JSON round trips with a printed wire type', () => {
  it('a void root decodes as undefined on static <T>() and reflection (val) forms', () => {
    const json = createJsonEncoderFn<void>()(undefined)!;
    expect(json).toBe('[null]');
    expect(createJsonDecoderFn<undefined>()(json)).toBe(undefined);
    expect(createJsonDecoderFn(undefined)(json)).toBe(undefined);
  });

  it('a property whose union has no data member decodes without it on static <T>() and reflection (val) forms', () => {
    type Buffered = {x: ArrayBufferLike; y: number};
    const blob: Buffered = {x: new ArrayBuffer(2), y: 5};
    const json = createJsonEncoderFn<Buffered>()(blob)!;
    expect(json).toBe('{"y":5}');
    expect(createJsonEncoderFn(blob)(blob)).toBe(json);
    expect(createJsonDecoderFn<Buffered>()(json)).toEqual({y: 5});
    expect(createJsonDecoderFn(blob)(json)).toEqual({y: 5});
  });
});
