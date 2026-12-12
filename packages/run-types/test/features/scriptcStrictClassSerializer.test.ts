import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn} from '@mionjs/run-types';

let pointBuilds = 0;

export class Point {
  x = 0;
  y = 0;
}

registerClassSerializer(Point, {
  deserialize: (data) => {
    pointBuilds++;
    const point = new Point();
    point.x = data.x;
    point.y = data.y;
    return point;
  },
});

export class Money {
  constructor(public cents: number = 0) {}
}

registerClassSerializer(Money, {
  serialize: (money: Money): string => String(money.cents),
  deserialize: (cents) => new Money(Number(cents)),
});

const samplePoint = new Point();
samplePoint.x = 3;
samplePoint.y = 4;

// Own strict suite: a class instance reaching untyped code (the reflection forms, the test runner) adds scriptc
// dynamic-tier functions program-wide, so these cases keep their own pin.
describe('scriptc strict class serializers', () => {
  // Under scriptc the public decoders return a data copy of the class, so these check the data and that the handler ran.
  it('a registered class round-trips through its handler on static <T>() and reflection (val) forms', () => {
    const json = createJsonEncoderFn<Point>()(samplePoint)!;
    expect(json).toBe('{"x":3,"y":4}');
    expect(createJsonEncoderFn(samplePoint)(samplePoint)).toBe(json);
    const before = pointBuilds;
    expect(createJsonDecoderFn<Point>()(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(samplePoint)(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonParseFn<Point>()(json)).toMatchObject({x: 3, y: 4});
    expect(pointBuilds - before).toBe(3);
    expect(() => createJsonParseFn(samplePoint)('{"x":"3","y":4}')).toThrow();
  });

  it('a registered serialize owns the wire on static <T>() and reflection (val) forms', () => {
    const money = new Money(250);
    const json = createJsonEncoderFn<Money>()(money)!;
    expect(json).toBe('"250"');
    expect(createJsonEncoderFn(money)(money)).toBe(json);
    expect(createJsonDecoderFn<Money>()(json).cents).toBe(250);
    expect(createJsonDecoderFn(money)(json).cents).toBe(250);
  });

  it('a registered class inside a union round-trips on static <T>() and reflection (val) forms', () => {
    type PointOrZ = Point | {z: number};
    const value = samplePoint as PointOrZ;
    const json = createJsonEncoderFn<PointOrZ>()(value)!;
    expect(createJsonEncoderFn(value)(value)).toBe(json);
    expect(createJsonDecoderFn<PointOrZ>()(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(value)(json)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn<PointOrZ>()(createJsonEncoderFn<PointOrZ>()({z: 1})!)).toMatchObject({z: 1});
  });

  it('an unregistered class decodes and parses on static <T>() and reflection (val) forms', () => {
    class Spot {
      x = 0;
      y = 0;
    }
    const spot = new Spot();
    spot.x = 3;
    spot.y = 4;
    const spotJson = createJsonEncoderFn<Spot>()(spot)!;
    expect(spotJson).toBe('{"x":3,"y":4}');
    expect(createJsonEncoderFn(spot)(spot)).toBe(spotJson);
    expect(createJsonDecoderFn<Spot>()(spotJson)).toMatchObject({x: 3, y: 4});
    expect(createJsonDecoderFn(spot)(spotJson)).toMatchObject({x: 3, y: 4});
    const parseStatic = createJsonParseFn<Spot>();
    const parseReflect = createJsonParseFn(spot);
    expect(parseStatic(spotJson)).toMatchObject({x: 3, y: 4});
    expect(parseReflect(spotJson)).toMatchObject({x: 3, y: 4});
    expect(() => parseStatic('{"x":"3","y":4}')).toThrow();
    expect(() => parseReflect('{"x":"3","y":4}')).toThrow();
  });
});
