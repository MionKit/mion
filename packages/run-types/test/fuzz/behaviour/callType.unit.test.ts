// Checks which functions get which values, with stand-ins that record their input.

import {describe, expect, it} from 'vitest';
import type {RunTypeMockOptions} from '../../../src/mocking/mockTypes.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {ALL_SITES} from '../core/fnSites.ts';
import {generateMock} from '../type/mockSeedFuzz.ts';
import {callType} from './callType.ts';

const node = (kind: number, extra: object): RunType => ({id: `n${kind}`, kind, ...extra}) as unknown as RunType;
/** `Node = {name: string; next: Node}`, which the mock ends at `maxMockRecursion`. **/
const linked = node(RunTypeKind.objectLiteral, {children: []});
linked.children!.push(
  node(RunTypeKind.property, {name: 'name', child: node(RunTypeKind.string, {})}),
  node(RunTypeKind.property, {name: 'next', child: linked})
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
    const mock = (options: RunTypeMockOptions): unknown => generateMock(linked, options.mock?.seed);
    const module = {sites, runType: () => linked, mock: () => mock};
    callType({id: 'linked', preset: 'fixed', source: ''}, module, {seed: 7, fixedTuples: false}, () => {});

    const ids = ALL_SITES.map(({id}) => id);
    expect([...withCycle].sort()).toEqual(ids.filter((id) => id.includes('Circular')).sort());
    expect(withCycle.size).toBe(8);
    expect([...withTree].sort()).toEqual(ids.sort());
  });
});
