// numberMode holds at any depth, and validate, the errors and parse give one answer for each value.

import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createParseFn,
  createValidateFn,
  getRunTypeId,
  type GetValidationErrorsFn,
} from '@mionjs/run-types';
import {array, object, union} from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {runParse} from '../suites/parse/oracle.ts';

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

/** The functions one answer is expected from, in both call shapes. */
interface Fns {
  validate: ((value: unknown) => boolean)[];
  errors: GetValidationErrorsFn[];
  parse: ((value: unknown) => unknown)[];
}

const finite: Shelf = shelf(1, 'item');

/** A shelf of ones with `tested` at one place. */
function shelf(tested: number, place: keyof Shelf): Shelf {
  const at = (name: keyof Shelf): number => (name === place ? tested : 1);
  return {
    item: {n: at('item')},
    items: [{n: 1}, {n: at('items')}],
    many: {n: at('many')},
    tree: {n: 1, kids: [{n: 1, kids: [{n: at('tree'), kids: []}]}]},
    byName: new Map([['a', {n: at('byName')}]]),
  };
}

/** The JSON form, not yet a text: a text cannot hold NaN. A typed object would not work in a binary: mutate writes on it. */
function wire(tested: number, place: keyof Shelf): unknown {
  const {item, items, many, tree, byName} = shelf(tested, place);
  return {item, items, many, tree, byName: [...byName]};
}

const PLACES: (keyof Shelf)[] = ['item', 'items', 'many', 'tree', 'byName'];

function expectAll(fns: Fns, tested: number, accepted: boolean): void {
  for (const place of PLACES) {
    const title = `${tested} at ${place}`;
    for (const validate of fns.validate) expect(validate(shelf(tested, place)), `validate ${title}`).toBe(accepted);
    for (const errors of fns.errors) expect(errors(shelf(tested, place)).length === 0, `errors ${title}`).toBe(accepted);
    for (const parse of fns.parse) {
      expect(runParse(parse, wire(tested, place)).kind, `parse ${title}`).toBe(accepted ? 'ok' : 'validation');
    }
  }
}

const FINE_JSON = {item: '{"n":1}', items: '[]', many: '{"n":1}', tree: '{"n":1,"kids":[]}', byName: '[["a",{"n":1}]]'};
const WRONG_JSON = {
  item: '{"n":"x"}',
  items: '[{"n":"x"}]',
  many: '{"n":"x"}',
  tree: '{"n":1,"kids":[{"n":"x","kids":[]}]}',
  byName: '[["a",{"n":"x"}]]',
};

/** A function missing at run time accepts everything, so each one must refuse something. */
function expectWrongRefused(fns: Fns): void {
  for (const place of PLACES) {
    const json = `{${PLACES.map((name) => `"${name}":${name === place ? WRONG_JSON[name] : FINE_JSON[name]}`).join()}}`;
    const value = JSON.parse(json);
    value.byName = new Map(value.byName);
    for (const validate of fns.validate) expect(validate(value), `validate wrong ${place}`).toBe(false);
    for (const errors of fns.errors) expect(errors(value), `errors wrong ${place}`).toHaveLength(1);
    for (const parse of fns.parse) expect(runParse(parse, JSON.parse(json)).kind, `parse wrong ${place}`).toBe('validation');
  }
}

describe('numberMode in nested types', () => {
  it('typeof accepts NaN and Infinity at every place', () => {
    const fns: Fns = {
      validate: [createValidateFn<Shelf>(undefined, {numberMode: 'typeof'}), createValidateFn(finite, {numberMode: 'typeof'})],
      errors: [
        createGetValidationErrorsFn<Shelf>(undefined, {numberMode: 'typeof'}),
        createGetValidationErrorsFn(finite, {numberMode: 'typeof'}),
      ],
      parse: [
        createParseFn<Shelf>(undefined, {numberMode: 'typeof'}),
        createParseFn(finite, {numberMode: 'typeof'}),
        createParseFn<Shelf>(undefined, {numberMode: 'typeof', strategy: 'mutate'}),
        createParseFn(finite, {numberMode: 'typeof', strategy: 'mutate'}),
      ],
    };
    for (const tested of [1, NaN, Infinity]) expectAll(fns, tested, true);
    expectWrongRefused(fns);
    expect(getRunTypeId<Shelf>()).toBe(getRunTypeId(finite));
  });

  it('notNaN refuses NaN and accepts Infinity at every place', () => {
    const fns: Fns = {
      validate: [createValidateFn<Shelf>(undefined, {numberMode: 'notNaN'}), createValidateFn(finite, {numberMode: 'notNaN'})],
      errors: [
        createGetValidationErrorsFn<Shelf>(undefined, {numberMode: 'notNaN'}),
        createGetValidationErrorsFn(finite, {numberMode: 'notNaN'}),
      ],
      parse: [createParseFn<Shelf>(undefined, {numberMode: 'notNaN'}), createParseFn(finite, {numberMode: 'notNaN'})],
    };
    expectAll(fns, Infinity, true);
    expectAll(fns, NaN, false);
  });

  it('a call without the option still refuses both, beside calls that have it', () => {
    const fns: Fns = {
      validate: [createValidateFn<Shelf>(), createValidateFn(finite)],
      errors: [createGetValidationErrorsFn<Shelf>(), createGetValidationErrorsFn(finite)],
      parse: [createParseFn<Shelf>(), createParseFn(finite)],
    };
    expectAll(fns, 1, true);
    for (const tested of [NaN, Infinity]) expectAll(fns, tested, false);
  });

  it('holds beside the key checks and the cycle check', () => {
    const validate = [
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', checkUnknowns: true}),
      createValidateFn(finite, {numberMode: 'typeof', checkUnknowns: true}),
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', checkUnionUnknowns: true}),
      createValidateFn(finite, {numberMode: 'typeof', checkUnionUnknowns: true}),
      createValidateFn<Shelf>(undefined, {numberMode: 'typeof', rejectCircularRefs: true}),
      createValidateFn(finite, {numberMode: 'typeof', rejectCircularRefs: true}),
    ];
    expectAll({validate, errors: [], parse: []}, NaN, true);
    expectWrongRefused({validate, errors: [], parse: []});
  });

  it('holds in the compact form', () => {
    const sample: {items: Item[]} = {items: [{n: 1}]};
    for (const parse of [
      createParseFn<{items: Item[]}>(undefined, {numberMode: 'typeof', strategy: 'compact'}),
      createParseFn(sample, {numberMode: 'typeof', strategy: 'compact'}),
    ]) {
      expect(runParse(parse, [[[NaN]]]).kind).toBe('ok');
      expect(runParse(parse, [[['x']]]).kind).toBe('validation');
    }
    expect(runParse(createParseFn<{items: Item[]}>(undefined, {strategy: 'compact'}), [[[NaN]]]).kind).toBe('validation');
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
