// numberMode holds at any depth, and validate, the errors and parse give one answer for each value.

import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn, getRunTypeId, overrideValidate} from '@mionjs/run-types';
import {array, object, union} from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

interface Item {
  n: number;
}
interface Tree {
  n: number;
  kids: Tree[];
}
type Many = {n: number} | {s: string};
interface Shelf {
  item: Item;
  items: Item[];
  many: Many;
  tree: Tree;
  byName: Map<string, Item>;
}

type Validate = (value: unknown) => boolean;
type Errors = (value: unknown) => unknown[];
type Parse = (value: unknown) => unknown;
interface Trio {
  title: string;
  validate: Validate;
  errors: Errors;
  parses: Parse[];
}

const finite: Shelf = shelf(1, 'item');

/** A shelf of ones with `n` at one place. */
function shelf(n: number, place: string): Shelf {
  const at = (name: string): number => (name === place ? n : 1);
  return {
    item: {n: at('item')},
    items: [{n: 1}, {n: at('items')}],
    many: {n: at('many')},
    tree: {n: 1, kids: [{n: 1, kids: [{n: at('tree'), kids: []}]}]},
    byName: new Map([['a', {n: at('byName')}]]),
  };
}
/** The JSON form that parse reads, not yet a text: a text cannot hold NaN. */
function wire(n: number, place: string): unknown {
  const {item, items, many, tree, byName} = shelf(n, place);
  return {item, items, many, tree, byName: [...byName]};
}
const PLACES = ['item', 'items', 'many', 'tree', 'byName'];

function parses(parse: Parse, value: unknown): boolean {
  try {
    parse(value);
    return true;
  } catch {
    return false;
  }
}

function expectAll(trios: Trio[], n: number, accepted: boolean): void {
  for (const trio of trios) {
    for (const place of PLACES) {
      expect(trio.validate(shelf(n, place)), `${trio.title}: validate ${n} at ${place}`).toBe(accepted);
      expect(trio.errors(shelf(n, place)).length === 0, `${trio.title}: errors ${n} at ${place}`).toBe(accepted);
      // A fresh value for each parse: the mutate strategy may change it.
      trio.parses.forEach((parse, index) => {
        expect(parses(parse, wire(n, place)), `${trio.title}: parse ${index} of ${n} at ${place}`).toBe(accepted);
      });
    }
  }
}

describe('numberMode in nested types', () => {
  it('typeof accepts NaN and Infinity at every place', () => {
    const trios: Trio[] = [
      {
        title: 'static',
        validate: createValidateFn<Shelf>(undefined, {numberMode: 'typeof'}),
        errors: createGetValidationErrorsFn<Shelf>(undefined, {numberMode: 'typeof'}),
        parses: [
          createParseFn<Shelf>(undefined, {numberMode: 'typeof'}),
          createParseFn<Shelf>(undefined, {numberMode: 'typeof', strategy: 'mutate'}),
        ],
      },
      {
        title: 'value-first',
        validate: createValidateFn(finite, {numberMode: 'typeof'}),
        errors: createGetValidationErrorsFn(finite, {numberMode: 'typeof'}),
        parses: [
          createParseFn(finite, {numberMode: 'typeof'}),
          createParseFn(finite, {numberMode: 'typeof', strategy: 'mutate'}),
        ],
      },
    ];
    for (const n of [1, NaN, Infinity]) expectAll(trios, n, true);
    expect(getRunTypeId<Shelf>()).toBe(getRunTypeId(finite));
  });

  it('notNaN refuses NaN and accepts Infinity at every place', () => {
    const trios: Trio[] = [
      {
        title: 'static',
        validate: createValidateFn<Shelf>(undefined, {numberMode: 'notNaN'}),
        errors: createGetValidationErrorsFn<Shelf>(undefined, {numberMode: 'notNaN'}),
        parses: [createParseFn<Shelf>(undefined, {numberMode: 'notNaN'})],
      },
      {
        title: 'value-first',
        validate: createValidateFn(finite, {numberMode: 'notNaN'}),
        errors: createGetValidationErrorsFn(finite, {numberMode: 'notNaN'}),
        parses: [createParseFn(finite, {numberMode: 'notNaN'})],
      },
    ];
    expectAll(trios, Infinity, true);
    expectAll(trios, NaN, false);
  });

  it('a call without the option still refuses both, beside calls that have it', () => {
    const trios: Trio[] = [
      {
        title: 'static',
        validate: createValidateFn<Shelf>(),
        errors: createGetValidationErrorsFn<Shelf>(),
        parses: [createParseFn<Shelf>()],
      },
      {
        title: 'value-first',
        validate: createValidateFn(finite),
        errors: createGetValidationErrorsFn(finite),
        parses: [createParseFn(finite)],
      },
    ];
    expectAll(trios, 1, true);
    for (const n of [NaN, Infinity]) expectAll(trios, n, false);
  });

  it('holds beside the key checks and the cycle check', () => {
    for (const validate of [
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', checkUnknowns: true}),
      createValidateFn(finite, {numberMode: 'typeof', checkUnknowns: true}),
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', checkUnionUnknowns: true}),
      createValidateFn(finite, {numberMode: 'typeof', checkUnionUnknowns: true}),
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', rejectCircularRefs: true}),
      createValidateFn(finite, {numberMode: 'typeof', rejectCircularRefs: true}),
    ]) {
      for (const place of PLACES) expect(validate(shelf(NaN, place)), place).toBe(true);
    }
  });

  it('holds in the compact form', () => {
    const sample: {items: Item[]} = {items: [{n: 1}]};
    for (const parse of [
      createParseFn<{items: Item[]}>(undefined, {numberMode: 'typeof', strategy: 'compact'}),
      createParseFn(sample, {numberMode: 'typeof', strategy: 'compact'}),
    ]) {
      expect(parses(parse, [[[NaN]]])).toBe(true);
      expect(parses(parse, [[['x']]])).toBe(false);
    }
    expect(parses(createParseFn<{items: Item[]}>(undefined, {strategy: 'compact'}), [[[NaN]]])).toBe(false);
  });

  it('holds in a type built from builders', () => {
    const item = object({n: TF.number()});
    const schema = object({items: array(item), many: union([item, object({s: TF.string()})])});
    const validate = createValidateFn(schema, {numberMode: 'typeof'});
    const errors = createGetValidationErrorsFn(schema, {numberMode: 'typeof'});
    expect(validate({items: [{n: NaN}], many: {n: NaN}})).toBe(true);
    expect(errors({items: [{n: NaN}], many: {n: NaN}})).toEqual([]);
    expect(createValidateFn(schema)({items: [{n: NaN}], many: {n: 1}})).toBe(false);
  });
});

type Owned = {readonly __brand: 'numberModeNested'; n: number} | {readonly __brand: 'numberModeNested'; s: string};
interface Owner {
  owned: Owned;
}
overrideValidate<Owned>((value): value is Owned => (value as {n?: number} | null)?.n === 7);

describe('numberMode and a validate override', () => {
  // The generated body would refuse the first (no brand) and accept the second; the override does the opposite.
  const accepted = {n: 7};
  const refused = {__brand: 'numberModeNested', n: 1};
  const sample = {__brand: 'numberModeNested', n: 7} as Owned;
  const holder: Owner = {owned: sample};

  it('runs the override at the root', () => {
    for (const validate of [
      createValidateFn<Owned>(undefined, {numberMode: 'typeof'}),
      createValidateFn(sample, {numberMode: 'typeof'}),
      createValidateFn<Owned>(undefined, {numberMode: 'notNaN'}),
      createValidateFn(sample, {numberMode: 'notNaN'}),
    ]) {
      expect(validate(accepted)).toBe(true);
      expect(validate(refused)).toBe(false);
    }
  });

  it('runs the override inside another type, and the errors agree', () => {
    for (const validate of [
      createValidateFn<Owner>(undefined, {numberMode: 'typeof'}),
      createValidateFn(holder, {numberMode: 'typeof'}),
    ]) {
      expect(validate({owned: accepted})).toBe(true);
      expect(validate({owned: refused})).toBe(false);
    }
    for (const errors of [
      createGetValidationErrorsFn<Owner>(undefined, {numberMode: 'typeof'}),
      createGetValidationErrorsFn(holder, {numberMode: 'typeof'}),
    ]) {
      expect(errors({owned: accepted})).toEqual([]);
      expect(errors({owned: refused})).toHaveLength(1);
    }
  });
});
