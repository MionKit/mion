// Checks which functions get which values.

import {describe, expect, it} from 'vitest';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import type {RunTypeMockOptions} from '../../../src/mocking/mockTypes.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {ALL_SITES} from '../core/fnSites.ts';
import {callType} from './callType.ts';

const node = (kind: number, extra: object): RunType => ({id: `n${kind}`, kind, ...extra}) as unknown as RunType;
/** `Node = {name: string; next?: Node}` **/
const linked = node(RunTypeKind.objectLiteral, {children: []});
linked.children!.push(
  node(RunTypeKind.property, {name: 'name', child: node(RunTypeKind.string, {})}),
  node(RunTypeKind.property, {name: 'next', child: linked, optional: true})
);

function hasCycle(value: unknown, above: readonly unknown[] = []): boolean {
  if (typeof value !== 'object' || value === null) return false;
  if (above.includes(value)) return true;
  return Object.values(value).some((child) => hasCycle(child, [...above, value]));
}

describe('callType', () => {
  it('gives a value that holds itself only to the functions that reject one', () => {
    const withCycle = new Set<string>();
    const withTree = new Set<string>();
    const sites = ALL_SITES.map(({id}) => () => (input: unknown) => {
      (hasCycle(input) ? withCycle : withTree).add(id);
      return true;
    });
    const mock = (options: RunTypeMockOptions): unknown => {
      const random = new MockRandom(options.mock?.seed);
      return {name: random.string(5), next: {name: random.string(5)}};
    };
    const module = {sites, runType: () => linked, dataType: () => linked, mock: () => mock};
    callType({id: 'linked', preset: 'fixed', source: ''}, module, {seed: 7, fixedTuples: false}, () => {});

    const ids = ALL_SITES.map(({id}) => id);
    expect([...withCycle].sort()).toEqual(ids.filter((id) => id.includes('Circular')).sort());
    expect(withCycle.size).toBe(8);
    expect([...withTree].sort()).toEqual(ids.sort());
  });

  it('records the same for a type that only got another id', () => {
    const rowsWithId = (typeId: string): string[] => {
      const rows: string[] = [];
      const sites = ALL_SITES.map(() => () => Object.defineProperty(() => true, 'name', {value: `hash_${typeId}`}));
      const runType = {...node(RunTypeKind.string, {}), id: typeId} as RunType;
      const module = {sites, runType: () => runType, dataType: () => runType, mock: () => () => 'text'};
      callType({id: 'renamed', preset: 'fixed', source: ''}, module, {seed: 7, fixedTuples: false}, (...row) => {
        rows.push(row.join(' '));
      });
      return rows;
    };
    const rows = rowsWithId('first');
    expect(rows.length).toBeGreaterThan(ALL_SITES.length);
    expect(rowsWithId('second')).toEqual(rows);
  });

  it('gives no mock, and says so, when `DataOnly<T>` still holds non-data', () => {
    const property = (name: string, child: RunType): RunType => node(RunTypeKind.property, {name, child});
    const kept = node(RunTypeKind.objectLiteral, {children: [property('text', node(RunTypeKind.string, {}))]});
    const holding = node(RunTypeKind.objectLiteral, {
      children: [...kept.children!, property('blob', node(RunTypeKind.symbol, {notSupported: true}))],
    });
    const run = (dataType: RunType) => {
      const streams = new Set<string>();
      const module = {sites: [], runType: () => holding, dataType: () => dataType, mock: () => () => ({text: 'a'})};
      const {isMockless} = callType(
        {id: 'held', preset: 'fixed', source: ''},
        module,
        {seed: 7, fixedTuples: false},
        (stream) => {
          streams.add(stream);
        }
      );
      return {isMockless, hasMock: streams.has('mock')};
    };
    expect(run(kept)).toEqual({isMockless: false, hasMock: true});
    expect(run(holding)).toEqual({isMockless: true, hasMock: false});
  });
});
