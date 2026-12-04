// Objects, interfaces and records in emitMode static: the validation and serialization suites' object cases.
import {describeStaticSuites} from './staticSuite.ts';
import {OBJECT} from '../validation/Object.ts';
import {OBJECTS} from '../serialization/Objects.ts';
import {RECORDS} from '../serialization/Records.ts';

const VALIDATION_OBJECT = 'test/suites/validation/Object.ts';
const SERIALIZATION_OBJECTS = 'test/suites/serialization/Objects.ts';
const SERIALIZATION_RECORDS = 'test/suites/serialization/Records.ts';

describeStaticSuites(
  'objects and records',
  [
    {kind: 'validation', file: VALIDATION_OBJECT, cases: OBJECT},
    {kind: 'serialization', file: SERIALIZATION_OBJECTS, cases: OBJECTS},
    {kind: 'serialization', file: SERIALIZATION_RECORDS, cases: RECORDS},
  ],
  {
    // Named keys next to an index signature: refused by design.
    [`${VALIDATION_OBJECT}#index_signature_named_props`]: ['static-data-mixed-keys'],
    [`${VALIDATION_OBJECT}#index_signature_non_root`]: ['static-data-mixed-keys'],
    [`${SERIALIZATION_RECORDS}#index_property_and_prop`]: ['static-data-mixed-keys'],
    [`${SERIALIZATION_RECORDS}#index_property_extra`]: ['static-data-mixed-keys'],
    [`${SERIALIZATION_RECORDS}#index_property_non_root`]: ['static-data-mixed-keys'],
    // A user class as data: refused by design.
    [`${VALIDATION_OBJECT}#class_simple`]: ['static-data-class-instance'],
    [`${VALIDATION_OBJECT}#rpc_error_class`]: ['static-data-class-instance'],
    [`${VALIDATION_OBJECT}#class_inheritance`]: ['static-data-class-instance'],
    [`${SERIALIZATION_OBJECTS}#class`]: ['static-data-class-instance'],
    [`${SERIALIZATION_OBJECTS}#extended_class`]: ['static-data-class-instance'],
    [`${SERIALIZATION_OBJECTS}#non_serializable_class`]: ['static-data-class-instance'],
    [`${SERIALIZATION_OBJECTS}#registered_root_class`]: ['static-data-class-instance'],
    [`${SERIALIZATION_OBJECTS}#nested_registered_class`]: ['static-data-class-instance'],
    // Call signature params with optional or rest slots have no fixed wire position: refused by design.
    [`${VALIDATION_OBJECT}#call_signature_params_with_optional`]: ['static-data-tuple-layout'],
    [`${VALIDATION_OBJECT}#call_signature_params_with_rest`]: ['static-data-tuple-layout'],
    // Not data in any build: the root error every mode reports.
    [`${VALIDATION_OBJECT}#function_top_level`]: ['validate-function-root', 'validation-errors-function-root'],
    [`${VALIDATION_OBJECT}#interface_callable`]: ['validate-function-root', 'validation-errors-function-root'],
  }
);
