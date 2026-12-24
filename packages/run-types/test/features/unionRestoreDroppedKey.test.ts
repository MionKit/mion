// A union restore writes back a required `any` key JSON dropped (its value was undefined), on the member that asks for it.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';

type Tagged = {k: 'a'; held: any} | {k: 'b'; b: number};
type TaggedInherited = {k: 'a'; constructor: any} | {k: 'b'; b: number};
type OtherKey = {held: any; a: string} | {b: number};
type EachDrops = {held: any; a: string} | {other: unknown; b: number};
type SameKind = {held: any; n: {p: string}} | {n: {q: string}};
type NestedDrops = {held: any; n: {p: any; r: string}} | {n: {q: string}};
type WeakMember = {held: any; a?: string} | {b?: number};
type PairedKey = {held: any; a: string} | {held: Date; b: number} | {c: boolean};
type InArray = {held: any; a: string}[] | string;
type TwoArrays = {held: any; a: string}[] | {b: number}[];
type BothArraysDrop = {held: any; a: string}[] | {other: any; b: string}[];
type TwoArrayProps = {n: {held: any; a: string}[]} | {n: {b: number}[]; m: string};
type InNested = {k: 'a'; n: {held: any}} | {k: 'b'; n: {b: string}};
type InRecord = {held: any; [key: string]: unknown} | {b: Date};
type Indexed = {k: 'a'; held: any} | {k: 'b'; b: number} | Date | string;
type Beside = {held: any; a: string} | string;
type MayBeEither = {held: any; a: string} | {a: string; c?: number};
type OptionalItem = [string, (number | null)?] | boolean;

type Lane = {encode: (value: any) => string | undefined; decode: (wire: string) => any};

function expectRoundTrips<T>(lanes: Lane[], isValid: (value: unknown) => boolean, values: (() => T)[]) {
  for (const {encode, decode} of lanes) {
    for (const make of values) {
      const back = decode(encode(make())!);
      expect(isValid(back)).toBe(true);
      // toStrictEqual tells an own undefined key from a missing one.
      expect(back).toStrictEqual(make());
    }
  }
}

describe('every strategy gives the dropped key back', () => {
  it('a tag names the member', () => {
    expectRoundTrips<Tagged>(
      [
        {encode: createJsonEncoderFn<Tagged>(), decode: createJsonDecoderFn<Tagged>()},
        {
          encode: createJsonEncoderFn<Tagged>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<Tagged>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<Tagged>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<Tagged>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<Tagged>(),
      [() => ({k: 'a', held: undefined}), () => ({k: 'a', held: 1}), () => ({k: 'b', b: 1})]
    );
  });

  it('a tag names the member for an inherited name', () => {
    expectRoundTrips<TaggedInherited>(
      [
        {encode: createJsonEncoderFn<TaggedInherited>(), decode: createJsonDecoderFn<TaggedInherited>()},
        {
          encode: createJsonEncoderFn<TaggedInherited>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<TaggedInherited>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<TaggedInherited>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<TaggedInherited>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<TaggedInherited>(),
      [() => ({k: 'a', constructor: undefined}), () => ({k: 'a', constructor: 1})]
    );
  });

  it('no tag: another member asks for a key the wire lacks', () => {
    expectRoundTrips<OtherKey>(
      [
        {encode: createJsonEncoderFn<OtherKey>(), decode: createJsonDecoderFn<OtherKey>()},
        {
          encode: createJsonEncoderFn<OtherKey>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<OtherKey>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<OtherKey>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<OtherKey>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<OtherKey>(),
      [() => ({held: undefined, a: 'x'}), () => ({b: 1})]
    );
  });

  it('no tag: each member loses its own key', () => {
    expectRoundTrips<EachDrops>(
      [
        {encode: createJsonEncoderFn<EachDrops>(), decode: createJsonDecoderFn<EachDrops>()},
        {
          encode: createJsonEncoderFn<EachDrops>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<EachDrops>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<EachDrops>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<EachDrops>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<EachDrops>(),
      [() => ({held: undefined, a: 'x'}), () => ({other: undefined, b: 1}), () => ({other: 1, b: 1})]
    );
  });

  it('no tag: a key of the same JSON kind is told apart by its value', () => {
    expectRoundTrips<SameKind>(
      [
        {encode: createJsonEncoderFn<SameKind>(), decode: createJsonDecoderFn<SameKind>()},
        {
          encode: createJsonEncoderFn<SameKind>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<SameKind>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<SameKind>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<SameKind>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<SameKind>(),
      [() => ({held: undefined, n: {p: 'x'}}), () => ({n: {q: 'x'}})]
    );
  });

  it('no tag: that value lost a key too', () => {
    expectRoundTrips<NestedDrops>(
      [
        {encode: createJsonEncoderFn<NestedDrops>(), decode: createJsonDecoderFn<NestedDrops>()},
        {
          encode: createJsonEncoderFn<NestedDrops>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<NestedDrops>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<NestedDrops>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<NestedDrops>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<NestedDrops>(),
      [() => ({held: undefined, n: {p: undefined, r: 'x'}}), () => ({n: {q: 'x'}})]
    );
  });

  it('no tag: a member of optional keys only', () => {
    expectRoundTrips<WeakMember>(
      [
        {encode: createJsonEncoderFn<WeakMember>(), decode: createJsonDecoderFn<WeakMember>()},
        {
          encode: createJsonEncoderFn<WeakMember>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<WeakMember>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<WeakMember>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<WeakMember>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<WeakMember>(),
      [() => ({held: undefined, a: 'x'})]
    );
  });

  it('the key beside a Date of the same name', () => {
    expectRoundTrips<PairedKey>(
      [
        {encode: createJsonEncoderFn<PairedKey>(), decode: createJsonDecoderFn<PairedKey>()},
        {
          encode: createJsonEncoderFn<PairedKey>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<PairedKey>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<PairedKey>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<PairedKey>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<PairedKey>(),
      [() => ({held: undefined, a: 'x'}), () => ({held: 1, a: 'x'}), () => ({c: true})]
    );
  });

  it('in an array member', () => {
    expectRoundTrips<InArray>(
      [
        {encode: createJsonEncoderFn<InArray>(), decode: createJsonDecoderFn<InArray>()},
        {
          encode: createJsonEncoderFn<InArray>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<InArray>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<InArray>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<InArray>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<InArray>(),
      [() => [{held: undefined, a: 'x'}], () => 's']
    );
  });

  it('in one of two array members', () => {
    expectRoundTrips<TwoArrays>(
      [
        {encode: createJsonEncoderFn<TwoArrays>(), decode: createJsonDecoderFn<TwoArrays>()},
        {
          encode: createJsonEncoderFn<TwoArrays>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<TwoArrays>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<TwoArrays>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<TwoArrays>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<TwoArrays>(),
      [() => [{held: undefined, a: 'x'}], () => [{b: 1}], () => []]
    );
  });

  it('in two array members that both lose a key', () => {
    expectRoundTrips<BothArraysDrop>(
      [
        {encode: createJsonEncoderFn<BothArraysDrop>(), decode: createJsonDecoderFn<BothArraysDrop>()},
        {
          encode: createJsonEncoderFn<BothArraysDrop>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<BothArraysDrop>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<BothArraysDrop>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<BothArraysDrop>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<BothArraysDrop>(),
      [() => [{held: undefined, a: 'x'}], () => [{other: undefined, b: 'x'}], () => [{other: 1, b: 'x'}]]
    );
  });

  it('in one of two array members of a property', () => {
    expectRoundTrips<TwoArrayProps>(
      [
        {encode: createJsonEncoderFn<TwoArrayProps>(), decode: createJsonDecoderFn<TwoArrayProps>()},
        {
          encode: createJsonEncoderFn<TwoArrayProps>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<TwoArrayProps>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<TwoArrayProps>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<TwoArrayProps>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<TwoArrayProps>(),
      [() => ({n: [{held: undefined, a: 'x'}]}), () => ({n: [{b: 1}], m: 'x'})]
    );
  });

  it('in a nested object', () => {
    expectRoundTrips<InNested>(
      [
        {encode: createJsonEncoderFn<InNested>(), decode: createJsonDecoderFn<InNested>()},
        {
          encode: createJsonEncoderFn<InNested>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<InNested>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<InNested>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<InNested>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<InNested>(),
      [() => ({k: 'a', n: {held: undefined}}), () => ({k: 'b', n: {b: 'x'}})]
    );
  });

  it('in a record beside an object', () => {
    expectRoundTrips<InRecord>(
      [
        {encode: createJsonEncoderFn<InRecord>(), decode: createJsonDecoderFn<InRecord>()},
        {
          encode: createJsonEncoderFn<InRecord>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<InRecord>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<InRecord>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<InRecord>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<InRecord>(),
      [() => ({held: undefined, x: 1}), () => ({b: new Date(0)})]
    );
  });

  it('in a union sent as an index and a value', () => {
    expectRoundTrips<Indexed>(
      [
        {encode: createJsonEncoderFn<Indexed>(), decode: createJsonDecoderFn<Indexed>()},
        {
          encode: createJsonEncoderFn<Indexed>(undefined, {strategy: 'mutate'}),
          decode: createJsonDecoderFn<Indexed>(undefined, {strategy: 'mutate'}),
        },
        {
          encode: createJsonEncoderFn<Indexed>(undefined, {strategy: 'compact'}),
          decode: createJsonDecoderFn<Indexed>(undefined, {strategy: 'compact'}),
        },
      ],
      createValidateFn<Indexed>(),
      [() => ({k: 'a', held: undefined}), () => ({k: 'b', b: 1}), () => new Date(0), () => 's']
    );
  });

  it('beside a string, compact holds null in the slot', () => {
    const isBeside = createValidateFn<Beside>();
    expect(createJsonDecoderFn<Beside>()('{"a":"x"}')).toStrictEqual({held: undefined, a: 'x'});
    expect(createJsonDecoderFn<Beside>(undefined, {strategy: 'mutate'})('{"a":"x"}')).toStrictEqual({held: undefined, a: 'x'});
    const wire = createJsonEncoderFn<Beside>(undefined, {strategy: 'compact'})({held: undefined, a: 'x'})!;
    const compact = createJsonDecoderFn<Beside>(undefined, {strategy: 'compact'})(wire);
    expect(compact).toStrictEqual({held: null, a: 'x'});
    expect(isBeside(compact)).toBe(true);
  });
});

describe('a value valid for a member without the key is left alone', () => {
  it('and keeps every key it has', () => {
    const decoders = [
      createJsonDecoderFn<MayBeEither>(),
      createJsonDecoderFn<MayBeEither>(undefined, {strategy: 'mutate'}),
      createJsonDecoderFn<MayBeEither>(undefined, {strategy: 'compact'}),
    ];
    for (const decode of decoders) {
      expect(decode('{"a":"x"}')).toStrictEqual({a: 'x'});
      expect(decode('{"a":"x","c":1}')).toStrictEqual({a: 'x', c: 1});
    }
    expect(createJsonDecoderFn<WeakMember>()('{"b":1}')).toStrictEqual({b: 1});
    expect(createJsonDecoderFn<WeakMember>(undefined, {strategy: 'mutate'})('{"b":1}')).toStrictEqual({b: 1});
  });

  it('a null optional tuple item is not a dropped key', () => {
    expect(createJsonDecoderFn<OptionalItem>()('["a",null]')).toStrictEqual(['a', null]);
    expect(createJsonDecoderFn<OptionalItem>(undefined, {strategy: 'mutate'})('["a",null]')).toStrictEqual(['a', null]);
  });
});

describe('the value form writes the key back too', () => {
  it('by a tag', () => {
    const sample = {k: 'a', held: undefined} as Tagged;
    expect(createJsonDecoderFn(sample)('{"k":"a"}')).toStrictEqual({k: 'a', held: undefined});
    expect(createJsonDecoderFn(sample, {strategy: 'mutate'})('{"k":"a"}')).toStrictEqual({k: 'a', held: undefined});
    expect(createJsonDecoderFn(sample, {strategy: 'compact'})('{"k":"a"}')).toStrictEqual({k: 'a', held: undefined});
  });

  it('by its value', () => {
    const sample = [{held: undefined, a: 'x'}] as TwoArrays;
    expect(createJsonDecoderFn(sample)('[{"a":"x"}]')).toStrictEqual([{held: undefined, a: 'x'}]);
    expect(createJsonDecoderFn(sample, {strategy: 'mutate'})('[{"a":"x"}]')).toStrictEqual([{held: undefined, a: 'x'}]);
    const nested = {k: 'a', n: {held: undefined}} as InNested;
    expect(createJsonDecoderFn(nested)('{"k":"a","n":{}}')).toStrictEqual({k: 'a', n: {held: undefined}});
  });

  it('marker: both getRunTypeId call shapes give one id', () => {
    const sample = {held: undefined, a: 'x'} as OtherKey;
    expect(getRunTypeId(sample)).toBe(getRunTypeId<OtherKey>());
  });
});
