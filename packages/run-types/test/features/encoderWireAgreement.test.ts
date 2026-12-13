// Every JSON strategy writes the same data: clone, mutate and compact agree with DataOnly<T> and with each other.
import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';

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
