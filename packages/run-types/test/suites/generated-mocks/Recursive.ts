import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {LISTS, runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

interface Tree {
  v: string;
  next?: Tree;
}
interface Fork {
  left?: Fork;
  right?: Fork;
  n: number;
}
interface Folder {
  name: string;
  kids: Folder[];
}
interface Author {
  name: string;
  books: Book[];
}
interface Book {
  title: string;
  author?: Author;
}
interface Red {
  green?: Green;
}
interface Green {
  blue: Blue | null;
}
interface Blue {
  reds: Red[];
}
type Nested = Nested[];
type Json = string | Json[] | {[key: string]: Json};
interface Tagged {
  id: number;
  children: {[key: string]: Tagged};
}
interface Keyed {
  [key: `k-${number}`]: Keyed;
}
type Slots = [string, Slots | null, Slots?];
export type Rest = [number, ...Rest[]];
type RestMiddle = [boolean, ...RestMiddle[], number];
interface WithSlots {
  pair: [WithSlots | undefined, number];
  tags: string[];
}
interface MaybeSelf {
  self: MaybeSelf | undefined;
}
interface Inner {
  box?: {inner: Inner; tags: string[]};
}
interface Shared {
  n: number;
  a?: Shared;
}
interface TwoLoops {
  shared: Shared;
  again?: TwoLoops;
  list: Shared[];
}
/** `tags` is empty at a limit of 1 when a method wrongly counts as a loop. */
interface Cloned {
  clone(): Cloned;
  tags: string[];
  nick?: string;
}
interface Box<Item> {
  tags: string[];
  size?: number;
  take(value: Item): void;
}
/** Its own type is an argument of what it holds, never a value. */
interface Boxed {
  box: Box<Boxed>;
  tags: string[];
}
interface HasCell {
  cell: {
    a0: boolean;
    a1: boolean;
    a2: boolean;
    a3: boolean;
    a4: boolean;
    a5: boolean;
    a6: boolean;
    a7: boolean;
    a8: boolean;
    b0: null;
    b1: null;
    b2: null;
    b3: null;
    b4: null;
    b5: null;
    b6: null;
    b7: null;
    b8: null;
    c0: 1;
    c1: 1;
    c2: 1;
    c3: 1;
    c4: 1;
    c5: 1;
    c6: 1;
    c7: 1;
    c8: 1;
    d0: 'x';
    d1: 'x';
    d2: 'x';
    d3: 'x';
    d4: 'x';
    d5: 'x';
    d6: 'x';
    d7: 'x';
    d8: 'x';
    back?: Grid;
  };
}
/** The cell has no name and is held twice: for its size it gets a function of its own. */
interface Grid {
  left?: HasCell['cell'];
  right?: HasCell['cell'];
}
/** Only the keys are drawn: no value fits. */
interface NoValue {
  [key: `k-${number}`]: {a: never; self: NoValue};
}
interface Base {
  child?: Derived;
  tags: string[];
}
interface Derived extends Base {
  extra: boolean;
}

const tree = {v: 'x'} as Tree;
const fork = {n: 1} as Fork;
const folder = {name: 'x', kids: []} as Folder;
const author = {name: 'x', books: []} as Author;
const book = {title: 'x'} as Book;
const red = {} as Red;
const nested = [] as Nested;
const json = 'x' as Json;
const tagged = {id: 1, children: {}} as Tagged;
const keyed = {} as Keyed;
const slots = ['x', null] as Slots;
export const rest = [1] as Rest;
const restMiddle = [true, 1] as RestMiddle;
const withSlots = {pair: [undefined, 1], tags: []} as WithSlots;
const maybeSelf = {self: undefined} as MaybeSelf;
const inner = {} as Inner;
const twoLoops = {shared: {n: 1}, list: []} as TwoLoops;
const folders = [] as Folder[];
const holder = {tree: {v: 'x'}, tags: []} as {tree: Tree; tags: string[]};
const cloned: Cloned = {clone: () => cloned, tags: ['x']};
const boxed: Boxed = {box: {tags: [], take: () => undefined}, tags: []};
const grid = {} as Grid;
const noValue = {} as NoValue;
const derived = {extra: true, tags: []} as Derived;

export const LIMITS: Partial<MockOptions>[] = [0, -1, 1, 1.5, 2, 3].map((maxMockRecursion) => ({maxMockRecursion}));
const LIKELY: Partial<MockOptions>[] = [
  {optionalProbability: 0.9},
  {optionalProbability: 1},
  {optionalProbability: 1, maxMockRecursion: 2},
];
const FEW_ITEMS = LIMITS.map((options) => ({...options, maxRandomItemsLength: 4}));
const FIXED_LENGTH: Partial<MockOptions>[] = [{arrayLength: 2, maxMockRecursion: 4}, ...LISTS];

const last: MockOptions = {...defaultMockOptions, maxMockRecursion: 1};
export const likely: MockOptions = {...defaultMockOptions, optionalProbability: 1, maxRandomItemsLength: 3, maxMockRecursion: 3};
const SLOT_BAGS: Partial<MockOptions>[] = [
  {tupleOptions: [last, last, last]},
  {tupleOptions: [likely, likely, last]},
  {paramsOptions: [likely, {...likely, maxMockRecursion: 0}]},
  // The bag of the second round sits in the bag of the first.
  {tupleOptions: [likely, {...likely, tupleOptions: [likely, last, last]}, {...last, tupleOptions: [last, likely]}]},
];
export const ARMS: Partial<MockOptions>[] = [0, 1, 2].map((unionIndex) => ({
  unionIndex,
  maxMockRecursion: 3,
  maxRandomItemsLength: 3,
}));

/** Every mock of these is valid, whatever the options. */
export const RECURSIVE: Record<string, GeneratedMockCase> = {
  object: {
    title: 'an object that may hold itself',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Tree>(), runType: runTypeOf(getRunTypeId<Tree>())}),
    value: () => ({mock: createMockDataFn(tree), runType: runTypeOf(getRunTypeId(tree))}),
    options: [
      ...LIMITS,
      ...LIKELY,
      {optionalPropertyProbability: {next: 1}},
      {optionalPropertyProbability: {next: 1}, maxMockRecursion: 3},
    ],
  },
  two_members: {
    title: 'two members that hold the object, each with its own count',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Fork>(), runType: runTypeOf(getRunTypeId<Fork>())}),
    value: () => ({mock: createMockDataFn(fork), runType: runTypeOf(getRunTypeId(fork))}),
    options: [...LIMITS, ...LIKELY, {optionalPropertyProbability: {left: 1, right: 0.5}}],
  },
  list_member: {
    title: 'an object with a list of itself',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Folder>(), runType: runTypeOf(getRunTypeId<Folder>())}),
    value: () => ({mock: createMockDataFn(folder), runType: runTypeOf(getRunTypeId(folder))}),
    options: [...FEW_ITEMS, ...LIMITS.slice(0, 3), ...FIXED_LENGTH],
  },
  pair: {
    title: 'two objects that hold each other',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Author>(), runType: runTypeOf(getRunTypeId<Author>())}),
    value: () => ({mock: createMockDataFn(author), runType: runTypeOf(getRunTypeId(author))}),
    options: [...FEW_ITEMS, ...LIKELY],
  },
  pair_other_end: {
    title: 'two objects that hold each other, from the other end',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Book>(), runType: runTypeOf(getRunTypeId<Book>())}),
    value: () => ({mock: createMockDataFn(book), runType: runTypeOf(getRunTypeId(book))}),
    options: [...FEW_ITEMS, ...LIKELY],
  },
  ring: {
    title: 'three objects in a ring',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Red>(), runType: runTypeOf(getRunTypeId<Red>())}),
    value: () => ({mock: createMockDataFn(red), runType: runTypeOf(getRunTypeId(red))}),
    options: [...FEW_ITEMS, ...LIKELY],
  },
  list: {
    title: 'a list of itself',
    kind: 'array',
    levels: 3,
    static: () => ({mock: createMockDataFn<Nested>(), runType: runTypeOf(getRunTypeId<Nested>())}),
    value: () => ({mock: createMockDataFn(nested), runType: runTypeOf(getRunTypeId(nested))}),
    options: [...FEW_ITEMS, ...LIMITS, ...FIXED_LENGTH],
  },
  json: {
    title: 'a union with a list and a record of itself',
    kind: 'union',
    levels: 3,
    static: () => ({mock: createMockDataFn<Json>(), runType: runTypeOf(getRunTypeId<Json>())}),
    value: () => ({mock: createMockDataFn(json), runType: runTypeOf(getRunTypeId(json))}),
    options: [...FEW_ITEMS, ...ARMS],
  },
  record: {
    title: 'a record of the object that holds it',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Tagged>(), runType: runTypeOf(getRunTypeId<Tagged>())}),
    value: () => ({mock: createMockDataFn(tagged), runType: runTypeOf(getRunTypeId(tagged))}),
    options: FEW_ITEMS,
  },
  template_keys: {
    title: 'template keys over itself',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Keyed>(), runType: runTypeOf(getRunTypeId<Keyed>())}),
    value: () => ({mock: createMockDataFn(keyed), runType: runTypeOf(getRunTypeId(keyed))}),
    options: FEW_ITEMS,
  },
  tuple: {
    title: 'a tuple with itself or null, and an optional slot',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Slots>(), runType: runTypeOf(getRunTypeId<Slots>())}),
    value: () => ({mock: createMockDataFn(slots), runType: runTypeOf(getRunTypeId(slots))}),
    options: [...LIMITS.slice(0, 5), ...LIKELY.slice(0, 1), ...SLOT_BAGS, {unionIndex: 1, maxMockRecursion: 3}],
  },
  rest: {
    title: 'a rest of itself',
    kind: 'tuple',
    levels: 3,
    static: () => ({mock: createMockDataFn<Rest>(), runType: runTypeOf(getRunTypeId<Rest>())}),
    value: () => ({mock: createMockDataFn(rest), runType: runTypeOf(getRunTypeId(rest))}),
    options: [...FEW_ITEMS, ...SLOT_BAGS],
  },
  rest_middle: {
    title: 'a rest of itself before a last item',
    kind: 'tuple',
    levels: 3,
    static: () => ({mock: createMockDataFn<RestMiddle>(), runType: runTypeOf(getRunTypeId<RestMiddle>())}),
    value: () => ({mock: createMockDataFn(restMiddle), runType: runTypeOf(getRunTypeId(restMiddle))}),
    options: FEW_ITEMS,
  },
  unnamed: {
    title: 'an unnamed object on the loop',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Inner>(), runType: runTypeOf(getRunTypeId<Inner>())}),
    value: () => ({mock: createMockDataFn(inner), runType: runTypeOf(getRunTypeId(inner))}),
    options: [...LIMITS, ...LIKELY],
  },
  two_loops: {
    title: 'two loops that share a type',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<TwoLoops>(), runType: runTypeOf(getRunTypeId<TwoLoops>())}),
    value: () => ({mock: createMockDataFn(twoLoops), runType: runTypeOf(getRunTypeId(twoLoops))}),
    options: [...FEW_ITEMS, ...LIKELY],
  },
  parent_list: {
    title: 'a list of a type that loops',
    kind: 'array',
    levels: 3,
    static: () => ({mock: createMockDataFn<Folder[]>(), runType: runTypeOf(getRunTypeId<Folder[]>())}),
    value: () => ({mock: createMockDataFn(folders), runType: runTypeOf(getRunTypeId(folders))}),
    options: FEW_ITEMS,
  },
  parent_object: {
    title: 'an object that holds a type that loops',
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{tree: Tree; tags: string[]}>(),
      runType: runTypeOf(getRunTypeId<{tree: Tree; tags: string[]}>()),
    }),
    value: () => ({mock: createMockDataFn(holder), runType: runTypeOf(getRunTypeId(holder))}),
    options: [...LIMITS, ...LIKELY],
  },
  large_unnamed: {
    title: 'a large unnamed object on the loop, held twice',
    kind: 'objectLiteral',
    levels: 3,
    static: () => ({mock: createMockDataFn<Grid>(), runType: runTypeOf(getRunTypeId<Grid>())}),
    value: () => ({mock: createMockDataFn(grid), runType: runTypeOf(getRunTypeId(grid))}),
    options: LIMITS,
  },
  no_value: {
    title: 'template keys over a value that can never exist',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<NoValue>(), runType: runTypeOf(getRunTypeId<NoValue>())}),
    value: () => ({mock: createMockDataFn(noValue), runType: runTypeOf(getRunTypeId(noValue))}),
    options: FEW_ITEMS,
  },
  method: {
    title: 'a method that returns the object is no loop',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Cloned>(), runType: runTypeOf(getRunTypeId<Cloned>())}),
    value: () => ({mock: createMockDataFn(cloned), runType: runTypeOf(getRunTypeId(cloned))}),
    options: LIMITS,
  },
  type_argument: {
    title: 'a type argument is no loop',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Boxed>(), runType: runTypeOf(getRunTypeId<Boxed>())}),
    value: () => ({mock: createMockDataFn(boxed), runType: runTypeOf(getRunTypeId(boxed))}),
    options: LIMITS,
  },
  parent_interface: {
    title: 'a loop through a parent interface',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Derived>(), runType: runTypeOf(getRunTypeId<Derived>())}),
    value: () => ({mock: createMockDataFn(derived), runType: runTypeOf(getRunTypeId(derived))}),
    options: [...LIMITS, ...LIKELY],
  },
  slot_or_undefined: {
    title: 'a slot that holds the object or undefined',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<WithSlots>(), runType: runTypeOf(getRunTypeId<WithSlots>())}),
    value: () => ({mock: createMockDataFn(withSlots), runType: runTypeOf(getRunTypeId(withSlots))}),
    options: [...LIMITS, ...SLOT_BAGS.slice(0, 2), {unionIndex: 1, maxMockRecursion: 2}],
  },
  required_or_undefined: {
    title: 'a required member that holds the object or undefined',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<MaybeSelf>(), runType: runTypeOf(getRunTypeId<MaybeSelf>())}),
    value: () => ({mock: createMockDataFn(maybeSelf), runType: runTypeOf(getRunTypeId(maybeSelf))}),
    options: [...LIMITS, {unionIndex: 1}, {unionIndex: 1, maxMockRecursion: 2}],
  },
};
