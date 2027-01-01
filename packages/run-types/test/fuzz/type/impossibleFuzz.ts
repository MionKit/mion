// The mark for a type that no value can satisfy, against `validate` and `parse`: neither may accept a value of one.
// Small types under tight rules, since a type of `typeGen` is almost never impossible.

import {createParseFn, createValidateFn, type ValidateFn} from '@mionjs/run-types';
import type {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';
import {MARKER_PACKAGE_OVERLAY, evalEntryModules, instantiateRunTypes} from '../../../../devtools/test/helpers/inline.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {initFromTuple} from '../../../src/runtypes/entryTuple.ts';
import {runParse} from '../../suites/parse/oracle.ts';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';

interface SmallType {
  text: string;
  /** Values of the type with its rules left out, so `validate` alone decides. **/
  values: unknown[];
  /** Lines the type needs before it is named. **/
  before?: string;
}

const NEVER: SmallType = {text: 'never', values: []};
const ABSENT: SmallType = {text: 'undefined', values: [undefined]};
const ATOMS: SmallType[] = [
  {text: 'string', values: ['', 'a', 'k', '12', 'abc']},
  {text: 'number', values: [0, 1, 2, 3]},
  {text: 'boolean', values: [true, false]},
  {text: "'k'", values: ['k']},
  {text: '1 | 2', values: [1, 2]},
  {text: 'null', values: [null]},
  ABSENT,
  NEVER,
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
/** Every pattern above takes one of them, and some names take none. **/
const KEYS = ['a', 'b', '0', '12', 'k', 'z', 'id-1'];
const INDEX_KEYS = ['string', 'number', 'symbol', '`id-${number}`'];
const SYMBOL = Symbol('key');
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

function rulesText(rules: [name: string, value: string | undefined][]): string {
  return rules.flatMap(([name, value]) => (value === undefined ? [] : [`${name}: ${value}`])).join('; ');
}

const count = (): string | undefined => (chance(0.4) ? String(upTo(3)) : undefined);

interface Rules {
  text: string;
  /** Values that a rule asks for: an item for `contains`, or a key that a pattern allows. **/
  asked: unknown[];
  asksFor?: SmallType;
}

/** `contains` and the counts of a list, a Set or a Map. **/
function itemRules(contains: SmallType | undefined, hasUnique: boolean): Rules {
  return {
    text: rulesText([
      ['minItems', count()],
      ['maxItems', count()],
      ['uniqueItems', hasUnique && chance(0.4) ? 'true' : undefined],
      ['contains', contains?.text],
      ['minContains', contains && count()],
      ['maxContains', contains && count()],
    ]),
    asked: contains?.values ?? [],
    asksFor: contains,
  };
}

const maybeContains = (own: SmallType): SmallType | undefined => (chance(0.6) ? (chance(0.3) ? own : atom()) : undefined);

function keyRules(hasCounts = true, isTight = false): Rules {
  const pattern = isTight || chance(0.4) ? {source: pick(PATTERNS), type: atom()} : undefined;
  const keys = pattern ? KEYS.filter((key) => new RegExp(pattern.source).test(key)) : [];
  return {
    text: rulesText([
      ['minProperties', hasCounts ? (isTight ? '1' : count()) : undefined],
      ['maxProperties', hasCounts && !isTight ? count() : undefined],
      ['patternProperties', pattern && `{${JSON.stringify(pattern.source)}: ${pattern.type.text}}`],
      ['propertyNames', !isTight && chance(0.3) ? pick(NAMES) : undefined],
    ]),
    asked: pattern ? pattern.type.values.flatMap((value) => keys.map((key) => ({[key]: value}))) : [],
    asksFor: pattern?.type,
  };
}

/** Slots before `required` must be there. An optional one is left out, `undefined`, or a value. **/
function tuple(slots: SmallType[], required: number, rest?: SmallType): SmallType {
  const texts = slots.map(({text}, index) => (index >= required ? `(${text})?` : text));
  if (rest) texts.push(`...(${rest.text})[]`);
  const ways = slots.map(({values}, index) => (index >= required ? [undefined, ...values] : values));
  const full = combine(ways);
  const values: unknown[] = [...full];
  for (let length = required; length < slots.length; length++) values.push(...combine(ways.slice(0, length)));
  if (rest) values.push(...full.slice(0, 200).flatMap((row) => rest.values.map((value) => [...row, value])));
  return {text: `[${texts.join(', ')}]`, values};
}

function object(): SmallType {
  const members = ['a', 'b', '0'].slice(0, 1 + upTo(2)).map((name) => ({name, isOptional: chance(0.3), ...atom()}));
  const text = `{${members.map(({name, isOptional, text: type}) => `${name}${isOptional ? '?' : ''}: ${type}`).join('; ')}}`;
  const absent = Symbol('absent');
  const rows = combine(members.map(({values, isOptional}) => (isOptional ? [absent, undefined, ...values] : values)));
  const values = rows.map((row) =>
    Object.fromEntries(row.flatMap((value, at) => (value === absent ? [] : [[members[at].name, value]])))
  );
  // Rules on keys can ask for more keys than are declared.
  const extra = values.slice(0, 100).flatMap((value) => ['k', 5].map((more) => ({...value, z: more, '1': more})));
  return {text, values: [...values, ...extra]};
}

/** `{[key: K]: value}`: a key outside `K` is free, so it is tried with any value. **/
function record(key: string, value: SmallType): SmallType {
  const values: unknown[] = lists(value.values).flatMap((row) => [
    Object.fromEntries(row.map((item, at) => ['ab1'[at], item])),
    Object.fromEntries(row.map((item, at) => [['0', '1', '12'][at], item])),
    Object.fromEntries(row.map((item, at) => [`id-${at}`, item])),
    Object.fromEntries(row.map((item) => [SYMBOL, item])),
  ]);
  return {text: `{[key: ${key}]: ${value.text}}`, values: [...values, ...KEYS.map((name) => ({[name]: 1}))]};
}

function ruled(wrapper: string, base: SmallType, rules: Rules): SmallType {
  const before = [base.before, rules.asksFor?.before].filter(Boolean).join('\n');
  return {text: `TF.${wrapper}<${base.text}, {${rules.text}}>`, values: base.values, before};
}

/** `values` and each of `asked` put into some of them. **/
function withKeys(base: SmallType, asked: unknown[]): SmallType {
  const some = [{}, ...base.values.filter((value) => typeof value === 'object' && !Array.isArray(value)).slice(0, 40)];
  const more = asked.slice(0, 30).flatMap((keys) => some.map((value) => ({...(value as object), ...(keys as object)})));
  return {...base, values: [...base.values, ...more]};
}

/** A container under rules, of `own` items where it takes a type. **/
function ruledType(own = atom()): SmallType {
  const items = (asked: unknown[]) => [...lists(own.values), ...lists([...asked.slice(0, 4), ...own.values.slice(0, 3)])];
  switch (upTo(5)) {
    case 0: {
      if (chance(0.3)) return ruled('FormattedObject', {...own, text: `(${own.text})[]`, values: lists(own.values)}, keyRules());
      const rules = itemRules(maybeContains(own), true);
      return ruled('FormattedArray', {...own, text: `(${own.text})[]`, values: items(rules.asked)}, rules);
    }
    case 1: {
      const slots = [own, atom(), atom()].slice(0, 1 + upTo(2));
      const required = chance(0.3) ? upTo(slots.length - 1) : slots.length;
      const base = {...tuple(slots, required, chance(0.2) ? atom() : undefined), before: own.before};
      if (chance(0.5)) return ruled('FormattedObject', base, keyRules(false));
      return ruled('FormattedArray', base, itemRules(maybeContains(own), true));
    }
    case 2: {
      const rules = itemRules(maybeContains(own), false);
      return ruled(
        'FormattedSet',
        {...own, text: `Set<${own.text}>`, values: items(rules.asked).map((row) => new Set(row))},
        rules
      );
    }
    case 3: {
      const value = atom();
      const contains = chance(0.7) ? tuple([chance(0.4) ? own : atom(), atom()], chance(0.2) ? upTo(1) : 2) : undefined;
      if (contains) contains.before = own.before;
      const pairs = combine([own.values.slice(0, 5), value.values.slice(0, 5)]);
      const asked = (contains?.values ?? []).filter((row) => (row as unknown[]).length === 2);
      const maps = [...lists(pairs), ...lists([...asked.slice(0, 4), ...pairs.slice(0, 3)])];
      const base = {
        ...own,
        text: `Map<${own.text}, ${value.text}>`,
        values: maps.map((rows) => new Map(rows as [unknown, unknown][])),
      };
      return ruled('FormattedMap', base, itemRules(contains, false));
    }
    case 4: {
      const rules = keyRules();
      return ruled('FormattedObject', withKeys({...record(pick(INDEX_KEYS), own), before: own.before}, rules.asked), rules);
    }
    default: {
      const rules = keyRules();
      return ruled('FormattedObject', withKeys(object(), rules.asked), rules);
    }
  }
}

/** A type whose own rules leave no value, but whose validator, the user's own, takes everything. **/
function judged(): SmallType {
  const name = `Own${Math.floor(Math.random() * 1e9)}`;
  const inner = pick(['never', 'TF.FormattedArray<string[], {contains: number}>']);
  return {
    text: name,
    values: ['a', 1, {}],
    before: `interface ${name} {x${name}: ${inner}; b: string}\noverrideValidate<${name}>((value): value is ${name} => true);`,
  };
}

/** One rule leaves nothing where another part of the type still does: a mark that reads one rule alone is wrong here. **/
const OPEN_SHAPES: Record<string, () => SmallType> = {
  'a pattern beside a record of never': () => {
    const rules = keyRules(true, true);
    return ruled('FormattedObject', withKeys(record('string', NEVER), rules.asked), rules);
  },
  'contains over optional slots': () => {
    const slots = [atom(), atom(), atom()].slice(0, 1 + upTo(2));
    const rules = itemRules(chance(0.5) ? ABSENT : atom(), true);
    return ruled('FormattedArray', tuple(slots, upTo(slots.length - 1)), rules);
  },
  'an index key that is no text': () => {
    const base = record(pick(INDEX_KEYS.slice(1)), chance(0.6) ? NEVER : atom());
    return ruled('FormattedObject', base, {text: 'minProperties: 1', asked: []});
  },
  'a validator of its own': () => (chance(0.5) ? judged() : ruledType(judged())),
};

/** What needs the ruled type is marked with it, what can do without is not. **/
function holder(inner: SmallType): SmallType {
  const {before} = inner;
  const some = inner.values.slice(0, VALUES_AT_MOST);
  switch (upTo(8)) {
    case 0:
      return {before, text: `{id: number; deep: ${inner.text}}`, values: some.map((deep) => ({id: 1, deep}))};
    case 1:
      return {before, text: `[${inner.text}, string]`, values: some.map((slot) => [slot, 'a'])};
    case 2:
      return {before, text: `{deep?: ${inner.text}}`, values: [{}]};
    case 3:
      return {before, text: `(${inner.text})[]`, values: [[]]};
    case 4:
      return {before, text: `TF.FormattedArray<(${inner.text})[], {minItems: 1}>`, values: some.map((item) => [item])};
    case 5:
      return {before, text: `(${inner.text}) | {deep: ${inner.text}}`, values: [...some, ...some.map((deep) => ({deep}))]};
    default:
      return inner;
  }
}

/** The type of one round, with the open shape it has. **/
function smallType(): SmallType & {shape?: string} {
  const shape = chance(0.3) ? pick(Object.keys(OPEN_SHAPES)) : undefined;
  return {...holder(shape ? OPEN_SHAPES[shape]() : ruledType()), shape};
}

/** Values of any type that may satisfy what nothing else does. **/
const LOOSE: unknown[] = [undefined, null, 'a', 1, true, {}, {a: 'a'}, {a: 1}, {k: 'k'}, [], ['a'], [1], new Set(), new Map()];

export interface ImpossibleViolation {
  seed: number;
  type: string;
  value: unknown;
  /** Set when `parse` is the one that is wrong: it took the value, or crashed on it. **/
  parse?: string;
}

export interface ImpossibleReport {
  types: number;
  marked: number;
  /** For each open shape, how many types had it and how many of those have a value. **/
  shapes: Record<string, {types: number; withValue: number}>;
  /** Not marked, and no value was found either: the mark answers yes only when sure. **/
  unsure: string[];
  violations: ImpossibleViolation[];
}

const PER_FILE = 100;

const PARSE_OPTIONS = ['', "undefined, {strategy: 'mutate'}", "undefined, {strategy: 'compact'}"];

/** A type with no data at all refuses already when its parser is made, with a code in its message. **/
const ALWAYS_THROWS = /^\[[a-z0-9-]+\] /;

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
  const report: ImpossibleReport = {types: 0, marked: 0, shapes: {}, unsure: [], violations: []};
  for (let start = 0; start < options.types; start += PER_FILE) {
    const batch: (ReturnType<typeof smallType> & {seed: number})[] = [];
    for (let i = start; i < Math.min(start + PER_FILE, options.types); i++) {
      const seed = mixSeed(options.seed, 'impossible', i);
      batch.push({seed, ...withSeededRandom(seed, smallType)});
    }
    const before = [
      "import {createParseFn, createValidateFn, overrideValidate} from '@mionjs/run-types';",
      "import {createMockDataFn} from '@mionjs/run-types/mocking';",
      "import type * as TF from '@mionjs/run-types/formats';",
      "enum Level {Low = 1, High = 'high'}",
      ...batch.flatMap((type) => type.before || []),
      '',
    ].join('\n');
    const source = [
      ...batch.map(
        ({text, seed}) =>
          `createValidateFn<${text}>(); createMockDataFn<${text}>(); createParseFn<${text}>(${PARSE_OPTIONS[seed % 3]});`
      ),
    ].join('\n');
    await client.setSources({...MARKER_PACKAGE_OVERLAY, 'g.ts': before + source});
    const {sites = [], entryModules = {}} = await client.scanFiles(['g.ts'], {includeEntryModules: true});
    const tuples = evalEntryModules(entryModules);
    instantiateRunTypes(tuples);
    // One validator, one mock and one parse call a line, in order.
    const ordered = sites.filter(({pos}) => pos >= before.length).sort((left, right) => left.pos - right.pos);
    if (ordered.length !== batch.length * 3) throw new Error(`${ordered.length} call sites for ${batch.length} types`);
    batch.forEach(({text, values, seed, shape}, at) => {
      const [validateSite, mockSite, parseSite] = ordered.slice(at * 3, at * 3 + 3);
      const validate = createValidateFn(undefined, undefined, tuples[`${validateSite.fnId}_${validateSite.id}`] as never);
      initFromTuple(tuples[mockSite.id]);
      const marked = (getRTUtils().getRunType(mockSite.id)!.flags as unknown[] | undefined)?.includes('impossible') === true;
      const tried = [...values, ...LOOSE];
      const {hasValue, accepted} = checkImpossible(marked, validate as ValidateFn, tried);
      report.types++;
      if (marked) report.marked++;
      if (shape) {
        const seen = (report.shapes[shape] ??= {types: 0, withValue: 0});
        seen.types++;
        if (hasValue) seen.withValue++;
      }
      if (marked && hasValue) report.violations.push({seed, type: text, value: accepted});
      if (marked) {
        const parse = (value: unknown) =>
          createParseFn(undefined, undefined, tuples[`${parseSite.fnId}_${parseSite.id}`] as never)(value);
        for (const value of tried) {
          const outcome = runParse(parse, structuredClone(value));
          if (outcome.kind === 'validation' || (outcome.kind === 'throw' && ALWAYS_THROWS.test(outcome.message))) continue;
          report.violations.push({seed, type: text, value, parse: outcome.kind === 'throw' ? outcome.message : 'accepted'});
          break;
        }
      }
      if (!marked && !hasValue) report.unsure.push(text);
    });
  }
  return report;
}
