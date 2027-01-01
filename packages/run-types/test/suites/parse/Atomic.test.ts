import {describe, expect, it} from 'vitest';
import {createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectThrowsTypeError, expectValidationError} from './oracle.ts';

enum StringRole {
  Admin = 'admin',
  Guest = 'guest',
}

enum NumericStatus {
  Pending = 0,
  Active = 1,
}

enum MixedKind {
  Zero = 0,
  Label = 'label',
}

type Brand = {readonly __brand: 'x'};

describe('parse phase 1: atomic primitives (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: string = 'hello';
    expect(getRunTypeId<string>()).toBe(getRunTypeId(sample));
    expect(createParseFn<string>()).toBe(createParseFn(sample));
  });

  it('string (static)', () => {
    const parse = createParseFn<string>();
    const oracle = createReferenceParse<string>(createRestoreFromJsonFn<string>(), createValidateFn<string>());
    for (const input of ['', 'hello', 'unicode 🚀', 123, true, null, undefined, {}, []]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('string (reflection)', () => {
    const sample: string = 'seed';
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<string>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['', 'world', 0, false, null, undefined]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('boolean (static)', () => {
    const parse = createParseFn<boolean>();
    const oracle = createReferenceParse<boolean>(createRestoreFromJsonFn<boolean>(), createValidateFn<boolean>());
    for (const input of [true, false, 'true', 1, 0, null, undefined, {}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('boolean (reflection)', () => {
    const sample = true as boolean;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<boolean>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [true, false, 'false', 0, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('null (static)', () => {
    const parse = createParseFn<null>();
    const oracle = createReferenceParse<null>(createRestoreFromJsonFn<null>(), createValidateFn<null>());
    for (const input of [null, undefined, false, 0, '', {}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('null (reflection)', () => {
    const sample: null = null;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<null>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [null, undefined, 0, 'null']) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('undefined (static)', () => {
    const parse = createParseFn<undefined>();
    const oracle = createReferenceParse<undefined>(createRestoreFromJsonFn<undefined>(), createValidateFn<undefined>());
    for (const input of [undefined, null, [null]]) assertParseMatchesOracle(parse, oracle, input);
    // The decoder reads anything as `undefined`; parse refuses what the encoder never writes.
    for (const input of [0, '', false, {}, [], [1], [null, null]]) expectValidationError(parse, input, 'undefined');
  });

  it('undefined (reflection)', () => {
    const sample: undefined = undefined;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<undefined>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [undefined, null, [null]]) assertParseMatchesOracle(parse, oracle, input);
    // The decoder reads anything as `undefined`; parse refuses what the encoder never writes.
    for (const input of [1, 'nope', true]) expectValidationError(parse, input, 'undefined');
  });

  it('void (static)', () => {
    const parse = createParseFn<void>();
    const oracle = createReferenceParse<void>(createRestoreFromJsonFn<void>(), createValidateFn<void>());
    for (const input of [undefined, null, [null]]) assertParseMatchesOracle(parse, oracle, input);
    // The decoder reads anything as `undefined`; parse refuses what the encoder never writes.
    for (const input of [0, '', false, {}]) expectValidationError(parse, input, 'void');
  });

  it('void (reflection)', () => {
    const sample: void = undefined;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<void>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [undefined, null, [null]]) assertParseMatchesOracle(parse, oracle, input);
    // The decoder reads anything as `undefined`; parse refuses what the encoder never writes.
    for (const input of [42, 'x']) expectValidationError(parse, input, 'void');
  });
});

describe('parse phase 1: number & numberMode variants (paired static and reflection)', () => {
  const inputs: unknown[] = [
    0,
    -0,
    42,
    3.14,
    Number.NaN,
    Number.POSITIVE_INFINITY,
    Number.NEGATIVE_INFINITY,
    '42',
    true,
    null,
    undefined,
  ];

  it('number default isFinite (static)', () => {
    const parse = createParseFn<number>();
    const oracle = createReferenceParse<number>(createRestoreFromJsonFn<number>(), createValidateFn<number>());
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number default isFinite (reflection)', () => {
    const sample: number = 1;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<number>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('refuses every non-finite value as a number (static and reflection)', () => {
    const sample: number = 1;
    for (const parse of [createParseFn<number>(), createParseFn(sample)]) {
      for (const input of ['x', '42', Number.NaN, Number.POSITIVE_INFINITY, null]) {
        expectValidationError(parse, input, 'number');
      }
    }
  });

  it('number numberMode: notNaN (static)', () => {
    const parse = createParseFn<number>(undefined, {numberMode: 'notNaN'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn<number>(),
      createValidateFn<number>(undefined, {numberMode: 'notNaN'})
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number numberMode: notNaN (reflection)', () => {
    const sample: number = 1;
    const parse = createParseFn(sample, {numberMode: 'notNaN'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn(sample),
      createValidateFn(sample, {numberMode: 'notNaN'})
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number numberMode: typeof (static)', () => {
    const parse = createParseFn<number>(undefined, {numberMode: 'typeof'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn<number>(),
      createValidateFn<number>(undefined, {numberMode: 'typeof'})
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number numberMode: typeof (reflection)', () => {
    const sample: number = 1;
    const parse = createParseFn(sample, {numberMode: 'typeof'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn(sample),
      createValidateFn(sample, {numberMode: 'typeof'})
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });
});

describe('parse phase 1: bigint & URL wire-converted leaves (paired static and reflection)', () => {
  const bigintInputs: unknown[] = ['0', '42', '-9007199254740993', '', ' 42', '0x10', '12.3', 'abc', 42, null, undefined];

  it('bigint (static)', () => {
    const parse = createParseFn<bigint>();
    const oracle = createReferenceParse<bigint>(createRestoreFromJsonFn<bigint>(), createValidateFn<bigint>());
    for (const input of bigintInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'abc', 'bigint');
    expectValidationError(parse, 42n, 'string');
  });

  it('bigint (reflection)', () => {
    const sample: bigint = 1n;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<bigint>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of bigintInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'abc', 'bigint');
    expectValidationError(parse, 42n, 'string');
  });

  it('URL (static)', () => {
    const parse = createParseFn<URL>();
    const oracle = createReferenceParse<URL>(createRestoreFromJsonFn<URL>(), createValidateFn<URL>());
    for (const input of [
      'https://example.com/a?b=1',
      'http://localhost:3000',
      '',
      'not-a-url',
      '://missing',
      123,
      null,
      undefined,
      {},
    ]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    for (const badStr of ['', 'not-a-url', '://missing']) {
      expectThrowsTypeError(() => parse(badStr));
    }
    expectValidationError(parse, 123, 'string');
  });

  it('URL (reflection)', () => {
    const sample = new URL('https://example.com');
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<URL>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['https://example.com/path', 'not a url', 42, false, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectThrowsTypeError(() => parse('not a url'));
    expectValidationError(parse, 42, 'string');
  });
});

describe('parse phase 1: literals & enums (paired static and reflection)', () => {
  it('string literal (static & reflection)', () => {
    const parseStatic = createParseFn<'admin'>();
    const oracleStatic = createReferenceParse<'admin'>(createRestoreFromJsonFn<'admin'>(), createValidateFn<'admin'>());
    const sample = 'admin' as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<'admin'>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['admin', 'guest', '', 1, null, undefined]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('number literal (static & reflection)', () => {
    const parseStatic = createParseFn<42>();
    const oracleStatic = createReferenceParse<42>(createRestoreFromJsonFn<42>(), createValidateFn<42>());
    const sample = 42 as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<42>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [42, 43, '42', null, true]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('boolean literal (static & reflection)', () => {
    const parseStatic = createParseFn<true>();
    const oracleStatic = createReferenceParse<true>(createRestoreFromJsonFn<true>(), createValidateFn<true>());
    const sample = true as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<true>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [true, false, 'true', 1, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('bigint literal (static & reflection)', () => {
    const parseStatic = createParseFn<9007199254740993n>();
    const oracleStatic = createReferenceParse<9007199254740993n>(
      createRestoreFromJsonFn<9007199254740993n>(),
      createValidateFn<9007199254740993n>()
    );
    const sample = 9007199254740993n as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<9007199254740993n>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['9007199254740993', '9007199254740992', 9007199254740993, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
    expectValidationError(parseStatic, 'bad', 'literal');
    expectValidationError(parseReflect, 'bad', 'literal');
    expectValidationError(parseStatic, '9007199254740992', 'literal');
    expectValidationError(parseReflect, '9007199254740992', 'literal');
  });

  it('string, numeric, and mixed enums (static & reflection)', () => {
    const parseStrStatic = createParseFn<StringRole>();
    const oracleStrStatic = createReferenceParse<StringRole>(
      createRestoreFromJsonFn<StringRole>(),
      createValidateFn<StringRole>()
    );
    const roleVal: StringRole = ((): StringRole => StringRole.Admin)();
    const parseStrReflect = createParseFn(roleVal);
    for (const input of ['admin', 'guest', 'other', 0, null]) {
      assertParseMatchesOracle(parseStrStatic, oracleStrStatic, input);
      assertParseMatchesOracle(parseStrReflect, oracleStrStatic, input);
    }

    const parseNumStatic = createParseFn<NumericStatus>();
    const oracleNumStatic = createReferenceParse<NumericStatus>(
      createRestoreFromJsonFn<NumericStatus>(),
      createValidateFn<NumericStatus>()
    );
    const statusVal: NumericStatus = ((): NumericStatus => NumericStatus.Pending)();
    const parseNumReflect = createParseFn(statusVal);
    for (const input of [0, 1, 2, '0', null]) {
      assertParseMatchesOracle(parseNumStatic, oracleNumStatic, input);
      assertParseMatchesOracle(parseNumReflect, oracleNumStatic, input);
    }

    const parseMixStatic = createParseFn<MixedKind>();
    const oracleMixStatic = createReferenceParse<MixedKind>(createRestoreFromJsonFn<MixedKind>(), createValidateFn<MixedKind>());
    const mixVal: MixedKind = ((): MixedKind => MixedKind.Label)();
    const parseMixReflect = createParseFn(mixVal);
    for (const input of [0, 'label', 1, 'other', false, null]) {
      assertParseMatchesOracle(parseMixStatic, oracleMixStatic, input);
      assertParseMatchesOracle(parseMixReflect, oracleMixStatic, input);
    }
  });

  it('a branded enum takes the member values, not the member names (static & reflection)', () => {
    // `NumericStatus.Active & Brand` and `1 & Brand` share one id, so the first one built also answers for the other.
    type LowNumber = (1 | 2) & Brand;
    const role = StringRole.Admin as StringRole & Brand;
    const status = NumericStatus.Pending as NumericStatus & Brand;
    const mixed = MixedKind.Zero as MixedKind & Brand;
    const low = 1 as LowNumber;
    const forms: {parsers: ((input: unknown) => unknown)[]; good: (string | number)[]; bad: (string | number)[]}[] = [
      {
        parsers: [createParseFn<StringRole & Brand>(), createParseFn(role)],
        good: ['admin', 'guest'],
        bad: ['StringRole.Admin', 'Admin', 0],
      },
      {
        parsers: [createParseFn<NumericStatus & Brand>(), createParseFn(status)],
        good: [0, 1],
        bad: ['NumericStatus.Pending', 'Pending', 2, '0'],
      },
      {
        parsers: [createParseFn<MixedKind & Brand>(), createParseFn(mixed)],
        good: [0, 'label'],
        bad: ['MixedKind.Zero', 'Zero', 1],
      },
      {parsers: [createParseFn<LowNumber>(), createParseFn(low)], good: [1, 2], bad: ['NumericStatus.Active', 0]},
    ];
    for (const {parsers, good, bad} of forms) {
      for (const parse of parsers) {
        for (const input of good) expect(parse(input)).toBe(input);
        for (const input of bad) expectValidationError(parse, input);
      }
    }
    for (const isStatus of [createValidateFn<NumericStatus & Brand>(), createValidateFn(status)]) {
      expect(isStatus(0)).toBe(true);
      expect(isStatus('NumericStatus.Pending')).toBe(false);
    }
  });
});

describe('parse phase 1: atomic TypeFormat checks (paired static and reflection)', () => {
  type BoundedString = TF.String<{minLength: 3; maxLength: 6}>;
  type BoundedNumber = TF.Number<{min: 0; max: 100}>;
  type BoundedBigInt = TF.BigInt<{min: 10n; max: 100n}>;
  type BoundedUrl = TF.UrlHttp<{maxLength: 25}>;

  it('string format (static & reflection)', () => {
    const parseStatic = createParseFn<BoundedString>();
    const oracleStatic = createReferenceParse<BoundedString>(
      createRestoreFromJsonFn<BoundedString>(),
      createValidateFn<BoundedString>()
    );
    const sample = 'abcd' as BoundedString;
    const parseReflect = createParseFn(sample);
    for (const input of ['abc', 'abcdef', 'ab', 'abcdefg', 123, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
  });

  it('email & uuid formats (static & reflection)', () => {
    const parseEmail = createParseFn<TF.Email>();
    const oracleEmail = createReferenceParse<TF.Email>(createRestoreFromJsonFn<TF.Email>(), createValidateFn<TF.Email>());
    const emailSample = 'a@b.com' as TF.Email;
    const parseEmailReflect = createParseFn(emailSample);
    for (const input of ['alice@example.com', 'not-an-email', 42, null]) {
      assertParseMatchesOracle(parseEmail, oracleEmail, input);
      assertParseMatchesOracle(parseEmailReflect, oracleEmail, input);
    }

    const parseUuid = createParseFn<TF.UUID>();
    const oracleUuid = createReferenceParse<TF.UUID>(createRestoreFromJsonFn<TF.UUID>(), createValidateFn<TF.UUID>());
    const uuidSample = '550e8400-e29b-41d4-a716-446655440000' as TF.UUID;
    const parseUuidReflect = createParseFn(uuidSample);
    for (const input of ['550e8400-e29b-41d4-a716-446655440000', 'not-a-uuid', 0]) {
      assertParseMatchesOracle(parseUuid, oracleUuid, input);
      assertParseMatchesOracle(parseUuidReflect, oracleUuid, input);
    }
  });

  it('number format (static & reflection)', () => {
    const parseStatic = createParseFn<BoundedNumber>();
    const oracleStatic = createReferenceParse<BoundedNumber>(
      createRestoreFromJsonFn<BoundedNumber>(),
      createValidateFn<BoundedNumber>()
    );
    const sample = 50 as BoundedNumber;
    const parseReflect = createParseFn(sample);
    for (const input of [0, 50, 100, -1, 101, Number.NaN, Number.POSITIVE_INFINITY, '50', null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
  });

  it('bigint format (static & reflection)', () => {
    const parseStatic = createParseFn<BoundedBigInt>();
    const oracleStatic = createReferenceParse<BoundedBigInt>(
      createRestoreFromJsonFn<BoundedBigInt>(),
      createValidateFn<BoundedBigInt>()
    );
    const sample = 50n as BoundedBigInt;
    const parseReflect = createParseFn(sample);
    for (const input of ['10', '50', '100', '9', '101', 'bad', 50, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
  });

  it('URL format (static & reflection)', () => {
    const parseStatic = createParseFn<BoundedUrl>();
    const oracleStatic = createReferenceParse<BoundedUrl>(createRestoreFromJsonFn<BoundedUrl>(), createValidateFn<BoundedUrl>());
    const sample = new URL('https://example.com') as BoundedUrl;
    const parseReflect = createParseFn(sample);
    for (const input of [
      'https://example.com',
      'https://example.com/too-long-path',
      'ftp://example.com',
      'not-a-url',
      123,
      null,
    ]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleStatic, input);
    }
    expectThrowsTypeError(() => parseStatic('not-a-url'));
    expectValidationError(parseStatic, 'https://example.com/too-long-path');
  });
});
