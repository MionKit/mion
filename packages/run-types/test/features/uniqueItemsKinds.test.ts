import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// The uniqueItems rule: data by JSON value, non-data by reference, an `undefined` or non-data property skipped.
type UniqueUnknowns = TF.FormattedArray<unknown[], {uniqueItems: true}>;
type UniqueMembers = TF.FormattedSet<Set<unknown>, {uniqueItems: true}>;
type UniquePairs = TF.FormattedMap<Map<unknown, unknown>, {uniqueItems: true}>;
interface Optional {
  a: number;
  b?: number;
}
type UniqueOptionals = TF.FormattedArray<Optional[], {uniqueItems: true}>;
class Point {
  constructor(public x: number) {}
  label = () => 'x=' + this.x;
}
type UniquePoints = TF.FormattedArray<Point[], {uniqueItems: true}>;

const unknowns: UniqueUnknowns = [];
const members: UniqueMembers = new Set<unknown>();
const pairs: UniquePairs = new Map<unknown, unknown>();
const optionals: UniqueOptionals = [];
const points: UniquePoints = [];

const arrayChecks = () => [createValidateFn<UniqueUnknowns>(), createValidateFn(unknowns)];
const setChecks = () => [createValidateFn<UniqueMembers>(), createValidateFn(members)];
const mapChecks = () => [createValidateFn<UniquePairs>(), createValidateFn(pairs)];

describe('uniqueItems equality rule, kind by kind (static and reflection)', () => {
  it('primitives compare by value, with their kind kept apart', () => {
    for (const isUnique of arrayChecks()) {
      expect(isUnique([1, '1', 1n, true, null, undefined])).toBe(true);
      expect(isUnique([0, -0])).toBe(false);
      expect(isUnique([NaN, NaN])).toBe(false);
    }
  });

  it('objects compare by value, key order ignored', () => {
    for (const isUnique of arrayChecks()) {
      expect(
        isUnique([
          {a: 1, b: 2},
          {a: 1, b: 3},
        ])
      ).toBe(true);
      expect(
        isUnique([
          {a: 1, b: 2},
          {b: 2, a: 1},
        ])
      ).toBe(false);
    }
  });

  it('a property holding undefined counts as missing', () => {
    for (const isUnique of arrayChecks()) expect(isUnique([{a: 1, b: undefined}, {a: 1}])).toBe(false);
    for (const isUnique of [
      createValidateFn<UniqueOptionals>(),
      createValidateFn(optionals),
      createValidateFn<UniqueOptionals>(undefined, {typedInput: true}),
      createValidateFn(optionals, {typedInput: true}),
    ]) {
      expect(isUnique([{a: 1, b: undefined}, {a: 1}])).toBe(false);
      expect(isUnique([{a: 1, b: 2}, {a: 1}])).toBe(true);
    }
  });

  it('an absent optional named like an Object.prototype member counts as missing', () => {
    type UniqueNamed = TF.FormattedArray<{a: number; toString?: string}[], {uniqueItems: true}>;
    const absent = JSON.parse('[{"a":1},{"a":1}]') as UniqueNamed;
    const present = JSON.parse('[{"a":1,"toString":"x"},{"a":1}]') as UniqueNamed;
    for (const isUnique of [
      createValidateFn<UniqueNamed>(),
      createValidateFn(absent),
      createValidateFn<UniqueNamed>(undefined, {typedInput: true}),
      createValidateFn(absent, {typedInput: true}),
    ]) {
      expect(isUnique(absent)).toBe(false);
      expect(isUnique(present)).toBe(true);
    }
  });

  it('arrays and tuples compare by items in order', () => {
    for (const isUnique of arrayChecks()) {
      expect(
        isUnique([
          [1, 2],
          [2, 1],
        ])
      ).toBe(true);
      expect(
        isUnique([
          [1, 2],
          [1, 2],
        ])
      ).toBe(false);
    }
  });

  it('Dates compare by time', () => {
    for (const isUnique of arrayChecks()) {
      expect(isUnique([new Date(1), new Date(2)])).toBe(true);
      expect(isUnique([new Date(1), new Date(1)])).toBe(false);
      expect(isUnique([{at: new Date(1)}, {at: new Date(1)}])).toBe(false);
    }
  });

  it('a nested Set or Map compares by its entries in insertion order', () => {
    for (const isUnique of arrayChecks()) {
      expect(isUnique([new Set([1, 2]), new Set([1, 2])])).toBe(false);
      expect(isUnique([new Set([1, 2]), new Set([2, 1])])).toBe(true);
      expect(isUnique([new Map([['a', 1]]), new Map([['a', 1]])])).toBe(false);
      expect(isUnique([new Map([['a', 1]]), new Map([['a', 2]])])).toBe(true);
    }
  });

  it('class instances compare by their data fields, a function field is skipped', () => {
    for (const isUnique of [
      createValidateFn<UniquePoints>(),
      createValidateFn(points),
      createValidateFn<UniquePoints>(undefined, {typedInput: true}),
      createValidateFn(points, {typedInput: true}),
    ]) {
      expect(isUnique([new Point(1), new Point(2)])).toBe(true);
      expect(isUnique([new Point(1), new Point(1)])).toBe(false);
    }
    for (const isUnique of arrayChecks())
      expect(
        isUnique([
          {a: 1, f: () => 1},
          {a: 1, f: () => 2},
        ])
      ).toBe(false);
  });

  it('functions and symbols compare by reference, never by source or description', () => {
    const fn = () => 1;
    const sym = Symbol('a');
    for (const isUnique of arrayChecks()) {
      expect(isUnique([() => 1, () => 1])).toBe(true);
      expect(isUnique([fn, fn])).toBe(false);
      expect(isUnique([[() => 1], [() => 1]])).toBe(true);
      expect(isUnique([[fn], [fn]])).toBe(false);
      expect(isUnique([[Symbol('a')], [Symbol('a')]])).toBe(true);
      expect(isUnique([[sym], [sym]])).toBe(false);
    }
  });

  it('RegExp, Promise and binary values compare by reference', () => {
    const regexp = /a/;
    const bytes = new Uint8Array([1]);
    const promise = Promise.resolve(1);
    for (const isUnique of arrayChecks()) {
      expect(isUnique([/a/, /b/])).toBe(true);
      expect(isUnique([/a/, /a/])).toBe(true);
      expect(isUnique([regexp, regexp])).toBe(false);
      expect(isUnique([new Uint8Array([1]), new Uint8Array([1])])).toBe(true);
      expect(isUnique([bytes, bytes])).toBe(false);
      expect(isUnique([new ArrayBuffer(1), new ArrayBuffer(1)])).toBe(true);
      expect(isUnique([Promise.resolve(1), Promise.resolve(1)])).toBe(true);
      expect(isUnique([[promise], [promise]])).toBe(false);
    }
  });

  it('a Set follows the same rule over its members', () => {
    const regexp = /a/;
    for (const isUnique of setChecks()) {
      expect(isUnique(new Set<unknown>([{a: 1}, {a: 2}]))).toBe(true);
      expect(isUnique(new Set<unknown>([{a: 1}, {a: 1, b: undefined}]))).toBe(false);
      expect(isUnique(new Set<unknown>([/a/, /a/]))).toBe(true);
      expect(isUnique(new Set<unknown>([[regexp], [regexp]]))).toBe(false);
    }
  });

  it('a Map compares its [key, value] pairs, a primitive key is unique already', () => {
    const regexp = /a/;
    for (const isUnique of mapChecks()) {
      expect(
        isUnique(
          new Map<unknown, unknown>([
            [{a: 1}, 'x'],
            [{a: 1}, 'y'],
          ])
        )
      ).toBe(true);
      expect(
        isUnique(
          new Map<unknown, unknown>([
            [{a: 1}, 'x'],
            [{a: 1}, 'x'],
          ])
        )
      ).toBe(false);
      expect(
        isUnique(
          new Map<unknown, unknown>([
            ['a', {a: 1}],
            ['b', {a: 1}],
          ])
        )
      ).toBe(true);
      expect(
        isUnique(
          new Map<unknown, unknown>([
            [{a: 1}, /a/],
            [{a: 1}, /a/],
          ])
        )
      ).toBe(true);
      expect(
        isUnique(
          new Map<unknown, unknown>([
            [{a: 1}, regexp],
            [{a: 1}, regexp],
          ])
        )
      ).toBe(false);
    }
  });
});
