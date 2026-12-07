import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createParseFn,
  createRestoreFromJsonFn,
  overrideParse,
  SerializationError,
  ValidationError,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {assertParseMatchesOracle, createReferenceParse} from './oracle.ts';

interface CustomParsed {
  raw: string;
}

overrideParse<CustomParsed>((value) => ({raw: String(value)}));

describe('parse phase 0: error classes & rtUtils helpers', () => {
  it('constructs SerializationError with expected and optional cause', () => {
    const err = new SerializationError('number');
    expect(err).toBeInstanceOf(Error);
    expect(err).toBeInstanceOf(SerializationError);
    expect(err.name).toBe('SerializationError');
    expect(err.expected).toBe('number');
    expect(err.message).toContain('number');
    expect(err.cause).toBeUndefined();

    const rootCause = new TypeError('bad wire');
    const withCause = new SerializationError('URL', rootCause);
    expect(withCause.expected).toBe('URL');
    expect(withCause.cause).toBe(rootCause);
  });

  it('constructs ValidationError with optional expected', () => {
    const err = new ValidationError('stringFormat');
    expect(err).toBeInstanceOf(Error);
    expect(err).toBeInstanceOf(ValidationError);
    expect(err.name).toBe('ValidationError');
    expect(err.expected).toBe('stringFormat');
    expect(err.message).toContain('stringFormat');

    const bare = new ValidationError();
    expect(bare.expected).toBeUndefined();
    expect(bare.message).toBe('Validation failed');
  });

  it('exposes serializationError and validationError factories on rtUtils', () => {
    const utl = getRTUtils();
    const ser = utl.serializationError('boolean');
    expect(ser).toBeInstanceOf(SerializationError);
    expect(ser.expected).toBe('boolean');

    const val = utl.validationError('number');
    expect(val).toBeInstanceOf(ValidationError);
    expect(val.expected).toBe('number');

    const bareVal = utl.validationError();
    expect(bareVal).toBeInstanceOf(ValidationError);
    expect(bareVal.expected).toBeUndefined();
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
      // @mion-downgrade-error internal-kind-not-compilable
      const fn = createParseFn<symbol>();
      fn(Symbol('x'));
    }).toThrow();

    const symVal: symbol = Symbol('x');
    expect(() => {
      // @mion-downgrade-error internal-kind-not-compilable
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

  it('routes overrideParse across plain, checkUnknowns, and checkUnionUnknowns variants', () => {
    const parsePlain = createParseFn<CustomParsed>();
    const parseStrict = createParseFn<CustomParsed>(undefined, {checkUnknowns: true});
    const parseUnion = createParseFn<CustomParsed>(undefined, {checkUnionUnknowns: true});
    expect(parsePlain(42)).toEqual({raw: '42'});
    expect(parseStrict(true)).toEqual({raw: 'true'});
    expect(parseUnion('ok')).toEqual({raw: 'ok'});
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
  const getUserErrors = createGetValidationErrorsFn<UserWire>();
  const oracleUser = createReferenceParse<UserWire>(restoreUser, getUserErrors);

  it('returns restored value and leaves input unmutated for valid input', () => {
    const iso = '2026-01-02T03:04:05.000Z';
    const input = {name: 'Alice', age: 30, role: 'admin', createdAt: iso, extra: 'dropped'};
    const result = oracleUser(input);
    expect(result).toEqual({name: 'Alice', age: 30, role: 'admin', createdAt: new Date(iso)});
    expect(input).toEqual({name: 'Alice', age: 30, role: 'admin', createdAt: iso, extra: 'dropped'});
  });

  it('throws SerializationError on wrong wire type or literal mismatch, even after an earlier format error', () => {
    expect(() => oracleUser({name: 123, age: 30, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'})).toThrow(
      SerializationError
    );
    try {
      oracleUser({name: 'Alice', age: 30, role: 'superadmin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected SerializationError');
    } catch (err) {
      expect(err).toBeInstanceOf(SerializationError);
      expect((err as SerializationError).expected).toBe('union');
    }

    try {
      oracleUser({name: 'Al', age: 'bad', role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected SerializationError');
    } catch (err) {
      expect(err).toBeInstanceOf(SerializationError);
      expect((err as SerializationError).expected).toBe('number');
    }
  });

  it('throws ValidationError on format failure, non-finite number, or invalid Date string', () => {
    try {
      oracleUser({name: 'Al', age: 30, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected ValidationError');
    } catch (err) {
      expect(err).toBeInstanceOf(ValidationError);
      expect((err as ValidationError).expected).toBe('string');
    }

    try {
      oracleUser({name: 'Alice', age: Number.NaN, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected ValidationError');
    } catch (err) {
      expect(err).toBeInstanceOf(ValidationError);
      expect((err as ValidationError).expected).toBe('number');
    }

    try {
      oracleUser({name: 'Alice', age: 30, role: 'admin', createdAt: 'not-a-date'});
      expect.unreachable('expected ValidationError');
    } catch (err) {
      expect(err).toBeInstanceOf(ValidationError);
      expect((err as ValidationError).expected).toBe('date');
    }
  });

  it('assertParseMatchesOracle verifies valid, SerializationError, and ValidationError agreement', () => {
    const parseUnknown = createParseFn<unknown>();
    const oracleUnknown = createReferenceParse<unknown>(
      createRestoreFromJsonFn<unknown>(),
      createGetValidationErrorsFn<unknown>()
    );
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

  it('classifies nested URL throws and wire Map/Set invalid Date strings as ValidationError', () => {
    interface NestedWire {
      link: URL;
      dates: Set<Date>;
      byKey: Map<string, Date>;
    }
    const oracleNested = createReferenceParse<NestedWire>(
      createRestoreFromJsonFn<NestedWire>(),
      createGetValidationErrorsFn<NestedWire>()
    );
    const valid = {
      link: 'https://example.com',
      dates: ['2026-01-02T00:00:00.000Z'],
      byKey: [['a', '2026-01-02T00:00:00.000Z']],
    };
    expect(() => oracleNested({...valid, link: 'not-a-url'})).toThrow(ValidationError);
    expect(() => oracleNested({...valid, dates: ['not-a-date']})).toThrow(ValidationError);
    expect(() => oracleNested({...valid, byKey: [['a', 'not-a-date']]})).toThrow(ValidationError);
    expect(() => oracleNested({...valid, dates: [123]})).toThrow(SerializationError);
    expect(() => oracleNested({...valid, byKey: [['a', 123]]})).toThrow(SerializationError);
  });
});
