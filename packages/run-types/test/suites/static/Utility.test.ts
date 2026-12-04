// Utility types and type mappings in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {UTILITY as VALIDATION_UTILITY_CASES} from '../validation/Utility.ts';
import {TYPE_MAPPINGS as VALIDATION_TYPE_MAPPINGS_CASES} from '../validation/TypeMappings.ts';
import {UTILITY_TYPES as SERIALIZATION_UTILITY_TYPES_CASES} from '../serialization/UtilityTypes.ts';

const VALIDATION_UTILITY = 'test/suites/validation/Utility.ts';
const VALIDATION_TYPE_MAPPINGS = 'test/suites/validation/TypeMappings.ts';
const SERIALIZATION_UTILITY_TYPES = 'test/suites/serialization/UtilityTypes.ts';

describeStaticSuites(
  'utility types and type mappings',
  [
    {kind: 'validation', file: VALIDATION_UTILITY, cases: VALIDATION_UTILITY_CASES},
    {kind: 'validation', file: VALIDATION_TYPE_MAPPINGS, cases: VALIDATION_TYPE_MAPPINGS_CASES},
    {kind: 'serialization', file: SERIALIZATION_UTILITY_TYPES, cases: SERIALIZATION_UTILITY_TYPES_CASES},
  ],
  {},
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
