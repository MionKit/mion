// What `maxMockRecursion` counts: how often a mock re-enters one node of a looping type.

import type {MockOptions} from './mockTypes.ts';

/** The first visit of a node counts, so 0 or less means 1. **/
export function recursionLimit(mock: MockOptions): number {
  return mock.maxMockRecursion < 1 ? 1 : mock.maxMockRecursion;
}
