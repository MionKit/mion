import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

// The scriptc lane builds this file from `--target scriptc` output without --strict, so whole-value expects add no pin.
describe('scriptc target wire decode', () => {
  // The root undefined decode runs natively in scriptcStrictFastPath; void is here, its result unread (SC1090).
  it('a root void decodes from its [null] envelope on static <T>() and reflection (val) forms', () => {
    const voidSample: void = undefined;
    const decodeStatic = createJsonDecoderFn<void>();
    const decodeReflect = createJsonDecoderFn(voidSample);
    expect(() => decodeStatic('[null]')).not.toThrow();
    expect(() => decodeReflect('[null]')).not.toThrow();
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
