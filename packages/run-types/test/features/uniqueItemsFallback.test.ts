import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// An index signature item has no typed key, so uniqueItems falls back to the shared helper, still by JSON value.
interface Tagged {
  tags: Record<string, string>;
}
type UniqueLabels = TF.FormattedArray<Record<string, string>[], {uniqueItems: true}>;
type TaggedSet = TF.FormattedSet<Set<Tagged>, {uniqueItems: true}>;
type TaggedMap = TF.FormattedMap<Map<Tagged, string>, {uniqueItems: true}>;

const one: Tagged = {tags: {a: '1'}};
const sameAsOne: Tagged = {tags: {a: '1'}};
const two: Tagged = {tags: {a: '2'}};
const labels: UniqueLabels = [{a: '1'}];
const taggedSet: TaggedSet = new Set<Tagged>([one]);
const taggedMap: TaggedMap = new Map<Tagged, string>([[one, 'x']]);

describe('uniqueItems over index signature items (static and reflection)', () => {
  it('an array of records compares items by JSON value', () => {
    for (const isUnique of [
      createValidateFn<UniqueLabels>(undefined, {typedInput: true}),
      createValidateFn(labels, {typedInput: true}),
    ]) {
      expect(isUnique([{a: '1'}, {a: '2'}])).toBe(true);
      expect(isUnique([{a: '1'}, {a: '1'}])).toBe(false);
    }
  });

  it('a Set of members holding a record compares members by JSON value', () => {
    for (const isUnique of [
      createValidateFn<TaggedSet>(undefined, {typedInput: true}),
      createValidateFn(taggedSet, {typedInput: true}),
    ]) {
      expect(isUnique(new Set<Tagged>([one, two]))).toBe(true);
      expect(isUnique(new Set<Tagged>([one, sameAsOne]))).toBe(false);
    }
  });

  it('a Map keyed by members holding a record compares pairs by JSON value', () => {
    for (const isUnique of [
      createValidateFn<TaggedMap>(undefined, {typedInput: true}),
      createValidateFn(taggedMap, {typedInput: true}),
    ]) {
      expect(
        isUnique(
          new Map<Tagged, string>([
            [one, 'x'],
            [two, 'x'],
          ])
        )
      ).toBe(true);
      expect(
        isUnique(
          new Map<Tagged, string>([
            [one, 'x'],
            [sameAsOne, 'x'],
          ])
        )
      ).toBe(false);
    }
  });
});
