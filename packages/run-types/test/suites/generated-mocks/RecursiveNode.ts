// Apart from Recursive.ts: past the limit a native build throws where Node gives `undefined`, and a bag there cannot lack the limit.

import {getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {ARMS, LIMITS, SLOT_BAGS, likely} from './Recursive.ts';
import {runTypeOf} from '../../util/generatedMockCase.ts';
import type {Rest, Slots} from './Recursive.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr};
interface Linked {
  next: Linked | null;
}
interface Endless {
  n: number;
  next: Endless;
}

const expr = {k: 'lit', v: 1} as Expr;
const linked = {next: null} as Linked;
const endless = {n: 1} as Endless;
const slots = ['x', null] as Slots;
const rest = [1] as Rest;

const {maxMockRecursion: _limit, ...noLimit} = {...defaultMockOptions, maxRandomItemsLength: 1};
const unlimited = noLimit as MockOptions;

export const RECURSIVE_NODE: Record<string, GeneratedMockCase> = {
  expression: {
    title: 'a union whose arm requires two of itself',
    kind: 'union',
    static: () => ({mock: createMockDataFn<Expr>(), runType: runTypeOf(getRunTypeId<Expr>())}),
    value: () => ({mock: createMockDataFn(expr), runType: runTypeOf(getRunTypeId(expr))}),
    options: [...LIMITS, ...ARMS],
  },
  linked: {
    title: 'a required member that holds the object or null',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Linked>(), runType: runTypeOf(getRunTypeId<Linked>())}),
    value: () => ({mock: createMockDataFn(linked), runType: runTypeOf(getRunTypeId(linked))}),
    options: [...LIMITS, ...ARMS],
  },
  endless: {
    title: 'an object no finite value fits',
    kind: 'objectLiteral',
    static: () => ({mock: createMockDataFn<Endless>(), runType: runTypeOf(getRunTypeId<Endless>())}),
    value: () => ({mock: createMockDataFn(endless), runType: runTypeOf(getRunTypeId(endless))}),
    options: LIMITS,
  },
  tuple_limits: {
    title: 'a tuple that must hold itself, by its slot bags',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Slots>(), runType: runTypeOf(getRunTypeId<Slots>())}),
    value: () => ({mock: createMockDataFn(slots), runType: runTypeOf(getRunTypeId(slots))}),
    options: [...SLOT_BAGS.slice(0, 4), {unionIndex: 1, maxMockRecursion: 3}],
  },
  rest_no_limit: {
    title: 'a rest of itself, a slot bag without a limit',
    kind: 'tuple',
    static: () => ({mock: createMockDataFn<Rest>(), runType: runTypeOf(getRunTypeId<Rest>())}),
    value: () => ({mock: createMockDataFn(rest), runType: runTypeOf(getRunTypeId(rest))}),
    options: [{tupleOptions: [unlimited, unlimited]}, {tupleOptions: [likely, unlimited]}],
  },
};
