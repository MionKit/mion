import {ATOMIC} from './Atomic.ts';
import type {GeneratedMockCase} from './types.ts';

/** Every group; each has its own `*.test.ts` runner. */
export const GENERATED_MOCKS: Record<string, Record<string, GeneratedMockCase>> = {ATOMIC};
