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
  it('constructs SerializationError with path, expected, and reverse-unwind helper', () => {
    const err = new SerializationError(['id'], 'number');
    expect(err).toBeInstanceOf(Error);
    expect(err).toBeInstanceOf(SerializationError);
    expect(err.name).toBe('SerializationError');
    expect(err.path).toEqual(['id']);
    expect(err.expected).toBe('number');
    expect(err.message).toContain('id');
    expect(err.message).toContain('number');

    const unwound = new SerializationError(['leaf'], 'string').pushPath(2).pushPath('items').finalizePath();
    expect(unwound.path).toEqual(['items', 2, 'leaf']);
    expect(unwound.message).toContain('items[2].leaf');

    const segmentOnly = new SerializationError(['items', {key: 0}], 'number');
    expect(segmentOnly.message).toContain('items[0]');
    expect(segmentOnly.message).not.toContain('items.[0]');
  });

  it('constructs ValidationError with RTValidationError list', () => {
    const errors = [{path: ['name'], expected: 'string', format: {name: 'stringFormat', val: 3, formatPath: ['minLength']}}];
    const err = new ValidationError(errors);
    expect(err).toBeInstanceOf(Error);
    expect(err).toBeInstanceOf(ValidationError);
    expect(err.name).toBe('ValidationError');
    expect(err.errors).toEqual(errors);
    expect(err.message).toContain('name');
  });

  it('exposes serializationError and validationError factories on rtUtils', () => {
    const utl = getRTUtils();
    const ser = utl.serializationError(['a', 0], 'boolean');
    expect(ser).toBeInstanceOf(SerializationError);
    expect(ser.path).toEqual(['a', 0]);
    expect(ser.expected).toBe('boolean');

    const val = utl.validationError([{path: ['x'], expected: 'number'}]);
    expect(val).toBeInstanceOf(ValidationError);
    expect(val.errors).toEqual([{path: ['x'], expected: 'number'}]);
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

  it('throws on unsupported concrete kinds in phase 0 (static and reflection)', () => {
    expect(() => {
      // @mion-downgrade-error internal-kind-not-compilable
      const fn = createParseFn<string>();
      fn('hello');
    }).toThrow();

    const strVal: string = 'hello';
    expect(() => {
      // @mion-downgrade-error internal-kind-not-compilable
      const fn = createParseFn(strVal);
      fn('hello');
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
      expect((err as SerializationError).path).toEqual(['role']);
    }

    // Earlier field fails format check (`name: 'Al'`), later field fails wire type (`age: 'bad'`).
    try {
      oracleUser({name: 'Al', age: 'bad', role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected SerializationError');
    } catch (err) {
      expect(err).toBeInstanceOf(SerializationError);
      expect((err as SerializationError).path).toEqual(['age']);
      expect((err as SerializationError).expected).toBe('number');
    }
  });

  it('throws ValidationError on format constraint failure or non-finite number', () => {
    try {
      oracleUser({name: 'Al', age: 30, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected ValidationError');
    } catch (err) {
      expect(err).toBeInstanceOf(ValidationError);
      const valErr = err as ValidationError;
      expect(valErr.errors).toHaveLength(1);
      expect(valErr.errors[0]!.path).toEqual(['name']);
      expect(valErr.errors[0]!.format).toBeDefined();
    }

    try {
      oracleUser({name: 'Alice', age: Number.NaN, role: 'admin', createdAt: '2026-01-02T00:00:00.000Z'});
      expect.unreachable('expected ValidationError');
    } catch (err) {
      expect(err).toBeInstanceOf(ValidationError);
      expect((err as ValidationError).errors[0]!.path).toEqual(['age']);
    }
  });

  it('assertParseMatchesOracle verifies valid, SerializationError, and ValidationError agreement', () => {
    const parseUnknown = createParseFn<unknown>();
    const oracleUnknown = createReferenceParse<unknown>(
      createRestoreFromJsonFn<unknown>(),
      createGetValidationErrorsFn<unknown>()
    );
    assertParseMatchesOracle(parseUnknown, oracleUnknown, {a: 1, nested: ['x']});

    // Self-consistency check on UserWire for all three outcome kinds.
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
});
