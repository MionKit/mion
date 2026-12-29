import {describe, expect, it} from 'vitest';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

type StrictList = TF.FormattedArray<string[], {contains: TF.IPv4; minContains: 2}>;
type StrictSet = TF.FormattedSet<Set<string>, {contains: 'x'}>;
type StrictMap = TF.FormattedMap<Map<string, number>, {contains: ['x', number]}>;
type StrictItems = TF.FormattedObject<(string | number)[], {patternProperties: {'^0$': number}}>;
type StrictObject = TF.FormattedObject<{at: string | number}, {patternProperties: {'^a': number}}>;
type StrictNames = TF.FormattedObject<Record<string, number>, {propertyNames: TF.String<{maxLength: 3}>}>;

// Own strict suite, so its limit moves only with the rules.
describe('scriptc strict mock of contains, patternProperties and propertyNames', () => {
  it('contains on a list, a Set and a Map', () => {
    expect(createMockDataFn<StrictList>()({mock: {seed: 3}}).length).toBeGreaterThan(1);
    expect(createMockDataFn<StrictSet>()({mock: {seed: 3}}).has('x')).toBe(true);
    expect(createMockDataFn<StrictMap>()({mock: {seed: 3}}).has('x')).toBe(true);
  });

  it('patternProperties on a list and an object', () => {
    expect(typeof createMockDataFn<StrictItems>()({mock: {seed: 3, arrayLength: 1}})[0]).toBe('number');
    expect(typeof createMockDataFn<StrictObject>()({mock: {seed: 3}}).at).toBe('number');
  });

  it('propertyNames on a record', () => {
    for (const key of Object.keys(createMockDataFn<StrictNames>()({mock: {seed: 3}}))) expect(key.length).toBeLessThan(4);
  });
});
