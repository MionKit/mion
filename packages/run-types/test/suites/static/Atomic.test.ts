// Atomic types in emitMode static: the validation and serialization suites' atomic cases.
import {describeStaticSuites} from './staticSuite.ts';
import {ATOMIC as VALIDATION_ATOMIC} from '../validation/Atomic.ts';
import {ATOMIC as SERIALIZATION_ATOMIC} from '../serialization/Atomic.ts';

const VALIDATION = 'test/suites/validation/Atomic.ts';
const SERIALIZATION = 'test/suites/serialization/Atomic.ts';

describeStaticSuites(
  'atomic',
  [
    {kind: 'validation', file: VALIDATION, cases: VALIDATION_ATOMIC},
    {kind: 'serialization', file: SERIALIZATION, cases: SERIALIZATION_ATOMIC},
  ],
  {
    // No real type: refused by design.
    [`${VALIDATION}#any`]: ['static-data-untyped'],
    [`${VALIDATION}#unknown`]: ['static-data-untyped'],
    [`${VALIDATION}#object`]: ['static-data-untyped'],
    [`${SERIALIZATION}#any`]: ['static-data-untyped'],
    [`${SERIALIZATION}#not_supported_any`]: ['static-data-untyped'],
    [`${SERIALIZATION}#object`]: ['static-data-untyped'],
    // Not data in any build: the root error every mode reports.
    [`${VALIDATION}#symbol`]: ['validate-symbol-root', 'validation-errors-symbol-root'],
    [`${VALIDATION}#literal_symbol`]: ['validate-symbol-root', 'validation-errors-symbol-root'],
    [`${VALIDATION}#regexp`]: ['validate-non-data-root', 'validation-errors-non-data-root'],
    [`${SERIALIZATION}#symbol`]: ['json-prepare-clone-symbol-root', 'json-restore-symbol-root', 'static-data-no-wire'],
    [`${SERIALIZATION}#regexp`]: ['json-prepare-clone-non-data-root', 'json-restore-non-data-root', 'static-data-no-wire'],
    [`${SERIALIZATION}#never`]: ['json-prepare-clone-never-root', 'json-restore-never-root', 'static-data-no-wire'],
    // No JSON form: refused by design.
    [`${SERIALIZATION}#literal_symbol`]: ['static-data-no-wire'],
  }
);
