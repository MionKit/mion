// Functions and extra params in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {FUNCTIONS as SERIALIZATION_FUNCTIONS_CASES} from '../serialization/Functions.ts';
import {EXTRA_PARAMS as SERIALIZATION_EXTRA_PARAMS_CASES} from '../serialization/ExtraParams.ts';

const SERIALIZATION_FUNCTIONS = 'test/suites/serialization/Functions.ts';
const SERIALIZATION_EXTRA_PARAMS = 'test/suites/serialization/ExtraParams.ts';

describeStaticSuites(
  'functions and extra params',
  [
    {kind: 'serialization', file: SERIALIZATION_FUNCTIONS, cases: SERIALIZATION_FUNCTIONS_CASES},
    {kind: 'serialization', file: SERIALIZATION_EXTRA_PARAMS, cases: SERIALIZATION_EXTRA_PARAMS_CASES},
  ],
  {},
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
