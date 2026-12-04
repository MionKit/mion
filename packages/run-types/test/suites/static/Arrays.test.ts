// Arrays and tuples in emitMode static: the validation and serialization suites' array and tuple cases.
import {describeStaticSuites} from './staticSuite.ts';
import {ARRAY} from '../validation/Array.ts';
import {TUPLE} from '../validation/Tuple.ts';
import {ARRAYS} from '../serialization/Arrays.ts';
import {TUPLES} from '../serialization/Tuples.ts';

const VALIDATION_ARRAY = 'test/suites/validation/Array.ts';
const VALIDATION_TUPLE = 'test/suites/validation/Tuple.ts';
const SERIALIZATION_ARRAYS = 'test/suites/serialization/Arrays.ts';
const SERIALIZATION_TUPLES = 'test/suites/serialization/Tuples.ts';

describeStaticSuites(
  'arrays and tuples',
  [
    {kind: 'validation', file: VALIDATION_ARRAY, cases: ARRAY},
    {kind: 'validation', file: VALIDATION_TUPLE, cases: TUPLE},
    {kind: 'serialization', file: SERIALIZATION_ARRAYS, cases: ARRAYS},
    {kind: 'serialization', file: SERIALIZATION_TUPLES, cases: TUPLES},
  ],
  {
    // Optional or rest slots have no fixed wire position: refused by design.
    [`${VALIDATION_TUPLE}#tuple_with_optional`]: ['static-data-tuple-layout'],
    [`${VALIDATION_TUPLE}#tuple_rest`]: ['static-data-tuple-layout'],
    [`${VALIDATION_TUPLE}#tuple_circular`]: ['static-data-tuple-layout'],
    [`${VALIDATION_TUPLE}#tuple_multiple_trailing_optionals`]: ['static-data-tuple-layout'],
    [`${SERIALIZATION_TUPLES}#tuple_with_optional`]: ['static-data-tuple-layout'],
    [`${SERIALIZATION_TUPLES}#tuple_rest_parameter`]: ['static-data-tuple-layout'],
    [`${SERIALIZATION_TUPLES}#tuple_circular`]: ['static-data-tuple-layout'],
    // Not data in any build: the root error every mode reports.
    [`${VALIDATION_ARRAY}#regexp_array`]: ['validate-non-data-root', 'validation-errors-non-data-root'],
    [`${VALIDATION_ARRAY}#symbol_array`]: ['validate-symbol-root', 'validation-errors-symbol-root'],
    [`${VALIDATION_TUPLE}#tuple_with_non_serializable`]: ['validate-function-root', 'validation-errors-function-root'],
    [`${SERIALIZATION_ARRAYS}#non_serializable_in_array`]: [
      'json-prepare-clone-symbol-root',
      'json-restore-symbol-root',
      'static-data-no-wire',
    ],
    [`${SERIALIZATION_TUPLES}#tuple_with_non_serializable`]: [
      'json-prepare-clone-function-root',
      'json-restore-function-root',
      'static-data-no-wire',
    ],
  }
);
