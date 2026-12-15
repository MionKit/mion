import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createJsonDecoderFn, createJsonParseFn} from '@mionjs/run-types';

// No handler: decode builds it with `new Bare()` and its declared props.
export class Bare {
  x = 0;
  y = 0;
}

registerClassSerializer(Bare);

// A constructor that cannot run bare: decode surfaces data-class-constructor-failed.
export class StrictRebuildNeedy {
  x = 0;
  constructor() {
    throw new Error('StrictRebuildNeedy needs arguments');
  }
}

registerClassSerializer(StrictRebuildNeedy);

// Own strict suite: each class adds scriptc dynamic fns program-wide, so these rows stay out of other pins.
describe('scriptc strict class rebuild', () => {
  it('undeclared wire keys never reach a class built without a handler', () => {
    const json = '{"x":3,"y":4,"extra":5,"__proto__":{"polluted":true}}';
    expect(createJsonDecoderFn<Bare>()(json)).toEqual({x: 3, y: 4});
    expect(createJsonParseFn<Bare>()(json)).toEqual({x: 3, y: 4});
  });

  it('a class whose constructor needs arguments fails with data-class-constructor-failed', () => {
    expect(() => createJsonDecoderFn<StrictRebuildNeedy>()('{"x":1}')).toThrow(
      /data-class-constructor-failed.*StrictRebuildNeedy/
    );
    expect(() => createJsonParseFn<StrictRebuildNeedy>()('{"x":1}')).toThrow(/data-class-constructor-failed.*StrictRebuildNeedy/);
  });
});
