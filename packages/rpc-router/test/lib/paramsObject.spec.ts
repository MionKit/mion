import {describe, it, expect} from 'vitest';
import {paramsFromObject} from '../../src/lib/paramsObject.ts';

describe('paramsFromObject', () => {
  const plain = {paramsCount: 2};
  const withRest = {paramsCount: 3, paramsRest: true};

  it('lists the params by position, an absent optional left undefined', () => {
    expect(paramsFromObject({'0': 'a', '1': 2}, plain)).toEqual(['a', 2]);
    expect(paramsFromObject({'0': 'a'}, plain)).toEqual(['a']);
    expect(paramsFromObject({'1': 2}, plain)).toEqual([undefined, 2]);
    expect(paramsFromObject({}, plain)).toEqual([]);
  });

  it('spreads the rest array after the fixed params, so a batch mapping index lands on the same item as in a tuple', () => {
    expect(paramsFromObject({'0': 'a', '2': ['x', 'y']}, withRest)).toEqual(['a', undefined, 'x', 'y']);
    expect(paramsFromObject({'0': 'a', '1': 1}, withRest)).toEqual(['a', 1]);
    expect(paramsFromObject({'2': []}, withRest)).toEqual([undefined, undefined]);
  });

  it('ignores a key that is not a declared position, like the static typed parse', () => {
    expect(paramsFromObject({'0': 'a', '2': 'b'}, plain)).toEqual(['a']);
    expect(paramsFromObject({x: 1, '00': 'a'}, plain)).toEqual([]);
    expect(paramsFromObject({'0': 'a'}, {})).toEqual([]);
  });

  it('refuses a rest value that is not an array', () => {
    expect(paramsFromObject({'0': 'a', '2': 'x'}, withRest)).toBeUndefined();
  });
});
