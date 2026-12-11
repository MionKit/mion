import {describe, expect, it} from 'vitest';
import {
  createFormatTransformFn,
  createGetValidationErrorsFn,
  createParseFn,
  createPrepareForJsonFn,
  createRestoreFromJsonFn,
  createValidateFn,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

interface Account {
  id: number;
  name: string;
  createdAt: Date;
  balance: bigint;
}

const sampleAccount: Account = {id: 3, name: 'Lin', createdAt: new Date('2026-04-02T08:00:00.000Z'), balance: 120n};
// Built outside the cases: an object literal passed as `unknown` is a dynamic object under scriptc.
const badAccount: unknown = {...sampleAccount, id: 'x'};

// Each factory result is called inline, on both getRunTypeId call shapes: `createX<T>()(v)` and `createX(val)(v)`.
// The strict lane pins this file: one case per factory, so a dynamic inline call adds one finding.
describe('inline factory calls', () => {
  it('createGetValidationErrorsFn', () => {
    expect(createGetValidationErrorsFn<Account>()(sampleAccount).length).toBe(0);
    expect(createGetValidationErrorsFn(sampleAccount)(sampleAccount).length).toBe(0);
    expect(createGetValidationErrorsFn<Account>()(badAccount).length).toBe(1);
    expect(createGetValidationErrorsFn(sampleAccount)(badAccount).length).toBe(1);
  });

  it('createPrepareForJsonFn and createRestoreFromJsonFn', () => {
    const prepared = createPrepareForJsonFn<Account>()(sampleAccount);
    expect(createPrepareForJsonFn(sampleAccount)(sampleAccount)).toStrictEqual(prepared);
    const wire: unknown = JSON.parse(JSON.stringify(prepared));
    expect(createRestoreFromJsonFn<Account>()(wire)).toStrictEqual(sampleAccount);
    expect(createRestoreFromJsonFn(sampleAccount)(JSON.parse(JSON.stringify(prepared)))).toStrictEqual(sampleAccount);
  });

  it('createParseFn', () => {
    const wire = (): unknown => JSON.parse(JSON.stringify(createPrepareForJsonFn<Account>()(sampleAccount)));
    expect(createParseFn<Account>()(wire())).toStrictEqual(sampleAccount);
    expect(createParseFn(sampleAccount)(wire())).toStrictEqual(sampleAccount);
    expect(() => createParseFn<Account>()(badAccount)).toThrow();
  });

  it('createFormatTransformFn', () => {
    expect(createFormatTransformFn<Account>()(sampleAccount)).toStrictEqual(sampleAccount);
    expect(createFormatTransformFn(sampleAccount)(sampleAccount)).toStrictEqual(sampleAccount);
  });

  it('createMockDataFn', () => {
    expect(createValidateFn<Account>()(createMockDataFn<Account>()())).toBe(true);
    expect(createValidateFn(sampleAccount)(createMockDataFn(sampleAccount)())).toBe(true);
  });
});
