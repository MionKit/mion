// Nothing here may ask for the type's own rewrite function: it would load the transforms another way and hide a lost one.

import {describe, expect, it} from 'vitest';
import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

// mockSamples are not part of a type id, so each type needs its own maxLength.
type LowA = TF.String<{transform: {lowercase: true}; maxLength: 911; mockSamples: ['MixedA']}>;
type LowB = TF.String<{transform: {lowercase: true}; maxLength: 912; mockSamples: ['MixedB']}>;
type LowC = TF.String<{transform: {lowercase: true}; maxLength: 913; mockSamples: ['MixedC']}>;

describe('mock applies the transform of every format in a file with many reflected types', () => {
  it('static: createMockDataFn<T>()', () => {
    getRunTypeId<number>();
    expect(createMockDataFn<LowA>()()).toBe('mixeda');
    expect(createMockDataFn<LowB>()()).toBe('mixedb');
    expect(createMockDataFn<LowC>()()).toBe('mixedc');
  });

  it('reflection: createMockDataFn(value)', () => {
    const count: number = 1;
    getRunTypeId(count);
    const valueA = 'a' as LowA;
    const valueB = 'b' as LowB;
    const valueC = 'c' as LowC;
    expect(createMockDataFn(valueA)()).toBe('mixeda');
    expect(createMockDataFn(valueB)()).toBe('mixedb');
    expect(createMockDataFn(valueC)()).toBe('mixedc');
  });
});
