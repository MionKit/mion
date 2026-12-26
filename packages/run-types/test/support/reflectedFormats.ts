// Reflects two formats without mocking them, for a test file that mocks them after this module ran.

import {getRunTypeId} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

// mockSamples are not part of a type id, so each type needs its own maxLength.
export type ReflectedStatic = TF.String<{transform: {uppercase: true}; maxLength: 914; mockSamples: ['MixedStatic']}>;
export type ReflectedValue = TF.String<{transform: {uppercase: true}; maxLength: 915; mockSamples: ['MixedValue']}>;

const value = 'V' as ReflectedValue;

export const staticId = getRunTypeId<ReflectedStatic>();
export const valueId = getRunTypeId(value);
