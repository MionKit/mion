import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createParseFn,
  createRestoreFromJsonFn,
  getRunTypeId,
  ValidationError,
} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectSerializationError, expectValidationError} from './oracle.ts';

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

describe('parse phase 1: atomic primitives (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: string = 'hello';
    expect(getRunTypeId<string>()).toBe(getRunTypeId(sample));
    expect(createParseFn<string>()).toBe(createParseFn(sample));
  });

  it('string (static)', () => {
    const parse = createParseFn<string>();
    const oracle = createReferenceParse<string>(createRestoreFromJsonFn<string>(), createGetValidationErrorsFn<string>());
    for (const input of ['', 'hello', 'unicode 🚀', 123, true, null, undefined, {}, []]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('string (reflection)', () => {
    const sample: string = 'seed';
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<string>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of ['', 'world', 0, false, null, undefined]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('boolean (static)', () => {
    const parse = createParseFn<boolean>();
    const oracle = createReferenceParse<boolean>(createRestoreFromJsonFn<boolean>(), createGetValidationErrorsFn<boolean>());
    for (const input of [true, false, 'true', 1, 0, null, undefined, {}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('boolean (reflection)', () => {
    const sample: boolean = true;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<boolean>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [true, false, 'false', 0, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('null (static)', () => {
    const parse = createParseFn<null>();
    const oracle = createReferenceParse<null>(createRestoreFromJsonFn<null>(), createGetValidationErrorsFn<null>());
    for (const input of [null, undefined, false, 0, '', {}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('null (reflection)', () => {
    const sample: null = null;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<null>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [null, undefined, 0, 'null']) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('undefined (static)', () => {
    const parse = createParseFn<undefined>();
    const oracle = createReferenceParse<undefined>(
      createRestoreFromJsonFn<undefined>(),
      createGetValidationErrorsFn<undefined>()
    );
    for (const input of [undefined, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    for (const bad of [0, '', false, {}, []]) {
      expectSerializationError(parse, bad, 'undefined');
    }
  });

  it('undefined (reflection)', () => {
    const sample: undefined = undefined;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<undefined>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [undefined, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    for (const bad of [1, 'nope', true]) {
      expectSerializationError(parse, bad, 'undefined');
    }
  });

  it('void (static)', () => {
    const parse = createParseFn<void>();
    const oracle = createReferenceParse<void>(createRestoreFromJsonFn<void>(), createGetValidationErrorsFn<void>());
    for (const input of [undefined, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    for (const bad of [0, '', false, {}]) {
      expectSerializationError(parse, bad, 'void');
    }
  });

  it('void (reflection)', () => {
    const sample: void = undefined;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<void>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [undefined, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    for (const bad of [42, 'x']) {
      expectSerializationError(parse, bad, 'void');
    }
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
    const oracle = createReferenceParse<number>(createRestoreFromJsonFn<number>(), createGetValidationErrorsFn<number>());
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number default isFinite (reflection)', () => {
    const sample: number = 1;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<number>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number numberMode: notNaN (static)', () => {
    const parse = createParseFn<number>(undefined, {numberMode: 'notNaN'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn<number>(),
      createGetValidationErrorsFn<number>(undefined, {numberMode: 'notNaN'})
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
      createGetValidationErrorsFn(sample, {numberMode: 'notNaN'})
    );
    for (const input of inputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('number numberMode: typeof (static)', () => {
    const parse = createParseFn<number>(undefined, {numberMode: 'typeof'});
    const oracle = createReferenceParse<number>(
      createRestoreFromJsonFn<number>(),
      createGetValidationErrorsFn<number>(undefined, {numberMode: 'typeof'})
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
      createGetValidationErrorsFn(sample, {numberMode: 'typeof'})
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
    const oracle = createReferenceParse<bigint>(createRestoreFromJsonFn<bigint>(), createGetValidationErrorsFn<bigint>());
    for (const input of bigintInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'abc', 'bigint');
    expectSerializationError(parse, 42n, 'bigint');
  });

  it('bigint (reflection)', () => {
    const sample: bigint = 1n;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<bigint>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of bigintInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'abc', 'bigint');
    expectSerializationError(parse, 42n, 'bigint');
  });

  it('URL (static)', () => {
    const parse = createParseFn<URL>();
    const oracle = createReferenceParse<URL>(createRestoreFromJsonFn<URL>(), createGetValidationErrorsFn<URL>());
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
      expectValidationError(parse, badStr, 'URL');
    }
    expectSerializationError(parse, 123, 'URL');
  });

  it('URL (reflection)', () => {
    const sample = new URL('https://example.com');
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<URL>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of ['https://example.com/path', 'not a url', 42, false, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'not a url', 'URL');
    expectSerializationError(parse, 42, 'URL');
  });
});

describe('parse phase 1: literals & enums (paired static and reflection)', () => {
  it('string literal (static & reflection)', () => {
    const parseStatic = createParseFn<'admin'>();
    const oracleStatic = createReferenceParse<'admin'>(
      createRestoreFromJsonFn<'admin'>(),
      createGetValidationErrorsFn<'admin'>()
    );
    const sample = 'admin' as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<'admin'>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of ['admin', 'guest', '', 1, null, undefined]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('number literal (static & reflection)', () => {
    const parseStatic = createParseFn<42>();
    const oracleStatic = createReferenceParse<42>(createRestoreFromJsonFn<42>(), createGetValidationErrorsFn<42>());
    const sample = 42 as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<42>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [42, 43, '42', null, true]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('boolean literal (static & reflection)', () => {
    const parseStatic = createParseFn<true>();
    const oracleStatic = createReferenceParse<true>(createRestoreFromJsonFn<true>(), createGetValidationErrorsFn<true>());
    const sample = true as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<true>(createRestoreFromJsonFn(sample), createGetValidationErrorsFn(sample));
    for (const input of [true, false, 'true', 1, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
  });

  it('bigint literal (static & reflection)', () => {
    const parseStatic = createParseFn<9007199254740993n>();
    const oracleStatic = createReferenceParse<9007199254740993n>(
      createRestoreFromJsonFn<9007199254740993n>(),
      createGetValidationErrorsFn<9007199254740993n>()
    );
    const sample = 9007199254740993n as const;
    const parseReflect = createParseFn(sample);
    const oracleReflect = createReferenceParse<9007199254740993n>(
      createRestoreFromJsonFn(sample),
      createGetValidationErrorsFn(sample)
    );
    for (const input of ['9007199254740993', '9007199254740992', 9007199254740993, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
      assertParseMatchesOracle(parseReflect, oracleReflect, input);
    }
    expectValidationError(parseStatic, 'bad', 'literal');
    expectValidationError(parseReflect, 'bad', 'literal');
    expectSerializationError(parseStatic, '9007199254740992', 'literal');
    expectSerializationError(parseReflect, '9007199254740992', 'literal');
  });

  it('string, numeric, and mixed enums (static & reflection)', () => {
    const parseStrStatic = createParseFn<StringRole>();
    const oracleStrStatic = createReferenceParse<StringRole>(
      createRestoreFromJsonFn<StringRole>(),
      createGetValidationErrorsFn<StringRole>()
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
      createGetValidationErrorsFn<NumericStatus>()
    );
    const statusVal: NumericStatus = ((): NumericStatus => NumericStatus.Pending)();
    const parseNumReflect = createParseFn(statusVal);
    for (const input of [0, 1, 2, '0', null]) {
      assertParseMatchesOracle(parseNumStatic, oracleNumStatic, input);
      assertParseMatchesOracle(parseNumReflect, oracleNumStatic, input);
    }

    const parseMixStatic = createParseFn<MixedKind>();
    const oracleMixStatic = createReferenceParse<MixedKind>(
      createRestoreFromJsonFn<MixedKind>(),
      createGetValidationErrorsFn<MixedKind>()
    );
    const mixVal: MixedKind = ((): MixedKind => MixedKind.Label)();
    const parseMixReflect = createParseFn(mixVal);
    for (const input of [0, 'label', 1, 'other', false, null]) {
      assertParseMatchesOracle(parseMixStatic, oracleMixStatic, input);
      assertParseMatchesOracle(parseMixReflect, oracleMixStatic, input);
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
      createGetValidationErrorsFn<BoundedString>()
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
    const oracleEmail = createReferenceParse<TF.Email>(
      createRestoreFromJsonFn<TF.Email>(),
      createGetValidationErrorsFn<TF.Email>()
    );
    const emailSample = 'a@b.com' as TF.Email;
    const parseEmailReflect = createParseFn(emailSample);
    for (const input of ['alice@example.com', 'not-an-email', 42, null]) {
      assertParseMatchesOracle(parseEmail, oracleEmail, input);
      assertParseMatchesOracle(parseEmailReflect, oracleEmail, input);
    }

    const parseUuid = createParseFn<TF.UUID>();
    const oracleUuid = createReferenceParse<TF.UUID>(createRestoreFromJsonFn<TF.UUID>(), createGetValidationErrorsFn<TF.UUID>());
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
      createGetValidationErrorsFn<BoundedNumber>()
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
      createGetValidationErrorsFn<BoundedBigInt>()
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
    const oracleStatic = createReferenceParse<BoundedUrl>(
      createRestoreFromJsonFn<BoundedUrl>(),
      createGetValidationErrorsFn<BoundedUrl>()
    );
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
    expectValidationError(parseStatic, 'not-a-url', 'URL');
    expect(() => parseStatic('https://example.com/too-long-path')).toThrow(ValidationError);
  });
});
