// Reflect-form thunks author a REAL example value of the (now transparent) format
// type — the case's first valid sample (e.g. 100n, 9, 'john@example.com'). The value
// only drives `T` inference and is discarded at runtime, but a realistic literal keeps
// these snippets self-explanatory and safe to lift into docs. Every form is exercised:
// validate + getValidationErrors (static / reflect / deserialize-static /
// deserialize-reflect) + mockType; the getValidationErrors format-payload forms assert
// the exact format error survives every resolution path.
import * as TF from '@mionjs/run-types/formats';
import type {FormatValidationCase} from './types.ts';
import '@mionjs/run-types/formats';
import {createValidateFn, createGetValidationErrorsFn, createStandardSchema, type DataOnly} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {deserializeValidate, deserializeGetValidationErrors} from '../../util/deserializeRTFunctions.ts';
import {largeNumberFormatSamples} from '../largeNumbers.ts';

export const NUMBER_FORMAT = {
  number_max: {
    title: 'Inclusive max',
    description: 'numberFormat with an inclusive upper bound that rejects numbers above max.',
    validateNotes:
      'Boundary value 100 passes (inclusive); 101 fails on `max`. A non-number ("5") fails the number typeof gate before any format check.',
    validate: () => createValidateFn<TF.Number<{max: 100}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{max: 100}>>(),
    // One hand-authored Standard Schema expectation per file. Every other case
    // derives its expected issues from getExpectedErrors via runTypeErrorsToIssues
    // (the same mapping the factory uses), so this single case pins the real
    // consumer-facing {message, path} output independently: it trips if error
    // generation or the issue mapping changes. One case per file covers this
    // file's shapes without the ~265x maintenance of authoring every case.
    getExpectedStandardErrors: () => [
      [
        {
          message: 'Failed max constraint (100)',
          path: [],
          expected: 'number',
          format: {name: 'numberFormat', formatPath: ['max'], val: 100},
        },
      ],
      [{message: 'Expected number', path: [], expected: 'number'}],
    ],
    validateReflect: () => {
      const v: TF.Number<{max: 100}> = 100;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{max: 100}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{max: 100}> = 100;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{max: 100}> = 100;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{max: 100}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{max: 100}> = 100;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{max: 100}> = 100;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{max: 100}>>>(),
    validateSchema: () => createValidateFn(TF.number({max: 100})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{max: 100}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{max: 100}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({max: 100})),
    mockType: () => createMockDataFn<TF.Number<{max: 100}>>(),
    getSamples: () => ({valid: [100, 0, -50], invalid: [101, '5']}),
    expectedFormatErrors: () => [{name: 'numberFormat', val: 100, formatPathTail: 'max'}, null],
  },
  number_min: {
    title: 'Inclusive min',
    description: 'numberFormat with an inclusive lower bound that rejects numbers below min, equivalent to FormatPositive.',
    validateNotes: 'Boundary value 0 passes (inclusive); -1 fails on `min`.',
    validate: () => createValidateFn<TF.Number<{min: 0}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{min: 0}>>(),
    validateReflect: () => {
      const v: TF.Number<{min: 0}> = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{min: 0}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{min: 0}> = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{min: 0}> = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{min: 0}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{min: 0}> = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{min: 0}> = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{min: 0}>>>(),
    validateSchema: () => createValidateFn(TF.number({min: 0})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{min: 0}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{min: 0}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({min: 0})),
    mockType: () => createMockDataFn<TF.Number<{min: 0}>>(),
    getSamples: () => ({valid: [0, 1, 9999], invalid: [-1]}),
    expectedFormatErrors: () => [{name: 'numberFormat', val: 0, formatPathTail: 'min'}],
  },
  number_lt: {
    title: 'Exclusive max',
    description: 'numberFormat with an exclusive upper bound where the bound itself is rejected.',
    validateNotes:
      'Exclusive `lt`: 9 passes but the boundary 10 fails (and 11 above it). Lower bound is unconstrained, so -100 passes.',
    validate: () => createValidateFn<TF.Number<{lt: 10}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{lt: 10}>>(),
    validateReflect: () => {
      const v: TF.Number<{lt: 10}> = 9;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{lt: 10}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{lt: 10}> = 9;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{lt: 10}> = 9;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{lt: 10}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{lt: 10}> = 9;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{lt: 10}> = 9;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{lt: 10}>>>(),
    validateSchema: () => createValidateFn(TF.number({lt: 10})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{lt: 10}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{lt: 10}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({lt: 10})),
    mockType: () => createMockDataFn<TF.Number<{lt: 10}>>(),
    getSamples: () => ({valid: [9, 0, -100], invalid: [10, 11]}),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 10, formatPathTail: 'lt'},
      {name: 'numberFormat', val: 10, formatPathTail: 'lt'},
    ],
  },
  number_gt: {
    title: 'Exclusive min',
    description: 'numberFormat with an exclusive lower bound where the bound itself is rejected.',
    validateNotes: 'Exclusive `gt`: 1 passes but the boundary 0 fails (and -1 below it).',
    validate: () => createValidateFn<TF.Number<{gt: 0}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{gt: 0}>>(),
    validateReflect: () => {
      const v: TF.Number<{gt: 0}> = 1;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{gt: 0}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{gt: 0}> = 1;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{gt: 0}> = 1;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{gt: 0}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{gt: 0}> = 1;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{gt: 0}> = 1;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{gt: 0}>>>(),
    validateSchema: () => createValidateFn(TF.number({gt: 0})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{gt: 0}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{gt: 0}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({gt: 0})),
    mockType: () => createMockDataFn<TF.Number<{gt: 0}>>(),
    getSamples: () => ({valid: [1, 100], invalid: [0, -1]}),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 0, formatPathTail: 'gt'},
      {name: 'numberFormat', val: 0, formatPathTail: 'gt'},
    ],
  },
  number_integer: {
    title: 'Integer',
    description: 'numberFormat with the `integer` flag that rejects any non-whole number.',
    validateNotes:
      'Whole numbers (incl. 0 and negatives like -1) pass; fractional values (1.5, 3.14) fail on `integer`. No min/max bound, so any integer magnitude is accepted.',
    validate: () => createValidateFn<TF.Integer>(),
    standardSchema: () => createStandardSchema<TF.Integer>(),
    validateReflect: () => {
      const v: TF.Integer = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Integer>(),
    deserializeValidateReflect: () => {
      const v: TF.Integer = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Integer = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Integer>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Integer = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Integer = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Integer>>(),
    validateSchema: () => createValidateFn(TF.integer()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Integer>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Integer>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.integer()),
    mockType: () => createMockDataFn<TF.Integer>(),
    getSamples: () => ({
      valid: [0, 1, -1, 42, ...largeNumberFormatSamples('integer').valid],
      invalid: [1.5, 3.14, ...largeNumberFormatSamples('integer').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('integer').errors,
    ],
  },
  number_float: {
    title: 'Float',
    description:
      'numberFormat with the `float` tag: a generation/presentation annotation (fractional mocks), NEVER a failable constraint.',
    validateNotes: [
      'Every finite number passes, whole values (1, 0, -2) included - a float legally holds 2.0. The tag steers mock generation toward fractional samples; `float` and `integer` stay mutually exclusive as params.',
    ],
    validate: () => createValidateFn<TF.Float>(),
    standardSchema: () => createStandardSchema<TF.Float>(),
    validateReflect: () => {
      const v: TF.Float = 1.5;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Float>(),
    deserializeValidateReflect: () => {
      const v: TF.Float = 1.5;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Float = 1.5;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Float>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Float = 1.5;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Float = 1.5;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Float>>(),
    validateSchema: () => createValidateFn(TF.float()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Float>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Float>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.float()),
    mockType: () => createMockDataFn<TF.Float>(),
    getSamples: () => ({
      valid: [1.5, -0.5, 3.14, 1, 0, -2, ...largeNumberFormatSamples('float').valid],
      invalid: [...largeNumberFormatSamples('float').invalid],
    }),
    expectedFormatErrors: () => largeNumberFormatSamples('float').errors,
  },
  number_multipleOf: {
    title: 'Multiple of',
    description: 'numberFormat divisibility constraint where only multiples of 5 pass.',
    validateNotes:
      '0 counts as a multiple and passes; non-multiples (3, 7) fail on `multipleOf`. Negative multiples like -15 pass.',
    validate: () => createValidateFn<TF.Number<{multipleOf: 5}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{multipleOf: 5}>>(),
    validateReflect: () => {
      const v: TF.Number<{multipleOf: 5}> = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{multipleOf: 5}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{multipleOf: 5}> = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 5}> = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{multipleOf: 5}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 5}> = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{multipleOf: 5}> = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{multipleOf: 5}>>>(),
    validateSchema: () => createValidateFn(TF.number({multipleOf: 5})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{multipleOf: 5}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{multipleOf: 5}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({multipleOf: 5})),
    mockType: () => createMockDataFn<TF.Number<{multipleOf: 5}>>(),
    getSamples: () => ({valid: [0, 5, 10, -15], invalid: [3, 7]}),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 5, formatPathTail: 'multipleOf'},
      {name: 'numberFormat', val: 5, formatPathTail: 'multipleOf'},
    ],
  },
  number_multipleOf_decimal: {
    title: 'Decimal multiple of',
    description: 'numberFormat with a decimal step (cents), where float rounding in value / step must not reject valid values.',
    validateNotes: '19.99 / 0.01 is 1998.9999999999998 in floats, yet 19.99 and 0.3 pass; 19.995 and 0.001 fail on `multipleOf`.',
    validate: () => createValidateFn<TF.Number<{multipleOf: 0.01}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{multipleOf: 0.01}>>(),
    validateReflect: () => {
      const v: TF.Number<{multipleOf: 0.01}> = 19.99;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{multipleOf: 0.01}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{multipleOf: 0.01}> = 19.99;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 0.01}> = 19.99;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Number<{multipleOf: 0.01}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 0.01}> = 19.99;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{multipleOf: 0.01}> = 19.99;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{multipleOf: 0.01}>>>(),
    validateSchema: () => createValidateFn(TF.number({multipleOf: 0.01})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{multipleOf: 0.01}>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Number<{multipleOf: 0.01}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({multipleOf: 0.01})),
    mockType: () => createMockDataFn<TF.Number<{multipleOf: 0.01}>>(),
    getSamples: () => ({valid: [0, 19.99, 9.99, 0.3, -19.99], invalid: [19.995, 0.001]}),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 0.01, formatPathTail: 'multipleOf'},
      {name: 'numberFormat', val: 0.01, formatPathTail: 'multipleOf'},
    ],
  },
  number_multipleOf_tolerance: {
    title: 'Decimal multiple of with tolerance',
    description: 'numberFormat with a decimal step and a looser multipleOfTolerance for values that carry extra float noise.',
    validateNotes:
      '19.99000001 sits within the 1e-9 relative tolerance and passes; 19.995 is half a step away and fails on `multipleOf`.',
    validate: () => createValidateFn<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    validateReflect: () => {
      const v: TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}> = 19.99;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}> = 19.99;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}> = 19.99;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () =>
      deserializeGetValidationErrors<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}> = 19.99;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}> = 19.99;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>>(),
    validateSchema: () => createValidateFn(TF.number({multipleOf: 0.01, multipleOfTolerance: 1e-9})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    getValidationErrorsDataOnly: () =>
      createGetValidationErrorsFn<DataOnly<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({multipleOf: 0.01, multipleOfTolerance: 1e-9})),
    mockType: () => createMockDataFn<TF.Number<{multipleOf: 0.01; multipleOfTolerance: 1e-9}>>(),
    getSamples: () => ({valid: [0, 19.99, 19.99000001], invalid: [19.995]}),
    expectedFormatErrors: () => [{name: 'numberFormat', val: 0.01, formatPathTail: 'multipleOf'}],
  },
  number_combined: {
    title: 'Combined constraints',
    description:
      'numberFormat combining min, max, integer, and multipleOf, where each invalid sample trips a distinct constraint.',
    validateNotes:
      'All four constraints enforced together: -5 fails `min`, 105 fails `max`, 7 fails `multipleOf`, 2.5 fails `integer`. Boundary values 0 and 100 pass (both inclusive, integers, and multiples of 5).',
    validate: () => createValidateFn<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    standardSchema: () => createStandardSchema<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    validateReflect: () => {
      const v: TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}> = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    deserializeValidateReflect: () => {
      const v: TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}> = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}> = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () =>
      deserializeGetValidationErrors<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}> = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}> = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>>(),
    validateSchema: () => createValidateFn(TF.number({min: 0, max: 100, integer: true, multipleOf: 5})),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    getValidationErrorsDataOnly: () =>
      createGetValidationErrorsFn<DataOnly<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.number({min: 0, max: 100, integer: true, multipleOf: 5})),
    mockType: () => createMockDataFn<TF.Number<{min: 0; max: 100; integer: true; multipleOf: 5}>>(),
    getSamples: () => ({valid: [0, 5, 50, 100], invalid: [-5, 105, 7, 2.5]}),
    expectedFormatErrors: () => [
      {name: 'numberFormat', formatPathTail: 'min'},
      {name: 'numberFormat', formatPathTail: 'max'},
      {name: 'numberFormat', formatPathTail: 'multipleOf'},
      {name: 'numberFormat', formatPathTail: 'integer'},
    ],
  },
  number_int8: {
    title: 'Int8',
    description: 'numberFormat preset for the integer-only signed 8-bit range [-128, 127].',
    validateNotes:
      'Inclusive bounds min -128 / max 127, integer required: 128 fails `max`, -129 fails `min`, 1.5 fails `integer`.',
    validate: () => createValidateFn<TF.Int8>(),
    standardSchema: () => createStandardSchema<TF.Int8>(),
    validateReflect: () => {
      const v: TF.Int8 = -128;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Int8>(),
    deserializeValidateReflect: () => {
      const v: TF.Int8 = -128;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Int8 = -128;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Int8>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Int8 = -128;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Int8 = -128;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Int8>>(),
    validateSchema: () => createValidateFn(TF.int8()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Int8>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Int8>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.int8()),
    mockType: () => createMockDataFn<TF.Int8>(),
    getSamples: () => ({
      valid: [-128, 0, 127, ...largeNumberFormatSamples('int8').valid],
      invalid: [128, -129, 1.5, ...largeNumberFormatSamples('int8').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 127, formatPathTail: 'max'},
      {name: 'numberFormat', val: -128, formatPathTail: 'min'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('int8').errors,
    ],
  },
  number_uint8: {
    title: 'UInt8',
    description: 'numberFormat preset for the integer-only unsigned 8-bit range [0, 255].',
    validateNotes: 'Inclusive bounds min 0 / max 255, integer required: 256 fails `max`, -1 fails `min`.',
    validate: () => createValidateFn<TF.UInt8>(),
    standardSchema: () => createStandardSchema<TF.UInt8>(),
    validateReflect: () => {
      const v: TF.UInt8 = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.UInt8>(),
    deserializeValidateReflect: () => {
      const v: TF.UInt8 = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.UInt8 = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.UInt8>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.UInt8 = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.UInt8 = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.UInt8>>(),
    validateSchema: () => createValidateFn(TF.uint8()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.UInt8>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.UInt8>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.uint8()),
    mockType: () => createMockDataFn<TF.UInt8>(),
    getSamples: () => ({
      valid: [0, 128, 255, ...largeNumberFormatSamples('uint8').valid],
      invalid: [256, -1, ...largeNumberFormatSamples('uint8').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 255, formatPathTail: 'max'},
      {name: 'numberFormat', val: 0, formatPathTail: 'min'},
      ...largeNumberFormatSamples('uint8').errors,
    ],
  },
  number_int16: {
    title: 'Int16',
    description: 'numberFormat preset for the integer-only signed 16-bit range [-32768, 32767].',
    validateNotes:
      'Inclusive bounds min -32768 / max 32767, integer required: 32768 fails `max`, -32769 fails `min`, 1.5 fails `integer`.',
    validate: () => createValidateFn<TF.Int16>(),
    standardSchema: () => createStandardSchema<TF.Int16>(),
    validateReflect: () => {
      const v: TF.Int16 = -32768;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Int16>(),
    deserializeValidateReflect: () => {
      const v: TF.Int16 = -32768;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Int16 = -32768;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Int16>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Int16 = -32768;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Int16 = -32768;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Int16>>(),
    validateSchema: () => createValidateFn(TF.int16()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Int16>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Int16>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.int16()),
    mockType: () => createMockDataFn<TF.Int16>(),
    getSamples: () => ({
      valid: [-32768, 0, 32767, ...largeNumberFormatSamples('int16').valid],
      invalid: [32768, -32769, 1.5, ...largeNumberFormatSamples('int16').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 32767, formatPathTail: 'max'},
      {name: 'numberFormat', val: -32768, formatPathTail: 'min'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('int16').errors,
    ],
  },
  number_uint16: {
    title: 'UInt16',
    description: 'numberFormat preset for the integer-only unsigned 16-bit range [0, 65535].',
    validateNotes:
      'Inclusive bounds min 0 / max 65535, integer required: 65536 fails `max`, -1 fails `min`, 1.5 fails `integer`.',
    validate: () => createValidateFn<TF.UInt16>(),
    standardSchema: () => createStandardSchema<TF.UInt16>(),
    validateReflect: () => {
      const v: TF.UInt16 = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.UInt16>(),
    deserializeValidateReflect: () => {
      const v: TF.UInt16 = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.UInt16 = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.UInt16>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.UInt16 = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.UInt16 = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.UInt16>>(),
    validateSchema: () => createValidateFn(TF.uint16()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.UInt16>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.UInt16>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.uint16()),
    mockType: () => createMockDataFn<TF.UInt16>(),
    getSamples: () => ({
      valid: [0, 0, 65535, ...largeNumberFormatSamples('uint16').valid],
      invalid: [65536, -1, 1.5, ...largeNumberFormatSamples('uint16').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 65535, formatPathTail: 'max'},
      {name: 'numberFormat', val: 0, formatPathTail: 'min'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('uint16').errors,
    ],
  },
  number_int32: {
    title: 'Int32',
    description: 'numberFormat preset for the integer-only signed 32-bit range [-2147483648, 2147483647].',
    validateNotes:
      'Inclusive bounds min -2147483648 / max 2147483647, integer required: 2147483648 fails `max`, -2147483649 fails `min`, 1.5 fails `integer`.',
    validate: () => createValidateFn<TF.Int32>(),
    standardSchema: () => createStandardSchema<TF.Int32>(),
    validateReflect: () => {
      const v: TF.Int32 = -2147483648;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.Int32>(),
    deserializeValidateReflect: () => {
      const v: TF.Int32 = -2147483648;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.Int32 = -2147483648;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.Int32>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.Int32 = -2147483648;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.Int32 = -2147483648;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.Int32>>(),
    validateSchema: () => createValidateFn(TF.int32()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.Int32>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.Int32>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.int32()),
    mockType: () => createMockDataFn<TF.Int32>(),
    getSamples: () => ({
      valid: [-2147483648, 0, 2147483647, ...largeNumberFormatSamples('int32').valid],
      invalid: [2147483648, -2147483649, 1.5, ...largeNumberFormatSamples('int32').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 2147483647, formatPathTail: 'max'},
      {name: 'numberFormat', val: -2147483648, formatPathTail: 'min'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('int32').errors,
    ],
  },
  number_uint32: {
    title: 'UInt32',
    description: 'numberFormat preset for the integer-only unsigned 32-bit range [0, 4294967295].',
    validateNotes:
      'Inclusive bounds min 0 / max 4294967295, integer required: 4294967296 fails `max`, -1 fails `min`, 1.5 fails `integer`.',
    validate: () => createValidateFn<TF.UInt32>(),
    standardSchema: () => createStandardSchema<TF.UInt32>(),
    validateReflect: () => {
      const v: TF.UInt32 = 0;
      return createValidateFn(v);
    },
    deserializeValidate: () => deserializeValidate<TF.UInt32>(),
    deserializeValidateReflect: () => {
      const v: TF.UInt32 = 0;
      return deserializeValidate(v);
    },
    getValidationErrorsReflect: () => {
      const v: TF.UInt32 = 0;
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<TF.UInt32>(),
    deserializeGetValidationErrorsReflect: () => {
      const v: TF.UInt32 = 0;
      return deserializeGetValidationErrors(v);
    },
    mockTypeReflect: () => {
      const v: TF.UInt32 = 0;
      return createMockDataFn(v);
    },
    validateDataOnly: () => createValidateFn<DataOnly<TF.UInt32>>(),
    validateSchema: () => createValidateFn(TF.uint32()),
    getValidationErrors: () => createGetValidationErrorsFn<TF.UInt32>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<TF.UInt32>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.uint32()),
    mockType: () => createMockDataFn<TF.UInt32>(),
    getSamples: () => ({
      valid: [0, 0, 4294967295, ...largeNumberFormatSamples('uint32').valid],
      invalid: [4294967296, -1, 1.5, ...largeNumberFormatSamples('uint32').invalid],
    }),
    expectedFormatErrors: () => [
      {name: 'numberFormat', val: 4294967295, formatPathTail: 'max'},
      {name: 'numberFormat', val: 0, formatPathTail: 'min'},
      {name: 'numberFormat', val: true, formatPathTail: 'integer'},
      ...largeNumberFormatSamples('uint32').errors,
    ],
  },
} as const satisfies Record<string, FormatValidationCase>;
