import {describe, it, expect} from 'vitest';
import {
  createValidateFn,
  createGetValidationErrorsFn,
  type TypedValidateFn,
  type TypedGetValidationErrorsFn,
} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

interface Address {
  city: TF.String<{minLength: 2}>;
  zip: TF.String<{minLength: 5; maxLength: 5}>;
}

interface User {
  email: TF.Email;
  age: TF.Number<{integer: true; min: 0; max: 120}>;
  tags: TF.FormattedArray<TF.String<{minLength: 1}>[], {minItems: 1; maxItems: 5}>;
  address: Address;
  bio?: TF.String<{maxLength: 50}>;
}

interface Item {
  id: TF.UUID;
  qty: TF.Number<{integer: true; min: 1; max: 999}>;
}

interface Order {
  user: User;
  items: Item[];
  note: string | null;
}

const validUser: User = {
  email: 'ada@example.com' as TF.Email,
  age: 36 as User['age'],
  tags: ['dev' as TF.String<{minLength: 1}>] as User['tags'],
  address: {
    city: 'London' as Address['city'],
    zip: '12345' as Address['zip'],
  },
};

const invalidEmailUser: User = {
  email: 'not-an-email' as TF.Email,
  age: 36 as User['age'],
  tags: ['dev' as TF.String<{minLength: 1}>] as User['tags'],
  address: {
    city: 'London' as Address['city'],
    zip: '12345' as Address['zip'],
  },
};

const invalidNestedUser: User = {
  email: 'ada@example.com' as TF.Email,
  age: -5 as User['age'],
  tags: [] as unknown as User['tags'],
  address: {
    city: 'L' as Address['city'],
    zip: '123' as Address['zip'],
  },
};

const validOrder: Order = {
  user: validUser,
  items: [{id: '550e8400-e29b-41d4-a716-446655440000' as TF.UUID, qty: 2 as Item['qty']}],
  note: null,
};

const invalidOrder: Order = {
  user: validUser,
  items: [{id: 'bad-uuid' as TF.UUID, qty: 0 as Item['qty']}],
  note: 'rush',
};

describe('typedInput: true — createValidateFn', () => {
  it('validates metadata on typed structs (static <T> form)', () => {
    const validateUser: TypedValidateFn<User> = createValidateFn<User>(undefined, {typedInput: true});
    expect(validateUser(validUser)).toBe(true);
    expect(validateUser(invalidEmailUser)).toBe(false);
    expect(validateUser(invalidNestedUser)).toBe(false);
  });

  it('validates metadata on typed structs (value-first form)', () => {
    const validateUser: TypedValidateFn<User> = createValidateFn(validUser, {typedInput: true});
    expect(validateUser(validUser)).toBe(true);
    expect(validateUser(invalidEmailUser)).toBe(false);
  });

  it('validates nested named structs and arrays of named structs without boxing', () => {
    const validateOrder = createValidateFn<Order>(undefined, {typedInput: true});
    expect(validateOrder(validOrder)).toBe(true);
    expect(validateOrder(invalidOrder)).toBe(false);
  });

  it('supports builder schema form', () => {
    const schema = RT.object({name: TF.string(), count: TF.number()});
    const validate = createValidateFn(schema, {typedInput: true});
    expect(validate({name: 'ok', count: 1})).toBe(true);
    expect(validate({name: 'ok', count: Number.NaN})).toBe(false);
  });

  it('enforces T at compile time and returns boolean (not a type guard)', () => {
    const validateUser = createValidateFn<User>(undefined, {typedInput: true});
    const ok: boolean = validateUser(validUser);
    expect(ok).toBe(true);
    // typedInput: true rejects values not assignable to User; a type check, so no native build compiles the bad call.
    const _rejectsNumber: number extends Parameters<typeof validateUser>[0] ? false : true = true;
    void _rejectsNumber;
  });
});

describe('typedInput: true — createGetValidationErrorsFn', () => {
  it('reports metadata errors on typed structs (static <T> form)', () => {
    const getErrors: TypedGetValidationErrorsFn<User> = createGetValidationErrorsFn<User>(undefined, {typedInput: true});
    expect(getErrors(validUser)).toEqual([]);
    const emailErrs = getErrors(invalidEmailUser);
    expect(emailErrs.length).toBeGreaterThan(0);
    expect(emailErrs[0]?.path).toEqual(['email']);
    const nestedErrs = getErrors(invalidNestedUser);
    expect(nestedErrs.length).toBeGreaterThanOrEqual(4);
  });

  it('reports metadata errors on typed structs (value-first form)', () => {
    const getErrors = createGetValidationErrorsFn(validUser, {typedInput: true});
    expect(getErrors(validUser)).toEqual([]);
    expect(getErrors(invalidEmailUser)[0]?.path).toEqual(['email']);
  });

  it('reports errors on nested named structs and arrays', () => {
    const getOrderErrors = createGetValidationErrorsFn<Order>(undefined, {typedInput: true});
    expect(getOrderErrors(validOrder)).toEqual([]);
    const errs = getOrderErrors(invalidOrder);
    expect(errs.length).toBe(2);
    expect(errs[0]?.path).toEqual(['items', 0, 'id']);
    expect(errs[1]?.path).toEqual(['items', 0, 'qty']);
  });

  it('enforces T at compile time', () => {
    const getErrors = createGetValidationErrorsFn<User>(undefined, {typedInput: true});
    // typedInput: true rejects values not assignable to User; a type check, so no native build compiles the bad call.
    const _rejectsString: string extends Parameters<typeof getErrors>[0] ? false : true = true;
    void _rejectsString;
  });
});
