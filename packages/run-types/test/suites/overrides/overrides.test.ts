// Single runner for the whole overrides suite. The cases live in per-type-family
// fixtures (Atomic.ts, Interface.ts, …) — each declares a unique branded type and
// its module-scope overrides; importing them here registers those overrides. One
// case per type family runs all four universal families (validate,
// getValidationErrors, jsonEncoder, jsonDecoder) via the shared assert helpers;
// ObjectFns adds the object-only families.

import {describe} from 'vitest';
import {ATOMIC_OVERRIDE} from './Atomic.ts';
import {INTERFACE_OVERRIDE} from './Interface.ts';
import {ARRAY_OVERRIDE} from './Arrays.ts';
import {TUPLE_OVERRIDE} from './Tuples.ts';
import {UNION_OVERRIDE} from './Unions.ts';
import {CIRCULAR_OVERRIDE} from './Circular.ts';
import {registerObjectFnsCase} from './ObjectFns.ts';
import {registerJsonValueFnsCase} from './JsonValueFns.ts';
import {registerKeyCheckOptionsCase} from './KeyCheckOptions.ts';
import {registerOptionalPositionsCase} from './OptionalPositions.ts';
import {registerEveryCallCase} from './EveryCall.ts';
import {registerParseValidateCase} from './ParseValidate.ts';
import {registerRecordKeysCase} from './RecordKeys.ts';
import {registerUnionMemberPickCase} from './UnionMemberPick.ts';
import {registerOverrideCase} from './overrideAsserts.ts';

describe('overrides', () => {
  for (const overrideCase of [
    ATOMIC_OVERRIDE,
    INTERFACE_OVERRIDE,
    ARRAY_OVERRIDE,
    TUPLE_OVERRIDE,
    UNION_OVERRIDE,
    CIRCULAR_OVERRIDE,
  ]) {
    registerOverrideCase(overrideCase);
  }
  registerObjectFnsCase();
  registerJsonValueFnsCase();
  registerKeyCheckOptionsCase();
  registerOptionalPositionsCase();
  registerEveryCallCase();
  registerParseValidateCase();
  registerRecordKeysCase();
  registerUnionMemberPickCase();
});
