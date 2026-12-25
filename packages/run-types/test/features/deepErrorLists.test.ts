// Every error copies a path as long as its depth, so a list of deep errors has a limit.

import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createGetValidationErrorsFn} from '@mionjs/run-types';

interface DeepLink {
  count: number;
  next?: DeepLink;
}
interface DeepNamed {
  name: TF.String<{maxLength: 2}>;
  next?: DeepNamed;
}
interface DeepRows {
  rows: number[];
  next?: DeepRows;
}
interface DeepPicks {
  picks: TF.FormattedArray<unknown[], {contains: number[]}>;
  next?: DeepPicks;
}
interface DeepKeyed {
  keyed: TF.FormattedObject<Record<string, unknown>, {patternProperties: {'^a': number[]}}>;
  next?: DeepKeyed;
}
interface DeepNames {
  names: TF.FormattedObject<Record<string, unknown>, {propertyNames: TF.String<{maxLength: 3}>}>;
  next?: DeepNames;
}
const TOO_MANY = /Too many validation errors in a value nested this deep/;

function chain(fields: object, depth: number, value?: unknown): unknown {
  for (let i = 0; i < depth; i++) value = {...fields, next: value};
  return value;
}

describe('errors of a deep value', () => {
  it('lists every error below the limit (static)', () => {
    const errors = createGetValidationErrorsFn<DeepLink>()(chain({count: 'x'}, 900));
    expect(errors).toHaveLength(900);
    expect(errors[899]).toEqual({expected: 'number', path: [...Array(899).fill('next'), 'count']});
  });

  it('lists every error below the limit (reflection)', () => {
    const link: DeepLink = {count: 1};
    expect(createGetValidationErrorsFn(link)(chain({count: 'x'}, 900))).toHaveLength(900);
  });

  it('throws a RangeError past the limit, with no cycle (static)', () => {
    const getErrors = createGetValidationErrorsFn<DeepLink>();
    expect(() => getErrors(chain({count: 'x'}, 1500))).toThrow(TOO_MANY);
  });

  it('throws a RangeError past the limit, with no cycle (reflection)', () => {
    const link: DeepLink = {count: 1};
    const getErrors = createGetValidationErrorsFn(link);
    expect(() => getErrors(chain({count: 'x'}, 1500))).toThrow(TOO_MANY);
  });

  it('counts format errors too', () => {
    const getErrors = createGetValidationErrorsFn<DeepNamed>();
    const errors = getErrors(chain({name: 'long'}, 900));
    expect(errors).toHaveLength(900);
    expect(errors[0]).toEqual({
      expected: 'string',
      path: ['name'],
      format: {name: 'stringFormat', formatPath: ['maxLength'], val: 2},
    });
    expect(() => getErrors(chain({name: 'long'}, 1500))).toThrow(TOO_MANY);
  });

  it('stops many errors in one deep array', () => {
    const last = {rows: Array(20_000).fill('x')};
    const getErrors = createGetValidationErrorsFn<DeepRows>();
    expect(() => getErrors(chain({rows: []}, 500, last))).toThrow(TOO_MANY);
    expect(getErrors(chain({rows: []}, 50, last))).toHaveLength(20_000);
  });

  it('starts past a path of 100, and past a product of one million', () => {
    const getErrors = createGetValidationErrorsFn<number>();
    const errorAfter = (pathLength: number, listLength: number) =>
      getErrors('x', Array(pathLength).fill('a'), Array(listLength).fill({path: [], expected: 'string'}));
    expect(errorAfter(100, 20_000)).toHaveLength(20_001);
    expect(errorAfter(101, 9_900)).toHaveLength(9_901);
    expect(() => errorAfter(101, 9_901)).toThrow(TOO_MANY);
  });

  it('never limits a shallow list, whatever its length', () => {
    expect(createGetValidationErrorsFn<number[]>()(Array(300_000).fill('x'))).toHaveLength(300_000);
  });

  it('says nothing about a deep value with no errors', () => {
    expect(createGetValidationErrorsFn<DeepLink>()(chain({count: 1}, 2000))).toEqual([]);
  });

  // One item holds 20,000 errors, another one passes: `contains` drops the first list.
  const picks = {picks: [Array(20_000).fill('x'), [1]]};

  it('never throws for a valid value, whatever `contains` drops (static)', () => {
    const value = chain({picks: [[1]]}, 500, picks);
    expect(createGetValidationErrorsFn<DeepPicks>()(value)).toEqual([]);
  });

  it('never throws for a valid value, whatever `contains` drops (reflection)', () => {
    const link: DeepPicks = {picks: [[1]] as DeepPicks['picks']};
    expect(createGetValidationErrorsFn(link)(chain({picks: [[1]]}, 500, picks))).toEqual([]);
  });

  it('never throws for a valid value with a few dropped errors at every level', () => {
    const value = chain({picks: ['x', ['x', 'x'], [1]]}, 1500);
    expect(createGetValidationErrorsFn<DeepPicks>()(value)).toEqual([]);
  });

  it('reports one error for dropped ones, however many', () => {
    const at = (field: string) => [...Array(500).fill('next'), field];
    const noPick = chain({picks: [[1]]}, 500, {picks: [Array(20_000).fill('x')]});
    expect(createGetValidationErrorsFn<DeepPicks>()(noPick)).toEqual([
      {expected: 'array', path: at('picks'), format: {name: 'contains', formatPath: ['minContains'], val: 1}},
    ]);
    const badKeyed = chain({keyed: {}}, 500, {keyed: {a: Array(20_000).fill('x')}});
    expect(createGetValidationErrorsFn<DeepKeyed>()(badKeyed)).toEqual([
      {expected: 'object', path: at('keyed'), format: {name: 'patternProperties', formatPath: ['pattern'], val: '^a'}},
    ]);
    const badNames = chain({names: {}}, 500, {names: Object.fromEntries(Array.from({length: 5_000}, (_, i) => [`long${i}`, i]))});
    expect(createGetValidationErrorsFn<DeepNames>()(badNames)).toEqual([
      {expected: 'object', path: at('names'), format: {name: 'propertyNames', formatPath: ['propertyNames'], val: true}},
    ]);
  });
});
