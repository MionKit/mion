import {ARRAY} from './Array.ts';
import {ATOMIC} from './Atomic.ts';
import {CLASS} from './Class.ts';
import {CLASS_NODE} from './ClassNode.ts';
import {OBJECT} from './Object.ts';
import {OBJECT_NODE} from './ObjectNode.ts';
import {PROMISE} from './Promise.ts';
import {RECORD} from './Record.ts';
import {RECURSIVE} from './Recursive.ts';
import {RECURSIVE_NODE} from './RecursiveNode.ts';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {TUPLE} from './Tuple.ts';
import {UNION} from './Union.ts';
import {UNION_NODE} from './UnionNode.ts';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

/** Every group; each has its own `*.test.ts` runner. */
export const GENERATED_MOCKS: Record<string, Record<string, GeneratedMockCase>> = {
  ATOMIC,
  ARRAY,
  TUPLE,
  CLASS,
  CLASS_NODE,
  OBJECT,
  OBJECT_NODE,
  PROMISE,
  RECORD,
  RECURSIVE,
  RECURSIVE_NODE,
  RECURSIVE_REQUIRED,
  UNION,
  UNION_NODE,
};
