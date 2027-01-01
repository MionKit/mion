import {describe, expect, it} from 'vitest';
import {plantAtUndefined, undefinedWireHolds} from './undefinedWire.ts';

describe('undefinedWireHolds', () => {
  it.each([
    ['root null', null, undefined, undefined, true],
    ['root [null]', [null], [null], undefined, true],
    ['root number', 42, undefined, undefined, false],
    ['root empty list', [], undefined, undefined, false],
    ['list null', [1, null], [1, null], [1, undefined], true],
    ['list wrong value', [1, 2], [1, null], [1, undefined], false],
    ['key left out', {b: 1}, {b: 1}, {a: undefined, b: 1}, true],
    ['key wrong value', {a: 1, b: 1}, {b: 1}, {a: undefined, b: 1}, false],
    ['key null', {a: null, b: 1}, {b: 1}, {a: undefined, b: 1}, false],
    ['key null the encoder writes', {a: null}, {a: null}, {a: undefined}, true],
    ['unknown key', {x: 1, b: 1}, {b: 1}, {b: 1}, true],
    ['Set null', [null], [null], new Set([undefined]), true],
    ['Set wrong values read as one', [99, 'bad'], [null], new Set([undefined]), false],
    ['Set equal items', [1, 1, null], [1, null], new Set([1, undefined]), true],
    ['Map value', [['k', 1]], [['k', null]], new Map([['k', undefined]]), false],
    ['key under a Map value', [['k', {a: 1}]], [['k', {}]], new Map([['k', {a: undefined}]]), false],
    ['key under a union tag', [1, {a: 1}], [1, {}], {a: undefined}, false],
  ])('%s', (_name, raw, encoded, restored, holds) => {
    expect(undefinedWireHolds(raw, encoded, restored)).toBe(holds);
  });
});

describe('plantAtUndefined', () => {
  it('sets each undefined place, in a key and in a list', () => {
    expect(plantAtUndefined({list: [null]}, {a: undefined, list: [undefined]})).toEqual([
      {list: [null], a: 42},
      {list: [null], a: {}},
      {list: [null], a: null},
      {list: [42]},
      {list: [{}]},
      {list: [null]},
    ]);
  });
});
