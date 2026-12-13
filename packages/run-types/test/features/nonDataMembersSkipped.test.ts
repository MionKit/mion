// A value holding no data, directly or deeper inside, is skipped wherever it can be: a property, an index signature
// value, a union member. An object, record, class or union with every member skipped has nothing left, so its
// root factory throws `*-all-members-skipped-root`. A written `{}`, an empty interface and an all-optional data
// interface are data.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn} from '@mionjs/run-types';

const uniq: unique symbol = Symbol('uniq');

type Held = {
  id: string;
  tags: symbol[];
  byName: Map<string, symbol>;
  handlers: Set<() => void>;
  pair: [symbol];
  inner: {s: symbol};
  record: Record<string, symbol>;
  pending: Promise<number>[];
};

function heldValue(): Held {
  return {
    id: 'a',
    tags: [Symbol('t')],
    byName: new Map([['k', Symbol('v')]]),
    handlers: new Set([() => undefined]),
    pair: [Symbol('p')],
    inner: {s: Symbol('s')},
    record: {r: Symbol('r')},
    pending: [Promise.resolve(1)],
  };
}

const wrongHeld = {id: 'a', tags: 1, byName: 1, handlers: 1, pair: 1, inner: 1, record: 1, pending: 1};

describe('non-data held deeper inside a property is skipped', () => {
  it('validate checks only the data members (static shape)', () => {
    const validate = createValidateFn<Held>();
    expect(validate(heldValue())).toBe(true);
    expect(validate(wrongHeld)).toBe(true);
    expect(validate({...wrongHeld, id: 1})).toBe(false);
  });

  it('validate checks only the data members (value shape)', () => {
    const validate = createValidateFn(heldValue());
    expect(validate(wrongHeld)).toBe(true);
    expect(validate({...wrongHeld, id: 1})).toBe(false);
  });

  it('JSON writes and reads only the data members', () => {
    const encode = createJsonEncoderFn<Held>(undefined, {strategy: 'clone'});
    expect(JSON.parse(encode(heldValue()) as string)).toEqual({id: 'a'});
    const decode = createJsonDecoderFn<Held>();
    expect(decode('{"id":"a","tags":[1]}')).toEqual({id: 'a'});
  });

  it('JSON writes only the data members (value shape)', () => {
    const encode = createJsonEncoderFn(heldValue(), {strategy: 'clone'});
    expect(JSON.parse(encode(heldValue()) as string)).toEqual({id: 'a'});
  });
});

describe('non-data held deeper inside an index signature value is skipped', () => {
  type Handlers = {id: string; [key: number]: symbol[]};

  it('validate ignores the signature (static shape)', () => {
    const validate = createValidateFn<Handlers>();
    expect(validate({id: 'a', 0: 'not symbols'})).toBe(true);
    expect(validate({id: 1})).toBe(false);
  });

  it('validate ignores the signature (value shape)', () => {
    const sample: Handlers = {id: 'a', 0: [Symbol('x')]};
    const validate = createValidateFn(sample);
    expect(validate({id: 'a', 0: 'not symbols'})).toBe(true);
    expect(validate({id: 1})).toBe(false);
  });
});

describe('non-data held deeper inside a union member is skipped', () => {
  type Pick = {u: string | symbol[] | {s: symbol}};

  it('validate keeps only the data member (static shape)', () => {
    const validate = createValidateFn<Pick>();
    expect(validate({u: 'a'})).toBe(true);
    expect(validate({u: [Symbol('x')]})).toBe(false);
  });

  it('validate keeps only the data member (value shape)', () => {
    const sample: Pick = {u: 'a'};
    const validate = createValidateFn(sample);
    expect(validate({u: 'a'})).toBe(true);
    expect(validate({u: [Symbol('x')]})).toBe(false);
  });

  it('JSON round-trips the data member', () => {
    const encode = createJsonEncoderFn<Pick>(undefined, {strategy: 'clone'});
    const decode = createJsonDecoderFn<Pick>();
    expect(decode(encode({u: 'a'})!)).toEqual({u: 'a'});
  });
});

class SymbolOnly {
  s: symbol = Symbol('s');
}

describe('a root with every member skipped throws', () => {
  it('object, record, class and union (static shape)', () => {
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<{s: symbol[]}>()).toThrow(/validate-all-members-skipped-root/);
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<Record<string, symbol>>()).toThrow(/validate-all-members-skipped-root/);
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<SymbolOnly>()).toThrow(/validate-all-members-skipped-root/);
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<symbol[] | Array<typeof uniq>>()).toThrow(/validate-all-members-skipped-root/);
    // @mion-downgrade-error json-prepare-clone-all-members-skipped-root
    expect(() => createJsonEncoderFn<{s: symbol[]}>(undefined, {strategy: 'clone'})).toThrow(
      /json-prepare-clone-all-members-skipped-root/
    );
    // @mion-downgrade-error json-restore-all-members-skipped-root
    expect(() => createJsonDecoderFn<{s: symbol[]}>()).toThrow(/json-restore-all-members-skipped-root/);
  });

  it('names the dropped members in the message', () => {
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn<SymbolOnly>()).toThrow(/`s` is a symbol/);
  });

  it('object (value shape)', () => {
    const sample = {s: [Symbol('s')]};
    // @mion-downgrade-error validate-all-members-skipped-root
    expect(() => createValidateFn(sample)).toThrow(/validate-all-members-skipped-root/);
  });
});

interface Empty {}
interface Options {
  name?: string;
  size?: number;
}

describe('objects with no data members are still data', () => {
  it('a written {}, an empty interface and an all-optional interface (static shape)', () => {
    expect(createValidateFn<{}>()({})).toBe(true);
    expect(createValidateFn<Empty>()({})).toBe(true);
    expect(createValidateFn<Options>()({})).toBe(true);
    expect(createValidateFn<Options>()({name: 1})).toBe(false);
    expect(createJsonDecoderFn<Options>()(createJsonEncoderFn<Options>()({})!)).toEqual({});
    expect(createJsonDecoderFn<Empty>()(createJsonEncoderFn<Empty>()({})!)).toEqual({});
  });

  it('a written {}, an empty interface and an all-optional interface (value shape)', () => {
    const empty: Empty = {};
    const options: Options = {};
    expect(createValidateFn({})({})).toBe(true);
    expect(createValidateFn(empty)({})).toBe(true);
    expect(createValidateFn(options)({name: 1})).toBe(false);
  });
});
