// validate and getValidationErrors must agree: `validate(v) === (getValidationErrors(v).length === 0)` for every v,
// fuzz oracle O4. The email emitter tested its three roads (pattern, `emailRfc`, the localPart/domain split) in one
// order for validate and the opposite for the error list, so `EmailAddress<{localPart: {maxLength: 8}}>` answered
// validate=false with errors=[]. That pair is rejected now, so this spec covers O4 per road; the emitted lanes are
// pinned in Go (pkg/cachegen/typefunctions/formats/string/email_lane_agreement_test.go).

import type * as TF from '@mionjs/run-types/formats';
import {describe, expect, it} from 'vitest';
import {
  createFormatTransformFn,
  createGetValidationErrorsFn,
  createValidateFn,
  getRunTypeId,
  type TypeFormat,
} from '@mionjs/run-types';
import '@mionjs/run-types/formats';

type LowerDomain = TypeFormat<string, 'email', {domain: {transform: {lowercase: true}}}, never>;

// One character over EmailParts's 64-char local part.
const LONG_LOCAL_PART = `${'a'.repeat(65)}@example.com`;

function expectAgreement<T>(validate: (v: unknown) => boolean, errors: (v: unknown) => unknown[], values: string[]) {
  for (const value of values) {
    expect(validate(value), `validate(${value})`).toBe(errors(value).length === 0);
  }
}

describe('the email lanes agree on every road (O4)', () => {
  it('the pattern road — TF.Email', () => {
    const validate = createValidateFn<TF.Email>();
    const errors = createGetValidationErrorsFn<TF.Email>();
    expect(validate('joe@example.com')).toBe(true);
    expect(errors('joe@example.com')).toEqual([]);
    expect(validate('nope')).toBe(false);
    expect(errors('nope').length).toBeGreaterThan(0);
    expectAgreement(validate, errors, ['joe@example.com', 'nope', '', LONG_LOCAL_PART, 'a@b']);
  });

  it('the RFC road — TF.EmailAddress', () => {
    const validate = createValidateFn<TF.EmailAddress>();
    const errors = createGetValidationErrorsFn<TF.EmailAddress>();
    expect(validate('joe@example.com')).toBe(true);
    expect(errors('joe@example.com')).toEqual([]);
    expect(validate('not-an-email')).toBe(false);
    expect(errors('not-an-email').length).toBeGreaterThan(0);
    expectAgreement(validate, errors, ['joe@example.com', '"joe bloggs"@example.com', 'not-an-email', '', LONG_LOCAL_PART]);
  });

  it('the split road — TF.EmailParts', () => {
    const validate = createValidateFn<TF.EmailParts>();
    const errors = createGetValidationErrorsFn<TF.EmailParts>();
    expect(validate('joe@example.com')).toBe(true);
    expect(errors('joe@example.com')).toEqual([]);
    // The original bug's shape.
    expect(validate(LONG_LOCAL_PART)).toBe(false);
    expect(errors(LONG_LOCAL_PART).length).toBeGreaterThan(0);
    expectAgreement(validate, errors, ['joe@example.com', LONG_LOCAL_PART, 'no-at-sign', 'joe@tld', '']);
  });

  it('a domain part that checks nothing answers like an email with no domain part', () => {
    type NoDomain = TypeFormat<string, 'email', {localPart: {}}, never>;
    type EmptyDomain = TypeFormat<string, 'email', {domain: {}}, never>;
    const values = ['joe@example.com', 'joe@tld', 'joe@', '@', 'no-at-sign', ''];
    const plain = createValidateFn<NoDomain>();
    const empty = createValidateFn<EmptyDomain>();
    const transformed = createValidateFn<LowerDomain>();
    for (const value of values) {
      expect(empty(value), value).toBe(plain(value));
      expect(transformed(value), value).toBe(plain(value));
    }
    expect(empty('joe@tld')).toBe(true);
    expect(empty('no-at-sign')).toBe(false);
    expectAgreement(empty, createGetValidationErrorsFn<EmptyDomain>(), values);
    expectAgreement(transformed, createGetValidationErrorsFn<LowerDomain>(), values);
    const sample: EmptyDomain = 'joe@tld';
    expect(createValidateFn(sample)('no-at-sign')).toBe(false);
    expectAgreement(createValidateFn(sample), createGetValidationErrorsFn(sample), values);
  });

  it('a part transform rewrites its own part, and validate checks the value as given', () => {
    type EveryPart = TypeFormat<
      string,
      'email',
      {transform: {trim: true}; localPart: {maxLength: 5; transform: {uppercase: true}}; domain: {transform: {lowercase: true}}},
      never
    >;
    const lowerDomain = createFormatTransformFn<LowerDomain>();
    expect(lowerDomain('Joe@Example.COM')).toBe('Joe@example.com');
    expect(lowerDomain('A@B@C.IO')).toBe('A@B@c.io');
    expect(lowerDomain('No-At-Sign')).toBe('No-At-Sign');
    const everyPart = createFormatTransformFn<EveryPart>();
    expect(everyPart('  joe@Example.COM ')).toBe('JOE@example.com');
    const validate = createValidateFn<EveryPart>();
    expect(validate('  joe@Example.COM ')).toBe(true);
    expect(validate('   joe@Example.COM ')).toBe(false);
    const sample: LowerDomain = 'joe@x.io';
    expect(createFormatTransformFn(sample)('Joe@Example.COM')).toBe('Joe@example.com');
  });

  // Marker coverage: the value-inferred shape must resolve to the same entry as the static one.
  it('the value-inferred form agrees too, on the same entry', () => {
    const sample: TF.EmailAddress = 'joe@example.com';
    const validate = createValidateFn(sample);
    const errors = createGetValidationErrorsFn(sample);
    expect(validate('joe@example.com')).toBe(true);
    expect(errors('not-an-email').length).toBeGreaterThan(0);
    expectAgreement(validate, errors, ['joe@example.com', 'not-an-email', '']);
    expect(getRunTypeId(sample)).toBe(getRunTypeId<TF.EmailAddress>());
  });
});

// The type-level rejection of the pair lives in test/types/typesafety.test.ts (assertionsEmailPresetRoads).
describe('the RFC presets keep their own bounds', () => {
  it('a retuned minLength still applies', () => {
    const validate = createValidateFn<TF.EmailAddress<{minLength: 10}>>();
    const errors = createGetValidationErrorsFn<TF.EmailAddress<{minLength: 10}>>();
    expect(validate('joe@example.com')).toBe(true);
    expect(validate('a@b.co')).toBe(false);
    expectAgreement(validate, errors, ['joe@example.com', 'a@b.co', 'not-an-email']);
  });
});
