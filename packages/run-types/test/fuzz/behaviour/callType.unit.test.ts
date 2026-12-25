// Which functions get which values. The functions are stand-ins that write down what they are handed.

import {describe, expect, it} from 'vitest';
import type {RunTypeMockOptions} from '../../../src/mocking/mockTypes.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {ALL_SITES} from '../core/fnSites.ts';
import {generateMock} from '../type/mockSeedFuzz.ts';
import {callType} from './callType.ts';

const node = (kind: number, extra: object): RunType => ({id: `n${kind}`, kind, ...extra}) as unknown as RunType;
/** `Node = {name: string; next: Node}`: the mock stops it at its depth limit. **/
const linked = node(RunTypeKind.objectLiteral, {children: []});
linked.children!.push(
  node(RunTypeKind.property, {name: 'name', child: node(RunTypeKind.string, {})}),
  node(RunTypeKind.property, {name: 'next', child: linked})
);

const ERROR_LISTS = ALL_SITES.filter(({factory}) => factory === 'createGetValidationErrorsFn').map(({id}) => id);

function hasCycle(value: unknown, above: readonly unknown[] = []): boolean {
  if (typeof value !== 'object' || value === null) return false;
  if (above.includes(value)) return true;
  return Object.values(value).some((child) => hasCycle(child, [...above, value]));
}

describe('callType', () => {
  it('gives a cycle to every function of a value, and to no error list without the circular check', () => {
    const withCycle = new Set<string>();
    const withTree = new Set<string>();
    const sites = ALL_SITES.map(({id}) => () => (input: unknown) => {
      (hasCycle(input) ? withCycle : withTree).add(id);
      return true;
    });
    const mock = (options: RunTypeMockOptions): unknown => generateMock(linked, options.mock?.seed);
    const module = {sites, runType: () => linked, mock: () => mock};
    callType({id: 'linked', preset: 'fixed', source: ''}, module, {seed: 7, fixedTuples: false}, () => {});

    const takesValue = ALL_SITES.filter(({kind}) => kind !== 'decode' && kind !== 'schema').map(({id}) => id);
    const skipped = ERROR_LISTS.filter((id) => id !== 'errorsCircular');
    expect(skipped.length).toBeGreaterThan(0);
    expect([...withCycle].sort()).toEqual(takesValue.filter((id) => !skipped.includes(id)).sort());
    expect([...withTree]).toEqual(expect.arrayContaining(ERROR_LISTS));
  });
});
