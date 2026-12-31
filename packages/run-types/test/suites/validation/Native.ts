import * as TF from '@mionjs/run-types/formats';
import type {ValidationCase, ValidationSamples} from './types.ts';
import {
  createValidateFn,
  createGetValidationErrorsFn,
  createStandardSchema,
  getRunType,
  type DataOnly,
  type RTValidationError,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import {deserializeValidate, deserializeGetValidationErrors} from '../../util/deserializeRTFunctions.ts';

interface ReadonlyStock {
  counts: ReadonlyMap<string, number>;
  tags: ReadonlySet<string>[];
  either: ReadonlyMap<string, boolean> | string;
}

export const NATIVE = {
  map_string_number: {
    title: 'Map',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect'],
      reason: "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock loads it",
      version: '0.5.1',
    },
    description:
      'A Map with string keys and number values validates via `v instanceof Map` plus iteration over `v.entries()` checking each key and value against K / V.',
    validateNotes: [
      'Must be an actual `Map` instance — a plain object, array, or `Set` is rejected.',
      'The value side reuses the atomic `number` check, so a `NaN` value is rejected (path `{key, failed: "mapValue"}`).',
    ],
    validate: () => createValidateFn<Map<string, number>>(),
    standardSchema: () => createStandardSchema<Map<string, number>>(),
    // One hand-authored Standard Schema expectation per file. Every other case
    // derives its expected issues from getExpectedErrors via runTypeErrorsToIssues
    // (the same mapping the factory uses), so this single case pins the real
    // consumer-facing {message, path} output independently: it trips if error
    // generation or the issue mapping changes. One case per file covers this
    // file's shapes without the ~265x maintenance of authoring every case.
    getExpectedStandardErrors: () => [
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected string', path: [{key: 0, failed: 'mapKey'}], expected: 'string'}],
      [{message: 'Expected number', path: [{key: 0, failed: 'mapValue'}], expected: 'number'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
      [{message: 'Expected number', path: [{key: 0, failed: 'mapValue'}], expected: 'number'}],
      [{message: 'Expected map', path: [], expected: 'map'}],
    ],
    validateDataOnly: () => createValidateFn<DataOnly<Map<string, number>>>(),
    validateSchema: () => createValidateFn(RT.map(TF.string(), TF.number())),
    deserializeValidate: () => deserializeValidate<Map<string, number>>(),
    validateReflect: () => {
      const v: Map<string, number> = new Map();
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: Map<string, number> = new Map();
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<Map<string, number>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<Map<string, number>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.map(TF.string(), TF.number())),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<Map<string, number>>(),
    getValidationErrorsReflect: () => {
      const v: Map<string, number> = new Map();
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: Map<string, number> = new Map();
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<Map<string, number>>(),
    mockTypeReflect: () => {
      const v: Map<string, number> = new Map();
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => {
      // Typed: scriptc cannot convert the untyped `Map<any, any>` next to `Map<string, number>` samples.
      const empty = new Map<string, number>();
      const one = new Map([['a', 1]]);
      const many = new Map([
        ['a', 1],
        ['b', 2],
      ]);
      const wrongKey = new Map<any, number>([[1, 1]]);
      const wrongValue = new Map<string, any>([['a', 'not number']]);
      const nanValue = new Map<string, any>([['a', NaN]]);
      return {
        valid: [empty, one, many],
        invalid: [{}, [], null, 'not map', wrongKey, wrongValue, undefined, new Date(), nanValue, new Set()],
      };
    },
    // Typed: the inferred paths mix shapes, and a scriptc build cannot convert the result to the case type.
    getExpectedErrors: (): RTValidationError[][] => [
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      // wrongKey: Map with key=1 (number not string). Path is the
      // standard {key, failed} segment object: `key` is the entry's
      // iteration index, `failed` which side of the entry failed.
      [{path: [{key: 0, failed: 'mapKey'}], expected: 'string'}],
      [{path: [{key: 0, failed: 'mapValue'}], expected: 'number'}],
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [{key: 0, failed: 'mapValue'}], expected: 'number'}],
      [{path: [], expected: 'map'}],
    ],
  },

  set_string: {
    title: 'Set',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect'],
      reason: "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock loads it",
      version: '0.5.1',
    },
    description: 'A Set of strings validates via `v instanceof Set` plus iteration over `v.values()`.',
    validateNotes: [
      'Must be an actual `Set` instance — a plain object, array, or `Map` is rejected; each element is checked against the element type (set path is `{key, failed: "setKey"}`, where `key` is the iteration index).',
    ],
    validate: () => createValidateFn<Set<string>>(),
    standardSchema: () => createStandardSchema<Set<string>>(),
    validateDataOnly: () => createValidateFn<DataOnly<Set<string>>>(),
    validateSchema: () => createValidateFn(RT.set(TF.string())),
    deserializeValidate: () => deserializeValidate<Set<string>>(),
    validateReflect: () => {
      const v: Set<string> = new Set();
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: Set<string> = new Set();
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<Set<string>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<Set<string>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.set(TF.string())),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<Set<string>>(),
    getValidationErrorsReflect: () => {
      const v: Set<string> = new Set();
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: Set<string> = new Set();
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<Set<string>>(),
    mockTypeReflect: () => {
      const v: Set<string> = new Set();
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => {
      const empty = new Set<string>();
      const one = new Set(['a']);
      const many = new Set(['a', 'b', 'c']);
      const wrongType = new Set<any>([1]);
      const nullElement = new Set<any>([null]);
      return {
        valid: [empty, one, many],
        invalid: [{}, [], null, 'not set', wrongType, undefined, new Date(), new Map(), nullElement],
      };
    },
    // Typed: the inferred paths mix shapes, and a scriptc build cannot convert the result to the case type.
    getExpectedErrors: (): RTValidationError[][] => [
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      // wrongType: Set with item 1 (number not string). Set path is
      // {key, failed: 'setKey'} where `key` is the iteration index.
      [{path: [{key: 0, failed: 'setKey'}], expected: 'string'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      // nullElement: Set with item null (not string). The item value is
      // never serialised into the path — `key` is just the index (0).
      [{path: [{key: 0, failed: 'setKey'}], expected: 'string'}],
    ],
  },

  readonly_map_string_number: {
    title: 'ReadonlyMap',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect', 'validate/schema', 'getValidationErrors/schema'],
      reason:
        "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock or `getRunType` loads it",
      version: '0.5.1',
    },
    description: 'A `ReadonlyMap` is checked as the `Map` it is at run time, keys and values included.',
    validateNotes: '`Map` / `Set` builders make the writable type, so the schema form is `getRunType<…>()`.',
    validate: () => createValidateFn<ReadonlyMap<string, number>>(),
    standardSchema: () => createStandardSchema<ReadonlyMap<string, number>>(),
    validateDataOnly: () => createValidateFn<DataOnly<ReadonlyMap<string, number>>>(),
    validateSchema: () => createValidateFn(getRunType<ReadonlyMap<string, number>>()),
    deserializeValidate: () => deserializeValidate<ReadonlyMap<string, number>>(),
    validateReflect: () => {
      const v: ReadonlyMap<string, number> = new Map();
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: ReadonlyMap<string, number> = new Map();
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<ReadonlyMap<string, number>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<ReadonlyMap<string, number>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(getRunType<ReadonlyMap<string, number>>()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<ReadonlyMap<string, number>>(),
    getValidationErrorsReflect: () => {
      const v: ReadonlyMap<string, number> = new Map();
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: ReadonlyMap<string, number> = new Map();
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<ReadonlyMap<string, number>>(),
    mockTypeReflect: () => {
      const v: ReadonlyMap<string, number> = new Map();
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => ({
      valid: [new Map<string, number>(), new Map([['a', 1]])],
      invalid: [{}, [['a', 1]], null, new Set(), new Map<any, number>([[1, 1]]), new Map<string, any>([['a', 'not number']])],
    }),
    getExpectedErrors: (): RTValidationError[][] => [
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [], expected: 'map'}],
      [{path: [{key: 0, failed: 'mapKey'}], expected: 'string'}],
      [{path: [{key: 0, failed: 'mapValue'}], expected: 'number'}],
    ],
  },

  readonly_set_string: {
    title: 'ReadonlySet',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect', 'validate/schema', 'getValidationErrors/schema'],
      reason:
        "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock or `getRunType` loads it",
      version: '0.5.1',
    },
    description: 'A `ReadonlySet` is checked as the `Set` it is at run time, items included.',
    validateNotes: '`Map` / `Set` builders make the writable type, so the schema form is `getRunType<…>()`.',
    validate: () => createValidateFn<ReadonlySet<string>>(),
    standardSchema: () => createStandardSchema<ReadonlySet<string>>(),
    validateDataOnly: () => createValidateFn<DataOnly<ReadonlySet<string>>>(),
    validateSchema: () => createValidateFn(getRunType<ReadonlySet<string>>()),
    deserializeValidate: () => deserializeValidate<ReadonlySet<string>>(),
    validateReflect: () => {
      const v: ReadonlySet<string> = new Set();
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: ReadonlySet<string> = new Set();
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<ReadonlySet<string>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<ReadonlySet<string>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(getRunType<ReadonlySet<string>>()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<ReadonlySet<string>>(),
    getValidationErrorsReflect: () => {
      const v: ReadonlySet<string> = new Set();
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: ReadonlySet<string> = new Set();
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<ReadonlySet<string>>(),
    mockTypeReflect: () => {
      const v: ReadonlySet<string> = new Set();
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => ({
      valid: [new Set<string>(), new Set(['a', 'b'])],
      invalid: [{}, ['a'], null, new Map(), new Set<any>([1])],
    }),
    getExpectedErrors: (): RTValidationError[][] => [
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [], expected: 'set'}],
      [{path: [{key: 0, failed: 'setKey'}], expected: 'string'}],
    ],
  },

  readonly_collections_in_positions: {
    title: 'ReadonlyMap and ReadonlySet in a property, a list and a union',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect', 'validate/schema', 'getValidationErrors/schema'],
      reason:
        "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock or `getRunType` loads it",
      version: '0.5.1',
    },
    description: 'The read-only collections are data at every position, never a skipped member.',
    validateNotes: '`Map` / `Set` builders make the writable type, so the schema form is `getRunType<…>()`.',
    validate: () => createValidateFn<ReadonlyStock>(),
    standardSchema: () => createStandardSchema<ReadonlyStock>(),
    validateDataOnly: () => createValidateFn<DataOnly<ReadonlyStock>>(),
    validateSchema: () => createValidateFn(getRunType<ReadonlyStock>()),
    deserializeValidate: () => deserializeValidate<ReadonlyStock>(),
    validateReflect: () => {
      const v: ReadonlyStock = {counts: new Map(), tags: [], either: 'none'};
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: ReadonlyStock = {counts: new Map(), tags: [], either: 'none'};
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<ReadonlyStock>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<ReadonlyStock>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(getRunType<ReadonlyStock>()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<ReadonlyStock>(),
    getValidationErrorsReflect: () => {
      const v: ReadonlyStock = {counts: new Map(), tags: [], either: 'none'};
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: ReadonlyStock = {counts: new Map(), tags: [], either: 'none'};
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<ReadonlyStock>(),
    mockTypeReflect: () => {
      const v: ReadonlyStock = {counts: new Map(), tags: [], either: 'none'};
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => ({
      valid: [
        {counts: new Map([['a', 1]]), tags: [new Set(['x'])], either: new Map([['a', true]])},
        {counts: new Map<string, number>(), tags: [], either: 'none'},
      ],
      invalid: [
        {counts: 5, tags: [], either: 'none'},
        {counts: new Map<string, number>(), tags: [['x']], either: 'none'},
        {counts: new Map<string, number>(), tags: [], either: new Set()},
        {tags: [], either: 'none'},
      ],
    }),
    getExpectedErrors: (): RTValidationError[][] => [
      [{path: ['counts'], expected: 'map'}],
      [{path: ['tags', 0], expected: 'set'}],
      [{path: ['either'], expected: 'union'}],
      [{path: ['counts'], expected: 'map'}],
    ],
  },

  promise_string: {
    title: 'Promise',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect'],
      reason: "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock loads it",
      version: '0.5.1',
    },
    description: 'A `Promise` is not data, so the factory throws on first call.',
    validateNotes: [
      'DataOnly strips every thenable. The Go pipeline renders an alwaysThrow factory (validate-non-data-root / validation-errors-non-data-root). Validate the resolved value with `Awaited<P>` instead.',
    ],
    // @mion-downgrade-error validate-non-data-root
    validate: () => createValidateFn<Promise<string>>(),
    // @mion-downgrade-error validation-errors-non-data-root validate-non-data-root
    standardSchema: () => createStandardSchema<Promise<string>>(),
    validateDataOnly: () => createValidateFn<DataOnly<Promise<string>>>(),
    // @mion-downgrade-error validate-non-data-root
    validateSchema: () => createValidateFn(RT.promise(TF.string())),
    // @mion-downgrade-error validate-non-data-root
    deserializeValidate: () => deserializeValidate<Promise<string>>(),
    validateReflect: () => {
      const v: Promise<string> = Promise.resolve('x');
      // @mion-downgrade-error validate-non-data-root
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: Promise<string> = Promise.resolve('x');
      // @mion-downgrade-error validate-non-data-root
      return deserializeValidate(v);
    },
    // @mion-downgrade-error validation-errors-non-data-root
    getValidationErrors: () => createGetValidationErrorsFn<Promise<string>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<Promise<string>>>(),
    // @mion-downgrade-error validation-errors-non-data-root
    getValidationErrorsSchema: () => createGetValidationErrorsFn(RT.promise(TF.string())),
    // @mion-downgrade-error validation-errors-non-data-root
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<Promise<string>>(),
    getValidationErrorsReflect: () => {
      const v: Promise<string> = Promise.resolve('x');
      // @mion-downgrade-error validation-errors-non-data-root
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: Promise<string> = Promise.resolve('x');
      // @mion-downgrade-error validation-errors-non-data-root
      return deserializeGetValidationErrors(v);
    },
    // @mion-downgrade-error mock-non-data-root
    mockType: () => createMockDataFn<Promise<string>>(),
    mockTypeReflect: () => {
      const v: Promise<string> = Promise.resolve('x');
      // @mion-downgrade-error mock-non-data-root
      return createMockDataFn(v);
    },
    factoryThrows: true,
    getSamples: (): ValidationSamples => ({valid: [], invalid: []}),
  },

  awaited_promise: {
    title: 'Awaited',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect'],
      reason: "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock loads it",
      version: '0.5.1',
    },
    description:
      "TypeScript's built-in `Awaited<P>` utility resolves to the wrapped type, unwrapping the promise to its resolved type; tsgo resolves it at compile time, so this case lands as plain `string` in our cache and reuses the atomic string emit.",
    validateNotes: [
      '`Awaited<P>` is resolved at the type-checker layer to the resolved value type — `Awaited<Promise<string>>` becomes plain `string`. The validator is identical to the atomic-string emit; a real Promise does NOT satisfy it.',
    ],
    validate: () => createValidateFn<Awaited<Promise<string>>>(),
    standardSchema: () => createStandardSchema<Awaited<Promise<string>>>(),
    validateDataOnly: () => createValidateFn<DataOnly<Awaited<Promise<string>>>>(),
    validateSchema: () => createValidateFn(TF.string()),
    deserializeValidate: () => deserializeValidate<Awaited<Promise<string>>>(),
    validateReflect: () => {
      const v: Awaited<Promise<string>> = 'hello';
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: Awaited<Promise<string>> = 'hello';
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<Awaited<Promise<string>>>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<Awaited<Promise<string>>>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.string()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<Awaited<Promise<string>>>(),
    getValidationErrorsReflect: () => {
      const v: Awaited<Promise<string>> = 'hello';
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: Awaited<Promise<string>> = 'hello';
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<Awaited<Promise<string>>>(),
    mockTypeReflect: () => {
      const v: Awaited<Promise<string>> = 'hello';
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => ({
      valid: ['hello', ''],
      invalid: [42, null, undefined, Promise.resolve('x'), true, {}, []],
    }),
    getExpectedErrors: () => [
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
      [{path: [], expected: 'string'}],
    ],
  },
  url: {
    title: 'URL',
    scriptc: {
      skip: 'no-run',
      forms: ['mockType/static', 'mockType/reflect'],
      reason: "scriptc 0.5.1 cannot read `globalThis.URL`, which this suite's shared type bundle does when a mock loads it",
      version: '0.5.1',
    },
    description: 'A `URL` instance is required; its string form is not a URL.',
    validateNotes: [
      'Must be an actual URL instance (instanceof URL).',
      'A string, even a valid address, is rejected: decode JSON first, the decoder rebuilds the URL from its href.',
    ],
    validate: () => createValidateFn<URL>(),
    standardSchema: () => createStandardSchema<URL>(),
    validateDataOnly: () => createValidateFn<DataOnly<URL>>(),
    validateSchema: () => createValidateFn(TF.url()),
    deserializeValidate: () => deserializeValidate<URL>(),
    validateReflect: () => {
      const v: URL = new URL('https://example.com');
      return createValidateFn(v);
    },
    deserializeValidateReflect: () => {
      const v: URL = new URL('https://example.com');
      return deserializeValidate(v);
    },
    getValidationErrors: () => createGetValidationErrorsFn<URL>(),
    getValidationErrorsDataOnly: () => createGetValidationErrorsFn<DataOnly<URL>>(),
    getValidationErrorsSchema: () => createGetValidationErrorsFn(TF.url()),
    deserializeGetValidationErrors: () => deserializeGetValidationErrors<URL>(),
    getValidationErrorsReflect: () => {
      const v: URL = new URL('https://example.com');
      return createGetValidationErrorsFn(v);
    },
    deserializeGetValidationErrorsReflect: () => {
      const v: URL = new URL('https://example.com');
      return deserializeGetValidationErrors(v);
    },
    mockType: () => createMockDataFn<URL>(),
    mockTypeReflect: () => {
      const v: URL = new URL('https://example.com');
      return createMockDataFn(v);
    },
    getSamples: (): ValidationSamples => ({
      // Cast: scriptc cannot convert a class instance to `unknown` next to an object literal sample.
      valid: [
        new URL('https://example.com/a?b=1#c') as unknown,
        new URL('mailto:someone@example.com') as unknown,
        new URL('file:///tmp/a.txt') as unknown,
      ],
      invalid: ['https://example.com/', {href: 'https://example.com/'}, null],
    }),
    getExpectedErrors: () => [[{path: [], expected: 'URL'}], [{path: [], expected: 'URL'}], [{path: [], expected: 'URL'}]],
  },
} as const satisfies Record<string, ValidationCase>;
