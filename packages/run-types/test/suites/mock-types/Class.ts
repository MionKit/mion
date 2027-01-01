import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {LISTS, MEMBERS} from '../../util/mockCase.ts';
import type {MockCase} from '../../util/mockCase.ts';

interface Visit {
  at: Date;
  left?: Date;
}
interface ReadonlySets {
  own: ReadonlySet<string>;
  list: ReadonlySet<Date>[];
  either: ReadonlySet<number> | null;
}
export class ClassMockAccount {
  static table = 'accounts';
  static owner = 'a static with the name of a member';
  readonly id: number = 0;
  owner = '';
  opened: Date = new Date(0);
  nick?: string;
  private secret = 'x';
  protected locked = false;
  get shown(): string {
    return this.owner;
  }
  label(): string {
    return this.owner + this.secret + String(this.locked);
  }
}
class Branch {
  name = '';
  next?: Branch;
}
class ClassMockBox<Item> {
  constructor(public item: Item) {}
}

const date = new Date(0) as Date;
const map = new Map() as Map<string, number>;
const flags = new Map() as Map<boolean, number>;
const noValues = new Map() as Map<string, never>;
const nested = [] as Map<string, Map<number, string[]>>[];
const set = new Set() as Set<string>;
const both = new Set() as Set<boolean>;
const objects = new Set() as Set<{a: number; b?: Date}>;
const readonlyMap = new Map() as ReadonlyMap<string, number>;
const readonlySets = {own: new Set(), list: [], either: null} as ReadonlySets;
const visit = {at: new Date(0)} as Visit;
const dateArm = null as Date | string | null;
const account = new ClassMockAccount();
const accounts = [new ClassMockAccount()];
const branch = new Branch();
const box = new ClassMockBox<number>(1);

const DATES: Partial<MockOptions>[] = [
  {minDate: 1000, maxDate: new Date(2000)},
  {minDate: new Date(5000)},
  {maxDate: 5000},
  // Past the default maximum, now: a drawn Date throws.
  {minDate: 9e12},
];
/** More entries than there are keys: the draws go on until the last try. */
const ENTRIES: Partial<MockOptions>[] = [...LISTS, {arrayLength: 5}];
const LOOPS: Partial<MockOptions>[] = [
  {maxMockRecursion: 1, optionalProbability: 1},
  {maxMockRecursion: 3, optionalProbability: 1},
];

export const CLASS: Record<string, MockCase> = {
  date: {
    title: 'Date',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Date>(), runType: getRunType<Date>()}),
    value: () => ({mock: createMockDataFn(date), runType: getRunType(date)}),
    options: DATES,
  },
  map: {
    title: 'a Map',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Map<string, number>>(), runType: getRunType<Map<string, number>>()}),
    value: () => ({mock: createMockDataFn(map), runType: getRunType(map)}),
    options: LISTS,
  },
  map_of_booleans: {
    title: 'a Map that repeats its keys',
    kind: 'class',
    slow: true,
    static: () => ({mock: createMockDataFn<Map<boolean, number>>(), runType: getRunType<Map<boolean, number>>()}),
    value: () => ({mock: createMockDataFn(flags), runType: getRunType(flags)}),
    options: ENTRIES,
  },
  map_never: {
    title: 'a Map whose values cannot exist',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Map<string, never>>(), runType: getRunType<Map<string, never>>()}),
    value: () => ({mock: createMockDataFn(noValues), runType: getRunType(noValues)}),
    options: LISTS,
  },
  nested_map: {
    title: 'a list of Maps of Maps of lists',
    kind: 'array',
    static: () => ({
      mock: createMockDataFn<Map<string, Map<number, string[]>>[]>(),
      runType: getRunType<Map<string, Map<number, string[]>>[]>(),
    }),
    value: () => ({mock: createMockDataFn(nested), runType: getRunType(nested)}),
    options: LISTS,
  },
  set: {
    title: 'a Set',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Set<string>>(), runType: getRunType<Set<string>>()}),
    value: () => ({mock: createMockDataFn(set), runType: getRunType(set)}),
    options: LISTS,
  },
  set_of_booleans: {
    title: 'a Set that repeats its items',
    kind: 'class',
    slow: true,
    static: () => ({mock: createMockDataFn<Set<boolean>>(), runType: getRunType<Set<boolean>>()}),
    value: () => ({mock: createMockDataFn(both), runType: getRunType(both)}),
    options: ENTRIES,
  },
  set_of_objects: {
    title: 'a Set of objects',
    kind: 'class',
    static: () => ({
      mock: createMockDataFn<Set<{a: number; b?: Date}>>(),
      runType: getRunType<Set<{a: number; b?: Date}>>(),
    }),
    value: () => ({mock: createMockDataFn(objects), runType: getRunType(objects)}),
    options: [...LISTS, ...MEMBERS],
  },
  readonly_map: {
    title: 'a ReadonlyMap',
    kind: 'class',
    static: () => ({
      mock: createMockDataFn<ReadonlyMap<string, number>>(),
      runType: getRunType<ReadonlyMap<string, number>>(),
    }),
    value: () => ({mock: createMockDataFn(readonlyMap), runType: getRunType(readonlyMap)}),
    options: LISTS,
  },
  readonly_set_in_positions: {
    title: 'a ReadonlySet in a property, a list and a union',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<ReadonlySets>(), runType: getRunType<ReadonlySets>()}),
    value: () => ({mock: createMockDataFn(readonlySets), runType: getRunType(readonlySets)}),
    options: [...LISTS, ...MEMBERS],
  },
  dates: {
    title: 'dates in members',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Visit>(), runType: getRunType<Visit>()}),
    value: () => ({mock: createMockDataFn(visit), runType: getRunType(visit)}),
    options: [...DATES, ...MEMBERS],
  },
  date_arm: {
    title: 'a Date arm',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Date | string | null>(), runType: getRunType<Date | string | null>()}),
    value: () => ({mock: createMockDataFn(dateArm), runType: getRunType(dateArm)}),
    options: [...DATES, {unionIndex: 0}, {unionIndex: 1}, {unionIndex: 2}],
  },
  data_class: {
    title: 'a class of data',
    kind: 'class',
    static: () => ({mock: createMockDataFn<ClassMockAccount>(), runType: getRunType<ClassMockAccount>()}),
    value: () => ({mock: createMockDataFn(account), runType: getRunType(account)}),
    options: [...MEMBERS, ...LISTS],
  },
  class_list: {
    title: 'a list of a class',
    kind: 'array',
    static: () => ({mock: createMockDataFn<ClassMockAccount[]>(), runType: getRunType<ClassMockAccount[]>()}),
    value: () => ({mock: createMockDataFn(accounts), runType: getRunType(accounts)}),
    options: LISTS,
  },
  class_loop: {
    title: 'a class that holds itself',
    kind: 'class',
    static: () => ({mock: createMockDataFn<Branch>(), runType: getRunType<Branch>()}),
    value: () => ({mock: createMockDataFn(branch), runType: getRunType(branch)}),
    options: [...LOOPS, ...MEMBERS],
  },
  generic_class: {
    title: 'a generic class',
    kind: 'class',
    static: () => ({mock: createMockDataFn<ClassMockBox<number>>(), runType: getRunType<ClassMockBox<number>>()}),
    value: () => ({mock: createMockDataFn(box), runType: getRunType(box)}),
    options: MEMBERS,
  },
};
