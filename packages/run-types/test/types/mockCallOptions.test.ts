// Enforced by `typecheck:test` (vitest erases types); the runtime `it` keeps the file in the suite.

import {describe, it} from 'vitest';
import type {MockNodeHook, MockTypeFn} from '@mionjs/run-types/mocking';

type Mock = MockTypeFn<{name: string; createdAt: Date}>;

// The calls only need to typecheck, so each sits in a function that never runs.
function typeOnly(_check: (mock: Mock) => void): void {}

describe('MockTypeFn call options', () => {
  it('takes a call-time hook only with its root, like a factory-time hook', () => {
    typeOnly((mock) => {
      // @ts-expect-error a hook without `root` has no cursor to start from
      mock({hook: {length: () => 1}});
      mock({hook: {root: 0, length: () => 1}});
    });
  });

  it('takes a typed hook', () => {
    const hook: MockNodeHook<string> = {root: '', descend: (cursor) => cursor};
    typeOnly((mock) => mock({hook}));
  });

  it('takes a whole Date bound, never a partial one', () => {
    typeOnly((mock) => {
      // @ts-expect-error a Date bound is a Date or a timestamp
      mock({mock: {minDate: {}}});
      mock({mock: {minDate: new Date(0), maxDate: 0}});
    });
  });
});
