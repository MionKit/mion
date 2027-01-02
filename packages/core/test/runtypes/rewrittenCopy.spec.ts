/* ########
 * 2027 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect} from 'vitest';
import {copyData, rewrittenCopy} from '../../src/runtypes/rewrittenCopy.ts';
import type {ParamsJitFunctions} from '../../src/types/general.types.ts';

describe('copyData', () => {
  it('copies everything that holds data, and shares no part of it', () => {
    const value = {list: [{a: 1}], map: new Map([['k', {b: 2}]]), set: new Set([[3]])};
    const copy = copyData(value);
    expect(copy).toEqual(value);
    expect(copy.list).not.toBe(value.list);
    expect(copy.list[0]).not.toBe(value.list[0]);
    expect(copy.map.get('k')).not.toBe(value.map.get('k'));
    expect([...copy.set][0]).not.toBe([...value.set][0]);
  });

  it('shares a value with no data of its own to rewrite', () => {
    const shared = [new Date(0), new URL('http://a.b'), new Uint8Array([1]), () => 1];
    copyData(shared).forEach((item, index) => expect(item).toBe(shared[index]));
  });

  it('copies a frozen value, and keeps the class of an object', () => {
    class User {
      constructor(public name: string) {}
      greet = () => this.name;
    }
    const copy = copyData(Object.freeze(new User('Ada')) as User);
    expect(copy).toBeInstanceOf(User);
    copy.name = 'Bob';
    expect(copy.name).toBe('Bob');
  });

  it('copies what an accessor reads, so a write never reaches the original', () => {
    class Account {
      id = 1;
      #email = ' A@B.CO ';
      get email() {
        return this.#email;
      }
      set email(value) {
        this.#email = value;
      }
      get label() {
        return `<${this.email}>`;
      }
    }
    class Hidden {
      #email = ' A@B.CO ';
      get email() {
        return this.#email;
      }
      set email(value) {
        this.#email = value;
      }
    }
    for (const original of [new Account(), new (class extends Account {})(), new Hidden()]) {
      const copy = copyData(original);
      expect(copy.email).toBe(' A@B.CO ');
      copy.email = 'a@b.co';
      expect(copy.email).toBe('a@b.co');
      expect(original.email).toBe(' A@B.CO ');
      expect(Object.keys(copy)).toEqual(Object.keys(original));
    }
    expect(copyData(new Account()).label).toBe('< A@B.CO >');
  });

  it('copies a key named __proto__ as data', () => {
    const copy = copyData(JSON.parse('{"__proto__": {"evil": true}}'));
    expect(Object.getPrototypeOf(copy)).toBe(Object.prototype);
    expect(Object.keys(copy)).toEqual(['__proto__']);
  });
});

describe('rewrittenCopy', () => {
  it('returns the same array when the type rewrites nothing', () => {
    const params = [{a: 'A'}];
    expect(rewrittenCopy(params, {} as ParamsJitFunctions)).toBe(params);
  });

  it('rewrites the copy and leaves the params alone', () => {
    const lowercase = (params: {a: string}[]) => {
      params[0].a = params[0].a.toLowerCase();
      return params;
    };
    const params = [{a: 'A'}];
    expect(rewrittenCopy(params, {formatTransform: {fn: lowercase}} as unknown as ParamsJitFunctions)).toEqual([{a: 'a'}]);
    expect(params).toEqual([{a: 'A'}]);
  });
});
