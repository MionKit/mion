// Unions in emitMode static: the validation and serialization suites' union cases.
import {describeStaticSuites} from './staticSuite.ts';
import {UNION} from '../validation/Union.ts';
import {UNIONS} from '../serialization/Unions.ts';

const VALIDATION_UNION = 'test/suites/validation/Union.ts';
const SERIALIZATION_UNIONS = 'test/suites/serialization/Unions.ts';

describeStaticSuites(
  'unions',
  [
    {kind: 'validation', file: VALIDATION_UNION, cases: UNION},
    {kind: 'serialization', file: SERIALIZATION_UNIONS, cases: UNIONS},
  ],
  {
    // Object arms with no literal tag and no key of their own, or array arms only their items tell apart: refused by design.
    [`${VALIDATION_UNION}#large_union_eight_arms`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_of_array_types`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_mixed_arrays_and_objects`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_merged_property`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_subset_small_first`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_subset_nested_levels`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_subset_mixed_related_unrelated`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_array`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_object_with_discriminator`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_with_discriminator_property`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_mixed_with_discriminator`]: ['static-data-union-overlap'],
    // Object arms share one wire record, so a shared key of different types is refused even with a tag: by design.
    [`${SERIALIZATION_UNIONS}#shared_prop_divergent_date_string`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#shared_prop_divergent_bigint_number`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_shared_optional`]: ['static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_shared_slot_types`]: ['static-data-union-overlap'],
    // Named keys next to an index signature: refused by design.
    [`${VALIDATION_UNION}#union_with_index_arm`]: ['static-data-mixed-keys'],
    [`${VALIDATION_UNION}#union_mixed_with_index`]: ['static-data-mixed-keys', 'static-data-union-overlap'],
    [`${SERIALIZATION_UNIONS}#union_index_property_with_discriminator`]: ['static-data-mixed-keys', 'static-data-union-overlap'],
    // No real type: refused by design.
    [`${VALIDATION_UNION}#union_with_any_fallback`]: ['static-data-untyped'],
    [`${VALIDATION_UNION}#union_with_unknown_fallback`]: ['static-data-untyped'],
    [`${SERIALIZATION_UNIONS}#union_with_any`]: ['static-data-untyped'],
  }
);
