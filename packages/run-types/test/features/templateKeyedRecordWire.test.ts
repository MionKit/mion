import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
  createValidateFn,
} from '@mionjs/run-types';

// A template-literal key is a string on the wire: the typed output reads it as `string`, validation checks the pattern.
type Ids = Record<`id_${number}`, {n: number}>;
interface Holder {
  name: string;
  ids: Ids;
}

const ids: Ids = {id_1: {n: 1}, id_22: {n: 2}};
const holder: Holder = {name: 'h', ids};

describe('template-literal keyed record wire', () => {
  it('round trips through the JSON encoder and decoder, a key the pattern refuses into a parse error', () => {
    const encode = createJsonEncoderFn<Ids>();
    const decode = createJsonDecoderFn<Ids>();
    const parse = createJsonParseFn<Ids>();
    const json = encode(ids) ?? '';
    expect(json).toBe('{"id_1":{"n":1},"id_22":{"n":2}}');
    expect(decode(json)).toEqual(ids);
    // Plain JS copies the refused key and parse throws; the scriptc target's encoder drops it (data-only-values).
    const badJson = encode({...ids, bad_1: {n: 3}} as Ids) ?? '';
    let outcome = 'refused';
    try {
      outcome = JSON.stringify(parse(badJson));
    } catch {}
    expect(['refused', JSON.stringify(ids)]).toContain(outcome);
  });

  it('round trips nested in an object, value-first', () => {
    const encode = createJsonEncoderFn(holder);
    const decode = createJsonDecoderFn(holder);
    expect(decode(encode(holder) ?? '')).toEqual(holder);
  });

  it('rejects a key the pattern refuses', () => {
    const isIds = createValidateFn<Ids>();
    const parse = createJsonParseFn<Ids>();
    expect(isIds(ids)).toBe(true);
    expect(isIds({id_1: {n: 1}, bad_1: {n: 2}})).toBe(false);
    expect(isIds({id_x: {n: 1}})).toBe(false);
    expect(parse('{"id_1":{"n":1}}')).toEqual({id_1: {n: 1}});
    expect(() => parse('{"bad_1":{"n":1}}')).toThrow();
  });

  it('removes keys the pattern refuses', () => {
    const clean = createRemoveUnknownKeysFn<Holder>();
    const dirty = {name: 'h', ids: {id_1: {n: 1}, bad_1: {n: 2}}, extra: true};
    expect(clean(dirty as Holder)).toEqual({name: 'h', ids: {id_1: {n: 1}}});
  });
});
