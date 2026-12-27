import {ARRAY} from './Array.ts';
import {ATOMIC} from './Atomic.ts';
import {TUPLE} from './Tuple.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

/** Every group; each has its own `*.test.ts` runner. */
export const GENERATED_MOCKS: Record<string, Record<string, GeneratedMockCase>> = {ATOMIC, ARRAY, TUPLE};
