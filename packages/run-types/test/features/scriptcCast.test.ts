import {describe, expect, it} from 'vitest';
import {createScriptcCastFn, getRunTypeId} from '@mionjs/run-types';
import {object, boolean, optional} from '@mionjs/run-types/builders';
import {number, string} from '@mionjs/run-types/formats';

interface User {
  id: number;
  name: string;
  active?: boolean;
}

interface Profile {
  user: User;
  tags: string[];
  createdAt: Date;
}

const isScriptcBinary = !process.env.VITEST;
const sampleUser: User = {id: 1, name: 'Ada', active: true};
const sampleProfile: Profile = {
  user: sampleUser,
  tags: ['core'],
  createdAt: new Date('2026-05-01T12:00:00.000Z'),
};
const UserSchema = object({
  id: number(),
  name: string(),
  active: optional(boolean()),
});

describe('createScriptcCastFn', () => {
  it('static <T>() clones unknown object and strips extra keys', () => {
    const toUser = createScriptcCastFn<User>();
    const raw: unknown = JSON.parse('{"id":1,"name":"Ada","active":true,"extra":"drop"}');
    const out = toUser(raw);
    expect(out).not.toBe(raw);
    expect(out).toStrictEqual({id: 1, name: 'Ada', active: true});
    expect('extra' in out).toBe(false);
  });

  it('reflection (sample) clones unknown object and strips extra keys', () => {
    const toUser = createScriptcCastFn(sampleUser);
    const raw: unknown = JSON.parse('{"id":2,"name":"Grace","extra":99}');
    const out = toUser(raw);
    expect(out).not.toBe(raw);
    expect(out).toStrictEqual({id: 2, name: 'Grace'});
    expect('extra' in out).toBe(false);
  });

  it('value-first schema clones unknown object and strips extra keys', () => {
    const toUser = createScriptcCastFn(UserSchema);
    const raw: unknown = JSON.parse('{"id":3,"name":"Lin","active":false,"extra":1}');
    const out = toUser(raw);
    expect(out).not.toBe(raw);
    expect(out).toStrictEqual({id: 3, name: 'Lin', active: false});
  });

  it('static and reflection forms resolve to the same runtype id and compiled function', () => {
    expect(getRunTypeId<User>()).toBe(getRunTypeId(sampleUser));
    expect(createScriptcCastFn<User>()).toBe(createScriptcCastFn(sampleUser));
  });

  it('static <T>() deep-clones nested objects, arrays, and Dates', () => {
    const toProfile = createScriptcCastFn<Profile>();
    const createdAt = new Date('2026-05-01T12:00:00.000Z');
    const raw: unknown = {
      user: {id: 1, name: 'Ada', extra: true},
      tags: ['a', 'b'],
      createdAt,
      topExtra: 123,
    };
    const out = toProfile(raw);
    expect(out.user).toStrictEqual({id: 1, name: 'Ada'});
    expect(out.tags).toStrictEqual(['a', 'b']);
    expect(out.createdAt).toBeInstanceOf(Date);
    expect(out.createdAt).not.toBe(createdAt);
    expect(out.createdAt.getTime()).toBe(createdAt.getTime());
    expect('topExtra' in out).toBe(false);
  });

  it('reflection (sample) deep-clones nested objects, arrays, and Dates', () => {
    const toProfile = createScriptcCastFn(sampleProfile);
    const createdAt = new Date('2026-05-01T12:00:00.000Z');
    const raw: unknown = {
      user: {id: 4, name: 'Alan', extra: true},
      tags: ['x'],
      createdAt,
    };
    const out = toProfile(raw);
    expect(out.user).toStrictEqual({id: 4, name: 'Alan'});
    expect(out.tags).toStrictEqual(['x']);
    expect(out.createdAt).not.toBe(createdAt);
    expect(out.createdAt.getTime()).toBe(createdAt.getTime());
  });

  it('handles primitive types', () => {
    const toStr = createScriptcCastFn<string>();
    const sampleStr = 'hello';
    const toStrRefl = createScriptcCastFn(sampleStr);
    expect(toStr('ok' as unknown)).toBe('ok');
    expect(toStrRefl('ok' as unknown)).toBe('ok');
  });

  function expectThrowsTypeError(fn: () => unknown): void {
    let caught: unknown;
    try {
      fn();
    } catch (err) {
      caught = err;
    }
    expect(caught instanceof TypeError).toBe(true);
  }

  it('throws TypeError on null object input', () => {
    const toUser = createScriptcCastFn<User>();
    expectThrowsTypeError(() => toUser(null));
  });

  it('enforces required field types in scriptc (strips without type check in Node)', () => {
    const toUser = createScriptcCastFn<User>();
    const bad: unknown = JSON.parse('{"id":"not-a-number","name":"Ada","extra":1}');
    if (isScriptcBinary) {
      expectThrowsTypeError(() => toUser(bad));
    } else {
      const out = toUser(bad);
      expect('extra' in out).toBe(false);
    }
  });

  it('enforces optional field types in scriptc (strips without type check in Node)', () => {
    const toUser = createScriptcCastFn<User>();
    const badOpt: unknown = JSON.parse('{"id":1,"name":"Ada","active":123}');
    if (isScriptcBinary) {
      expectThrowsTypeError(() => toUser(badOpt));
    } else {
      const out = toUser(badOpt);
      expect(out.id).toBe(1);
    }
  });

  it('enforces nested object and array element types on all-required shapes in scriptc', () => {
    const toProfile = createScriptcCastFn<Profile>();
    const createdAt = new Date('2026-05-01T12:00:00.000Z');
    const badNestedUser: unknown = {user: {id: 'bad', name: 'Ada'}, tags: ['a'], createdAt};
    const badArrayElem: unknown = {user: {id: 1, name: 'Ada'}, tags: [123], createdAt};
    if (isScriptcBinary) {
      expectThrowsTypeError(() => toProfile(badNestedUser));
      expectThrowsTypeError(() => toProfile(badArrayElem));
    } else {
      expect(toProfile(badNestedUser).tags).toStrictEqual(['a']);
      expect(toProfile(badArrayElem).user.id).toBe(1);
    }
  });

  it('enforces object shape when given a primitive in scriptc', () => {
    const toUser = createScriptcCastFn<User>();
    const primitiveInput: unknown = 42;
    if (isScriptcBinary) {
      expectThrowsTypeError(() => toUser(primitiveInput));
    } else {
      expect(toUser(primitiveInput)).toStrictEqual({id: undefined, name: undefined});
    }
  });

  it('enforces primitive return type in scriptc (returns as-is in Node)', () => {
    const toStr = createScriptcCastFn<string>();
    const badPrim: unknown = 42;
    if (isScriptcBinary) {
      expectThrowsTypeError(() => toStr(badPrim));
    } else {
      expect(toStr(badPrim)).toBe(42);
    }
  });
});
