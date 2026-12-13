// Every JSON strategy writes the same data: clone, mutate and compact agree with DataOnly<T> and with each other.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';

type OptionalRegExp = {a: number; r?: RegExp};

describe('an optional RegExp property is left out', () => {
  it('on every strategy', () => {
    const value: OptionalRegExp = {a: 1, r: /x/};
    expect(createJsonEncoderFn<OptionalRegExp>()(value)).toBe('{"a":1}');
    expect(createJsonEncoderFn<OptionalRegExp>(undefined, {strategy: 'mutate'})({a: 1, r: /x/})).toBe('{"a":1}');
    expect(createJsonEncoderFn<OptionalRegExp>(undefined, {strategy: 'compact'})(value)).toBe('[1]');
  });

  it('marker: both getRunTypeId call shapes give one id', () => {
    const value: OptionalRegExp = {a: 1};
    expect(getRunTypeId(value)).toBe(getRunTypeId<OptionalRegExp>());
  });

  it('decodes back without the property', () => {
    expect(createJsonDecoderFn<OptionalRegExp>()('{"a":1}')).toEqual({a: 1});
  });
});

// TypeScript reads a JSDoc tag only on its own line, never after `;` on the member's line.
type HiddenInUnion =
  | {
      kind: 'a';
      /** @nonEnumerable */
      hidden?: string;
    }
  | {kind: 'b'; n: number};

describe('a @nonEnumerable member of a union arm follows the lone-object rule', () => {
  it('leaves out a non-enumerable value and writes an enumerable one on every strategy', () => {
    const withHidden = (enumerable: boolean): HiddenInUnion => {
      const value = {kind: 'a'} as HiddenInUnion;
      Object.defineProperty(value, 'hidden', {value: 'h', enumerable, writable: true, configurable: true});
      return value;
    };
    const cloneEncode = createJsonEncoderFn<HiddenInUnion>();
    const mutateEncode = createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'mutate'});
    const compactEncode = createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'compact'});
    const compactDecode = createJsonDecoderFn<HiddenInUnion>(undefined, {strategy: 'compact'});
    expect(cloneEncode(withHidden(false))).toBe('{"kind":"a"}');
    expect(mutateEncode(withHidden(false))).toBe('{"kind":"a"}');
    expect(compactDecode(compactEncode(withHidden(false))!)).toEqual({kind: 'a'});
    expect(cloneEncode(withHidden(true))).toBe('{"kind":"a","hidden":"h"}');
    expect(mutateEncode(withHidden(true))).toBe('{"kind":"a","hidden":"h"}');
    expect(compactDecode(compactEncode(withHidden(true))!)).toEqual({kind: 'a', hidden: 'h'});
  });
});

type ProtoNamed = {toString?: string; valueOf?: number; a: number};

describe('a property named like an Object.prototype member reads only an own key', () => {
  it('an absent optional is absent on every strategy', () => {
    // TypeScript refuses `{a: 1}` here: it reads the inherited toString function as the member.
    const absent: ProtoNamed = JSON.parse('{"a":1}');
    expect(createJsonEncoderFn<ProtoNamed>()(absent)).toBe('{"a":1}');
    expect(createJsonEncoderFn<ProtoNamed>(undefined, {strategy: 'mutate'})(JSON.parse('{"a":1}'))).toBe('{"a":1}');
    const compact = createJsonEncoderFn<ProtoNamed>(undefined, {strategy: 'compact'})(absent);
    expect(compact).toBe('[0,null,1]');
    expect(createJsonDecoderFn<ProtoNamed>(undefined, {strategy: 'compact'})(compact!)).toEqual({a: 1});
  });

  it('a present value is written and read back', () => {
    const value: ProtoNamed = {toString: 's', valueOf: 2, a: 1};
    const compact = createJsonEncoderFn<ProtoNamed>(undefined, {strategy: 'compact'})(value);
    expect(createJsonDecoderFn<ProtoNamed>(undefined, {strategy: 'compact'})(compact!)).toEqual(value);
    expect(createJsonDecoderFn<ProtoNamed>()(createJsonEncoderFn<ProtoNamed>()(value)!)).toEqual(value);
  });

  it('the parser takes the valid wire', () => {
    expect(createJsonParseFn<ProtoNamed>()('{"a":1}')).toEqual({a: 1});
  });

  it('a required unknown key JSON dropped reads undefined, not the inherited member', () => {
    const parsed = createJsonParseFn<{toString: unknown; valueOf: any}>()('{}') as Record<string, unknown>;
    expect(Object.hasOwn(parsed, 'toString') ? parsed.toString : 'own key missing').toBeUndefined();
    expect(Object.hasOwn(parsed, 'valueOf') ? parsed.valueOf : 'own key missing').toBeUndefined();
  });

  it('validate does not count an inherited member as the key', () => {
    expect(createValidateFn<{toString: unknown}>()({})).toBe(false);
    expect(createValidateFn<{toString: unknown}>()({toString: undefined})).toBe(true);
  });
});

type UnknownSlot = {a?: unknown; b: number};
type UnknownSlotUnion = {k: 'a'; a?: unknown} | {k: 'b'};

describe('compact keeps a present null in an optional slot with no free absent marker', () => {
  it('a lone object travels keyed', () => {
    const encode = createJsonEncoderFn<UnknownSlot>(undefined, {strategy: 'compact'});
    const decode = createJsonDecoderFn<UnknownSlot>(undefined, {strategy: 'compact'});
    expect(encode({a: null, b: 1})).toBe('{"b":1,"a":null}');
    expect(encode({b: 1})).toBe('{"b":1}');
    expect(decode('{"a":null,"b":1}')).toEqual({a: null, b: 1});
    expect(decode('{"b":1}')).toEqual({b: 1});
  });

  it('a union travels keyed', () => {
    const encode = createJsonEncoderFn<UnknownSlotUnion>(undefined, {strategy: 'compact'});
    const decode = createJsonDecoderFn<UnknownSlotUnion>(undefined, {strategy: 'compact'});
    expect(encode({k: 'a', a: null})).not.toBe(encode({k: 'a'}));
    expect(decode(encode({k: 'a', a: null})!)).toEqual({k: 'a', a: null});
    expect(decode(encode({k: 'a'})!)).toEqual({k: 'a'});
  });

  it('the compact parser reads the keyed wire', () => {
    expect(createJsonParseFn<UnknownSlot>(undefined, {strategy: 'compact'})('{"a":null,"b":1}')).toEqual({a: null, b: 1});
  });
});

type RestThenDate = [boolean, ...string[], Date];
type DatesThenNumber = [boolean, ...Date[], number];
type LeadingRest = [...Date[], bigint];

const d1 = new Date('2026-01-01T00:00:00.000Z');
const d2 = new Date('2027-01-01T00:00:00.000Z');
const restThenDate: RestThenDate[] = [
  [true, d1],
  [true, 'a', d1],
  [true, 'a', 'b', 'c', d1],
];
const datesThenNumber: DatesThenNumber[] = [
  [true, 7],
  [true, d1, 7],
  [true, d1, d2, 7],
];
const leadingRest: LeadingRest[] = [[5n], [d1, 5n], [d1, d2, 5n]];

describe('a tuple with a rest before its last item reads the items after the rest from the end', () => {
  it('validate and validation errors', () => {
    const isRestThenDate = createValidateFn<RestThenDate>();
    const errorsOf = createGetValidationErrorsFn<RestThenDate>();
    for (const value of restThenDate) {
      expect(isRestThenDate(value)).toBe(true);
      expect(errorsOf(value)).toEqual([]);
    }
    expect(isRestThenDate([true, 'a', 1, d1])).toBe(false);
    expect(isRestThenDate([true, 'a', 'b'])).toBe(false);
    expect(isRestThenDate([true])).toBe(false);
    expect(errorsOf([true, 'a', 1, d1]).map((error) => error.path)).toEqual([[2]]);
    expect(errorsOf([true, 'a', 'b']).map((error) => error.path)).toEqual([[2]]);
    expect(createValidateFn<DatesThenNumber>()([true, d1, d2, 7])).toBe(true);
    expect(createValidateFn<LeadingRest>()([d1, d2, 5n])).toBe(true);
  });

  it('every strategy round-trips', () => {
    const pairs = [
      [createJsonEncoderFn<RestThenDate>(), createJsonDecoderFn<RestThenDate>()],
      [
        createJsonEncoderFn<RestThenDate>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<RestThenDate>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<RestThenDate>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<RestThenDate>(undefined, {strategy: 'compact'}),
      ],
    ] as const;
    for (const [encode, decode] of pairs) {
      for (const value of restThenDate) expect(decode(encode([...value] as RestThenDate)!)).toEqual(value);
    }
    const datePairs = [
      [createJsonEncoderFn<DatesThenNumber>(), createJsonDecoderFn<DatesThenNumber>()],
      [
        createJsonEncoderFn<DatesThenNumber>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<DatesThenNumber>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<DatesThenNumber>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<DatesThenNumber>(undefined, {strategy: 'compact'}),
      ],
    ] as const;
    for (const [encode, decode] of datePairs) {
      for (const value of datesThenNumber) expect(decode(encode([...value] as DatesThenNumber)!)).toEqual(value);
    }
    const leadingPairs = [
      [createJsonEncoderFn<LeadingRest>(), createJsonDecoderFn<LeadingRest>()],
      [
        createJsonEncoderFn<LeadingRest>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<LeadingRest>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<LeadingRest>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<LeadingRest>(undefined, {strategy: 'compact'}),
      ],
    ] as const;
    for (const [encode, decode] of leadingPairs) {
      for (const value of leadingRest) expect(decode(encode([...value] as LeadingRest)!)).toEqual(value);
    }
  });

  it('the wire is the flat tuple', () => {
    expect(createJsonEncoderFn<RestThenDate>()([true, 'a', 'b', d1])).toBe('[true,"a","b","2026-01-01T00:00:00.000Z"]');
    expect(createJsonEncoderFn<LeadingRest>()([d1, 5n])).toBe('["2026-01-01T00:00:00.000Z","5"]');
  });

  it('parse on every strategy', () => {
    const wire = '[true,"a","b","2026-01-01T00:00:00.000Z"]';
    expect(createJsonParseFn<RestThenDate>()(wire)).toEqual([true, 'a', 'b', d1]);
    expect(createJsonParseFn<RestThenDate>(undefined, {strategy: 'mutate'})(wire)).toEqual([true, 'a', 'b', d1]);
    expect(createJsonParseFn<RestThenDate>(undefined, {strategy: 'compact'})(wire)).toEqual([true, 'a', 'b', d1]);
    expect(createJsonParseFn<DatesThenNumber>()('[true,"2026-01-01T00:00:00.000Z","2027-01-01T00:00:00.000Z",7]')).toEqual([
      true,
      d1,
      d2,
      7,
    ]);
    expect(() => createJsonParseFn<RestThenDate>()('[true,"a",1,"2026-01-01T00:00:00.000Z"]')).toThrow();
    expect(() => createJsonParseFn<RestThenDate>()('[true,"a","b",1]')).toThrow('$[3]');
  });

  it('removeUnknownKeys keeps every item', () => {
    type WithObjects = [{a: number}, ...{b: number}[], {c: number}];
    const strip = createRemoveUnknownKeysFn<WithObjects>();
    expect(strip([{a: 1}, {b: 2}, {b: 3}, {c: 4}])).toEqual([{a: 1}, {b: 2}, {b: 3}, {c: 4}]);
    const withUnknownKeys: WithObjects = JSON.parse('[{"a":1,"x":0},{"b":2,"x":0},{"b":3,"x":0},{"c":4,"x":0}]');
    expect(strip(withUnknownKeys)).toEqual([{a: 1}, {b: 2}, {b: 3}, {c: 4}]);
  });
});

describe('a middle rest with the head and tail overlapping', () => {
  type Ends = [boolean, ...string[], boolean];
  it('refuses a value shorter than its head and tail', () => {
    expect(createValidateFn<Ends>()([true])).toBe(false);
    expect(createGetValidationErrorsFn<Ends>()([true]).length).toBeGreaterThan(0);
    expect(() => createJsonParseFn<Ends>()('[true]')).toThrow();
    expect(createValidateFn<Ends>()([true, false])).toBe(true);
  });

  it('a bigint after the rest round-trips', () => {
    type DateThenBigint = [Date, ...string[], bigint];
    const value: DateThenBigint = [d1, 'a', 'b', 5n];
    const pairs = [
      [createJsonEncoderFn<DateThenBigint>(), createJsonDecoderFn<DateThenBigint>()],
      [
        createJsonEncoderFn<DateThenBigint>(undefined, {strategy: 'mutate'}),
        createJsonDecoderFn<DateThenBigint>(undefined, {strategy: 'mutate'}),
      ],
      [
        createJsonEncoderFn<DateThenBigint>(undefined, {strategy: 'compact'}),
        createJsonDecoderFn<DateThenBigint>(undefined, {strategy: 'compact'}),
      ],
    ] as const;
    for (const [encode, decode] of pairs) expect(decode(encode([...value] as DateThenBigint)!)).toEqual(value);
  });
});
