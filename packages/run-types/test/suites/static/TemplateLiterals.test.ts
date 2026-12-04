// Template literals in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {TEMPLATE_LITERAL as VALIDATION_TEMPLATE_LITERAL_CASES} from '../validation/TemplateLiteral.ts';
import {TEMPLATE_LITERALS as SERIALIZATION_TEMPLATE_LITERALS_CASES} from '../serialization/TemplateLiterals.ts';

const VALIDATION_TEMPLATE_LITERAL = 'test/suites/validation/TemplateLiteral.ts';
const SERIALIZATION_TEMPLATE_LITERALS = 'test/suites/serialization/TemplateLiterals.ts';

describeStaticSuites(
  'template literals',
  [
    {kind: 'validation', file: VALIDATION_TEMPLATE_LITERAL, cases: VALIDATION_TEMPLATE_LITERAL_CASES},
    {kind: 'serialization', file: SERIALIZATION_TEMPLATE_LITERALS, cases: SERIALIZATION_TEMPLATE_LITERALS_CASES},
  ],
  {},
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
