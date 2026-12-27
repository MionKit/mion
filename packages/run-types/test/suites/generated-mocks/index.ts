import {ARRAY} from './Array.ts';
import {ATOMIC} from './Atomic.ts';
import {OBJECT} from './Object.ts';
import {OBJECT_NODE} from './ObjectNode.ts';
import {RECORD} from './Record.ts';
import {TUPLE} from './Tuple.ts';
import {UNION} from './Union.ts';
import {UNION_NODE} from './UnionNode.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

/** Every group; each has its own `*.test.ts` runner. */
export const GENERATED_MOCKS: Record<string, Record<string, GeneratedMockCase>> = {
  ATOMIC,
  ARRAY,
  TUPLE,
  OBJECT,
  OBJECT_NODE,
  RECORD,
  UNION,
  UNION_NODE,
};
