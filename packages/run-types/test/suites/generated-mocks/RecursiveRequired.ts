// Types that need another value of themselves: past `maxMockRecursion` that throws, unless a union takes another arm.

import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {ARMS, LIMITS, likely} from './Recursive.ts';
import {runTypeOf} from '../../util/generatedMockCase.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr};
type Trio = string | number | {items: [Trio, Trio, Trio]};
interface Linked {
  next: Linked | null;
}
interface Endless {
  n: number;
  next: Endless;
}
/** Every arm needs `Ping` or `Pong` again. */
type Ping = {q: Pong} | {r: Ping};
type Pong = {p: Ping} | {q: Pong};
/** Only `North` has an arm that ends, and it is the last one. */
type East = {w: West} | {s: South} | {n: North};
type West = {e: East} | {s: South} | {n: North};
type South = {e: East} | {w: West} | {n: North};
type North = {n: North} | {e: East} | {w: West} | {s: South} | 'end';
type Term = {t: 'id'; n: string} | {t: 'call'; f: Term; a: Term[]} | {t: 'fn'; b: Step} | {t: 'bin'; l: Term; r: Term};
type Step = {t: 'ret'; e: Term} | {t: 'if'; c: Term; a: Step; b?: Step} | {t: 'seq'; s: Step[]} | {t: 'x'; e: Term};
/** The members of `leaf` lead back only through a method, which a mock never follows. */
interface Leaf {
  kind: 1;
  owner(): Branch;
}
interface OtherLeaf {
  kind: 2;
  owner(): Branch;
}
type Branch = {leaf: Leaf | OtherLeaf} | {l: Branch; r: Branch};
/** Both objects of the loop hold the same `next`. */
interface Left {
  next: Left | Right | undefined;
  both?: Left | Right;
}
interface Right {
  next: Left | Right | undefined;
  n: number;
}

const FEW: Partial<MockOptions>[] = LIMITS.map((options) => ({...options, maxRandomItemsLength: 2}));
const SLOT_BAG: Partial<MockOptions>[] = [
  {tupleOptions: [likely, {...likely, maxMockRecursion: 1}]},
  {tupleOptions: [likely, {...likely, unionIndex: 1}]},
];

// Only a class can hold itself from the start in a native build.
class EndlessNode {
  n = 1;
  next: Endless;
  constructor() {
    this.next = this;
  }
}
class PingNode {
  r: Ping;
  constructor() {
    this.r = this;
  }
}

const endless: Endless = new EndlessNode();
const endlessUnions = new PingNode() as Ping;
const expression = {k: 'lit', v: 1} as Expr;
const trio = 'x' as Trio;
const linked = {next: null} as Linked;
const branch = {leaf: {kind: 1, owner: () => branch}} as Branch;
const twoOwners = {next: undefined} as Left;
const syntaxTree = {t: 'id', n: 'x'} as Term;
const lateEnd = {n: 'end'} as East;
const endlessList = [] as Endless[];
const endlessMember = {tag: 'x', end: endless} as {tag: string; end: Endless};
const endlessOptional = {tag: 'x'} as {tag: string; end?: Endless};
const endlessSlot = ['x', {k: 'lit', v: 1}] as [string, Endless | Expr];
const endlessArm = 'end' as {p: Ping} | 'end';

export const RECURSIVE_REQUIRED: Record<string, GeneratedMockCase> = {
  expression: {
    title: 'a union whose arm requires two of itself',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Expr>(), runType: runTypeOf(getRunTypeId<Expr>())}),
    value: () => ({mock: createMockDataFn(expression), runType: runTypeOf(getRunTypeId(expression))}),
    options: [...LIMITS, ...ARMS],
  },
  trio: {
    title: 'a union whose arm requires three of itself in a tuple',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Trio>(), runType: runTypeOf(getRunTypeId<Trio>())}),
    value: () => ({mock: createMockDataFn(trio), runType: runTypeOf(getRunTypeId(trio))}),
    options: LIMITS,
  },
  linked: {
    title: 'a required member that holds the object or null',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Linked>(), runType: runTypeOf(getRunTypeId<Linked>())}),
    value: () => ({mock: createMockDataFn(linked), runType: runTypeOf(getRunTypeId(linked))}),
    options: [...LIMITS, ...ARMS],
  },
  method_in_union: {
    title: 'a union that leads back only through a method',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Branch>(), runType: runTypeOf(getRunTypeId<Branch>())}),
    value: () => ({mock: createMockDataFn(branch), runType: runTypeOf(getRunTypeId(branch))}),
    options: LIMITS,
  },
  two_owners: {
    title: 'members two objects of the loop share',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Left>(), runType: runTypeOf(getRunTypeId<Left>())}),
    value: () => ({mock: createMockDataFn(twoOwners), runType: runTypeOf(getRunTypeId(twoOwners))}),
    options: LIMITS,
  },
  syntax_tree: {
    title: 'a syntax tree of two unions',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Term>(), runType: runTypeOf(getRunTypeId<Term>())}),
    value: () => ({mock: createMockDataFn(syntaxTree), runType: runTypeOf(getRunTypeId(syntaxTree))}),
    options: [...FEW, {maxRandomItemsLength: 2, optionalProbability: 1}],
  },
  late_end: {
    title: 'four unions with one arm that ends',
    kind: 'union',
    static: () => ({mock: createMockDataFn<East>(), runType: runTypeOf(getRunTypeId<East>())}),
    value: () => ({mock: createMockDataFn(lateEnd), runType: runTypeOf(getRunTypeId(lateEnd))}),
    options: LIMITS,
  },
  endless: {
    title: 'an object no finite value fits',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Endless>(), runType: runTypeOf(getRunTypeId<Endless>())}),
    value: () => ({mock: createMockDataFn(endless), runType: runTypeOf(getRunTypeId(endless))}),
    options: LIMITS,
  },
  endless_list: {
    title: 'a list of an object no finite value fits',
    throws: true,
    kind: 'array',
    static: () => ({mock: createMockDataFn<Endless[]>(), runType: runTypeOf(getRunTypeId<Endless[]>())}),
    value: () => ({mock: createMockDataFn(endlessList), runType: runTypeOf(getRunTypeId(endlessList))}),
    options: LIMITS,
  },
  endless_member: {
    title: 'an object that holds one no finite value fits',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{tag: string; end: Endless}>(),
      runType: runTypeOf(getRunTypeId<{tag: string; end: Endless}>()),
    }),
    value: () => ({mock: createMockDataFn(endlessMember), runType: runTypeOf(getRunTypeId(endlessMember))}),
    options: LIMITS,
  },
  endless_optional: {
    title: 'an optional member no finite value fits',
    throws: true,
    kind: 'objectLiteral',
    static: () => ({
      mock: createMockDataFn<{tag: string; end?: Endless}>(),
      runType: runTypeOf(getRunTypeId<{tag: string; end?: Endless}>()),
    }),
    value: () => ({mock: createMockDataFn(endlessOptional), runType: runTypeOf(getRunTypeId(endlessOptional))}),
    options: [{optionalProbability: 0}, {optionalProbability: 1}],
  },
  endless_slot: {
    title: 'a slot with options of its own',
    kind: 'tuple',
    static: () => ({
      mock: createMockDataFn<[string, Endless | Expr]>(),
      runType: runTypeOf(getRunTypeId<[string, Endless | Expr]>()),
    }),
    value: () => ({mock: createMockDataFn(endlessSlot), runType: runTypeOf(getRunTypeId(endlessSlot))}),
    options: [...LIMITS, ...SLOT_BAG],
  },
  endless_unions: {
    title: 'two unions no finite value fits',
    throws: true,
    kind: 'union',
    static: () => ({mock: createMockDataFn<Ping>(), runType: runTypeOf(getRunTypeId<Ping>())}),
    value: () => ({mock: createMockDataFn(endlessUnions), runType: runTypeOf(getRunTypeId(endlessUnions))}),
    options: [...LIMITS, ...ARMS.slice(0, 2)],
  },
  endless_arm: {
    title: 'a union on no loop with an arm no finite value fits',
    kind: 'union',
    static: () => ({mock: createMockDataFn<{p: Ping} | 'end'>(), runType: runTypeOf(getRunTypeId<{p: Ping} | 'end'>())}),
    value: () => ({mock: createMockDataFn(endlessArm), runType: runTypeOf(getRunTypeId(endlessArm))}),
    options: [...LIMITS, {unionIndex: 0}, {unionIndex: 1}],
  },
};
