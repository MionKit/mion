import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

// Decodes the scriptc lane builds from `--target scriptc` output without --strict, so whole-value expects add no pin.
describe('scriptc target wire decode', () => {
  it('a root undefined or void decodes from its [null] envelope on static <T>() and reflection (val) forms', () => {
    const sample: undefined = undefined;
    expect(createJsonDecoderFn<undefined>()('[null]')).toBe(undefined);
    expect(createJsonDecoderFn(sample)('[null]')).toBe(undefined);
    // scriptc refuses to read a void call's result (SC1090), so the void decoder is only called.
    const decodeVoid = createJsonDecoderFn<void>();
    expect(() => decodeVoid('[null]')).not.toThrow();
  });

  it('a no-data union property round-trips dropped on static <T>() and reflection (val) forms', () => {
    type Buffered = {x: ArrayBufferLike; y: number};
    const buffered: Buffered = {x: new ArrayBuffer(2), y: 5};
    const json = createJsonEncoderFn<Buffered>()(buffered)!;
    expect(json).toBe('{"y":5}');
    expect(createJsonEncoderFn(buffered)(buffered)).toBe(json);
    expect(createJsonDecoderFn<Buffered>()(json)).toEqual({y: 5});
    expect(createJsonDecoderFn(buffered)(json)).toEqual({y: 5});
  });
});
