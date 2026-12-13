// Every JSON strategy writes the same data: clone, mutate and compact agree with DataOnly<T> and with each other.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';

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

function withHidden(enumerable: boolean): HiddenInUnion {
  const value = {kind: 'a'} as HiddenInUnion;
  Object.defineProperty(value, 'hidden', {value: 'h', enumerable, writable: true, configurable: true});
  return value;
}

describe('a @nonEnumerable member of a union arm follows the lone-object rule', () => {
  it('a non-enumerable value is left out on every strategy', () => {
    expect(createJsonEncoderFn<HiddenInUnion>()(withHidden(false))).toBe('{"kind":"a"}');
    expect(createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'mutate'})(withHidden(false))).toBe('{"kind":"a"}');
    const compact = createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'compact'})(withHidden(false));
    expect(createJsonDecoderFn<HiddenInUnion>(undefined, {strategy: 'compact'})(compact!)).toEqual({kind: 'a'});
  });

  it('an enumerable value is written on every strategy', () => {
    expect(createJsonEncoderFn<HiddenInUnion>()(withHidden(true))).toBe('{"kind":"a","hidden":"h"}');
    expect(createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'mutate'})(withHidden(true))).toBe(
      '{"kind":"a","hidden":"h"}'
    );
    const compact = createJsonEncoderFn<HiddenInUnion>(undefined, {strategy: 'compact'})(withHidden(true));
    expect(createJsonDecoderFn<HiddenInUnion>(undefined, {strategy: 'compact'})(compact!)).toEqual({kind: 'a', hidden: 'h'});
  });
});

type ProtoNamed = {toString?: string; valueOf?: number; a: number};

describe('a property named like an Object.prototype member reads only an own key', () => {
  it('an absent optional is absent on every strategy', () => {
    expect(createJsonEncoderFn<ProtoNamed>()({a: 1})).toBe('{"a":1}');
    expect(createJsonEncoderFn<ProtoNamed>(undefined, {strategy: 'mutate'})({a: 1})).toBe('{"a":1}');
    const compact = createJsonEncoderFn<ProtoNamed>(undefined, {strategy: 'compact'})({a: 1});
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
