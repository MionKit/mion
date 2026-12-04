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
    // Validate: array arms only their items tell apart. Each arm's item check takes its own item type, so tsc rejects the
    // call with the union (TS2345: 'string[] | number[]' is not assignable to 'string[]').
    [`${VALIDATION_UNION}#union_of_array_types`]: ['static-data-union-overlap'],
    [`${VALIDATION_UNION}#union_mixed_arrays_and_objects`]: ['static-data-union-overlap'],
    // Encode / decode: object arms with no literal tag and no key of their own, or arrays only their items tell apart.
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
