// A key two union members declare is written as the type of the member that accepts the whole object.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';

type AnyOrDate = {held: any; a: string} | {held: Date; b: number};
type UnknownOrBigint = {when: unknown; a: string} | {when: bigint; b: number};
type NestedKey = {x: {p: number}; a: string} | {x: {p: number; q: number}; b: number};
type NestedDate = {x: {p: number}; a: string} | {x: {p: number; d: Date}; b: number};
type ArrayItems = {x: any[]; a: string} | {x: Date[]; b: number};
type Three = {held: any; a: string} | {held: Date; b: number} | {held: bigint; c: boolean};

type Lane = {encode: (value: any) => string | undefined; decode: (wire: string) => any; parse: (wire: string) => any};

// Untyped values: a native binary cannot change a typed field in place, as mutate does.
function expectRoundTrips(lanes: Lane[], isValid: (value: unknown) => boolean, makeValues: () => any[]) {
  for (const {encode, decode, parse} of lanes) {
    const values = makeValues();
    const expected = makeValues();
    for (let i = 0; i < values.length; i++) {
      const wire = encode(values[i])!;
      expect(isValid(decode(wire))).toBe(true);
      expect(decode(wire)).toStrictEqual(expected[i]);
      expect(parse(wire)).toStrictEqual(expected[i]);
    }
  }
}

describe('every strategy reads back the type that was written', () => {
  it('a Date beside any', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<AnyOrDate>(),
          decode: createJsonDecoderFn<AnyOrDate>(),
          parse: createJsonParseFn<AnyOrDate>(),
        },
        {
          encode: createJsonEncoderFn<AnyOrDate>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<AnyOrDate>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<AnyOrDate>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<AnyOrDate>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<AnyOrDate>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<AnyOrDate>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<AnyOrDate>(),
      (): any[] => [
        {held: new Date(0), b: 1},
        {held: 'text', a: 'x'},
      ]
    );
  });

  it('a bigint beside unknown', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<UnknownOrBigint>(),
          decode: createJsonDecoderFn<UnknownOrBigint>(),
          parse: createJsonParseFn<UnknownOrBigint>(),
        },
        {
          encode: createJsonEncoderFn<UnknownOrBigint>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<UnknownOrBigint>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<UnknownOrBigint>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<UnknownOrBigint>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<UnknownOrBigint>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<UnknownOrBigint>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<UnknownOrBigint>(),
      (): any[] => [
        {when: 1n, b: 1},
        {when: 1, a: 'x'},
      ]
    );
  });

  it('a nested key the first type does not declare', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<NestedKey>(),
          decode: createJsonDecoderFn<NestedKey>(),
          parse: createJsonParseFn<NestedKey>(),
        },
        {
          encode: createJsonEncoderFn<NestedKey>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<NestedKey>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<NestedKey>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<NestedKey>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<NestedKey>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<NestedKey>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<NestedKey>(),
      (): any[] => [
        {x: {p: 1, q: 2}, b: 1},
        {x: {p: 1}, a: 'x'},
      ]
    );
  });

  it('a nested Date the first type does not declare', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<NestedDate>(),
          decode: createJsonDecoderFn<NestedDate>(),
          parse: createJsonParseFn<NestedDate>(),
        },
        {
          encode: createJsonEncoderFn<NestedDate>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<NestedDate>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<NestedDate>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<NestedDate>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<NestedDate>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<NestedDate>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<NestedDate>(),
      (): any[] => [
        {x: {p: 1, d: new Date(0)}, b: 1},
        {x: {p: 1}, a: 'x'},
      ]
    );
  });

  it('an array of Date beside an array of any', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<ArrayItems>(),
          decode: createJsonDecoderFn<ArrayItems>(),
          parse: createJsonParseFn<ArrayItems>(),
        },
        {
          encode: createJsonEncoderFn<ArrayItems>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<ArrayItems>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<ArrayItems>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<ArrayItems>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<ArrayItems>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<ArrayItems>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<ArrayItems>(),
      (): any[] => [
        {x: [new Date(0)], b: 1},
        {x: ['text'], a: 'x'},
      ]
    );
  });

  it('three members', () => {
    expectRoundTrips(
      [
        {
          encode: createJsonEncoderFn<Three>(),
          decode: createJsonDecoderFn<Three>(),
          parse: createJsonParseFn<Three>(),
        },
        {
          encode: createJsonEncoderFn<Three>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<Three>(undefined, {strategy: 'mutate'}),
          parse: createJsonParseFn<Three>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<Three>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<Three>(undefined, {strategy: 'compact'}),
          parse: createJsonParseFn<Three>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<Three>(),
      (): any[] => [
        {held: new Date(0), b: 1},
        {held: 1n, c: true},
        {held: null, a: 'x'},
      ]
    );
  });
});

it('a value two members accept takes the first type, as before', () => {
  type Shared = {held: any; a: string} | {held: Date; a: string; b?: number};
  const wire = createJsonEncoderFn<Shared>()({held: new Date(0), a: 'x'});
  expect(wire).toBe('{"held":[0,"1970-01-01T00:00:00.000Z"],"a":"x"}');
});

it('a wire written before still reads', () => {
  const old = '{"held":[0,"1970-01-01T00:00:00.000Z"],"a":"x"}';
  expect(createJsonDecoderFn<AnyOrDate>()(old)).toStrictEqual({held: '1970-01-01T00:00:00.000Z', a: 'x'});
  expect(createJsonParseFn<AnyOrDate>()(old)).toStrictEqual({held: '1970-01-01T00:00:00.000Z', a: 'x'});
});

describe('the value form picks the same type', () => {
  it('a Date beside any', () => {
    const sample = {held: new Date(0), b: 1} as AnyOrDate;
    const wire = createJsonEncoderFn(sample)(sample)!;
    expect(createJsonDecoderFn(sample)(wire)).toStrictEqual({held: new Date(0), b: 1});
    expect(createJsonParseFn(sample)(wire)).toStrictEqual({held: new Date(0), b: 1});
  });

  it('marker: both getRunTypeId call shapes give one id', () => {
    const sample = {held: new Date(0), b: 1} as AnyOrDate;
    expect(getRunTypeId(sample)).toBe(getRunTypeId<AnyOrDate>());
  });
});
