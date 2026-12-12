import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// uniqueItems on a Set or a Map compares members and pairs by their JSON value, so a Date inside counts by its time.
interface Event {
  id: number;
  at: Date;
  note?: string;
}
type EventSet = TF.FormattedSet<Set<Event>, {uniqueItems: true}>;
type EventMap = TF.FormattedMap<Map<Event, string>, {uniqueItems: true}>;

const first: Event = {id: 1, at: new Date('2026-01-01T00:00:00.000Z')};
const sameAsFirst: Event = {id: 1, at: new Date('2026-01-01T00:00:00.000Z')};
const later: Event = {id: 1, at: new Date('2026-01-02T00:00:00.000Z')};
const eventSet: EventSet = new Set([first, later]);
const eventMap: EventMap = new Map([[first, 'a']]);

describe('uniqueItems on Sets and Maps of objects holding a Date (static and reflection)', () => {
  it('a Set of objects holding a Date compares members by the Date', () => {
    for (const isUnique of [
      createValidateFn<EventSet>(undefined, {typedInput: true}),
      createValidateFn(eventSet, {typedInput: true}),
    ]) {
      expect(isUnique(new Set([first, later]))).toBe(true);
      expect(isUnique(new Set([first, sameAsFirst]))).toBe(false);
    }
  });

  it('a Map keyed by objects holding a Date compares pairs by the Date', () => {
    for (const isUnique of [
      createValidateFn<EventMap>(undefined, {typedInput: true}),
      createValidateFn(eventMap, {typedInput: true}),
    ]) {
      expect(
        isUnique(
          new Map([
            [first, 'a'],
            [later, 'a'],
          ])
        )
      ).toBe(true);
      expect(
        isUnique(
          new Map([
            [first, 'a'],
            [sameAsFirst, 'a'],
          ])
        )
      ).toBe(false);
      expect(
        isUnique(
          new Map([
            [first, 'a'],
            [sameAsFirst, 'b'],
          ])
        )
      ).toBe(true);
    }
  });
});
