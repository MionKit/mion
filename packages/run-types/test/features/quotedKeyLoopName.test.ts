// A quoted key that spells a generated loop variable (`'q-i0'`) used to be read as a variable the hoisted helper
// needs, so the function passed an undeclared name and threw a ReferenceError on its first call.
// Inline shapes on purpose: a named one (`Map`, `Record`) is its own entry and never hoists.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createRemoveUnknownKeysFn, createValidateFn} from '@mionjs/run-types';

// `i0` is the index of validate's loop over `a`, closed by the time `'q-i0'` is checked.
type ArrayIndexKey = {a: string[]; 'q-i0': bigint[]};
// `k0` is the key of the index-signature loop the helper for `'q-k0'` declares itself.
type OwnLoopKey = {a: string[]; 'q-k0': {[key: string]: {x: bigint}}};

const arrayIndexKey = (): ArrayIndexKey => ({a: ['x'], 'q-i0': [1n]});
const ownLoopKey = (): OwnLoopKey => ({a: ['x'], 'q-k0': {r: {x: 2n}}});

describe('a quoted key that spells a loop variable', () => {
  it('validate', () => {
    const validators = [
      createValidateFn<ArrayIndexKey>(),
      createValidateFn<ArrayIndexKey>(undefined, {checkUnknowns: true}),
      createValidateFn<ArrayIndexKey>(undefined, {checkUnionUnknowns: true}),
    ];
    for (const isValid of validators) {
      expect(isValid(arrayIndexKey())).toBe(true);
      expect(isValid({a: ['x'], 'q-i0': [1]})).toBe(false);
    }
  });

  it('JSON encoder, clone', () => {
    const encode = createJsonEncoderFn<OwnLoopKey>();
    const decode = createJsonDecoderFn<OwnLoopKey>();
    expect(decode(encode(ownLoopKey()) as string)).toEqual(ownLoopKey());
  });

  it('JSON encoder, compact', () => {
    const encode = createJsonEncoderFn<OwnLoopKey>(undefined, {strategy: 'compact'});
    const decode = createJsonDecoderFn<OwnLoopKey>(undefined, {strategy: 'compact'});
    expect(decode(encode(ownLoopKey()) as string)).toEqual(ownLoopKey());
  });

  it('removeUnknownKeys', () => {
    const removers = [
      createRemoveUnknownKeysFn<OwnLoopKey>(),
      createRemoveUnknownKeysFn<OwnLoopKey>(undefined, {sharedValues: 'share'}),
      createRemoveUnknownKeysFn<OwnLoopKey>(undefined, {sharedValues: 'refuse'}),
    ];
    for (const removeUnknownKeys of removers) {
      expect(removeUnknownKeys({...ownLoopKey(), extra: 1} as OwnLoopKey)).toEqual(ownLoopKey());
    }
  });
});
