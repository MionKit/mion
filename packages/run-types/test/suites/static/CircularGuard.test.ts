// Circular reference guard in emitMode static.
import {describeStaticSuites} from './staticSuite.ts';
import {CIRCULAR_GUARD as VALIDATION_CIRCULAR_GUARD_CASES} from '../validation/CircularGuard.ts';
import {CIRCULAR_GUARD as SERIALIZATION_CIRCULAR_GUARD_CASES} from '../serialization/CircularGuard.ts';

const VALIDATION_CIRCULAR_GUARD = 'test/suites/validation/CircularGuard.ts';
const SERIALIZATION_CIRCULAR_GUARD = 'test/suites/serialization/CircularGuard.ts';

describeStaticSuites(
  'circular reference guard',
  [
    {kind: 'validation', file: VALIDATION_CIRCULAR_GUARD, cases: VALIDATION_CIRCULAR_GUARD_CASES},
    {kind: 'serialization', file: SERIALIZATION_CIRCULAR_GUARD, cases: SERIALIZATION_CIRCULAR_GUARD_CASES},
  ],
  {
    // `rejectCircularRefs`: a parsed value holds no cycle, refused by design.
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_object_property`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_array_element`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_tuple_slot`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_index_signature`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_map_value`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_map_key`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_set_item`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_union_member`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_deeply_nested`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_under_noncircular_root`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#cycle_mutual`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#dag_shared_acyclic`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#dag_multi_level_shared`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#reentrant_getter_walk`]: ['static-marker-circular-guard'],
    [`${VALIDATION_CIRCULAR_GUARD}#disarmed_acyclic`]: ['static-marker-circular-guard'],
  },
  // The static JSON code is being replaced by one encoder and decoder for every mode: off until then.
  {jsonChecks: false}
);
