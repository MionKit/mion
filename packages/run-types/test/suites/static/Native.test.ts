// Native types and iterables in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {NATIVE as VALIDATION_NATIVE_CASES} from '../validation/Native.ts';
import {ITERABLES as SERIALIZATION_ITERABLES_CASES} from '../serialization/Iterables.ts';
import {OTHERS as SERIALIZATION_OTHERS_CASES} from '../serialization/Others.ts';

const VALIDATION_NATIVE = 'test/suites/validation/Native.ts';
const SERIALIZATION_ITERABLES = 'test/suites/serialization/Iterables.ts';
const SERIALIZATION_OTHERS = 'test/suites/serialization/Others.ts';

describeStaticSuites(
  'native types and iterables',
  [
    {kind: 'validation', file: VALIDATION_NATIVE, cases: VALIDATION_NATIVE_CASES},
    {kind: 'serialization', file: SERIALIZATION_ITERABLES, cases: SERIALIZATION_ITERABLES_CASES},
    {kind: 'serialization', file: SERIALIZATION_OTHERS, cases: SERIALIZATION_OTHERS_CASES},
  ],
  {
    // Not data in any build: the root error every mode reports.
    [`${VALIDATION_NATIVE}#promise_string`]: ['validate-non-data-root', 'validation-errors-non-data-root'],
  },
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
