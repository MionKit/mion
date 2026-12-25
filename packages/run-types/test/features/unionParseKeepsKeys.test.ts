// A parsed union value keeps the keys of every member that fits it, as the decoders do.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';

type Later = {held: any; a: string} | {a: string; c?: number};
type LaterDate = {d: Date; a: string} | {a: string; c: Date};
type Three = {a: string; x: Date} | {b: Date} | {b: Date; c: Date};
type LaterNested = {n: Later}[];
type NullOr = {a: string} | {b: number} | null;

type Lane = {encode: (value: any) => string | undefined; parse: (wire: string) => any};

const iso = '1970-01-01T00:00:00.000Z';

describe('every strategy keeps a key only a later member declares', () => {
  it('beside a dropped any key', () => {
    const isValid = createValidateFn<Later>();
    for (const parse of [
      createJsonParseFn<Later>(),
      createJsonParseFn<Later>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<Later>(undefined, {strategy: 'compact'}),
    ]) {
      const parsed = parse('{"a":"x","c":1}');
      expect(isValid(parsed)).toBe(true);
      expect(parsed).toStrictEqual({held: undefined, a: 'x', c: 1});
      expect(parse('{"a":"x","c":1,"held":2}')).toStrictEqual({held: 2, a: 'x', c: 1});
      expect(parse('{"a":"x"}')).toStrictEqual({held: undefined, a: 'x'});
    }
  });

  it('a key both sides rebuild', () => {
    for (const {encode, parse} of [
      {encode: createJsonEncoderFn<LaterDate>(), parse: createJsonParseFn<LaterDate>()},
      {
        encode: createJsonEncoderFn<LaterDate>(undefined, {strategy: 'mutate'}),
        parse: createJsonParseFn<LaterDate>(undefined, {strategy: 'mutate'}),
      },
      {
        encode: createJsonEncoderFn<LaterDate>(undefined, {strategy: 'compact'}),
        parse: createJsonParseFn<LaterDate>(undefined, {strategy: 'compact'}),
      },
    ] as Lane[]) {
      expect(parse(encode({d: new Date(0), a: 'x', c: new Date(1)})!)).toStrictEqual({d: new Date(0), a: 'x', c: new Date(1)});
      expect(parse(encode({a: 'x', c: new Date(0)})!)).toStrictEqual({a: 'x', c: new Date(0)});
      expect(parse(encode({d: new Date(0), a: 'x'})!)).toStrictEqual({d: new Date(0), a: 'x'});
    }
  });

  it('each of three members adds its own', () => {
    for (const {encode, parse} of [
      {encode: createJsonEncoderFn<Three>(), parse: createJsonParseFn<Three>()},
      {
        encode: createJsonEncoderFn<Three>(undefined, {strategy: 'mutate'}),
        parse: createJsonParseFn<Three>(undefined, {strategy: 'mutate'}),
      },
      {
        encode: createJsonEncoderFn<Three>(undefined, {strategy: 'compact'}),
        parse: createJsonParseFn<Three>(undefined, {strategy: 'compact'}),
      },
    ] as Lane[]) {
      const wire = encode({a: 'x', x: new Date(0), b: new Date(1), c: new Date(2)})!;
      expect(parse(wire)).toStrictEqual({a: 'x', x: new Date(0), b: new Date(1), c: new Date(2)});
      expect(parse(encode({b: new Date(1), c: new Date(2)})!)).toStrictEqual({b: new Date(1), c: new Date(2)});
      expect(parse(encode({b: new Date(1)})!)).toStrictEqual({b: new Date(1)});
    }
  });

  it('in an array item', () => {
    for (const {encode, parse} of [
      {encode: createJsonEncoderFn<LaterNested>(), parse: createJsonParseFn<LaterNested>()},
      {
        encode: createJsonEncoderFn<LaterNested>(undefined, {strategy: 'mutate'}),
        parse: createJsonParseFn<LaterNested>(undefined, {strategy: 'mutate'}),
      },
      {
        encode: createJsonEncoderFn<LaterNested>(undefined, {strategy: 'compact'}),
        parse: createJsonParseFn<LaterNested>(undefined, {strategy: 'compact'}),
      },
    ] as Lane[]) {
      expect(parse(encode([{n: {a: 'x', c: 1}}, {n: {a: 'y', held: 2}}])!)).toStrictEqual([
        {n: {held: undefined, a: 'x', c: 1}},
        {n: {held: 2, a: 'y'}},
      ]);
    }
  });

  it('beside null', () => {
    const parse = createJsonParseFn<NullOr>();
    expect(parse('{"a":"x","b":1}')).toStrictEqual({a: 'x', b: 1});
    expect(parse('null')).toBe(null);
    expect(() => parse('{}')).toThrow();
  });
});

it('the decoder gives the same keys', () => {
  const wire = `{"a":"x","d":"${iso}","c":"${iso}"}`;
  expect(createJsonDecoderFn<LaterDate>()(wire)).toStrictEqual(createJsonParseFn<LaterDate>()(wire));
});

describe('a member that does not fit adds nothing', () => {
  it('clone and compact drop its key', () => {
    for (const parse of [createJsonParseFn<Later>(), createJsonParseFn<Later>(undefined, {strategy: 'compact'})]) {
      expect(parse('{"a":"x","c":"bad"}')).toStrictEqual({held: undefined, a: 'x'});
    }
  });

  it('mutate leaves it as it came, like any undeclared key', () => {
    const parse = createJsonParseFn<LaterDate>(undefined, {strategy: 'mutate'});
    expect(parse(`{"a":"x","d":"${iso}","c":"bad"}`)).toStrictEqual({d: new Date(0), a: 'x', c: 'bad'});
  });
});

describe('a parser that refuses unknown keys picks as before', () => {
  it('checkUnknowns writes no key back', () => {
    for (const parse of [
      createJsonParseFn<Later>(undefined, {checkUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'mutate', checkUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'compact', checkUnknowns: true}),
    ]) {
      expect(parse('{"a":"x","c":1}')).toStrictEqual({a: 'x', c: 1});
    }
  });

  it('checkUnknowns', () => {
    for (const parse of [
      createJsonParseFn<Later>(undefined, {checkUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'mutate', checkUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'compact', checkUnknowns: true}),
    ]) {
      expect(parse('{"a":"x","held":2}')).toStrictEqual({held: 2, a: 'x'});
      expect(() => parse('{"a":"x","c":"bad"}')).toThrow();
      expect(() => parse('{"a":"x","zz":1}')).toThrow();
    }
  });

  it('checkUnionUnknowns', () => {
    for (const parse of [
      createJsonParseFn<Later>(undefined, {checkUnionUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'mutate', checkUnionUnknowns: true}),
      createJsonParseFn<Later>(undefined, {strategy: 'compact', checkUnionUnknowns: true}),
    ]) {
      expect(() => parse('{"a":"x","zz":1}')).toThrow();
    }
  });
});

describe('the value form keeps the key too', () => {
  it('beside a dropped any key', () => {
    const sample = {a: 'x', c: 1} as Later;
    expect(createJsonParseFn(sample)('{"a":"x","c":1}')).toStrictEqual({held: undefined, a: 'x', c: 1});
  });

  it('marker: both getRunTypeId call shapes give one id', () => {
    const sample = {a: 'x', c: 1} as Later;
    expect(getRunTypeId(sample)).toBe(getRunTypeId<Later>());
  });
});
