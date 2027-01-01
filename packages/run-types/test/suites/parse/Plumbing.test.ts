import {describe, expect, it} from 'vitest';
import {
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  isParseValidationError,
  overrideParse,
  PARSE_VALIDATION_ERROR_PREFIX,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {assertParseMatchesOracle, createReferenceParse, expectOracleRejects, expectThrowsTypeError} from './oracle.ts';

interface CustomParsed {
  raw: string;
}

overrideParse<CustomParsed>((value) => ({raw: String(value)}));

describe('parse phase 0: rtUtils invalid helpers & exports', () => {
  it('exposes invalid and isInvalid on rtUtils with PARSE_VALIDATION_ERROR_PREFIX', () => {
    expect(PARSE_VALIDATION_ERROR_PREFIX).toBe('rt-parse-validation-error');
    const utl = getRTUtils();
    const val = utl.invalid('number');
    expect(val instanceof Error).toBe(true);
    expect(val.message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: expected number`);
    const located = utl.invalid('number', '$.a[0]', 'string');
    expect(located.message).toBe(`${PARSE_VALIDATION_ERROR_PREFIX}: expected number at $.a[0], got string`);
    expect(utl.isInvalid(val)).toBe(true);
    expect(isParseValidationError(val)).toBe(true);

    const bareVal = utl.invalid();
    expect(bareVal instanceof Error).toBe(true);
    expect(bareVal.message).toBe(PARSE_VALIDATION_ERROR_PREFIX);
    expect(utl.isInvalid(bareVal)).toBe(true);
    expect(isParseValidationError(bareVal)).toBe(true);

    expect(utl.isInvalid(new Error('other'))).toBe(false);
    expect(utl.isInvalid(new TypeError('bad url'))).toBe(false);
    expect(utl.isInvalid(PARSE_VALIDATION_ERROR_PREFIX)).toBe(false);
    expect(utl.isInvalid(null)).toBe(false);
    expect(isParseValidationError(new Error('other'))).toBe(false);
    expect(isParseValidationError({message: PARSE_VALIDATION_ERROR_PREFIX})).toBe(false);
  });

  it('atPath moves a parse error under its parent and passes everything else through', () => {
    const utl = getRTUtils();
    const moved = utl.atPath(utl.invalid('number', '$.a', 'string'), '$.list[1]');
    expect(utl.isError(moved) ? moved.message : '').toBe(
      `${PARSE_VALIDATION_ERROR_PREFIX}: expected number at $.list[1].a, got string`
    );
    const others: unknown[] = ['text', 7, null, undefined, new Error('other'), new RangeError('too deep')];
    for (const other of others) expect(utl.atPath(other, '$.list')).toBe(other);
  });
});

describe('parse phase 0: plumbing for any & unknown (paired static and reflection)', () => {
  it('static createParseFn<any>() passes through values', () => {
    const parseAny = createParseFn<any>();
    const sample = {a: 1, b: [true, 'hi']};
    expect(parseAny(sample)).toBe(sample);
    expect(parseAny(null)).toBeNull();
    expect(parseAny(42)).toBe(42);
  });

  it('reflection createParseFn(anyVal) passes through values', () => {
    const anyVal: any = 'seed';
    const parseAny = createParseFn(anyVal);
    const sample = {a: 1, b: [true, 'hi']};
    expect(parseAny(sample)).toBe(sample);
    expect(parseAny(undefined)).toBeUndefined();
  });

  it('static createParseFn<unknown>() passes through values', () => {
    const parseUnknown = createParseFn<unknown>();
    const sample = {nested: [1, 2, 3]};
    expect(parseUnknown(sample)).toBe(sample);
    expect(parseUnknown('hello')).toBe('hello');
  });

  it('reflection createParseFn(unknownVal) passes through values', () => {
    const unknownVal: unknown = 'seed';
    const parseUnknown = createParseFn(unknownVal);
    const sample = {nested: [1, 2, 3]};
    expect(parseUnknown(sample)).toBe(sample);
    expect(parseUnknown(false)).toBe(false);
  });

  it('throws on unsupported non-data kinds (static and reflection)', () => {
    expect(() => {
      // @mion-downgrade-error json-restore-symbol-root
      const fn = createParseFn<symbol>();
      fn(Symbol('x'));
    }).toThrow();

    const symVal: symbol = Symbol('x');
    expect(() => {
      // @mion-downgrade-error json-restore-symbol-root
      const fn = createParseFn(symVal);
      fn(Symbol('x'));
    }).toThrow();
  });

  it('accepts ParseOptions combinations on any/unknown without error', () => {
    const parseStrict = createParseFn<unknown>(undefined, {
      strategy: 'clone',
      checkUnknowns: true,
      numberMode: 'notNaN',
      rejectCircularRefs: true,
    });
    const parseUnionKeys = createParseFn<unknown>(undefined, {
      checkUnionUnknowns: true,
      numberMode: 'typeof',
    });
    expect(parseStrict({ok: true})).toEqual({ok: true});
    expect(parseUnionKeys([1, 2])).toEqual([1, 2]);
  });

  it('routes overrideParse across clone, mutate, compact, and numberMode variants', () => {
    const parsePlain = createParseFn<CustomParsed>();
    const parseStrict = createParseFn<CustomParsed>(undefined, {checkUnknowns: true});
    const parseUnion = createParseFn<CustomParsed>(undefined, {checkUnionUnknowns: true});
    const parseMutate = createParseFn<CustomParsed>(undefined, {strategy: 'mutate'});
    const parseMutateStrict = createParseFn<CustomParsed>(undefined, {strategy: 'mutate', checkUnknowns: true});
    const parseMutateUnion = createParseFn<CustomParsed>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
    const parseCompact = createParseFn<CustomParsed>(undefined, {strategy: 'compact'});
    const parseCompactUnion = createParseFn<CustomParsed>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
    const parseNumberMode = createParseFn<CustomParsed>(undefined, {numberMode: 'typeof'});
    const parseMutateNumberMode = createParseFn<CustomParsed>(undefined, {strategy: 'mutate', numberMode: 'typeof'});
    expect(parsePlain(42)).toEqual({raw: '42'});
    expect(parseStrict(true)).toEqual({raw: 'true'});
    expect(parseUnion('ok')).toEqual({raw: 'ok'});
    expect(parseMutate(7)).toEqual({raw: '7'});
    expect(parseMutateStrict('s')).toEqual({raw: 's'});
    expect(parseMutateUnion(false)).toEqual({raw: 'false'});
    expect(parseCompact(9)).toEqual({raw: '9'});
    expect(parseCompactUnion('c')).toEqual({raw: 'c'});
    expect(parseNumberMode(5)).toEqual({raw: '5'});
    expect(parseMutateNumberMode(6)).toEqual({raw: '6'});
  });
});

describe('parse phase 0: referenceParse oracle & assertParseMatchesOracle', () => {
  interface UserWire {
    name: TF.String<{minLength: 3}>;
    age: number;
    role: 'admin' | 'guest';
    createdAt: Date;
  }

  const restoreUser = createRestoreFromJsonFn<UserWire>();
  const validateUser = createValidateFn<UserWire>();
  const oracleUser = createReferenceParse<UserWire>(restoreUser, validateUser);

  it('returns restored value and leaves input unmutated for valid input', () => {
    const iso = '2026-01-02T03:04:05.000Z';
    const input = {name: 'Alice', age: 30, role: 'admin', createdAt: iso, extra: 'dropped'};
    const result = oracleUser(input);
    expect(result).toEqual({name: 'Alice', age: 30, role: 'admin', createdAt: new Date(iso)});
    expect(input).toEqual({name: 'Alice', age: 30, role: 'admin', createdAt: iso, extra: 'dropped'});
  });

  it('throws parse validation error on wrong wire type, literal mismatch, format failure, non-finite number, or invalid Date', () => {
    expectOracleRejects(oracleUser, {name: 123, age: 30, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
    expectOracleRejects(oracleUser, {name: 'Alice', age: 30, role: 'superadmin', createdAt: '2026-01-02T00:00:00.000Z'});
    expectOracleRejects(oracleUser, {name: 'Al', age: 30, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
    expectOracleRejects(oracleUser, {name: 'Alice', age: Number.NaN, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
    expectOracleRejects(oracleUser, {name: 'Alice', age: 30, role: 'admin', createdAt: 'not-a-date'});
  });

  it('assertParseMatchesOracle verifies valid, parse validation error, and decode throw agreement', () => {
    const parseUnknown = createParseFn<unknown>();
    const oracleUnknown = createReferenceParse<unknown>(createRestoreFromJsonFn<unknown>(), createValidateFn<unknown>());
    assertParseMatchesOracle(parseUnknown, oracleUnknown, {a: 1, nested: ['x']});

    assertParseMatchesOracle(oracleUser, oracleUser, {
      name: 'Alice',
      age: 30,
      role: 'admin',
      createdAt: '2026-01-02T00:00:00.000Z',
    });
    assertParseMatchesOracle(oracleUser, oracleUser, {
      name: 99,
      age: 30,
      role: 'admin',
      createdAt: '2026-01-02T00:00:00.000Z',
    });
    assertParseMatchesOracle(oracleUser, oracleUser, {
      name: 'Al',
      age: 30,
      role: 'admin',
      createdAt: '2026-01-02T00:00:00.000Z',
    });
  });

  it('propagates native URL TypeError and throws parse validation error for invalid Date or wire mismatches', () => {
    interface NestedWire {
      link: URL;
      dates: Set<Date>;
      byKey: Map<string, Date>;
    }
    const oracleNested = createReferenceParse<NestedWire>(createRestoreFromJsonFn<NestedWire>(), createValidateFn<NestedWire>());
    const valid = {
      link: 'https://example.com',
      dates: ['2026-01-02T00:00:00.000Z'],
      byKey: [['a', '2026-01-02T00:00:00.000Z']],
    };
    expectThrowsTypeError(() => oracleNested({...valid, link: 'not-a-url'}));
    expectOracleRejects(oracleNested, {...valid, dates: ['not-a-date']});
    expectOracleRejects(oracleNested, {...valid, byKey: [['a', 'not-a-date']]});
    expectOracleRejects(oracleNested, {...valid, dates: [123]});
    expectOracleRejects(oracleNested, {...valid, byKey: [['a', 123]]});
  });
});
