// Per-variant assertion helpers for the validation adapters. Each helper
// exercises EXACTLY ONE thunk on a ValidationCase (one cell of the
// family × form matrix), so the validation/* and format-validation/*
// suites can register one it() per variant — a failing test name
// (`<title> — validate/deserialize-reflect`) pinpoints which form broke,
// and other forms in the same case keep running instead of being
// short-circuited by the first failing expect().
//
// A thunk field on a case can be in three states; titleFor() surfaces
// the state in the it() name so the test tree is self-documenting:
//   - function           → no suffix; assert runs the function
//   - undefined          → " (not implemented)"; assert silently early-returns
//   - 'not-supported'    → " (not supported)";   assert silently early-returns

import {expect} from 'vitest';
import {runTypeErrorsToIssues} from '@mionjs/run-types';
import type {RTValidationError} from '@mionjs/run-types';
import type {Thunk, TypedValidationCase, ValidationCase, ValidationInput} from '../suites/validation/types.ts';
import type {FormatValidationCase} from '../suites/format-validation/types.ts';
import {withInput} from './untyped.ts';
import {assertDataOnlyEquivalence, assertValidatorIdIntegrity} from './idIntegrityAsserts.ts';

/** Assert-input shape: a {@link TypedValidationCase} with every thunk field made
 *  OPTIONAL (only `title` + `getSamples` stay required). The suites enforce the
 *  full required-thunk contract via `satisfies Record<string, ValidationCase>`;
 *  the asserts only READ the thunks (skipping any that are absent or
 *  `'not-supported'` via `resolveThunk`), so the minimal `ValueFirstCase` mirror
 *  used by the value-first-define suite — which intentionally carries a subset —
 *  can still flow through the shared helpers. A `ValidationCase` is the `T = unknown` form. **/
export type AssertableCase<T = unknown> = Partial<TypedValidationCase<T>> & Pick<TypedValidationCase<T>, 'title' | 'getSamples'>;

/** Number of values to draw per mock case. Larger = better coverage;
 *  smaller = faster CI. 20 is enough to surface most random-pool drift
 *  bugs without bloating test runtimes. **/
export const MOCK_ITERATIONS = 20;

function safeStringify(value: unknown): string {
  try {
    return JSON.stringify(value, (_k, v) => (typeof v === 'bigint' ? `${v}n` : typeof v === 'symbol' ? v.toString() : v));
  } catch {
    return String(value);
  }
}

/** Resolves a thunk field to its callable form, or `undefined` if the case
 *  doesn't declare a working thunk (either omitted entirely or marked
 *  `'not-supported'`). Use at the top of every per-variant assert to skip
 *  both gaps with a single check. **/
function resolveThunk<T>(thunk: Thunk<T> | undefined): (() => T) | undefined {
  if (!thunk || thunk === 'not-supported') return undefined;
  return thunk;
}

/** The (family, form) coordinates that actually exist on a ValidationCase.
 *  Invalid combos like 'validate/format' or 'mockType/schema' are not in the
 *  union — passing one is a TS error at the test-file call site. **/
export type VariantKey =
  | `validate/${'static' | 'reflect' | 'deserialize-static' | 'deserialize-reflect' | 'schema'}`
  | `getValidationErrors/${'static' | 'reflect' | 'deserialize-static' | 'deserialize-reflect' | 'schema' | 'format'}`
  | `mockType/${'static' | 'reflect'}`
  | 'standardSchema';

/** A thunk field's state: a function, the `'not-supported'` sentinel, or omitted. **/
type ThunkState = 'fn' | 'not-supported' | 'missing';

function stateOf<F>(thunk: Thunk<F> | undefined): ThunkState {
  if (thunk === 'not-supported') return 'not-supported';
  return thunk ? 'fn' : 'missing';
}

/** Resolves a variant key to the state of the case's matching thunk field.
 *  'getValidationErrors/format' points at the same static thunk as
 *  'getValidationErrors/static' but is asserted with format-payload semantics
 *  by the format-validation suites. **/
function variantState<T>(c: AssertableCase<T>, key: VariantKey): ThunkState {
  switch (key) {
    case 'validate/static':
      return stateOf(c.validate);
    case 'validate/reflect':
      return stateOf(c.validateReflect);
    case 'validate/deserialize-static':
      return stateOf(c.deserializeValidate);
    case 'validate/deserialize-reflect':
      return stateOf(c.deserializeValidateReflect);
    case 'validate/schema':
      return stateOf(c.validateSchema);
    case 'getValidationErrors/static':
      return stateOf(c.getValidationErrors);
    case 'getValidationErrors/reflect':
      return stateOf(c.getValidationErrorsReflect);
    case 'getValidationErrors/deserialize-static':
      return stateOf(c.deserializeGetValidationErrors);
    case 'getValidationErrors/deserialize-reflect':
      return stateOf(c.deserializeGetValidationErrorsReflect);
    case 'getValidationErrors/schema':
      return stateOf(c.getValidationErrorsSchema);
    case 'getValidationErrors/format':
      return stateOf(c.getValidationErrors);
    case 'mockType/static':
      return stateOf(c.mockType);
    case 'mockType/reflect':
      return stateOf(c.mockTypeReflect);
    case 'standardSchema':
      return stateOf(c.standardSchema);
  }
}

/** Build the it() title for one variant. The key is used directly as the
 *  suffix (`<case title> — <family>/<form>`), with a state marker appended
 *  when the case's thunk is missing or marked as a known limitation:
 *   - function          → no suffix
 *   - `'not-supported'` → " (not supported)"
 *   - undefined         → " (not implemented)"
 *  Both gap markers surface in the test tree without anyone having to read
 *  the test body. **/
export function titleFor<T>(c: AssertableCase<T>, key: VariantKey): string {
  const state = variantState(c, key);
  const base = `${c.title} — ${key}`;
  if (state === 'not-supported') return `${base} (not supported)`;
  if (state === 'missing') return `${base} (not implemented)`;
  return base;
}

// =========================================================================
// typed cases: asserts bound while `T` is known
// =========================================================================

/** A validation case with its asserts bound while `T` is known, so a table loop needs no erased case type. **/
export interface ValidationCaseRun extends Pick<ValidationCase, 'title' | 'standardSchema' | 'factoryThrows'> {
  titleOf: (key: VariantKey) => string;
  run: (key: VariantKey) => void;
  idIntegrity: () => void;
  dataOnly: () => void;
}

/** A validation table entry: a bound typed case, or a case whose validators take `unknown`. **/
export type SuiteCase = ValidationCase | ValidationCaseRun;

function runVariant<T>(c: TypedValidationCase<T>, key: VariantKey): void {
  switch (key) {
    case 'validate/static':
      return assertValidateStatic<T>(c);
    case 'validate/reflect':
      return assertValidateReflect<T>(c);
    case 'validate/deserialize-static':
      return assertValidateDeserializeStatic<T>(c);
    case 'validate/deserialize-reflect':
      return assertValidateDeserializeReflect<T>(c);
    case 'validate/schema':
      return assertValidateSchema<T>(c);
    case 'getValidationErrors/static':
    case 'getValidationErrors/format':
      return assertGetValidationErrorsStatic<T>(c);
    case 'getValidationErrors/reflect':
      return assertGetValidationErrorsReflect<T>(c);
    case 'getValidationErrors/deserialize-static':
      return assertGetValidationErrorsDeserializeStatic<T>(c);
    case 'getValidationErrors/deserialize-reflect':
      return assertGetValidationErrorsDeserializeReflect<T>(c);
    case 'getValidationErrors/schema':
      return assertGetValidationErrorsSchema<T>(c);
    case 'mockType/static':
      return assertMockTypeStatic<T>(c);
    case 'mockType/reflect':
      return assertMockTypeReflect<T>(c);
    case 'standardSchema':
      return assertStandardSchema<T>(c);
  }
}

/** Binds a typed case's asserts; its validators take `T` (`typedInput: true`). **/
export function defineValidationCase<T>(c: TypedValidationCase<T>): ValidationCaseRun {
  return {
    title: c.title,
    standardSchema: c.standardSchema,
    factoryThrows: c.factoryThrows,
    titleOf: (key: VariantKey) => titleFor<T>(c, key),
    run: (key: VariantKey) => runVariant<T>(c, key),
    idIntegrity: () => assertValidatorIdIntegrity<T>(c),
    dataOnly: () => assertDataOnlyEquivalence<T>(c),
  };
}

/** Runs one variant of a table entry, bound or not. **/
export function runSuiteCase(c: SuiteCase, key: VariantKey): void {
  if ('run' in c) c.run(key);
  else runVariant<unknown>(c, key);
}

/** The it() title of one variant of a table entry, bound or not. **/
export function suiteCaseTitle(c: SuiteCase, key: VariantKey): string {
  return 'titleOf' in c ? c.titleOf(key) : titleFor(c, key);
}

// =========================================================================
// validate family — 5 variants
// =========================================================================

type TypedValidate<T> = Thunk<(value: ValidationInput<T>) => boolean>;
type TypedGetErrors<T> = Thunk<(value: ValidationInput<T>) => RTValidationError[]>;

/** Valid samples pass, invalid ones fail. A wrong-shaped invalid sample a native typed input refuses at the conversion counts as failed. **/
function checkValidate<T>(c: AssertableCase<T>, thunk: TypedValidate<T> | undefined, label: string): void {
  const factory = resolveThunk(thunk);
  if (!factory) return;
  if (c.factoryThrows) {
    expect(() => factory(), `${c.title} [${label}]: factory must throw`).toThrow();
    return;
  }
  const {valid, invalid} = c.getSamples();
  const validate = factory();
  valid.forEach((v, i) => {
    const converted = withInput<ValidationInput<T>>(v, (input) => {
      expect(validate(input), `${c.title} [${label}]: valid[${i}] should pass`).toBe(true);
    });
    expect(converted, `${c.title} [${label}]: valid[${i}] converts to the input type`).toBe(true);
  });
  invalid.forEach((v, i) => {
    withInput<ValidationInput<T>>(v, (input) => {
      expect(validate(input), `${c.title} [${label}]: invalid[${i}] should fail`).toBe(false);
    });
  });
}

/** Static form: createValidateFn<T>(). **/
export function assertValidateStatic<T>(c: AssertableCase<T>): void {
  checkValidate<T>(c, c.validate, 'static');
}

/** Reflect form: createValidateFn(value). T inferred from a runtime value's
 *  declared type; the value itself is discarded at runtime. **/
export function assertValidateReflect<T>(c: AssertableCase<T>): void {
  checkValidate<T>(c, c.validateReflect, 'reflect');
}

/** Deserialize-static form: validator rebuilt from the serialized
 *  RTCompiledFnData.code body via `new Function('utl', code)(rtUtils)`. **/
export function assertValidateDeserializeStatic<T>(c: AssertableCase<T>): void {
  checkValidate<T>(c, c.deserializeValidate, 'deserialize-static');
}

/** Deserialize-reflect form: same as deserialize-static but T inferred
 *  from a runtime value's declared type. **/
export function assertValidateDeserializeReflect<T>(c: AssertableCase<T>): void {
  checkValidate<T>(c, c.deserializeValidateReflect, 'deserialize-reflect');
}

/** Schema form: createValidateFn(<value-first builder schema>). Proves the
 *  value-first authoring path resolves a validator that agrees with the
 *  type-first surface on the same samples. **/
export function assertValidateSchema<T>(c: AssertableCase<T>): void {
  checkValidate<T>(c, c.validateSchema, 'schema');
}

// =========================================================================
// getValidationErrors family — 5 variants
// =========================================================================

/** Valid samples give no errors; invalid ones give `getExpectedErrors()[i]`, or at least one error when `exact` is false. **/
function checkGetErrors<T>(c: AssertableCase<T>, thunk: TypedGetErrors<T> | undefined, label: string, exact: boolean): void {
  const factory = resolveThunk(thunk);
  if (!factory) return;
  if (c.factoryThrows) {
    expect(() => factory(), `${c.title} [${label}]: factory must throw`).toThrow();
    return;
  }
  if (exact && !c.getExpectedErrors) throw new Error(`case ${c.title}: missing getExpectedErrors thunk`);
  const {valid, invalid} = c.getSamples();
  const expected = exact && c.getExpectedErrors ? c.getExpectedErrors() : [];
  if (exact && expected.length !== invalid.length) {
    throw new Error(
      `case ${c.title}: getExpectedErrors length (${expected.length}) must match invalid samples (${invalid.length})`
    );
  }
  const getErrors = factory();
  valid.forEach((v, i) => {
    const converted = withInput<ValidationInput<T>>(v, (input) => {
      expect(getErrors(input), `${c.title} [${label}]: valid[${i}] → no errors`).toEqual([]);
    });
    expect(converted, `${c.title} [${label}]: valid[${i}] converts to the input type`).toBe(true);
  });
  invalid.forEach((v, i) => {
    withInput<ValidationInput<T>>(v, (input) => {
      if (exact) expect(getErrors(input), `${c.title} [${label}]: invalid[${i}]`).toEqual(expected[i]);
      else expect(getErrors(input).length, `${c.title} [${label}]: invalid[${i}] → at least one error`).toBeGreaterThan(0);
    });
  });
}

/** Static form: createGetValidationErrorsFn<T>(). **/
export function assertGetValidationErrorsStatic<T>(c: AssertableCase<T>): void {
  checkGetErrors<T>(c, c.getValidationErrors, 'static', true);
}

/** Reflect form: createGetValidationErrorsFn(value). **/
export function assertGetValidationErrorsReflect<T>(c: AssertableCase<T>): void {
  checkGetErrors<T>(c, c.getValidationErrorsReflect, 'reflect', true);
}

/** Deserialize-static form: validator rebuilt from RTCompiledFnData.code. **/
export function assertGetValidationErrorsDeserializeStatic<T>(c: AssertableCase<T>): void {
  checkGetErrors<T>(c, c.deserializeGetValidationErrors, 'deserialize-static', true);
}

/** Deserialize-reflect form. **/
export function assertGetValidationErrorsDeserializeReflect<T>(c: AssertableCase<T>): void {
  checkGetErrors<T>(c, c.deserializeGetValidationErrorsReflect, 'deserialize-reflect', true);
}

/** Schema form: createGetValidationErrorsFn(<value-first builder schema>).
 *  A value-first leaf builder reflects the FORMAT of a type (e.g. `string()`
 *  → `TF.String<{}>`), so its error detail may carry format metadata the
 *  bare type-first error doesn't — we therefore assert the CONTRACT
 *  (valid → no errors; invalid → at least one error) rather than deep-equality
 *  with the type-first `expected`, which the static pass above already pins. **/
export function assertGetValidationErrorsSchema<T>(c: AssertableCase<T>): void {
  checkGetErrors<T>(c, c.getValidationErrorsSchema, 'schema', false);
}

// =========================================================================
// mockType family — 2 variants
// =========================================================================

/** Drives one mock fn for MOCK_ITERATIONS iterations and asserts each
 *  generated value passes the case's static validate. **/
function runMockPass<T>(c: AssertableCase<T>, mockFn: () => unknown, label: string): void {
  // expectMode === 'skip' means we exercise the mock generator but can't
  // validate output — either because the kind has no validate semantic
  // (functions) or because the paired validate factory is alwaysThrow
  // (root symbol). Either way, skip the validate call so it doesn't blow up.
  const expectMode = c.factoryThrows ? 'skip' : (c.mockTypeExpect ?? 'value');
  if (expectMode === 'skip') {
    for (let i = 0; i < MOCK_ITERATIONS; i++) mockFn();
    return;
  }
  const validateFactory = resolveThunk(c.validate);
  if (!validateFactory) {
    throw new Error(`case ${c.title}: mockType needs paired validate thunk to validate`);
  }
  const isValid = validateFactory();
  for (let i = 0; i < MOCK_ITERATIONS; i++) {
    const generated = mockFn();
    let ok = false;
    withInput<ValidationInput<T>>(generated, (input) => {
      ok = isValid(input);
    });
    if (!ok) {
      throw new Error(
        `${c.title} [${label}]: iteration ${i} — generated value did not pass validate. value=${safeStringify(generated)}`
      );
    }
  }
}

/** Static form: createMockDataFn<T>(). **/
export function assertMockTypeStatic<T>(c: AssertableCase<T>): void {
  const factory = resolveThunk(c.mockType);
  if (!factory) return;
  const expectMode = c.factoryThrows ? 'skip' : (c.mockTypeExpect ?? 'value');
  if (expectMode === 'throw') {
    const mockFn = factory();
    expect(() => mockFn(), `${c.title} [static]: mock fn should throw`).toThrow();
    return;
  }
  runMockPass<T>(c, factory(), 'static');
}

/** Reflect form: createMockDataFn(value). **/
export function assertMockTypeReflect<T>(c: AssertableCase<T>): void {
  const factory = resolveThunk(c.mockTypeReflect);
  if (!factory) return;
  const expectMode = c.factoryThrows ? 'skip' : (c.mockTypeExpect ?? 'value');
  if (expectMode === 'throw') {
    const mockFn = factory();
    expect(() => mockFn(), `${c.title} [reflect]: mock fn should throw`).toThrow();
    return;
  }
  runMockPass<T>(c, factory(), 'reflect');
}

// =========================================================================
// format-validation getValidationErrors — 4 variants (static / reflect /
// deserialize-static / deserialize-reflect), all asserting the format payload
// =========================================================================

/** Shared core for the format-payload getValidationErrors asserts. All four forms
 *  resolve a getValidationErrors factory that differs ONLY in how T is supplied
 *  (type-first, reflected from a value, or rebuilt from compiled data) and assert
 *  the SAME format payload — proving a bounded/branded format survives every
 *  resolution path and still reports the same `format` error (name, optional `val`,
 *  optional `formatPath` tail) via the case's index-parallel `expectedFormatErrors`.
 *  Matches on the format payload, not a full RTValidationError deep-equal — robust
 *  against incidental fields in the envelope. **/
function assertFormatGetValidationErrorsVia(
  c: FormatValidationCase,
  thunk: ValidationCase['getValidationErrors'],
  label: string
): void {
  const factory = resolveThunk(thunk);
  if (!factory) return;
  if (!c.expectedFormatErrors) throw new Error(`case ${c.title}: missing expectedFormatErrors thunk`);

  const {valid, invalid} = c.getSamples();
  const expected = c.expectedFormatErrors();
  if (expected.length !== invalid.length) {
    throw new Error(
      `case ${c.title}: expectedFormatErrors length (${expected.length}) must match invalid samples (${invalid.length})`
    );
  }

  const getErr = factory();

  valid.forEach((v, i) => {
    expect(getErr(v), `${c.title} [${label}]: valid[${i}] → no errors`).toEqual([]);
  });

  invalid.forEach((v, i) => {
    const errors = getErr(v);
    expect(errors.length, `${c.title} [${label}]: invalid[${i}] should produce at least one error`).toBeGreaterThan(0);

    const exp = expected[i];
    if (!exp) return;

    const formatErr = errors.find((entry) => entry.format?.name === exp.name)?.format;
    expect(formatErr, `${c.title} [${label}]: invalid[${i}] should carry a '${exp.name}' format error`).toBeDefined();

    if (exp.val !== undefined) {
      expect(formatErr?.val, `${c.title} [${label}]: invalid[${i}] format.val`).toEqual(exp.val);
    }
    if (exp.formatPathTail !== undefined) {
      const path = formatErr?.formatPath;
      expect(path?.[path.length - 1], `${c.title} [${label}]: invalid[${i}] format.formatPath tail`).toBe(exp.formatPathTail);
    }
  });
}

/** Static form — type-first `createGetValidationErrorsFn<Format…>()`. **/
export function assertFormatGetValidationErrorsStatic(c: FormatValidationCase): void {
  assertFormatGetValidationErrorsVia(c, c.getValidationErrors, 'format');
}
/** Reflect form — `createGetValidationErrorsFn(value)`, T inferred from a value. **/
export function assertFormatGetValidationErrorsReflect(c: FormatValidationCase): void {
  assertFormatGetValidationErrorsVia(c, c.getValidationErrorsReflect, 'format-reflect');
}
/** Deserialize-static form — getValidationErrors rebuilt from RTCompiledFnData.code. **/
export function assertFormatGetValidationErrorsDeserializeStatic(c: FormatValidationCase): void {
  assertFormatGetValidationErrorsVia(c, c.deserializeGetValidationErrors, 'format-deserialize-static');
}
/** Deserialize-reflect form. **/
export function assertFormatGetValidationErrorsDeserializeReflect(c: FormatValidationCase): void {
  assertFormatGetValidationErrorsVia(c, c.deserializeGetValidationErrorsReflect, 'format-deserialize-reflect');
}

// =========================================================================
// value-first-suite contract helper (kept as-is, consumed elsewhere)
// =========================================================================

/** Lightweight getValidationErrors contract used by the value-first suite: valid
 *  samples produce no errors, invalid samples produce at least one. A value-first
 *  leaf builder reflects the FORMAT of a type, so its error detail may carry
 *  metadata the bare type-first error doesn't — assert the contract, not a
 *  deep-equal against an expected-errors table (the validation suite pins those). **/
export function assertGetValidationErrorsContract<T>(c: AssertableCase<T>): void {
  if (!resolveThunk(c.getValidationErrors)) throw new Error(`case ${c.title}: missing getValidationErrors thunk`);
  checkGetErrors<T>(c, c.getValidationErrors, 'getValidationErrors', false);
}

// =========================================================================
// Standard Schema adapter — createStandardSchema<T>()
// =========================================================================

/** Exercises `createStandardSchema<T>()` against the case samples (single
 *  static form). Valid samples must come back as `{value}` with the input
 *  passed through BY REFERENCE (the adapter never strips/coerces); each invalid
 *  sample must come back as `{issues}` whose entries equal the expected
 *  consumer-facing issue list.
 *
 *  Expected issues per invalid value come from `getExpectedStandardErrors`
 *  (authored), else are DERIVED from `getExpectedErrors` via the same
 *  `runTypeErrorsToIssues` mapping the factory uses. Independently, when the
 *  case's static `getValidationErrors` resolves, a CONSISTENCY check asserts the
 *  adapter faithfully maps that validator's raw output — so every type is
 *  cross-checked even without an authored Standard expectation. **/
export function assertStandardSchema<T>(c: AssertableCase<T>): void {
  const factory = resolveThunk(c.standardSchema);
  if (!factory) return;
  if (c.factoryThrows) {
    expect(() => factory(), `${c.title} [standardSchema]: factory must throw`).toThrow();
    return;
  }
  const {valid, invalid} = c.getSamples();
  const validate = factory()['~standard'].validate;

  valid.forEach((v, i) => {
    const result = validate(v);
    if (result instanceof Promise) throw new Error(`${c.title} [standardSchema]: validate must be synchronous`);
    expect(result.issues, `${c.title} [standardSchema]: valid[${i}] → no issues`).toBeUndefined();
    // value is the input by reference (DataOnly is type-level only; nothing stripped).
    if (!result.issues) expect(result.value, `${c.title} [standardSchema]: valid[${i}] → value by reference`).toBe(v);
  });

  // Expected issues, one entry per invalid value: authored wins, else derive
  // from the raw expected errors.
  const expected = c.getExpectedStandardErrors
    ? c.getExpectedStandardErrors()
    : c.getExpectedErrors
      ? c.getExpectedErrors().map((errs) => runTypeErrorsToIssues(errs))
      : undefined;
  if (expected && expected.length !== invalid.length) {
    throw new Error(
      `case ${c.title}: getExpectedStandardErrors length (${expected.length}) must match invalid samples (${invalid.length})`
    );
  }

  // Consistency source — the case's own static getValidationErrors, mapped the
  // same way the factory maps it.
  const getErrFactory = resolveThunk(c.getValidationErrors);
  const getErr = getErrFactory ? getErrFactory() : undefined;

  invalid.forEach((v, i) => {
    const result = validate(v);
    if (result instanceof Promise) throw new Error(`${c.title} [standardSchema]: validate must be synchronous`);
    expect(result.issues, `${c.title} [standardSchema]: invalid[${i}] → issues present`).toBeDefined();
    if (!result.issues) return;
    expect(result.issues.length, `${c.title} [standardSchema]: invalid[${i}] → ≥1 issue`).toBeGreaterThan(0);
    if (getErr) {
      const issues = result.issues;
      withInput<ValidationInput<T>>(v, (input) => {
        expect(issues, `${c.title} [standardSchema]: invalid[${i}] consistency vs getValidationErrors`).toEqual(
          runTypeErrorsToIssues(getErr(input))
        );
      });
    }
    if (expected) {
      expect(result.issues, `${c.title} [standardSchema]: invalid[${i}] expected issues`).toEqual(expected[i]);
    }
  });
}
