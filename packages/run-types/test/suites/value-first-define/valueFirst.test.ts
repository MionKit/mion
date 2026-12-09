// value-first define — every VALUE_FIRST_SUITE case run through validate (per form) and a light getValidationErrors
// contract check, each delegating to its shared helper in util/validationAsserts.ts.
import {describe, it} from 'vitest';
import {VALUE_FIRST_SUITE} from './index.ts';
import {
  assertGetValidationErrorsContract,
  assertValidateDeserializeReflect,
  assertValidateDeserializeStatic,
  assertValidateReflect,
  assertValidateStatic,
  titleFor,
} from '../../util/validationAsserts.ts';

describe('value-first define', () => {
  for (const c of Object.values(VALUE_FIRST_SUITE)) {
    it(titleFor(c, 'validate/static'), () => assertValidateStatic(c));
    it(titleFor(c, 'validate/reflect'), () => assertValidateReflect(c));
    it(titleFor(c, 'validate/deserialize-static'), () => assertValidateDeserializeStatic(c));
    it(titleFor(c, 'validate/deserialize-reflect'), () => assertValidateDeserializeReflect(c));
    it(`${c.title} — getValidationErrors/static`, () => assertGetValidationErrorsContract(c));
  }
});
