// A large type used more than once gets a function of its own: what a call answers must not change with it.
// The type over `Column` has 40 fields and no name: only its size makes it a function.

import {describe, expect, it} from 'vitest';
import {
  type CircularPath,
  CircularReferenceError,
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
} from '@mionjs/run-types';

type Digit = '0' | '1' | '2' | '3' | '4' | '5' | '6' | '7' | '8' | '9';
type Column = `${'a' | 'b' | 'c' | 'd'}${Digit}`;

// Written out: scriptc cannot build a fixed shape from a computed one.
function byColumn<T>(value: T, d7 = value): {[K in Column]: T} {
  return {
    a0: value,
    a1: value,
    a2: value,
    a3: value,
    a4: value,
    a5: value,
    a6: value,
    a7: value,
    a8: value,
    a9: value,
    b0: value,
    b1: value,
    b2: value,
    b3: value,
    b4: value,
    b5: value,
    b6: value,
    b7: value,
    b8: value,
    b9: value,
    c0: value,
    c1: value,
    c2: value,
    c3: value,
    c4: value,
    c5: value,
    c6: value,
    c7: value,
    c8: value,
    c9: value,
    d0: value,
    d1: value,
    d2: value,
    d3: value,
    d4: value,
    d5: value,
    d6: value,
    d7,
    d8: value,
    d9: value,
  };
}

interface NumberSheets {
  first: {[K in Column]: number};
  second: {[K in Column]: number};
}

interface DateSheets {
  first: {[K in Column]: Date};
  second: {[K in Column]: Date};
}

interface RepeatedTree {
  next: RepeatedTree | null;
}

interface TreeSheets {
  first: {[K in Column]: RepeatedTree};
  second: {[K in Column]: RepeatedTree};
}

const numbers = (first: number, second: number): NumberSheets => ({first: byColumn(1, first), second: byColumn(1, second)});

function loopPath(parse: (value: unknown) => unknown, value: unknown): CircularPath {
  try {
    parse(value);
  } catch (error) {
    if (error instanceof CircularReferenceError) return error.path;
    throw error;
  }
  return [];
}

describe('a large type used twice', () => {
  it('checks both uses', () => {
    const wrong = numbers(1, NaN);
    const right = numbers(2, 3);
    for (const isSheets of [createValidateFn<NumberSheets>(), createValidateFn(right)]) {
      expect(isSheets(right)).toBe(true);
      expect(isSheets(wrong)).toBe(false);
      expect(isSheets(numbers(NaN, 1))).toBe(false);
    }
    expect(createGetValidationErrorsFn<NumberSheets>()(wrong)).toEqual([{path: ['second', 'd7'], expected: 'number'}]);
  });

  it('keeps the numberMode of the call in both uses', () => {
    const sample = numbers(1, 1);
    for (const isSheets of [
      createValidateFn<NumberSheets>(undefined, {numberMode: 'typeof'}),
      createValidateFn(sample, {numberMode: 'typeof'}),
    ]) {
      expect(isSheets(numbers(NaN, Infinity))).toBe(true);
    }
    const notNaN = createValidateFn<NumberSheets>(undefined, {numberMode: 'notNaN'});
    expect(notNaN(numbers(1, Infinity))).toBe(true);
    expect(notNaN(numbers(1, NaN))).toBe(false);
    const errors = createGetValidationErrorsFn<NumberSheets>(undefined, {numberMode: 'notNaN'});
    expect(errors(numbers(Infinity, Infinity))).toEqual([]);
    expect(errors(numbers(Infinity, NaN))).toEqual([{path: ['second', 'd7'], expected: 'number'}]);
  });

  it('round-trips through JSON in every layout', () => {
    const sheets: DateSheets = {first: byColumn(new Date(1), new Date(2)), second: byColumn(new Date(3), new Date(4))};
    const json = createJsonEncoderFn<DateSheets>()(sheets) as string;
    expect(createJsonDecoderFn<DateSheets>()(json)).toEqual(sheets);
    expect(createJsonParseFn<DateSheets>()(json)).toEqual(sheets);
    const compact = createJsonEncoderFn<DateSheets>(undefined, {strategy: 'compact'})(sheets) as string;
    expect(createJsonDecoderFn<DateSheets>(undefined, {strategy: 'compact'})(compact)).toEqual(sheets);
  });

  it('finds a value that holds itself in both uses', () => {
    const loop: RepeatedTree = {next: null};
    loop.next = {next: loop};
    const shared: RepeatedTree = {next: {next: null}};
    const right: TreeSheets = {first: byColumn(shared), second: byColumn(shared)};
    for (const isTrees of [
      createValidateFn<TreeSheets>(undefined, {rejectCircularRefs: true}),
      createValidateFn(right, {rejectCircularRefs: true}),
    ]) {
      expect(isTrees(right)).toBe(true);
      expect(isTrees({first: byColumn(shared, loop), second: byColumn(shared)})).toBe(false);
      expect(isTrees({first: byColumn(shared), second: byColumn(shared, loop)})).toBe(false);
    }
    const errors = createGetValidationErrorsFn<TreeSheets>(undefined, {rejectCircularRefs: true});
    expect(errors({first: byColumn(shared), second: byColumn(shared, loop)})).toEqual([
      {path: ['second', 'd7', 'next', 'next'], expected: 'circular'},
    ]);
  });

  it('finds data that holds itself in both uses, read in either layout', () => {
    const loop: RepeatedTree = {next: null};
    loop.next = loop;
    const plain: RepeatedTree = {next: null};
    const compactLoop: unknown[] = [];
    compactLoop.push(compactLoop);
    const compactPlain: unknown[] = [null];
    const right: TreeSheets = {first: byColumn(plain), second: byColumn(plain)};

    const parse = createParseFn<TreeSheets>(undefined, {rejectCircularRefs: true});
    expect(parse(right)).toEqual(right);
    expect(loopPath(parse, {first: byColumn(plain, loop), second: byColumn(plain)})).toEqual(['first', 'd7', 'next']);
    expect(loopPath(parse, {first: byColumn(plain), second: byColumn(plain, loop)})).toEqual(['second', 'd7', 'next']);

    const parseCompact = createParseFn<TreeSheets>(undefined, {strategy: 'compact', rejectCircularRefs: true});
    const columns = Object.values(byColumn(compactPlain));
    const looped = Object.values(byColumn(compactPlain, compactLoop));
    expect(parseCompact([columns, columns])).toEqual(right);
    expect(loopPath(parseCompact, [looped, columns])).toEqual([0, 37, 0]);
    expect(loopPath(parseCompact, [columns, looped])).toEqual([1, 37, 0]);
  });
});
