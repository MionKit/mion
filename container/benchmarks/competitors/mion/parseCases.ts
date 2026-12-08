// Mion parse benchmark entries across 4 strategies:
//   - parseClone: createParseFn<T>() (fused decode + validate, clone strategy)
//   - parseMutate: createParseFn<T>(undefined, {strategy: 'mutate'})
//   - restoreValidateClone: createRestoreFromJsonFn<T>() + createValidateFn<T>()
//   - restoreValidateMutate: createRestoreFromJsonFn<T>(undefined, {strategy: 'mutate'}) + createValidateFn<T>()
// TOTAL over every ParseCaseKey.

import {createParseFn, createRestoreFromJsonFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import type {ParseCompetitorCases, ParseFn} from '../../shared/harness/parseTypes.ts';
import type {
  ParseBlogPost,
  ParseEventPayload,
  ParseOrder,
  ParseProductPage,
  ParseToBeChecked,
  ParseUser,
  ParseUserWithDates,
} from '../../shared/parse-cases/Realworld.ts';
import type {NestedObject, OptionalObject, SimpleObject} from '../../shared/parse-cases/Objects.ts';
import type {DiscriminatedDateUnion, DiscriminatedJsonUnion} from '../../shared/parse-cases/Unions.ts';

interface AccountSignup {
  id: TF.UUIDv4;
  email: TF.Email;
  username: TF.String<{minLength: 3; maxLength: 32}>;
  age: TF.Number<{min: 18; max: 120; integer: true}>;
}

interface BoundedNumbers {
  score: TF.Number<{min: 0; max: 100}>;
  ratio: TF.Number<{min: 0; max: 1}>;
  count: TF.Number<{min: 1; integer: true}>;
}

function twoPass(restore: (v: unknown) => unknown, validate: (v: unknown) => boolean): ParseFn {
  return (value: unknown) => {
    const restored = restore(value);
    if (!validate(restored)) throw new Error('validation failed');
    return restored;
  };
}

export const parseCloneCases: ParseCompetitorCases = {
  'REALWORLD.user': () => createParseFn<ParseUser>(),
  'REALWORLD.order': () => createParseFn<ParseOrder>(),
  'REALWORLD.blog_post': () => createParseFn<ParseBlogPost>(),
  'REALWORLD.product_page': () => createParseFn<ParseProductPage>(),
  'REALWORLD.to_be_checked': () => createParseFn<ParseToBeChecked>(),
  'REALWORLD.user_with_dates': () => createParseFn<ParseUserWithDates>(),
  'REALWORLD.event_payload': () => createParseFn<ParseEventPayload>(),
  'OBJECTS.simple': () => createParseFn<SimpleObject>(),
  'OBJECTS.extra_keys': () => createParseFn<SimpleObject>(),
  'OBJECTS.nested': () => createParseFn<NestedObject>(),
  'OBJECTS.optional_fields': () => createParseFn<OptionalObject>(),
  'OBJECTS.record_numbers': () => createParseFn<Record<string, number>>(),
  'UNIONS.primitive_union': () => createParseFn<string | number | boolean>(),
  'UNIONS.discriminated_json': () => createParseFn<DiscriminatedJsonUnion>(),
  'UNIONS.discriminated_with_date': () => createParseFn<DiscriminatedDateUnion>(),
  'UNIONS.nullable_object': () => createParseFn<{id: number; name: string} | null>(),
  'WIRE_TYPES.date': () => createParseFn<Date>(),
  'WIRE_TYPES.bigint': () => createParseFn<bigint>(),
  'WIRE_TYPES.url': () => createParseFn<URL>(),
  'WIRE_TYPES.set_strings': () => createParseFn<Set<string>>(),
  'WIRE_TYPES.map_string_number': () => createParseFn<Map<string, number>>(),
  'WIRE_TYPES.temporal_instant': () => createParseFn<Temporal.Instant>(),
  'FORMATS.account_signup': () => createParseFn<AccountSignup>(),
  'FORMATS.bounded_numbers': () => createParseFn<BoundedNumbers>(),
};

export const parseMutateCases: ParseCompetitorCases = {
  'REALWORLD.user': {build: () => createParseFn<ParseUser>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.order': {build: () => createParseFn<ParseOrder>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.blog_post': {build: () => createParseFn<ParseBlogPost>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.product_page': {build: () => createParseFn<ParseProductPage>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.to_be_checked': {build: () => createParseFn<ParseToBeChecked>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.user_with_dates': {build: () => createParseFn<ParseUserWithDates>(undefined, {strategy: 'mutate'}), mutates: true},
  'REALWORLD.event_payload': {build: () => createParseFn<ParseEventPayload>(undefined, {strategy: 'mutate'}), mutates: true},
  'OBJECTS.simple': {build: () => createParseFn<SimpleObject>(undefined, {strategy: 'mutate'}), mutates: true},
  'OBJECTS.extra_keys': {build: () => createParseFn<SimpleObject>(undefined, {strategy: 'mutate'}), mutates: true},
  'OBJECTS.nested': {build: () => createParseFn<NestedObject>(undefined, {strategy: 'mutate'}), mutates: true},
  'OBJECTS.optional_fields': {build: () => createParseFn<OptionalObject>(undefined, {strategy: 'mutate'}), mutates: true},
  'OBJECTS.record_numbers': {build: () => createParseFn<Record<string, number>>(undefined, {strategy: 'mutate'}), mutates: true},
  'UNIONS.primitive_union': {build: () => createParseFn<string | number | boolean>(undefined, {strategy: 'mutate'}), mutates: true},
  'UNIONS.discriminated_json': {build: () => createParseFn<DiscriminatedJsonUnion>(undefined, {strategy: 'mutate'}), mutates: true},
  'UNIONS.discriminated_with_date': {build: () => createParseFn<DiscriminatedDateUnion>(undefined, {strategy: 'mutate'}), mutates: true},
  'UNIONS.nullable_object': {build: () => createParseFn<{id: number; name: string} | null>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.date': {build: () => createParseFn<Date>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.bigint': {build: () => createParseFn<bigint>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.url': {build: () => createParseFn<URL>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.set_strings': {build: () => createParseFn<Set<string>>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.map_string_number': {build: () => createParseFn<Map<string, number>>(undefined, {strategy: 'mutate'}), mutates: true},
  'WIRE_TYPES.temporal_instant': {build: () => createParseFn<Temporal.Instant>(undefined, {strategy: 'mutate'}), mutates: true},
  'FORMATS.account_signup': {build: () => createParseFn<AccountSignup>(undefined, {strategy: 'mutate'}), mutates: true},
  'FORMATS.bounded_numbers': {build: () => createParseFn<BoundedNumbers>(undefined, {strategy: 'mutate'}), mutates: true},
};

export const restoreValidateCloneCases: ParseCompetitorCases = {
  'REALWORLD.user': () => twoPass(createRestoreFromJsonFn<ParseUser>(), createValidateFn<ParseUser>()),
  'REALWORLD.order': () => twoPass(createRestoreFromJsonFn<ParseOrder>(), createValidateFn<ParseOrder>()),
  'REALWORLD.blog_post': () => twoPass(createRestoreFromJsonFn<ParseBlogPost>(), createValidateFn<ParseBlogPost>()),
  'REALWORLD.product_page': () => twoPass(createRestoreFromJsonFn<ParseProductPage>(), createValidateFn<ParseProductPage>()),
  'REALWORLD.to_be_checked': () => twoPass(createRestoreFromJsonFn<ParseToBeChecked>(), createValidateFn<ParseToBeChecked>()),
  'REALWORLD.user_with_dates': () => twoPass(createRestoreFromJsonFn<ParseUserWithDates>(), createValidateFn<ParseUserWithDates>()),
  'REALWORLD.event_payload': () => twoPass(createRestoreFromJsonFn<ParseEventPayload>(), createValidateFn<ParseEventPayload>()),
  'OBJECTS.simple': () => twoPass(createRestoreFromJsonFn<SimpleObject>(), createValidateFn<SimpleObject>()),
  'OBJECTS.extra_keys': () => twoPass(createRestoreFromJsonFn<SimpleObject>(), createValidateFn<SimpleObject>()),
  'OBJECTS.nested': () => twoPass(createRestoreFromJsonFn<NestedObject>(), createValidateFn<NestedObject>()),
  'OBJECTS.optional_fields': () => twoPass(createRestoreFromJsonFn<OptionalObject>(), createValidateFn<OptionalObject>()),
  'OBJECTS.record_numbers': () => twoPass(createRestoreFromJsonFn<Record<string, number>>(), createValidateFn<Record<string, number>>()),
  'UNIONS.primitive_union': () => twoPass(createRestoreFromJsonFn<string | number | boolean>(), createValidateFn<string | number | boolean>()),
  'UNIONS.discriminated_json': () => twoPass(createRestoreFromJsonFn<DiscriminatedJsonUnion>(), createValidateFn<DiscriminatedJsonUnion>()),
  'UNIONS.discriminated_with_date': () => twoPass(createRestoreFromJsonFn<DiscriminatedDateUnion>(), createValidateFn<DiscriminatedDateUnion>()),
  'UNIONS.nullable_object': () => twoPass(createRestoreFromJsonFn<{id: number; name: string} | null>(), createValidateFn<{id: number; name: string} | null>()),
  'WIRE_TYPES.date': () => twoPass(createRestoreFromJsonFn<Date>(), createValidateFn<Date>()),
  'WIRE_TYPES.bigint': () => twoPass(createRestoreFromJsonFn<bigint>(), createValidateFn<bigint>()),
  'WIRE_TYPES.url': () => twoPass(createRestoreFromJsonFn<URL>(), createValidateFn<URL>()),
  'WIRE_TYPES.set_strings': () => twoPass(createRestoreFromJsonFn<Set<string>>(), createValidateFn<Set<string>>()),
  'WIRE_TYPES.map_string_number': () => twoPass(createRestoreFromJsonFn<Map<string, number>>(), createValidateFn<Map<string, number>>()),
  'WIRE_TYPES.temporal_instant': () => twoPass(createRestoreFromJsonFn<Temporal.Instant>(), createValidateFn<Temporal.Instant>()),
  'FORMATS.account_signup': () => twoPass(createRestoreFromJsonFn<AccountSignup>(), createValidateFn<AccountSignup>()),
  'FORMATS.bounded_numbers': () => twoPass(createRestoreFromJsonFn<BoundedNumbers>(), createValidateFn<BoundedNumbers>()),
};

export const restoreValidateMutateCases: ParseCompetitorCases = {
  'REALWORLD.user': {build: () => twoPass(createRestoreFromJsonFn<ParseUser>(undefined, {strategy: 'mutate'}), createValidateFn<ParseUser>()), mutates: true},
  'REALWORLD.order': {build: () => twoPass(createRestoreFromJsonFn<ParseOrder>(undefined, {strategy: 'mutate'}), createValidateFn<ParseOrder>()), mutates: true},
  'REALWORLD.blog_post': {build: () => twoPass(createRestoreFromJsonFn<ParseBlogPost>(undefined, {strategy: 'mutate'}), createValidateFn<ParseBlogPost>()), mutates: true},
  'REALWORLD.product_page': {build: () => twoPass(createRestoreFromJsonFn<ParseProductPage>(undefined, {strategy: 'mutate'}), createValidateFn<ParseProductPage>()), mutates: true},
  'REALWORLD.to_be_checked': {build: () => twoPass(createRestoreFromJsonFn<ParseToBeChecked>(undefined, {strategy: 'mutate'}), createValidateFn<ParseToBeChecked>()), mutates: true},
  'REALWORLD.user_with_dates': {build: () => twoPass(createRestoreFromJsonFn<ParseUserWithDates>(undefined, {strategy: 'mutate'}), createValidateFn<ParseUserWithDates>()), mutates: true},
  'REALWORLD.event_payload': {build: () => twoPass(createRestoreFromJsonFn<ParseEventPayload>(undefined, {strategy: 'mutate'}), createValidateFn<ParseEventPayload>()), mutates: true},
  'OBJECTS.simple': {build: () => twoPass(createRestoreFromJsonFn<SimpleObject>(undefined, {strategy: 'mutate'}), createValidateFn<SimpleObject>()), mutates: true},
  'OBJECTS.extra_keys': {build: () => twoPass(createRestoreFromJsonFn<SimpleObject>(undefined, {strategy: 'mutate'}), createValidateFn<SimpleObject>()), mutates: true},
  'OBJECTS.nested': {build: () => twoPass(createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'mutate'}), createValidateFn<NestedObject>()), mutates: true},
  'OBJECTS.optional_fields': {build: () => twoPass(createRestoreFromJsonFn<OptionalObject>(undefined, {strategy: 'mutate'}), createValidateFn<OptionalObject>()), mutates: true},
  'OBJECTS.record_numbers': {build: () => twoPass(createRestoreFromJsonFn<Record<string, number>>(undefined, {strategy: 'mutate'}), createValidateFn<Record<string, number>>()), mutates: true},
  'UNIONS.primitive_union': {build: () => twoPass(createRestoreFromJsonFn<string | number | boolean>(undefined, {strategy: 'mutate'}), createValidateFn<string | number | boolean>()), mutates: true},
  'UNIONS.discriminated_json': {build: () => twoPass(createRestoreFromJsonFn<DiscriminatedJsonUnion>(undefined, {strategy: 'mutate'}), createValidateFn<DiscriminatedJsonUnion>()), mutates: true},
  'UNIONS.discriminated_with_date': {build: () => twoPass(createRestoreFromJsonFn<DiscriminatedDateUnion>(undefined, {strategy: 'mutate'}), createValidateFn<DiscriminatedDateUnion>()), mutates: true},
  'UNIONS.nullable_object': {build: () => twoPass(createRestoreFromJsonFn<{id: number; name: string} | null>(undefined, {strategy: 'mutate'}), createValidateFn<{id: number; name: string} | null>()), mutates: true},
  'WIRE_TYPES.date': {build: () => twoPass(createRestoreFromJsonFn<Date>(undefined, {strategy: 'mutate'}), createValidateFn<Date>()), mutates: true},
  'WIRE_TYPES.bigint': {build: () => twoPass(createRestoreFromJsonFn<bigint>(undefined, {strategy: 'mutate'}), createValidateFn<bigint>()), mutates: true},
  'WIRE_TYPES.url': {build: () => twoPass(createRestoreFromJsonFn<URL>(undefined, {strategy: 'mutate'}), createValidateFn<URL>()), mutates: true},
  'WIRE_TYPES.set_strings': {build: () => twoPass(createRestoreFromJsonFn<Set<string>>(undefined, {strategy: 'mutate'}), createValidateFn<Set<string>>()), mutates: true},
  'WIRE_TYPES.map_string_number': {build: () => twoPass(createRestoreFromJsonFn<Map<string, number>>(undefined, {strategy: 'mutate'}), createValidateFn<Map<string, number>>()), mutates: true},
  'WIRE_TYPES.temporal_instant': {build: () => twoPass(createRestoreFromJsonFn<Temporal.Instant>(undefined, {strategy: 'mutate'}), createValidateFn<Temporal.Instant>()), mutates: true},
  'FORMATS.account_signup': {build: () => twoPass(createRestoreFromJsonFn<AccountSignup>(undefined, {strategy: 'mutate'}), createValidateFn<AccountSignup>()), mutates: true},
  'FORMATS.bounded_numbers': {build: () => twoPass(createRestoreFromJsonFn<BoundedNumbers>(undefined, {strategy: 'mutate'}), createValidateFn<BoundedNumbers>()), mutates: true},
};
