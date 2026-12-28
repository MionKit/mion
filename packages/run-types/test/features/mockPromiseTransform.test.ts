// The transform a mock applies to what a Promise resolves to: a Promise's own transform function reaches nothing.
// Nothing here may call createFormatTransformFn: it would load the transforms another way.

import {describe, expect, it} from 'vitest';
import {overrideFormatTransform} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

type Low = TF.String<{maxLength: 941; transform: {lowercase: true}; mockSamples: ['A']}>;
type Ran = TF.String<{maxLength: 942; mockSamples: ['A']}>;
type NeverRan = TF.String<{maxLength: 943; mockSamples: ['A']}>;
type LowNeverRan = TF.String<{maxLength: 944; transform: {lowercase: true}; mockSamples: ['A']}>;
type ListRan = TF.FormattedArray<string[], {minItems: 1; maxItems: 41}>;
type ListNeverRan = TF.FormattedArray<string[], {minItems: 1; maxItems: 42}>;

overrideFormatTransform<Ran>(() => 'own' as never);
overrideFormatTransform<ListRan>(() => ['own'] as never);

/** The build reads these calls, but nothing runs them: a file the program never loads. **/
export function neverCalled(): void {
  overrideFormatTransform<NeverRan>(() => 'own' as never);
  overrideFormatTransform<LowNeverRan>(() => 'own' as never);
  overrideFormatTransform<ListNeverRan>(() => ['own'] as never);
}

describe('mock of a Promise and the transform of its value', () => {
  it('applies the transform of a format', async () => {
    expect(await createMockDataFn<Promise<Low>>()()).toBe('a');
  });

  it('applies an override that ran', async () => {
    expect(await createMockDataFn<Promise<Ran>>()()).toBe('own');
    expect(await createMockDataFn<Promise<ListRan>>()()).toEqual(['own']);
  });

  it('does not load an override that never ran', async () => {
    expect(await createMockDataFn<Promise<NeverRan>>()()).toBe('A');
    expect(await createMockDataFn<Promise<LowNeverRan>>()()).toBe('A');
    expect(await createMockDataFn<Promise<ListNeverRan>>()()).not.toEqual(['own']);
  });
});
