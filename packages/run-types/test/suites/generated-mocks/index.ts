import {ARRAY} from './Array.ts';
import {ATOMIC} from './Atomic.ts';
import {CLASS} from './Class.ts';
import {CLASS_NODE} from './ClassNode.ts';
import {FORMAT_BIGINT, FORMAT_NESTED, FORMAT_NUMBER, FORMAT_STRING} from './Format.ts';
import {FORMAT_DATE, FORMAT_DATE_NESTED} from './FormatDate.ts';
import {FORMAT_URL} from './FormatNode.ts';
import {FORMAT_TEMPORAL, FORMAT_TEMPORAL_NESTED} from './FormatTemporal.ts';
import {GENERATOR_NESTED, GENERATOR_STRING, REDRAWN_STRING, SAMPLING_UNION} from './Generator.ts';
import {REDRAWN_URL} from './GeneratorNode.ts';
import {OBJECT} from './Object.ts';
import {OBJECT_NODE} from './ObjectNode.ts';
import {PROMISE} from './Promise.ts';
import {RECORD} from './Record.ts';
import {RECURSIVE} from './Recursive.ts';
import {RECURSIVE_NODE} from './RecursiveNode.ts';
import {RECURSIVE_REQUIRED} from './RecursiveRequired.ts';
import {
  STRUCTURAL_COLLECTION,
  STRUCTURAL_LIST,
  STRUCTURAL_LOOP,
  STRUCTURAL_OBJECT,
  STRUCTURAL_THROWS,
  STRUCTURAL_TUPLE,
} from './Structural.ts';
import {STRUCTURAL_NODE} from './StructuralNode.ts';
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
  FORMAT_BIGINT,
  FORMAT_DATE,
  FORMAT_DATE_NESTED,
  FORMAT_NESTED,
  FORMAT_NUMBER,
  FORMAT_STRING,
  FORMAT_TEMPORAL,
  FORMAT_TEMPORAL_NESTED,
  FORMAT_URL,
  GENERATOR_NESTED,
  GENERATOR_STRING,
  REDRAWN_STRING,
  REDRAWN_URL,
  SAMPLING_UNION,
  OBJECT,
  OBJECT_NODE,
  PROMISE,
  RECORD,
  RECURSIVE,
  RECURSIVE_NODE,
  RECURSIVE_REQUIRED,
  STRUCTURAL_COLLECTION,
  STRUCTURAL_LIST,
  STRUCTURAL_LOOP,
  STRUCTURAL_NODE,
  STRUCTURAL_OBJECT,
  STRUCTURAL_THROWS,
  STRUCTURAL_TUPLE,
  UNION,
  UNION_NODE,
};
