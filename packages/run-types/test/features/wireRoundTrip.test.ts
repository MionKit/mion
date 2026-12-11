import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';

// Types whose scriptc wire type is new: an unregistered class, a void root, a property whose union has no data member.
describe('JSON round trips with a printed wire type', () => {
  it('an unregistered class decodes and parses on static <T>() and reflection (val) forms', () => {
    class Point {
      x = 0;
      y = 0;
    }
    const point = new Point();
    point.x = 3;
    point.y = 4;
    const pointJson = createJsonEncoderFn<Point>()(point)!;
    expect(pointJson).toBe('{"x":3,"y":4}');
    expect(createJsonEncoderFn(point)(point)).toBe(pointJson);
    expect(createJsonDecoderFn<Point>()(pointJson)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(point)(pointJson)).toMatchObject({x: 3, y: 4});
    const parseStatic = createJsonParseFn<Point>();
    const parseReflect = createJsonParseFn(point);
    expect(parseStatic(pointJson)).toMatchObject({x: 3, y: 4});
    expect(parseReflect(pointJson)).toMatchObject({x: 3, y: 4});
    expect(() => parseStatic('{"x":"3","y":4}')).toThrow();
    expect(() => parseReflect('{"x":"3","y":4}')).toThrow();
  });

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
