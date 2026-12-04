// Dates and times in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {DATETIME as VALIDATION_DATE_TIME_CASES} from '../validation/DateTime.ts';
import {DATETIME as SERIALIZATION_DATE_TIME_CASES} from '../serialization/DateTime.ts';

const VALIDATION_DATE_TIME = 'test/suites/validation/DateTime.ts';
const SERIALIZATION_DATE_TIME = 'test/suites/serialization/DateTime.ts';

describeStaticSuites(
  'dates and times',
  [
    {kind: 'validation', file: VALIDATION_DATE_TIME, cases: VALIDATION_DATE_TIME_CASES},
    {kind: 'serialization', file: SERIALIZATION_DATE_TIME, cases: SERIALIZATION_DATE_TIME_CASES},
  ],
  {},
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
