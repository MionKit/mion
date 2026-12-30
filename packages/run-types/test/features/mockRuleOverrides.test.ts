// A rule type, or an item under a rule, with a function of the user's own.

import {describe, expect, it} from 'vitest';
import {overrideFormatTransform, overrideValidate} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

type Child = TF.String<{maxLength: 7411; mockSamples: ['A']}>;
type Item = TF.String<{maxLength: 7412; mockSamples: ['A', 'B']}>;
type Plain = {readonly ruleText: 'A'};
type Judged = {judged: TF.Number<{max: 3}>};
overrideFormatTransform<Child>(() => 'child' as never);
overrideFormatTransform<Item>(() => 'item' as never);
overrideFormatTransform<Plain>(() => ({ruleText: 'plain'}) as never);
overrideValidate<Judged>((value): value is Judged => value !== undefined);

type RuleChild = TF.FormattedArray<string[], {contains: Child}>;
type RuleItem = TF.FormattedArray<Item[], {contains: string}>;
type RuleValue = TF.FormattedObject<Record<string, string>, {patternProperties: {'^a': Child}}>;
type RuleName = TF.FormattedObject<Record<string, number>, {propertyNames: Child}>;
type PlainChild = TF.FormattedArray<Plain[], {contains: Plain}>;
type PlainValue = TF.FormattedObject<{a: Plain}, {patternProperties: {'^a': Plain}}>;
type LooseList = TF.FormattedArray<Judged[], {contains: {judged: 9}}>;

const seeded = <T>(mock: (options: {mock: {seed: number}}) => T): T[] =>
  Array.from({length: 8}, (_, i) => mock({mock: {seed: i + 1}}));

describe('rules and overrideFormatTransform', () => {
  it('a format with one applies it (static)', () => {
    for (const list of seeded(createMockDataFn<RuleChild>())) expect(list).toContain('child');
    // Each item would match too, so the one match is all it holds.
    for (const list of seeded(createMockDataFn<RuleItem>())) expect(list).toHaveLength(1);
    for (const record of seeded(createMockDataFn<RuleValue>()))
      for (const [key, value] of Object.entries(record)) if (key.startsWith('a')) expect(value).toBe('child');
    for (const record of seeded(createMockDataFn<RuleName>())) expect(['', 'child']).toContain(Object.keys(record).join());
  });

  it('a format with one applies it (value)', () => {
    const list = [] as string[] as RuleChild;
    expect(createMockDataFn(list)()).toContain('child');
  });

  it('a type with no format ignores it (static)', () => {
    for (const list of seeded(createMockDataFn<PlainChild>())) expect(list).toContainEqual({ruleText: 'A'});
    for (const value of seeded(createMockDataFn<PlainValue>())) expect(value).toEqual({a: {ruleText: 'A'}});
  });

  it('a type with no format ignores it (value)', () => {
    const list = [] as Plain[] as PlainChild;
    expect(createMockDataFn(list)()).toContainEqual({ruleText: 'A'});
  });
});

it('the user function of overrideValidate judges a match', () => {
  const list = [] as unknown as LooseList;
  for (const mock of [createMockDataFn<LooseList>(), createMockDataFn(list)])
    for (const items of seeded(mock)) expect(items).toContainEqual({judged: 9});
});
