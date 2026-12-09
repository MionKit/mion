// Relative `now±P` Date bounds pinned under Vitest fake timers for deterministic clock checks.

import type * as TF from '@mionjs/run-types/formats';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import '@mionjs/run-types/formats';

const NOW = Date.UTC(2026, 5, 15, 12, 0, 0);

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date(NOW));
});
afterEach(() => {
  vi.useRealTimers();
});

describe('TF.Date — relative now±P bounds (date + time components)', () => {
  it('max: now — rejects future Dates', () => {
    const validate = createValidateFn<TF.Date<{max: 'now'}>>();
    expect(validate(new Date(NOW))).toBe(true);
    expect(validate(new Date(NOW - 1000))).toBe(true);
    expect(validate(new Date(NOW + 1000))).toBe(false);
  });

  it('min: now-P1DT12H — a day-and-a-half window using both component kinds', () => {
    const validate = createValidateFn<TF.Date<{min: 'now-P1DT12H'}>>();
    expect(validate(new Date(NOW))).toBe(true);
    expect(validate(new Date(NOW - 36 * 3600 * 1000))).toBe(true);
    expect(validate(new Date(NOW - 36 * 3600 * 1000 - 1000))).toBe(false);
  });
});
