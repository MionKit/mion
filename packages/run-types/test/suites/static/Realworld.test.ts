// Real world and large objects in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {REALWORLD as VALIDATION_REALWORLD_CASES} from '../validation/Realworld.ts';
import {REALWORLD as SERIALIZATION_REALWORLD_CASES} from '../serialization/Realworld.ts';
import {LARGE_OBJECTS as SERIALIZATION_LARGE_OBJECTS_CASES} from '../serialization/LargeObjects.ts';

const VALIDATION_REALWORLD = 'test/suites/validation/Realworld.ts';
const SERIALIZATION_REALWORLD = 'test/suites/serialization/Realworld.ts';
const SERIALIZATION_LARGE_OBJECTS = 'test/suites/serialization/LargeObjects.ts';

describeStaticSuites(
  'real world and large objects',
  [
    {kind: 'validation', file: VALIDATION_REALWORLD, cases: VALIDATION_REALWORLD_CASES},
    {kind: 'serialization', file: SERIALIZATION_REALWORLD, cases: SERIALIZATION_REALWORLD_CASES},
    {kind: 'serialization', file: SERIALIZATION_LARGE_OBJECTS, cases: SERIALIZATION_LARGE_OBJECTS_CASES},
  ],
  {},
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
