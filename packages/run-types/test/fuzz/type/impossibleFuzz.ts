// The mark for a type that no value can satisfy, against `validate`: a marked type must have no value it accepts.
// Small types under tight rules, since a type of `typeGen` is almost never impossible.

import {createValidateFn, type ValidateFn} from '@mionjs/run-types';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';
import {MARKER_PACKAGE_OVERLAY, evalEntryModules, instantiateRunTypes} from '../../../../devtools/test/helpers/inline.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {initFromTuple} from '../../../src/runtypes/entryTuple.ts';
import {isImpossible} from '../../../src/mocking/childMatch.ts';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';

interface SmallType {
  text: string;
  /** Values of the type with its rules left out, so `validate` alone decides. **/
  values: unknown[];
}

const ATOMS: SmallType[] = [
  {text: 'string', values: ['', 'a', 'k', '12', 'abc']},
  {text: 'number', values: [0, 1, 2, 3]},
  {text: 'boolean', values: [true, false]},
  {text: "'k'", values: ['k']},
  {text: '1 | 2', values: [1, 2]},
  {text: 'null', values: [null]},
  {text: 'undefined', values: [undefined]},
  {text: 'never', values: []},
  {text: 'bigint', values: [1n, 2n]},
  {text: 'Date', values: [new Date(1), new Date(2)]},
  {text: '{}', values: ['a', 1, {}, {a: 1}, []]},
  {text: '{a?: string}', values: [{}, {a: 'a'}, {a: undefined}]},
  {text: 'any', values: ['a', 1, null, undefined, true, {}, [], ['a', 1]]},
  {text: 'unknown', values: ['k', 2, null, undefined, false, {a: 'a'}, ['k', 'a']]},
  {text: 'TF.String<{minLength: 2}>', values: ['ab', 'abc', '12']},
  {text: 'TF.Number<{min: 2; max: 1}>', values: []},
  {text: 'Level', values: [1, 'high']},
];
const PATTERNS = ['^a$', '^[ab]', '^0$', '^\\d+$', 'k', '^.$', '^(a|1)$'];
const NAMES = ['string', "'a'", "'0' | 'b'", 'never', 'TF.String<{minLength: 2}>', 'TF.String<{maxLength: 1}>', 'number'];
const VALUES_AT_MOST = 1500;

const chance = (part: number): boolean => Math.random() < part;
const pick = <T>(list: readonly T[]): T => list[Math.floor(Math.random() * list.length)];
const upTo = (most: number): number => Math.floor(Math.random() * (most + 1));

/** Every way to take one value of each list. **/
function combine(lists: unknown[][]): unknown[][] {
  let rows: unknown[][] = [[]];
  for (const list of lists) rows = rows.flatMap((row) => list.map((value) => [...row, value])).slice(0, VALUES_AT_MOST);
  return rows;
}

/** Lists of 0 to 3 of the values. **/
function lists(values: unknown[]): unknown[][] {
  const few = values.slice(0, 7);
  return [[], ...combine([few]), ...combine([few, few]), ...combine([few, few, few])];
}

function atom(): SmallType {
  if (chance(0.7)) return pick(ATOMS);
  const [left, right] = [pick(ATOMS), pick(ATOMS)];
  return {text: `(${left.text}) | (${right.text})`, values: [...left.values, ...right.values]};
}

/** The type of a property. Never `never`: `validate` skips such a property as no data, while no value has it. **/
function member(): SmallType {
  const type = atom();
  return /^[(]?never/.test(type.text) && !type.values.length ? member() : type;
}

function rulesText(rules: [name: string, value: string | undefined][]): string {
  return rules.flatMap(([name, value]) => (value === undefined ? [] : [`${name}: ${value}`])).join('; ');
}

const count = (): string | undefined => (chance(0.4) ? String(upTo(3)) : undefined);
const patterns = (): string | undefined => (chance(0.4) ? `{${JSON.stringify(pick(PATTERNS))}: ${atom().text}}` : undefined);

/** `contains` and the counts of a list, a Set or a Map. **/
function itemRules(own: SmallType, isList: boolean): [string, string | undefined][] {
  const contains = chance(0.6) ? (chance(0.3) ? own.text : atom().text) : undefined;
  return [
    ['minItems', count()],
    ['maxItems', count()],
    ['uniqueItems', isList && chance(0.4) ? 'true' : undefined],
    ['contains', contains],
    ['minContains', contains && count()],
    ['maxContains', contains && count()],
  ];
}

function keyRules(): [string, string | undefined][] {
  return [
    ['minProperties', count()],
    ['maxProperties', count()],
    ['patternProperties', patterns()],
    ['propertyNames', chance(0.3) ? pick(NAMES) : undefined],
  ];
}

function tuple(): SmallType {
  const slots = [atom(), atom(), atom()].slice(0, 1 + upTo(2));
  const optional = chance(0.3) ? '?' : '';
  const rest = chance(0.2) ? atom() : undefined;
  const texts = slots.map(({text}, index) => (index === slots.length - 1 && optional ? `(${text})?` : text));
  if (rest) texts.push(`...(${rest.text})[]`);
  const full = combine(slots.map(({values}) => values));
  const values: unknown[] = [...full];
  if (optional) values.push(...combine(slots.slice(0, -1).map((slot) => slot.values)));
  if (rest) values.push(...full.slice(0, 200).flatMap((row) => rest.values.map((value) => [...row, value])));
  return {text: `[${texts.join(', ')}]`, values};
}

function object(): SmallType {
  const members = ['a', 'b', '0'].slice(0, 1 + upTo(2)).map((name) => ({name, isOptional: chance(0.3), ...member()}));
  const text = `{${members.map(({name, isOptional, text: type}) => `${name}${isOptional ? '?' : ''}: ${type}`).join('; ')}}`;
  const absent = Symbol('absent');
  const rows = combine(members.map(({values, isOptional}) => (isOptional ? [absent, ...values] : values)));
  const values = rows.map((row) =>
    Object.fromEntries(row.flatMap((value, at) => (value === absent ? [] : [[members[at].name, value]])))
  );
  // Rules on keys can ask for more keys than are declared.
  const extra = values.slice(0, 100).flatMap((value) => ['k', 5].map((more) => ({...value, z: more, '1': more})));
  return {text, values: [...values, ...extra]};
}

/** A container under rules. **/
function ruledType(): SmallType {
  const shape = upTo(5);
  const own = atom();
  let base: SmallType;
  let wrapper: string;
  let rules = itemRules(own, true);
  if (shape === 0) {
    base = {text: `(${own.text})[]`, values: lists(own.values)};
    wrapper = 'FormattedArray';
    if (chance(0.3)) {
      wrapper = 'FormattedObject';
      rules = keyRules();
    }
  } else if (shape === 1) {
    base = tuple();
    wrapper = 'FormattedArray';
    if (chance(0.5)) {
      wrapper = 'FormattedObject';
      rules = keyRules().slice(2);
    }
  } else if (shape === 2) {
    base = {text: `Set<${own.text}>`, values: lists(own.values).map((items) => new Set(items))};
    wrapper = 'FormattedSet';
    rules = itemRules(own, false);
  } else if (shape === 3) {
    const value = atom();
    const pairs = combine([own.values.slice(0, 5), value.values.slice(0, 5)]);
    base = {text: `Map<${own.text}, ${value.text}>`, values: lists(pairs).map((rows) => new Map(rows as [unknown, unknown][]))};
    wrapper = 'FormattedMap';
    const contains = chance(0.7) ? `[${chance(0.4) ? own.text : atom().text}, ${atom().text}]` : undefined;
    rules = [...itemRules(own, false).slice(0, 2), ['contains', contains], ['minContains', contains && count()]];
  } else if (shape === 4) {
    const {text, values} = member();
    base = {
      text: `Record<string, ${text}>`,
      values: lists(values).map((row) => Object.fromEntries(row.map((item, at) => ['ab1'[at], item]))),
    };
    wrapper = 'FormattedObject';
    rules = keyRules();
  } else {
    base = object();
    wrapper = 'FormattedObject';
    rules = keyRules();
  }
  return {text: `TF.${wrapper}<${base.text}, {${rulesText(rules)}}>`, values: base.values};
}

/** What needs the ruled type is marked with it, what can do without is not. **/
function holder(inner: SmallType): SmallType {
  const some = inner.values.slice(0, VALUES_AT_MOST);
  switch (upTo(5)) {
    case 0:
      return {text: `{id: number; deep: ${inner.text}}`, values: some.map((deep) => ({id: 1, deep}))};
    case 1:
      return {text: `[${inner.text}, string]`, values: some.map((slot) => [slot, 'a'])};
    case 2:
      return {text: `{deep?: ${inner.text}}`, values: [{}]};
    case 3:
      return {text: `(${inner.text})[]`, values: [[]]};
    default:
      return inner;
  }
}

/** Values of any type that may satisfy what nothing else does. **/
const LOOSE: unknown[] = [undefined, null, 'a', 1, true, {}, {a: 'a'}, {a: 1}, {k: 'k'}, [], ['a'], [1], new Set(), new Map()];

export interface ImpossibleViolation {
  seed: number;
  type: string;
  value: unknown;
}

export interface ImpossibleReport {
  types: number;
  marked: number;
  /** Not marked, and no value was found either: the mark answers yes only when sure. **/
  unsure: string[];
  violations: ImpossibleViolation[];
}

const PER_FILE = 100;

/** A type is marked, or some value of it is accepted; both at once is a violation. **/
export function checkImpossible(
  marked: boolean,
  validate: ValidateFn,
  values: unknown[]
): {hasValue: boolean; accepted?: unknown} {
  const accepted = values.findIndex((value) => validate(value));
  return accepted < 0 ? {hasValue: false} : {hasValue: true, ...(marked ? {accepted: values[accepted]} : {})};
}

export async function runImpossibleFuzz(
  client: ResolverClient,
  options: {seed: number; types: number}
): Promise<ImpossibleReport> {
  const report: ImpossibleReport = {types: 0, marked: 0, unsure: [], violations: []};
  for (let start = 0; start < options.types; start += PER_FILE) {
    const batch: (SmallType & {seed: number})[] = [];
    for (let i = start; i < Math.min(start + PER_FILE, options.types); i++) {
      const seed = mixSeed(options.seed, 'impossible', i);
      batch.push({seed, ...withSeededRandom(seed, () => holder(ruledType()))});
    }
    const source = [
      "import {createValidateFn} from '@mionjs/run-types';",
      "import {createMockDataFn} from '@mionjs/run-types/mocking';",
      "import type * as TF from '@mionjs/run-types/formats';",
      "enum Level {Low = 1, High = 'high'}",
      ...batch.map(({text}) => `createValidateFn<${text}>(); createMockDataFn<${text}>();`),
    ].join('\n');
    await client.setSources({...MARKER_PACKAGE_OVERLAY, 'g.ts': source});
    const {sites = [], entryModules = {}} = await client.scanFiles(['g.ts'], {includeEntryModules: true});
    const tuples = evalEntryModules(entryModules);
    instantiateRunTypes(tuples);
    // One validator and one mock call a line, in order.
    const ordered = [...sites].sort((left, right) => left.pos - right.pos);
    if (ordered.length !== batch.length * 2) throw new Error(`${ordered.length} call sites for ${batch.length} types`);
    batch.forEach(({text, values, seed}, at) => {
      const [validateSite, mockSite] = ordered.slice(at * 2, at * 2 + 2);
      const validate = createValidateFn(undefined, undefined, tuples[`${validateSite.fnId}_${validateSite.id}`] as never);
      initFromTuple(tuples[mockSite.id]);
      const marked = isImpossible(getRTUtils().getRunType(mockSite.id)!);
      const {hasValue, accepted} = checkImpossible(marked, validate as ValidateFn, [...values, ...LOOSE]);
      report.types++;
      if (marked) report.marked++;
      if (marked && hasValue) report.violations.push({seed, type: text, value: accepted});
      if (!marked && !hasValue) report.unsure.push(text);
    });
  }
  return report;
}
