// Mocks of formats work in an app whose only formats import is type-only, so erased at run time.
// A vitest project of its own, as another file's import would load the formats. Never add a VALUE import of them here.

import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';

interface User {
  id: TF.UUIDv4;
  email?: TF.Email;
  age: TF.Number<{integer: true; min: 0; max: 130}>;
}

const MOCK_ROUNDS = 25;

const SEED_USER: User = {
  id: '3f2f38f5-8b2e-4b0e-9f0a-0d9c2a4b1e77' as TF.UUIDv4,
  email: 'seed@example.com' as TF.Email,
  age: 30 as TF.Number<{integer: true; min: 0; max: 130}>,
};

describe('mocks of formats — sound without a formats value import', () => {
  it('static shape: every createMockDataFn<User>() value passes createValidateFn<User>()', () => {
    const mockUser = createMockDataFn<User>();
    const isUser = createValidateFn<User>();
    for (let round = 0; round < MOCK_ROUNDS; round++) {
      const value = mockUser();
      expect(isUser(value)).toBe(true);
    }
  });

  it('reflection shape: every createMockDataFn(value) mock passes createValidateFn(value)', () => {
    const mockUser = createMockDataFn(SEED_USER);
    const isUser = createValidateFn(SEED_USER);
    for (let round = 0; round < MOCK_ROUNDS; round++) {
      const value = mockUser();
      expect(isUser(value)).toBe(true);
    }
  });

  it('both getRunTypeId shapes resolve the same hash (marker coverage rule)', () => {
    expect(getRunTypeId(SEED_USER)).toBe(getRunTypeId<User>());
  });
});
