// validation / Atomic — per-variant it() blocks: every ATOMIC case yields up to
// 12 it()s (5 validate + 5 getValidationErrors + 2 mockType), each driven by its own
// helper in util/validationAsserts.ts. A missing thunk is signaled by the
// " (not implemented)" suffix in the it() title (built at registration time).
import {describe, it} from 'vitest';
import {ATOMIC} from './Atomic.ts';
import type {ValidationCaseRun, VariantKey} from '../../util/validationAsserts.ts';

const VARIANTS: VariantKey[] = [
  'validate/static',
  'validate/reflect',
  'validate/deserialize-static',
  'validate/deserialize-reflect',
  'validate/schema',
  'getValidationErrors/static',
  'getValidationErrors/reflect',
  'getValidationErrors/deserialize-static',
  'getValidationErrors/deserialize-reflect',
  'getValidationErrors/schema',
  'mockType/static',
  'mockType/reflect',
];

describe('validation / Atomic', () => {
  const table: Readonly<Record<string, ValidationCaseRun>> = ATOMIC;
  for (const c of Object.values(table)) {
    for (const key of VARIANTS) it(c.titleOf(key), () => c.run(key));
  }
});
