// Built-in generators pass their own validator; the type-first block pins both createMockDataFn call shapes.

import {describe, it, expect} from 'vitest';
import {createValidateFn, type InjectTypeFnArgs, type RunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {GEN} from '@mionjs/run-types/formats';

const DRAWS = 200;

interface Row {
  validate: (value: unknown) => boolean;
  mock: () => string;
  shape: RegExp;
}
function row<T extends string>(_schema: RunType<T>, shape: RegExp, fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): Row {
  return {
    validate: createValidateFn<T>(undefined, undefined, fns?.[0]),
    // Called where it is made: a native build cannot hold a mock function of `T`.
    mock: () => createMockDataFn<T>(undefined, undefined, fns?.[1])() as unknown as string,
    shape,
  };
}

// One schema per built-in, plus the shape each output must have.
const GENERATORS: Record<string, Row> = {
  city: row(TF.string({generator: GEN.city}), /^[A-Z][A-Za-z]*( [A-Za-z]+)*$/),
  companyName: row(TF.string({generator: GEN.companyName}), /^[A-Z][a-z]+( - | and |, | )[A-Z][A-Za-z]+( and [A-Z][a-z]+)?$/),
  country: row(TF.string({generator: GEN.country}), /^[A-Z][a-z]+( [A-Z][a-z]+)*$/),
  email: row(TF.string({generator: GEN.email}), /^[a-z]+_[a-z]+@[a-z]+\.[a-z]+$/),
  firstName: row(TF.string({generator: GEN.firstName}), /^[A-Z][a-z]+$/),
  fullName: row(TF.string({generator: GEN.fullName}), /^[A-Z][a-z]+ [A-Z][a-z]+$/),
  jobTitle: row(TF.string({generator: GEN.jobTitle}), /^[A-Za-z]+( [A-Za-z]+)*$/),
  lastName: row(TF.string({generator: GEN.lastName}), /^[A-Z][a-z]+$/),
  loremIpsum: row(TF.string({generator: GEN.loremIpsum}), /^[A-Z][a-z]*( [a-z]+)*\.$/),
  phoneCountryCode: row(TF.string({generator: GEN.phoneCountryCode}), /^\+[1-9]\d{0,2}$/),
  phoneNumber: row(TF.string({generator: GEN.phoneNumber}), /^\+[1-9]\d{9,12}$/),
  phoneNumberLocal: row(TF.string({generator: GEN.phoneNumberLocal}), /^[1-9]\d{7,10}$/),
  postcode: row(TF.string({generator: GEN.postcode}), /^\d{5}(-\d{4})?$/),
  state: row(TF.string({generator: GEN.state}), /^[A-Z][a-z]+( [A-Z][a-z]+)?$/),
  streetAddress: row(TF.string({generator: GEN.streetAddress}), /^[1-9]\d{0,3} [A-Z][a-z]+ [A-Z][a-z]+$/),
};

describe('mock generators: every built-in', () => {
  for (const [name, {validate, mock, shape}] of Object.entries(GENERATORS)) {
    it(`${name}: every draw validates and has the expected shape`, () => {
      for (let i = 0; i < DRAWS; i++) {
        const value = mock();
        expect(validate(value), value).toBe(true);
        expect(value).toMatch(shape);
      }
    });
  }
});

describe('mock generators: under the format rules', () => {
  const bounded: Record<string, Row> = {
    'fullName within 6..8': row(TF.string({generator: GEN.fullName, minLength: 6, maxLength: 8}), /./),
    'companyName exactly 12': row(TF.string({generator: GEN.companyName, length: 12}), /./),
    'loremIpsum 200..220': row(TF.string({generator: GEN.loremIpsum, minLength: 200, maxLength: 220}), /./),
    'loremIpsum up to 3': row(TF.string({generator: GEN.loremIpsum, maxLength: 3}), /./),
    'postcode exactly 10': row(TF.string({generator: GEN.postcode, length: 10}), /./),
    'phoneNumber exactly 11': row(TF.string({generator: GEN.phoneNumber, length: 11}), /./),
    'streetAddress up to 10': row(TF.string({generator: GEN.streetAddress, maxLength: 10}), /./),
    'firstName lowercase only': row(TF.string({generator: GEN.firstName, transform: {lowercase: true}}), /./),
    'city without spaces': row(TF.string({generator: GEN.city, disallowedChars: {val: ' '}}), /./),
    'Alpha firstName up to 4': row(TF.alpha({generator: GEN.firstName, maxLength: 4}), /./),
  };
  for (const [label, {validate, mock}] of Object.entries(bounded)) {
    it(`${label}: every draw validates`, () => {
      for (let i = 0; i < DRAWS; i++) {
        const value = mock();
        expect(validate(value), value).toBe(true);
      }
    });
  }

  it('a contains child built from a generator', () => {
    const schema = RT.array(TF.string(), {contains: TF.string({generator: GEN.postcode, length: 5}), minContains: 1});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
});

// The mock cuts or pads instead of throwing.
describe('mock generators: out of their natural lengths', () => {
  const fitted: Record<string, Row> = {
    'lastName cut to 1': row(TF.string({generator: GEN.lastName, maxLength: 1}), /^[A-Z]$/),
    'fullName padded to 60..70': row(
      TF.string({generator: GEN.fullName, minLength: 60, maxLength: 70}),
      /^[A-Z][a-z]+( [A-Za-z]+)+$/
    ),
    'Alpha firstName padded without spaces': row(TF.alpha({generator: GEN.firstName, minLength: 30}), /^[A-Za-z]{30,}$/),
    'phoneNumberLocal padded with digits': row(TF.string({generator: GEN.phoneNumberLocal, length: 20}), /^[1-9]\d{19}$/),
    'phoneCountryCode padded to 8': row(TF.string({generator: GEN.phoneCountryCode, length: 8}), /^\+\d{7}$/),
    'postcode in the gap at 7': row(TF.string({generator: GEN.postcode, length: 7}), /^\d{5}[-\d]\d$/),
    'loremIpsum padded to 1000': row(
      TF.string({generator: GEN.loremIpsum, minLength: 1000}),
      /^[A-Z][a-z]*( [a-z]+)*\.( [A-Z].*)?$/
    ),
    'loremIpsum cut to 1': row(TF.string({generator: GEN.loremIpsum, length: 1}), /^[A-Z]$/),
    'email cut to 10, its _ replaced': row(
      TF.string({generator: GEN.email, maxLength: 10, disallowedChars: {val: '_'}}),
      /^[a-z]+[A-Za-z\d ]?[a-z@.]*$/
    ),
    'fullName in capitals only': row(
      TF.string({generator: GEN.fullName, allowedChars: {val: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ '}}),
      /^[A-Z]+ [A-Z]+$/
    ),
    'Alpha fullName, its space replaced': row(TF.alpha({generator: GEN.fullName}), /^[A-Z][a-z]+[A-Za-z][A-Z][a-z]+$/),
    'Numeric phoneNumber, its + replaced': row(TF.numeric({generator: GEN.phoneNumber}), /^\d{11,14}$/),
    'lastName from digits only': row(TF.string({generator: GEN.lastName, allowedChars: {val: '0123456789'}}), /^\d{2,10}$/),
    'streetAddress cut to 7 without spaces': row(
      TF.string({
        generator: GEN.streetAddress,
        maxLength: 7,
        allowedChars: {val: 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'},
      }),
      /^\d[A-Za-z\d]{0,6}$/
    ),
  };
  for (const [label, {validate, mock, shape}] of Object.entries(fitted)) {
    it(`${label}: every draw validates and keeps its kind`, () => {
      for (let i = 0; i < DRAWS; i++) {
        const value = mock();
        expect(validate(value), value).toBe(true);
        expect(value).toMatch(shape);
      }
    });
  }

  it('type-first: a too-short format is cut, both call shapes', () => {
    type Initials = TF.String<{maxLength: 2; generator: 'fullName'}>;
    const validate = createValidateFn<Initials>();
    const sample = 'AB' as Initials;
    for (const mock of [createMockDataFn<Initials>(), createMockDataFn(sample)]) {
      for (let i = 0; i < DRAWS; i++) expect(validate(mock()), 'cut fullName').toBe(true);
    }
  });
});

type User = {
  firstName: TF.String<{maxLength: 120; generator: GEN.firstName}>;
  lastName: TF.String<{maxLength: 120; generator: 'lastName'}>;
  phone?: TF.String<{generator: 'phoneNumber'}>;
};

describe('mock generators: type-first, both call shapes', () => {
  const check = (mock: () => User) => {
    const validate = createValidateFn<User>();
    for (let i = 0; i < DRAWS; i++) {
      const user = mock();
      expect(validate(user)).toBe(true);
      expect(user.firstName).toMatch(/^[A-Z][a-z]+$/);
      expect(user.lastName).toMatch(/^[A-Z][a-z]+$/);
    }
  };

  it('static', () => check(createMockDataFn<User>()));

  it('value', () => {
    const sample = {firstName: 'Ann', lastName: 'Lee'} as User;
    check(createMockDataFn(sample));
  });

  it('firstName and lastName twins keep their own generators', () => {
    const firstNames = new Set<string>(['Aaron', 'Olivia', 'Mei', 'Liam', 'Sofia']);
    const mock = createMockDataFn<User>();
    let lastNameLooksLikeFirst = 0;
    for (let i = 0; i < DRAWS; i++) if (firstNames.has(mock().lastName)) lastNameLooksLikeFirst++;
    expect(lastNameLooksLikeFirst).toBeLessThan(DRAWS / 4);
  });
});

describe('mock generators: the three phone generators agree', () => {
  // One seed draws one country row across all three phone generators.
  it('for the same seed', () => {
    const code = createMockDataFn(TF.string({generator: GEN.phoneCountryCode}));
    const full = createMockDataFn(TF.string({generator: GEN.phoneNumber}));
    const local = createMockDataFn(TF.string({generator: GEN.phoneNumberLocal}));
    for (let seed = 1; seed <= 200; seed++) {
      const options = {mock: {seed}};
      const [countryCode, number, national] = [code(options), full(options), local(options)];
      expect(number.startsWith(countryCode), `${number} vs ${countryCode}`).toBe(true);
      expect(national).toHaveLength(number.length - countryCode.length);
    }
  });
});
