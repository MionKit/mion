// A rule type, or an item under a rule, with a function of the user's own.

import {describe, expect, it} from 'vitest';
import {getRunTypeId, overrideFormatTransform, overrideValidate} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import type {MockShape} from '../util/generatedMockCase.ts';
import {runTypeOf} from '../util/generatedMockCase.ts';
import {checkSameValues} from '../util/sameValues.ts';

type Child = TF.String<{maxLength: 7411; mockSamples: ['A']}>;
type Item = TF.String<{maxLength: 7412; mockSamples: ['A', 'B']}>;
type Plain = {readonly ruleText: 'A'};
type Judged = {judged: 1 | 2 | 3};
type JudgedText = TF.String<{maxLength: 7413}>;
overrideFormatTransform<Child>(() => 'child' as never);
overrideFormatTransform<Item>(() => 'item' as never);
overrideFormatTransform<Plain>(() => ({ruleText: 'plain'}) as never);
overrideValidate<Judged>((value): value is Judged => value !== undefined);
overrideValidate<JudgedText>((value): value is JudgedText => value !== undefined);

type RuleChild = TF.FormattedArray<string[], {contains: Child}>;
type RuleItem = TF.FormattedArray<Item[], {contains: string}>;
type RuleValue = TF.FormattedObject<Record<string, string>, {patternProperties: {'^a': Child}}>;
type RuleName = TF.FormattedObject<Record<string, number>, {propertyNames: Child}>;
type PlainChild = TF.FormattedArray<Plain[], {contains: Plain}>;
type PlainValue = TF.FormattedObject<{a: Plain}, {patternProperties: {'^a': Plain}}>;
type LooseList = TF.FormattedArray<Judged[], {contains: {judged: 'x'}}>;
type TextList = TF.FormattedArray<JudgedText[], {contains: 5}>;

async function isGenerated({runType}: MockShape): Promise<boolean> {
  const report = await checkSameValues(runType, {title: 'rule', seeds: [1, 2, 3, 4, 5, 6, 7, 8]});
  expect(report.difference).toBeUndefined();
  return report.generated;
}

describe('rules and overrideFormatTransform', () => {
  it('a format with one stays on the walker, which applies it (static)', async () => {
    expect(createMockDataFn<RuleChild>()()).toContain('child');
    expect(await isGenerated({mock: createMockDataFn<RuleChild>(), runType: runTypeOf(getRunTypeId<RuleChild>())})).toBe(false);
    expect(await isGenerated({mock: createMockDataFn<RuleItem>(), runType: runTypeOf(getRunTypeId<RuleItem>())})).toBe(false);
    expect(await isGenerated({mock: createMockDataFn<RuleValue>(), runType: runTypeOf(getRunTypeId<RuleValue>())})).toBe(false);
    expect(await isGenerated({mock: createMockDataFn<RuleName>(), runType: runTypeOf(getRunTypeId<RuleName>())})).toBe(false);
  });

  it('a format with one stays on the walker, which applies it (value)', async () => {
    const list = [] as string[] as RuleChild;
    expect(createMockDataFn(list)()).toContain('child');
    expect(await isGenerated({mock: createMockDataFn(list), runType: runTypeOf(getRunTypeId(list))})).toBe(false);
  });

  it('a type with no format ignores it, generated too (static)', async () => {
    expect(createMockDataFn<PlainChild>()()).toContainEqual({ruleText: 'A'});
    expect(await isGenerated({mock: createMockDataFn<PlainChild>(), runType: runTypeOf(getRunTypeId<PlainChild>())})).toBe(true);
    expect(await isGenerated({mock: createMockDataFn<PlainValue>(), runType: runTypeOf(getRunTypeId<PlainValue>())})).toBe(true);
  });

  it('a type with no format ignores it, generated too (value)', async () => {
    const list = [] as Plain[] as PlainChild;
    expect(createMockDataFn(list)()).toContainEqual({ruleText: 'A'});
    expect(await isGenerated({mock: createMockDataFn(list), runType: runTypeOf(getRunTypeId(list))})).toBe(true);
  });
});

describe('rules and overrideValidate', () => {
  it('the user function judges a match, one of another kind too (static)', async () => {
    const loose = {mock: createMockDataFn<LooseList>(), runType: runTypeOf(getRunTypeId<LooseList>())};
    const text = {mock: createMockDataFn<TextList>(), runType: runTypeOf(getRunTypeId<TextList>())};
    expect(loose.mock()).toContainEqual({judged: 'x'});
    expect(text.mock()).toContain(5);
    expect([await isGenerated(loose), await isGenerated(text)]).toEqual([true, true]);
  });

  it('the user function judges a match, one of another kind too (value)', () => {
    const loose = [] as unknown as LooseList;
    const text = [] as unknown as TextList;
    expect(createMockDataFn(loose)()).toContainEqual({judged: 'x'});
    expect(createMockDataFn(text)()).toContain(5);
  });
});
