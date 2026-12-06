// validation / CircularGuard — every circular-guard case run through validate
// and getValidationErrors, in both the static `<T>()` and reflect `(value)`
// call shapes (the marker both-shapes rule). The guard is armed per-call via
// `{rejectCircularRefs: true}` inside each thunk, so no global state is touched.
import {describe, it} from 'vitest';
import {CIRCULAR_GUARD} from './CircularGuard.ts';
import {assertCircularGetValidationErrors, assertCircularValidate} from '../../util/circularGuardAsserts.ts';
import type {CircularGuardValidationCase} from '../../util/circularGuardAsserts.ts';

describe('validation / CircularGuard', () => {
  // One case type for the loop: scriptc cannot compile a value of the union of every case's literal type.
  const table: Readonly<Record<string, CircularGuardValidationCase>> = CIRCULAR_GUARD;
  for (const testCase of Object.values(table)) {
    it(`${testCase.title} — validate/static`, () => assertCircularValidate(testCase, false));
    it(`${testCase.title} — validate/reflect`, () => assertCircularValidate(testCase, true));
    it(`${testCase.title} — getValidationErrors/static`, () => assertCircularGetValidationErrors(testCase, false));
    it(`${testCase.title} — getValidationErrors/reflect`, () => assertCircularGetValidationErrors(testCase, true));
  }
});
