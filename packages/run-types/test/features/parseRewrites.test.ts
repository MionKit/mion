// Parse applies the `transform` of each text format after the type check and before the format check, in every
// strategy. Nothing else rewrites: validate, decode and encode take a value as it is written.

import {describe, it, expect} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import '@mionjs/run-types/formats';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
  isParseValidationError,
  overrideFormatTransform,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {rewriteFn} from '../util/rewriteFn.ts';

type CleanEmail = TF.Transform<TF.Email, {trim: true; lowercase: true}>;
type ShortName = TF.String<{minLength: 2; maxLength: 4; transform: {trim: true}}>;
interface Signup {
  email: CleanEmail;
  name?: ShortName;
  tags: TF.Transform<string, {trim: true}>[];
}

const RAW = {email: ' John@Example.COM ', name: '  Jo  ', tags: [' a ']};
const CLEAN = {email: 'john@example.com', name: 'Jo', tags: ['a']};

function refused(run: () => unknown): boolean {
  try {
    run();
    return false;
  } catch (err) {
    return isParseValidationError(err);
  }
}

describe('parse applies the rewrites of a type', () => {
  it('in every strategy and key check', () => {
    expect(createParseFn<Signup>()(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn<Signup>(undefined, {checkUnknowns: true})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn<Signup>(undefined, {checkUnionUnknowns: true})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn<Signup>(undefined, {strategy: 'mutate'})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn<Signup>(undefined, {strategy: 'mutate', checkUnknowns: true})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn<Signup>(undefined, {strategy: 'compact'})([RAW.email, RAW.tags, RAW.name])).toEqual(CLEAN);
    expect(createJsonParseFn<Signup>()(JSON.stringify(RAW))).toEqual(CLEAN);
  });

  it('for the value-first call too', () => {
    const sample: Signup = {email: 'a@b.co' as CleanEmail, tags: []};
    expect(createParseFn(sample)(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn(sample, {checkUnknowns: true})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn(sample, {strategy: 'mutate'})(structuredClone(RAW))).toEqual(CLEAN);
    expect(createParseFn(sample, {strategy: 'compact'})([RAW.email, RAW.tags, RAW.name])).toEqual(CLEAN);
    expect(createJsonParseFn(sample)(JSON.stringify(RAW))).toEqual(CLEAN);
  });

  it('leaves the input of a clone parse as it was', () => {
    const input = structuredClone(RAW);
    createParseFn<Signup>()(input);
    expect(input).toEqual(RAW);
  });

  it('checks the rules on the rewritten text', () => {
    const parse = createParseFn<ShortName>();
    expect(parse('      abcd      ')).toBe('abcd');
    expect(refused(() => parse(' a '))).toBe(true);
    expect(refused(() => parse(5))).toBe(true);
  });

  it('rewrites a template before its fixed text is checked', () => {
    type Id = `id-${string}` & TF.Lowercase;
    const id = 'id-a' as Id;
    for (const parse of [createParseFn<Id>(), createParseFn(id)]) {
      expect(parse('ID-AB')).toBe('id-ab');
      expect(refused(() => parse('XX-AB'))).toBe(true);
    }
  });

  it('takes the union member that fits after its rewrite', () => {
    const parse = createParseFn<CleanEmail | number>();
    expect(parse(' X@Y.COM ')).toBe('x@y.com');
    expect(parse(5)).toBe(5);
    expect(refused(() => parse('no email'))).toBe(true);
  });

  it('keeps a value that a member with no rewrite takes, whatever the written order', () => {
    const sample: TF.Lowercase | 'ABC' = 'ABC';
    const parsers = [
      createParseFn<TF.Lowercase | 'ABC'>(),
      createParseFn<'ABC' | TF.Lowercase>(undefined, {strategy: 'mutate'}),
      createParseFn<TF.Lowercase | 'ABC'>(undefined, {strategy: 'compact'}),
      createParseFn(sample as TF.Lowercase | 'ABC'),
    ];
    for (const parse of parsers) {
      expect(parse('ABC')).toBe('ABC');
      expect(parse('ABX')).toBe('abx');
    }
  });

  it('does so for objects, and a key only the other member declares is rewritten', () => {
    type Named = {id: string} | {id: string; email: CleanEmail};
    type Coded = {code: TF.Lowercase} | {code: 'ABC'};
    const written = {id: 'A', email: ' X@Y.COM '};
    const named = [
      createParseFn<Named>(),
      createParseFn<Named>(undefined, {strategy: 'mutate'}),
      createParseFn<Named>(undefined, {checkUnionUnknowns: true}),
      createParseFn<Named>(undefined, {checkUnknowns: true}),
      createParseFn(written as Named),
    ];
    for (const parse of named) expect(parse({...written})).toEqual({id: 'A', email: 'x@y.com'});
    for (const parse of [createParseFn<Coded>(), createParseFn<Coded>(undefined, {strategy: 'mutate'})]) {
      expect(parse({code: 'ABC'})).toEqual({code: 'ABC'});
      expect(parse({code: 'ABX'})).toEqual({code: 'abx'});
    }
  });

  it('loses no key of an object inside a member, or of a list item', () => {
    type Nested = {p: {id: string}} | {p: {id: string; email: CleanEmail}};
    type Lists = {id: string}[] | {id: string; email: CleanEmail}[];
    const item = {id: '1', email: ' X@Y.COM '};
    const clean = {id: '1', email: 'x@y.com'};
    const nested = {p: item};
    for (const parse of [
      createParseFn<Nested>(),
      createParseFn<Nested>(undefined, {strategy: 'mutate'}),
      createParseFn<Nested>(undefined, {checkUnionUnknowns: true}),
      createParseFn(nested as Nested),
    ])
      expect(parse(structuredClone(nested))).toEqual({p: clean});
    for (const parse of [
      createParseFn<Lists>(),
      createParseFn<Lists>(undefined, {strategy: 'mutate'}),
      createParseFn([item] as Lists),
    ])
      expect(parse([{...item}])).toEqual([clean]);
  });

  it('sends each key through its own type', () => {
    const parse = createParseFn<{id: TF.Uppercase; [k: string]: TF.Lowercase | TF.Uppercase}>();
    expect(parse({id: 'ab', x: 'CD'})).toEqual({id: 'AB', x: 'cd'});
  });

  it('keeps it too when the JSON carries the number of the member', () => {
    type Numbered = TF.Lowercase | 'ABC' | Date;
    type Fields = {a: TF.Lowercase} | {a: 'ABC'} | {a: Date};
    const text: Numbered = 'ABC' as Numbered;
    for (const [encode, parse] of [
      [createJsonEncoderFn<Numbered>(), createJsonParseFn<Numbered>()],
      [createJsonEncoderFn(text), createJsonParseFn(text)],
    ] as const) {
      expect(parse(encode('ABC')!)).toBe('ABC');
      expect(parse(encode('ABX' as TF.Lowercase)!)).toBe('abx');
    }
    const encodeFields = createJsonEncoderFn<Fields>();
    const parseFields = createJsonParseFn<Fields>();
    expect(parseFields(encodeFields({a: 'ABC'})!)).toEqual({a: 'ABC'});
    expect(parseFields(encodeFields({a: 'ABX' as TF.Lowercase})!)).toEqual({a: 'abx'});
  });
});

describe('nothing else rewrites', () => {
  it('validate, decode and encode take the value as written', () => {
    const value = 'John@Example.COM';
    expect(createValidateFn<CleanEmail>()(value)).toBe(true);
    expect(createJsonDecoderFn<Signup>()(JSON.stringify(RAW))).toEqual(RAW);
    expect(JSON.parse(createJsonEncoderFn<Signup>()(structuredClone(RAW) as never)!)).toEqual(RAW);
  });
});

type OwnName = TF.String<{maxLength: 41; mockSamples: ['A']}>;
overrideFormatTransform<OwnName>((value) => `${value}!`);

describe('overrideFormatTransform', () => {
  it('changes parse, mocks and the live rewrite alike', () => {
    expect(createParseFn<{name: OwnName}>()({name: 'A'})).toEqual({name: 'A!'});
    expect(createParseFn<OwnName>()('A')).toBe('A!');
    expect(createMockDataFn<{name: OwnName}>()()).toEqual({name: 'A!'});
    expect(rewriteFn<{name: OwnName}>()({name: 'A'})).toEqual({name: 'A!'});
  });
});

describe('the live rewrite', () => {
  type Own = {
    texts: (TF.Lowercase | number)[];
    pair: [TF.Lowercase, ...TF.Lowercase[]];
    byKey: Record<string, TF.Lowercase>;
    map: Map<string, TF.Lowercase>;
    set: Set<TF.Lowercase>;
    child: {name: TF.Lowercase};
    name: TF.Lowercase;
  };

  it('leaves a value of another shape alone and rewrites the rest', () => {
    const list = {length: 3};
    const other = {texts: list, pair: list, byKey: 'ABC', map: [['a', 'B']], set: list, child: 'AB', name: 'AB'};
    expect(rewriteFn<Own>()(structuredClone(other))).toEqual({...other, name: 'ab'});
    expect(rewriteFn<Own>()(null)).toBe(null);
  });

  it('rewrites a key that only the larger of two objects declares', () => {
    type Named = {id: string} | {id: string; name: TF.Transform<string, {trim: true}>};
    const written = {id: ' A ', name: ' x '};
    for (const rewrite of [rewriteFn<Named>(), createParseFn<Named>()]) {
      expect(rewrite({...written})).toEqual({id: ' A ', name: 'x'});
      expect(rewrite({id: ' A '})).toEqual({id: ' A '});
    }
  });

  it('rewrites each of two objects with their own keys when both fit, as parse does', () => {
    type Trimmed = TF.Transform<string, {trim: true}>;
    type Both = {a: Trimmed} | {b: Trimmed};
    const written = {a: ' x ', b: ' y '};
    for (const parse of [
      createParseFn<Both>(undefined, {strategy: 'mutate'}),
      createParseFn(written as Both, {strategy: 'mutate'}),
    ])
      expect(parse({...written})).toEqual({a: 'x', b: 'y'});
    expect(rewriteFn<Both>()({...written})).toEqual({a: 'x', b: 'y'});
  });

  it('rewrites the larger of two objects that share a key', () => {
    type Trimmed = TF.Transform<string, {trim: true}>;
    type Larger = {a: Trimmed} | {a: Trimmed; b: Trimmed};
    expect(rewriteFn<Larger>()({a: ' x ', b: ' y '})).toEqual({a: 'x', b: 'y'});
  });

  // Compact JSON holds the keys by name, required ones first, whatever order the type writes them in.
  interface Unsorted {
    zeta: TF.Lowercase;
    beta?: TF.Uppercase;
    mid: number;
    alpha: TF.Uppercase;
  }
  type UnsortedUnion = {zeta: TF.Lowercase; kind: 'a'; beta?: TF.Uppercase} | {zeta: TF.Lowercase; mid: number; kind: 'b'};
  const unsorted: Unsorted = {zeta: 'ZZ', beta: 'bb', mid: 1, alpha: 'aa'};
  const unsortedUnion = {zeta: 'ZZ', kind: 'a', beta: 'bb'} as UnsortedUnion;

  it('compact rewrites each key at its own place, static', () => {
    const wire = createJsonEncoderFn<Unsorted>(undefined, {strategy: 'compact'})(unsorted) as string;
    expect(wire).toBe('["aa",1,"ZZ","bb"]');
    const parsed = createParseFn<Unsorted>(undefined, {strategy: 'compact'})(JSON.parse(wire));
    expect(parsed).toEqual({zeta: 'zz', beta: 'BB', mid: 1, alpha: 'AA'});
    const unionWire = createJsonEncoderFn<UnsortedUnion>(undefined, {strategy: 'compact'})(unsortedUnion) as string;
    const parsedUnion = createParseFn<UnsortedUnion>(undefined, {strategy: 'compact'})(JSON.parse(unionWire));
    expect(parsedUnion).toEqual({zeta: 'zz', kind: 'a', beta: 'BB'});
  });

  it('compact rewrites each key at its own place, reflection', () => {
    const wire = createJsonEncoderFn(unsorted, {strategy: 'compact'})(unsorted) as string;
    const parsed = createParseFn(unsorted, {strategy: 'compact'})(JSON.parse(wire));
    expect(parsed).toEqual({zeta: 'zz', beta: 'BB', mid: 1, alpha: 'AA'});
    const unionWire = createJsonEncoderFn(unsortedUnion, {strategy: 'compact'})(unsortedUnion) as string;
    const parsedUnion = createParseFn(unsortedUnion, {strategy: 'compact'})(JSON.parse(unionWire));
    expect(parsedUnion).toEqual({zeta: 'zz', kind: 'a', beta: 'BB'});
  });

  it('leaves an undeclared key alone', () => {
    expect(rewriteFn<Record<`x${string}`, TF.Lowercase>>()({x1: 'AB', y: 'CD'})).toEqual({x1: 'ab', y: 'CD'});
  });

  it('leaves an object told apart only after its rewrite as written, which validate refuses; parse reads it', () => {
    type Either = {a: CleanEmail} | {b: CleanEmail};
    const written = {a: ' X@Y.COM '};
    const live = rewriteFn<Either>()({...written});
    expect(live).toEqual(written);
    expect(createValidateFn<Either>()(live)).toBe(false);
    expect(createParseFn<Either>()({...written})).toEqual({a: 'x@y.com'});
  });
});
