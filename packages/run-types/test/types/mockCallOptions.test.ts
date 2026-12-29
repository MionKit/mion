// Enforced by `typecheck:test` (vitest erases types); the runtime `it` keeps the file in the suite.

import {describe, it} from 'vitest';
import type {MockTypeFn} from '@mionjs/run-types/mocking';

type Mock = MockTypeFn<{name: string; createdAt: Date}>;

// The calls only need to typecheck, so each sits in a function that never runs.
function typeOnly(_check: (mock: Mock) => void): void {}

describe('MockTypeFn call options', () => {
  it('takes a whole Date bound, never a partial one', () => {
    typeOnly((mock) => {
      // @ts-expect-error a Date bound is a Date or a timestamp
      mock({mock: {minDate: {}}});
      mock({mock: {minDate: new Date(0), maxDate: 0}});
    });
  });
});
