import {describe, expect, it} from 'vitest';
import {getRunType} from '@mionjs/run-types';
import type {RunType} from '../../../src/runtypes/types.ts';
import {mixSeed, withSeededRandom} from '../core/seededRng.ts';
import {isNonDataType, plantNonData, reachesNonData, type PlantOptions} from './plantNonData.ts';

const SEEDS = 60;

function planted(type: RunType, mock: () => unknown, options?: PlantOptions): unknown[] {
  return Array.from({length: SEEDS}, (_, at) =>
    withSeededRandom(mixSeed(7, 'plant', at), () => plantNonData(type, mock, options))
  );
}

const refuse = (): never => {
  throw new Error('a type that is no data as a whole has no mock');
};

const isBuffer = (value: unknown) => value instanceof ArrayBuffer || ArrayBuffer.isView(value);

interface EveryKind {
  text: string;
  call: () => void;
  mark: symbol;
  pattern: RegExp;
  wait: Promise<number>;
  bytes: Uint8Array;
  marks: symbol[];
  method(): void;
}

describe('plantNonData', () => {
  it('puts every kind at a member', () => {
    for (const value of planted(getRunType<EveryKind>(), () => ({text: 'a'})) as EveryKind[]) {
      expect(value.text).toBe('a');
      expect(typeof value.call).toBe('function');
      expect(typeof value.method).toBe('function');
      expect(typeof value.mark).toBe('symbol');
      expect(value.pattern).toBeInstanceOf(RegExp);
      expect(value.wait).toBeInstanceOf(Promise);
      expect(isBuffer(value.bytes)).toBe(true);
      expect(value.marks.every((mark) => typeof mark === 'symbol')).toBe(true);
    }
  });

  it('puts every kind at an optional member, sometimes, and always with `absent: 0`', () => {
    const type = getRunType<Partial<EveryKind>>();
    const all = ['bytes', 'call', 'mark', 'marks', 'method', 'pattern', 'text', 'wait'];
    for (const value of planted(type, () => ({text: 'a'}), {absent: 0})) {
      expect(Object.keys(value as object).sort()).toEqual(all);
    }
    const values = planted(type, () => ({text: 'a'})) as Partial<EveryKind>[];
    for (const name of ['bytes', 'call', 'mark', 'marks', 'pattern', 'wait'] as const) {
      const {length} = values.filter((value) => name in value);
      expect(length, name).toBeGreaterThan(0);
      expect(length, name).toBeLessThan(SEEDS);
    }
  });

  it('puts symbol keys', () => {
    interface Marked {
      text: string;
      [key: symbol]: number;
    }
    const marked = planted(getRunType<Marked>(), () => ({text: 'a'}), {absent: 0}) as object[];
    expect(marked.every((value) => Object.getOwnPropertySymbols(value).length === 1)).toBe(true);
  });

  it('sometimes picks an arm that holds only non-data', () => {
    const values = planted(getRunType<string | {mark: symbol} | RegExp[]>(), () => 'a');
    expect(values.some((value) => value === 'a')).toBe(true);
    expect(values.some((value) => Array.isArray(value) && value[0] instanceof RegExp)).toBe(true);
    expect(values.some((value) => typeof (value as {mark?: symbol}).mark === 'symbol')).toBe(true);
  });

  it('keeps the arm a mock picked when the other one is a plain symbol', () => {
    const date = new Date(0);
    expect(planted(getRunType<Date | symbol>(), () => date).every((value) => value === date)).toBe(true);
  });

  it('reaches lists, tuples, Maps, Sets, arms and nested objects', () => {
    type Item = {id: number; mark: symbol};
    const list = planted(getRunType<Item[]>(), () => [{id: 1}, {id: 2}]) as Item[][];
    expect(list.flat().every(({mark}) => typeof mark === 'symbol')).toBe(true);
    const slots = planted(getRunType<[string, ...Item[], boolean]>(), () => ['a', {id: 1}, true]) as [string, Item, boolean][];
    expect(slots.every(([, {mark}]) => typeof mark === 'symbol')).toBe(true);
    const map = planted(getRunType<Map<string, Item>>(), () => new Map([['a', {id: 1}]])) as Map<string, Item>[];
    expect(map.every((entries) => typeof entries.get('a')?.mark === 'symbol')).toBe(true);
    const set = planted(getRunType<Set<Item>>(), () => new Set([{id: 1}])) as Set<Item>[];
    expect(set.every((items) => typeof [...items][0].mark === 'symbol')).toBe(true);
    type Arms = {kind: 'a'; mark: symbol} | {kind: 'b'; inner: Item};
    const arms = planted(getRunType<Arms>(), () => ({kind: 'b', inner: {id: 1}})) as {inner: Item}[];
    expect(arms.every(({inner}) => typeof inner.mark === 'symbol')).toBe(true);
    // The mock of an arm lacks its non-data member.
    const lacking = planted(getRunType<Arms>(), () => ({kind: 'a'})) as {mark: symbol}[];
    expect(lacking.every(({mark}) => typeof mark === 'symbol')).toBe(true);
  });

  it('builds a type that is no data as a whole, without its mock', () => {
    expect(planted(getRunType<symbol>(), refuse).every((value) => typeof value === 'symbol')).toBe(true);
    expect(planted(getRunType<DataView>(), refuse).every(isBuffer)).toBe(true);
    const pairs = planted(getRunType<[symbol, string]>(), refuse) as [symbol, string][];
    expect(pairs.every(([mark, text]) => typeof mark === 'symbol' && typeof text === 'string')).toBe(true);
  });

  it('plants nothing where the type is data', () => {
    const value = {name: 'a', at: new Date(0), tags: ['x']};
    for (const drawn of planted(getRunType<{name: string; at: Date; tags: string[]; none?: never}>(), () => value)) {
      expect(drawn).toEqual({name: 'a', at: new Date(0), tags: ['x']});
    }
  });
});

describe('the questions about a type', () => {
  it('no data as a whole', () => {
    expect(isNonDataType(getRunType<symbol[]>())).toBe(true);
    expect(isNonDataType(getRunType<{mark: symbol}>())).toBe(true);
    expect(isNonDataType(getRunType<{id: number; mark: symbol}>())).toBe(false);
    expect(isNonDataType(getRunType<never>())).toBe(false);
  });

  it('no data somewhere inside', () => {
    expect(reachesNonData(getRunType<Map<string, {id: number; mark?: symbol}>>())).toBe(true);
    expect(reachesNonData(getRunType<{id: number; next?: {none: never}}>())).toBe(false);
  });
});
