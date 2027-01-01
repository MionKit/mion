// A createMockDataFn site alone applies a format's transform: for a string the rewrite is inside the mock function.
// Nothing here may ask for the type's own rewrite function, and `maxLength: 33` keeps this type's id apart from other suites'
// Lowercase formats, so no other call site can hide a regression. Both getRunTypeId call shapes are covered.

import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import '@mionjs/run-types/formats';
import type {Lowercase} from '@mionjs/run-types/formats';

type LoweredProbe = Lowercase<{maxLength: 33; mockSamples: ['MiXeDPROBE', 'UPPERPROBE', 'already']}>;

describe('mock applies format transforms when nothing else asks for them', () => {
  it('lowercases pool samples drawn for a Lowercase format', () => {
    const isLowered = createValidateFn<LoweredProbe>();
    const mock = createMockDataFn<LoweredProbe>();
    for (let i = 0; i < 12; i++) {
      const value = mock() as string;
      expect(value).toBe(value.toLowerCase());
      expect(isLowered(value)).toBe(true);
    }
  });

  it('static and reflect getRunTypeId forms converge for the format', () => {
    const staticId = getRunTypeId<LoweredProbe>();
    const sample: LoweredProbe = 'already';
    expect(getRunTypeId(sample)).toBe(staticId);
  });
});
