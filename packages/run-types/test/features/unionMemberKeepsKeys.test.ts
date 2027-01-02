// The member a union value is written as: one the whole value fits, that keeps every key of it, the narrowest first.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, getRunTypeId} from '@mionjs/run-types';

type KeyUnknown = {a?: unknown} | {c: number; a: Date};
type OptionalKey = {a: {n: string; m?: string}} | {a: {n: string; z: string}; b: string};
type MayBeUndefined = {a: {n: string; m: string | undefined}} | {a: {n: string; z: string}; b: string};
type WithA = {id: string; a?: string};
type WithB = {id: string; b?: string};
type NestedEither = {p: WithA} | {p: WithB};
type Crossed = {a: unknown; b: Date} | {a: Date; b: unknown};

// One union per key, so one encoder runs them all.
type Cases = {
  keyUnknown?: KeyUnknown;
  allUnknown?: {a: unknown} | {a: Date};
  nestedUnknown?: {p: {a: unknown}} | {p: {a: Date}};
  listUnknown?: unknown[] | Date[];
  indexUnknown?: {[key: string]: unknown} | {c: number; a: Date};
  objectOrDate?: object | {a: Date};
  objectOrDates?: object | Date[];
  optionalKey?: OptionalKey;
  mayBeUndefined?: MayBeUndefined;
  nestedWider?: {p: {id: string}} | {p: {id: string; email: string}};
  nestedEither?: NestedEither;
  nestedList?: {p: WithA[]} | {p: WithB[]};
  lists?: WithA[] | WithB[];
  tuples?: [WithA] | [WithB];
  rests?: [string, ...WithA[]] | [string, ...WithB[]];
  listOrTuple?: WithA[] | [WithB];
  mapValues?: Map<string, WithA> | Map<string, WithB>;
  mapKeys?: Map<WithA, string> | Map<WithB, string>;
  setItems?: Set<WithA> | Set<WithB>;
  keyNamedValues?: {m: Map<string, {id: string}>} | {m: Map<string, WithA>} | {m: {values: number}};
  dateOrObject?: {p: Date | {id?: string; a?: string}} | {p: {id?: string; b?: string}};
  emptyList?: {a: {c: number}[]} | {a: Date[]; c: number};
  threeWays?: {p: {id: string}} | {p: WithA} | {p: {id: string; b: Date}};
  sharedCandidate?:
    | {p: WithA; q: {k: string; c?: string}; z: string}
    | {p: WithB; q: {k: string; c?: string}}
    | {p: WithA; q: {k: string}};
  sharedByTwo?: {p: WithA; z: string} | {p: WithB; q: {k: string; c?: string}} | {p: WithA; q: {k: string; d?: string}};
};

type Lane = {encode: (value: any) => string | undefined; decode: (wire: string) => any; parse: (wire: string) => any};

const STRATEGIES = ['clone', 'mutate', 'compact'] as const;
type Lanes = Record<(typeof STRATEGIES)[number], Lane>;

const LANES: Lanes = {
  clone: {
    encode: createJsonEncoderFn<Cases>(),
    decode: createJsonDecoderFn<Cases>(),
    parse: createJsonParseFn<Cases>(),
  },
  mutate: {
    encode: createJsonEncoderFn<Cases>(undefined, {strategy: 'mutate'}),
    decode: createJsonDecoderFn<Cases>(undefined, {strategy: 'mutate'}),
    parse: createJsonParseFn<Cases>(undefined, {strategy: 'mutate'}),
  },
  compact: {
    encode: createJsonEncoderFn<Cases>(undefined, {strategy: 'compact'}),
    decode: createJsonDecoderFn<Cases>(undefined, {strategy: 'compact'}),
    parse: createJsonParseFn<Cases>(undefined, {strategy: 'compact'}),
  },
};
const ROOT_LANES: Record<'keyUnknown' | 'mayBeUndefined' | 'nestedEither', Lanes> = {
  keyUnknown: {
    clone: {
      encode: createJsonEncoderFn<KeyUnknown>(),
      decode: createJsonDecoderFn<KeyUnknown>(),
      parse: createJsonParseFn<KeyUnknown>(),
    },
    mutate: {
      encode: createJsonEncoderFn<KeyUnknown>(undefined, {strategy: 'mutate'}),
      decode: createJsonDecoderFn<KeyUnknown>(undefined, {strategy: 'mutate'}),
      parse: createJsonParseFn<KeyUnknown>(undefined, {strategy: 'mutate'}),
    },
    compact: {
      encode: createJsonEncoderFn<KeyUnknown>(undefined, {strategy: 'compact'}),
      decode: createJsonDecoderFn<KeyUnknown>(undefined, {strategy: 'compact'}),
      parse: createJsonParseFn<KeyUnknown>(undefined, {strategy: 'compact'}),
    },
  },
  mayBeUndefined: {
    clone: {
      encode: createJsonEncoderFn<MayBeUndefined>(),
      decode: createJsonDecoderFn<MayBeUndefined>(),
      parse: createJsonParseFn<MayBeUndefined>(),
    },
    mutate: {
      encode: createJsonEncoderFn<MayBeUndefined>(undefined, {strategy: 'mutate'}),
      decode: createJsonDecoderFn<MayBeUndefined>(undefined, {strategy: 'mutate'}),
      parse: createJsonParseFn<MayBeUndefined>(undefined, {strategy: 'mutate'}),
    },
    compact: {
      encode: createJsonEncoderFn<MayBeUndefined>(undefined, {strategy: 'compact'}),
      decode: createJsonDecoderFn<MayBeUndefined>(undefined, {strategy: 'compact'}),
      parse: createJsonParseFn<MayBeUndefined>(undefined, {strategy: 'compact'}),
    },
  },
  nestedEither: {
    clone: {
      encode: createJsonEncoderFn<NestedEither>(),
      decode: createJsonDecoderFn<NestedEither>(),
      parse: createJsonParseFn<NestedEither>(),
    },
    mutate: {
      encode: createJsonEncoderFn<NestedEither>(undefined, {strategy: 'mutate'}),
      decode: createJsonDecoderFn<NestedEither>(undefined, {strategy: 'mutate'}),
      parse: createJsonParseFn<NestedEither>(undefined, {strategy: 'mutate'}),
    },
    compact: {
      encode: createJsonEncoderFn<NestedEither>(undefined, {strategy: 'compact'}),
      decode: createJsonDecoderFn<NestedEither>(undefined, {strategy: 'compact'}),
      parse: createJsonParseFn<NestedEither>(undefined, {strategy: 'compact'}),
    },
  },
};

const id = 'i';
// Built anew for each use, as mutate changes them. Untyped: a native binary cannot change a typed field in place.
const VALUES: Record<string, () => any[]> = {
  keyUnknown: (): any[] => [{c: 1, a: new Date(0)}, {a: 'text'}, {}],
  allUnknown: (): any[] => [{a: new Date(0)}, {a: 'text'}],
  nestedUnknown: (): any[] => [{p: {a: new Date(0)}}, {p: {a: 'text'}}],
  listUnknown: (): any[] => [[new Date(0)], ['text', 1], []],
  indexUnknown: (): any[] => [
    {c: 1, a: new Date(0)},
    {c: 1, a: 'text', d: true},
  ],
  objectOrDate: (): any[] => [{a: new Date(0)}, {a: 'text', b: 1}],
  objectOrDates: (): any[] => [[new Date(0)], ['text']],
  optionalKey: (): any[] => [{a: {n: 'x', z: 'z'}, b: 'b'}, {a: {n: 'x', m: 'm'}}],
  mayBeUndefined: (): any[] => [{a: {n: 'x', z: 'z'}, b: 'b'}, {a: {n: 'x', m: 'm'}}],
  nestedWider: (): any[] => [{p: {id, email: 'e'}}, {p: {id}}],
  nestedEither: (): any[] => [{p: {id, a: 'a'}}, {p: {id, b: 'b'}}, {p: {id}}],
  nestedList: (): any[] => [{p: [{id}, {id, b: 'b'}]}, {p: [{id, a: 'a'}]}, {p: []}],
  lists: (): any[] => [[{id}, {id, b: 'b'}], [{id, a: 'a'}]],
  tuples: (): any[] => [[{id, a: 'a'}], [{id, b: 'b'}]],
  rests: (): any[] => [
    ['x', {id}, {id, a: 'a'}],
    ['x', {id}, {id, b: 'b'}],
  ],
  listOrTuple: (): any[] => [[{id, a: 'a'}], [{id, b: 'b'}], [{id}, {id, a: 'a'}]],
  mapValues: (): any[] => [new Map([['k', {id, a: 'a'}]]), new Map([['k', {id, b: 'b'}]])],
  mapKeys: (): any[] => [new Map([[{id, a: 'a'}, 'v']]), new Map([[{id, b: 'b'}, 'v']])],
  setItems: (): any[] => [new Set([{id, a: 'a'}]), new Set([{id, b: 'b'}])],
  keyNamedValues: (): any[] => [{m: {values: 5}}, {m: new Map([['k', {id, a: 'a'}]])}],
  dateOrObject: (): any[] => [{p: {id, a: 'a'}}, {p: {id, b: 'b'}}, {p: new Date(0)}],
  emptyList: (): any[] => [{a: [], c: 1}, {a: []}, {a: [new Date(0)], c: 1}, {a: [{c: 1}]}],
  threeWays: (): any[] => [{p: {id, b: new Date(0)}}, {p: {id, a: 'a'}}, {p: {id}}],
  sharedCandidate: (): any[] => [
    {p: {id}, q: {k: 'k', c: 'c'}},
    {p: {id, a: 'a'}, q: {k: 'k'}},
    {p: {id, b: 'b'}, q: {k: 'k', c: 'c'}},
  ],
  sharedByTwo: (): any[] => [{p: {id}, q: {k: 'k'}}],
};

function expectRoundTrips({encode, decode, parse}: Lane, makeValues: () => any[]) {
  const values = makeValues();
  const expected = makeValues();
  for (let i = 0; i < values.length; i++) {
    const wire = encode(values[i])!;
    expect(decode(wire)).toStrictEqual(expected[i]);
    expect(parse(wire)).toStrictEqual(expected[i]);
  }
}

describe('a value of one member comes back equal', () => {
  for (const strategy of STRATEGIES) {
    for (const name of Object.keys(VALUES)) {
      it(`${strategy}: ${name}`, () => expectRoundTrips(LANES[strategy], () => VALUES[name]().map((value) => ({[name]: value}))));
    }
    for (const name of ['keyUnknown', 'mayBeUndefined', 'nestedEither'] as const) {
      it(`${strategy}: ${name} as the whole type`, () => expectRoundTrips(ROOT_LANES[name][strategy], VALUES[name]));
    }
  }
});

it('an optional key named as an inherited one reads undefined', () => {
  type Named = {a?: unknown} | {c: number; a: Date; toString?: string};
  const wire = createJsonEncoderFn<Named>()({c: 1, a: new Date(0)})!;
  for (const read of [createJsonDecoderFn<Named>()(wire), createJsonParseFn<Named>()(wire)] as any[]) {
    expect(read.a).toStrictEqual(new Date(0));
    expect(read.toString).toBe(undefined);
  }
});

describe('the JSON', () => {
  it('no key of the value is dropped', () => {
    const value = {a: {n: 'x', z: 'z'}, b: 'b'};
    expect(createJsonEncoderFn<OptionalKey>()(value)).toBe('{"a":{"n":"x","z":"z"},"b":"b"}');
    expect(createJsonEncoderFn<OptionalKey>(undefined, {strategy: 'compact'})(value)).toBe('[[0,["x","z"]],"b"]');
    expect(createJsonEncoderFn<MayBeUndefined>()(value)).toBe('{"a":[1,{"n":"x","z":"z"}],"b":"b"}');
    expect(createJsonEncoderFn<MayBeUndefined>(undefined, {strategy: 'compact'})(value)).toBe('[[1,["x","z"]],"b"]');
  });

  it('the order the members are declared in changes nothing', () => {
    type One = {p: {id: string; a?: string}} | {p: {id: string; b?: string}};
    type Other = {p: {b?: string; id: string}} | {p: {a?: string; id: string}};
    const value = {p: {id: 'i', b: 'b'}};
    expect(createJsonEncoderFn<Other>()(value)).toBe(createJsonEncoderFn<One>()(value));
    expect(createJsonEncoderFn<Other>(undefined, {strategy: 'compact'})(value)).toBe(
      createJsonEncoderFn<One>(undefined, {strategy: 'compact'})(value)
    );
  });

  it('two members keep a Date each: both keys are written as one of them, which parse takes', () => {
    const [value] = ((): any[] => [{a: new Date(0), b: new Date(0)}])();
    const wire = createJsonEncoderFn<Crossed>()(value)!;
    expect(wire).toBe('{"a":[0,"1970-01-01T00:00:00.000Z"],"b":[0,"1970-01-01T00:00:00.000Z"]}');
    expect(createJsonParseFn<Crossed>()(wire)).toStrictEqual(createJsonDecoderFn<Crossed>()(wire));
  });

  it('a value no member declares every key of keeps the keys of one', () => {
    const [value] = ((): any[] => [{p: {id: 'i', a: 'a', b: 'b'}}])();
    expect(createJsonEncoderFn<NestedEither>()(value)).toBe('{"p":{"id":"i","a":"a"}}');
  });
});

describe('JSON written before still reads', () => {
  it('a Date written as text stays text', () => {
    // Number 1 is the member with `unknown`.
    const old = '{"a":[1,"1970-01-01T00:00:00.000Z"]}';
    expect(createJsonDecoderFn<KeyUnknown>()(old)).toStrictEqual({a: '1970-01-01T00:00:00.000Z'});
    expect(createJsonParseFn<KeyUnknown>()(old)).toStrictEqual({a: '1970-01-01T00:00:00.000Z'});
  });

  it('a key that was dropped stays away', () => {
    const old = '{"a":[0,{"n":"x","m":null}],"b":"b"}';
    const compact = '[[0,[null,"x"]],"b"]';
    const expected = {a: {n: 'x', m: undefined}, b: 'b'};
    expect(createJsonDecoderFn<MayBeUndefined>()(old)).toStrictEqual(expected);
    expect(createJsonDecoderFn<MayBeUndefined>(undefined, {strategy: 'compact'})(compact)).toStrictEqual(expected);
  });
});

describe('the value form picks the same member', () => {
  it('marker: both getRunTypeId call shapes give one id', () => {
    const sample = {c: 1, a: new Date(0)} as KeyUnknown;
    expect(getRunTypeId(sample)).toBe(getRunTypeId<KeyUnknown>());
  });

  it('a Date beside unknown', () => {
    const sample = {c: 1, a: new Date(0)} as KeyUnknown;
    const wire = createJsonEncoderFn(sample)(sample)!;
    expect(createJsonDecoderFn(sample)(wire)).toStrictEqual({c: 1, a: new Date(0)});
  });
});
