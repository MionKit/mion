// Recursive types in emitMode static: the validation and serialization suites' circular cases.
import {describeStaticSuites} from './staticSuite.ts';
import {CIRCULAR} from '../validation/Circular.ts';
import {CIRCULAR_REFS} from '../serialization/CircularRefs.ts';

const VALIDATION_CIRCULAR = 'test/suites/validation/Circular.ts';
const SERIALIZATION_CIRCULAR = 'test/suites/serialization/CircularRefs.ts';

describeStaticSuites(
  'recursive types',
  [
    {kind: 'validation', file: VALIDATION_CIRCULAR, cases: CIRCULAR},
    {kind: 'serialization', file: SERIALIZATION_CIRCULAR, cases: CIRCULAR_REFS},
  ],
  {
    // An optional tuple slot has no fixed wire position: refused by design.
    [`${VALIDATION_CIRCULAR}#object_with_tuple_prop`]: ['static-data-tuple-layout'],
    [`${SERIALIZATION_CIRCULAR}#circular_tuple`]: ['static-data-tuple-layout'],
    [`${SERIALIZATION_CIRCULAR}#circular_tuple_complex`]: ['static-data-tuple-layout'],
  }
);
