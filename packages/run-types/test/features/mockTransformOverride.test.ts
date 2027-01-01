// A mock applies overrideFormatTransform at the same places as the type's own function does.
// Nothing here may ask for the type's own rewrite function: it would load the overrides another way.

import {describe, expect, it} from 'vitest';
import {overrideFormatTransform} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

type Root = TF.String<{maxLength: 931; mockSamples: ['A']}>;
type Prop = TF.String<{maxLength: 932; mockSamples: ['A']}>;
type Item = TF.String<{maxLength: 936; mockSamples: ['A']}>;
type Letter = TF.String<{maxLength: 937; mockSamples: ['A']}>;
type List = TF.FormattedArray<Letter[], {minItems: 2; maxItems: 2}>;
type Score = TF.Number<{min: 1; max: 938}>;
type Plain = {readonly text: 'A'};

overrideFormatTransform<Root>(() => 'root' as never);
overrideFormatTransform<Prop>(() => 'prop' as never);
overrideFormatTransform<Item>(() => 'item' as never);
overrideFormatTransform<List>((value) => [...value, 'end'] as never);
overrideFormatTransform<Score>(() => -1 as never);
overrideFormatTransform<Plain>(() => ({text: 'plain'}) as never);

describe('mock and overrideFormatTransform', () => {
  it('applies at the root, both call shapes', () => {
    const value = 'A' as Root;
    expect(createMockDataFn<Root>()()).toBe('root');
    expect(createMockDataFn(value)()).toBe('root');
  });

  it('applies in containers, to any formatted type', () => {
    expect(createMockDataFn<{prop: Prop}>()()).toEqual({prop: 'prop'});
    expect(createMockDataFn<{score: Score}>()()).toEqual({score: -1});
    expect(createMockDataFn<TF.FormattedArray<Item[], {minItems: 2; maxItems: 2}>>()()).toEqual(['item', 'item']);
  });

  it('applies once to a drawn formatted list, at the root and below', () => {
    expect(createMockDataFn<List>()()).toEqual(['A', 'A', 'end']);
    expect(createMockDataFn<{list: List}>()()).toEqual({list: ['A', 'A', 'end']});
  });

  it('is ignored by a type with no format', () => {
    expect(createMockDataFn<Plain>()()).toEqual({text: 'A'});
    expect(createMockDataFn<{plain: Plain}>()()).toEqual({plain: {text: 'A'}});
  });

  it('applies to a type with no format inside a formatted collection', () => {
    type Plains = TF.FormattedArray<Plain[], {minItems: 1; maxItems: 1}>;
    expect(createMockDataFn<Plains>()()).toEqual([{text: 'plain'}]);
    expect(createMockDataFn<{list: Plains}>()()).toEqual({list: [{text: 'plain'}]});
    expect(createMockDataFn<TF.FormattedObject<{plain: Plain}, {minProperties: 1}>>()()).toEqual({plain: {text: 'plain'}});
  });
});
