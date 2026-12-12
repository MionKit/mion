import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// uniqueItems compares items by their JSON value, so two Dates, Maps or Sets are duplicates exactly when their JSON is.
interface Event {
  id: number;
  at: Date;
  note?: string;
}
interface Tagged {
  id: number;
  tags: Set<string>;
  counts: Map<string, number>;
}
type UniqueDates = TF.FormattedArray<Date[], {uniqueItems: true}>;
type UniqueEvents = TF.FormattedArray<Event[], {uniqueItems: true}>;
type UniqueTagged = TF.FormattedArray<Tagged[], {uniqueItems: true}>;

const first: Event = {id: 1, at: new Date('2026-01-01T00:00:00.000Z')};
const sameAsFirst: Event = {id: 1, at: new Date('2026-01-01T00:00:00.000Z')};
const later: Event = {id: 1, at: new Date('2026-01-02T00:00:00.000Z')};
const tagged = (tags: string[], counts: [string, number][]): Tagged => ({id: 1, tags: new Set(tags), counts: new Map(counts)});

const dates: UniqueDates = [new Date(1), new Date(2)];
const events: UniqueEvents = [first, later];
const taggedItems: UniqueTagged = [tagged(['a'], [['a', 1]])];

describe('uniqueItems on arrays over Dates, Maps and Sets (static and reflection)', () => {
  it('two different Dates are distinct, two equal ones are duplicates', () => {
    for (const isUnique of [
      createValidateFn<UniqueDates>(undefined, {typedInput: true}),
      createValidateFn(dates, {typedInput: true}),
    ]) {
      expect(isUnique([new Date(1), new Date(2)])).toBe(true);
      expect(isUnique([new Date(1), new Date(1)])).toBe(false);
    }
  });

  it('objects holding a Date compare by the Date', () => {
    for (const isUnique of [
      createValidateFn<UniqueEvents>(undefined, {typedInput: true}),
      createValidateFn(events, {typedInput: true}),
    ]) {
      expect(isUnique([first, later])).toBe(true);
      expect(isUnique([first, sameAsFirst])).toBe(false);
    }
  });

  it('objects holding a Set and a Map compare by their entries', () => {
    for (const isUnique of [
      createValidateFn<UniqueTagged>(undefined, {typedInput: true}),
      createValidateFn(taggedItems, {typedInput: true}),
    ]) {
      expect(isUnique([tagged(['a'], [['a', 1]]), tagged(['b'], [['a', 1]])])).toBe(true);
      expect(isUnique([tagged(['a'], [['a', 1]]), tagged(['a'], [['a', 2]])])).toBe(true);
      expect(isUnique([tagged(['a'], [['a', 1]]), tagged(['a'], [['a', 1]])])).toBe(false);
    }
  });
});
