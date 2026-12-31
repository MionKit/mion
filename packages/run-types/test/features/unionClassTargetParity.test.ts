import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

let tickBuilds = 0;

export class ParityTick {
  constructor(public n: string) {}
}
registerClassSerializer(ParityTick, {
  deserialize: (data) => {
    tickBuilds++;
    return new ParityTick(data.n);
  },
});

export class ParitySubTick extends ParityTick {
  constructor(n: string) {
    super(n);
  }
}

export class ParityTock {
  constructor(public n: string) {}
}
registerClassSerializer(ParityTock, {deserialize: (data) => new ParityTock(data.n)});

export class ParityLate {
  constructor(public late: string) {}
}

class ParityFree {
  constructor(public f: string) {}
}

type TickOrRecord = ParityTick | Record<string, string>;
type PointOrTick = {n: string} | ParityTick;
type TickOrTock = ParityTick | ParityTock;
type FreeOrMore = {f: string; g?: string} | ParityFree;
type LateOrRecord = ParityLate | Record<string, string>;

// Runs on Node and as a scriptc binary, so each expected JSON is what both must write.
describe('a union with a class picks the same member on every target', () => {
  it('a class beside a record, on static <T>() and reflection (val) forms', () => {
    const tick: TickOrRecord = new ParityTick('x');
    const encode = createJsonEncoderFn<TickOrRecord>();
    expect(encode(tick)).toBe('[0,{"n":"x"}]');
    expect(createJsonEncoderFn(tick as TickOrRecord)(tick)).toBe('[0,{"n":"x"}]');
    expect(encode({n: 'x'})).toBe('[1,{"n":"x"}]');
    expect(createJsonEncoderFn<TickOrRecord>(undefined, {strategy: 'compact'})(tick)).toBe('[0,["x"]]');
  });

  it('only the exact class counts: not a subclass, an own `constructor` key or an object with no prototype', () => {
    const encode = createJsonEncoderFn<TickOrRecord>();
    expect(encode(new ParitySubTick('x'))).toBe('[1,{"n":"x"}]');
    expect(encode({n: 'x', constructor: 'y'})).toBe('[1,{"n":"x","constructor":"y"}]');
    const bare = Object.create(null) as Record<string, string>;
    bare['n'] = 'x';
    expect(encode(bare)).toBe('[1,{"n":"x"}]');
  });

  it('a class not registered yet is written by its shape', () => {
    const encode = createJsonEncoderFn<LateOrRecord>();
    expect(encode(new ParityLate('x'))).toBe('[1,{"late":"x"}]');
    registerClassSerializer(ParityLate, {deserialize: (data) => new ParityLate(data.late)});
    expect(encode(new ParityLate('x'))).toBe('[0,{"late":"x"}]');
  });

  it('a class beside a plain object of its shape, on static <T>() and reflection (val) forms', () => {
    const plain: PointOrTick = {n: 'x'};
    const encode = createJsonEncoderFn<PointOrTick>();
    expect(encode(plain)).toBe('[0,{"n":"x"}]');
    expect(createJsonEncoderFn(plain as PointOrTick)(plain)).toBe('[0,{"n":"x"}]');
    expect(encode(new ParityTick('x'))).toBe('[0,{"n":"x"}]');
    expect(encode(new ParitySubTick('x'))).toBe('[0,{"n":"x"}]');
    expect(createJsonEncoderFn<PointOrTick>(undefined, {strategy: 'compact'})(plain)).toBe('[0,["x"]]');
    expect(createJsonEncoderFn<PointOrTick[]>()([new ParityTick('a'), {n: 'b'}])).toBe('[[0,{"n":"a"}],[0,{"n":"b"}]]');
  });

  it('decodes the class index through its handler, and the other index without it', () => {
    const before = tickBuilds;
    expect(createJsonDecoderFn<PointOrTick>()('[0,{"n":"x"}]')).toMatchObject({n: 'x'});
    expect(tickBuilds - before).toBe(1);
    const decode = createJsonDecoderFn<TickOrRecord>();
    decode('[0,{"n":"x"}]');
    expect(tickBuilds - before).toBe(2);
    decode('[1,{"n":"x"}]');
    expect(tickBuilds - before).toBe(2);
  });

  it('two classes of one shape', () => {
    const encode = createJsonEncoderFn<TickOrTock>();
    expect(encode(new ParityTick('x'))).toBe('[0,{"n":"x"}]');
    expect(encode(new ParityTock('x'))).toBe('[1,{"n":"x"}]');
  });

  it('an unregistered class beside an object with one more optional key', () => {
    const encode = createJsonEncoderFn<FreeOrMore>();
    expect(encode(new ParityFree('x'))).toBe('[0,{"f":"x"}]');
    expect(encode({f: 'x'})).toBe('[0,{"f":"x"}]');
  });

  it('a property that is a class in one member and a plain object in another', () => {
    const encode = createJsonEncoderFn<{a: ParityTick} | {a: {n: string; m?: string}}>();
    expect(encode({a: new ParityTick('x')})).toBe('{"a":[0,{"n":"x"}]}');
    expect(encode({a: {n: 'x', m: 'y'}})).toBe('{"a":[0,{"n":"x"}]}');
  });
});
