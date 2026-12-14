// A type holding itself through an array, apart from wireTypesEveryNode.rows.ts: scriptc refuses its compact wire under
// --strict (recursive-tuple-through-array), so its suite alone carries that pin.
import {createPrepareForJsonFn, createRestoreFromJsonFn, getRunTypeId} from '@mionjs/run-types';
import {row, type WireRow} from './wireRow.ts';

export interface Tree {
  value: bigint;
  children: Tree[];
}

export const treeRows: WireRow[] = [
  row<Tree>({
    name: 'recursive interface',
    json: {clone: ['{"value":"1","children":[{"value":"2","children":[]}]}'], compact: ['["1",[["2",[]]]]']},
    samples: () => [{value: 1n, children: [{value: 2n, children: []}]}],
    ids: [getRunTypeId<Tree>(), getRunTypeId({value: 1n, children: []} as Tree)],
    clone: [createPrepareForJsonFn<Tree>(), createRestoreFromJsonFn<Tree>()],
    compact: [
      createPrepareForJsonFn<Tree>(undefined, {strategy: 'compact'}),
      createRestoreFromJsonFn<Tree>(undefined, {strategy: 'compact'}),
    ],
  }),
];
