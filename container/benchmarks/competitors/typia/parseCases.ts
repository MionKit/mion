// typia parse benchmark entries: `typia.misc.createAssertClone<T>()` validates + clones + strips
// unknown keys on JSON-native types (closest equivalent to Mion `createParseFn` clone).
// Wire-decoded JS runtime types (Date, bigint, URL, Set, Map, Temporal) are NOT_SUPPORTED:
// typia does not decode wire strings/arrays into Date/bigint/URL/Set/Map/Temporal instances.
// TOTAL over every ParseCaseKey.

import typia, {tags} from 'typia';
import {NOT_SUPPORTED, type ParseCompetitorCases} from '../../shared/harness/parseTypes.ts';
import type {
  ParseBlogPost,
  ParseOrder,
  ParseProductPage,
  ParseToBeChecked,
  ParseUser,
} from '../../shared/parse-cases/Realworld.ts';
import type {NestedObject, OptionalObject, SimpleObject} from '../../shared/parse-cases/Objects.ts';
import type {DiscriminatedJsonUnion} from '../../shared/parse-cases/Unions.ts';

type Integer = tags.TagBase<{
  target: 'number';
  kind: 'integer';
  value: undefined;
  validate: 'Number.isInteger($input)';
}>;

interface AccountSignup {
  id: string & tags.Pattern<'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-4[0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$'>;
  email: string & tags.Format<'email'>;
  username: string & tags.MinLength<3> & tags.MaxLength<32>;
  age: number & Integer & tags.Minimum<18> & tags.Maximum<120>;
}

interface BoundedNumbers {
  score: number & tags.Minimum<0> & tags.Maximum<100>;
  ratio: number & tags.Minimum<0> & tags.Maximum<1>;
  count: number & Integer & tags.Minimum<1>;
}

const NO_WIRE_DECODE = NOT_SUPPORTED; // typia has no wire-to-JS-object decoding (Date, bigint, URL, Set, Map, Temporal)

export const parseCases: ParseCompetitorCases = {
  'REALWORLD.user': () => typia.misc.createAssertClone<ParseUser>(),
  'REALWORLD.order': () => typia.misc.createAssertClone<ParseOrder>(),
  'REALWORLD.blog_post': () => typia.misc.createAssertClone<ParseBlogPost>(),
  'REALWORLD.product_page': () => typia.misc.createAssertClone<ParseProductPage>(),
  'REALWORLD.to_be_checked': () => typia.misc.createAssertClone<ParseToBeChecked>(),
  'REALWORLD.user_with_dates': NO_WIRE_DECODE,
  'REALWORLD.event_payload': NO_WIRE_DECODE,
  'OBJECTS.simple': () => typia.misc.createAssertClone<SimpleObject>(),
  'OBJECTS.extra_keys': () => typia.misc.createAssertClone<SimpleObject>(),
  'OBJECTS.nested': () => typia.misc.createAssertClone<NestedObject>(),
  'OBJECTS.optional_fields': () => typia.misc.createAssertClone<OptionalObject>(),
  'OBJECTS.record_numbers': () => typia.misc.createAssertClone<Record<string, number>>(),
  'UNIONS.primitive_union': () => typia.misc.createAssertClone<string | number | boolean>(),
  'UNIONS.discriminated_json': () => typia.misc.createAssertClone<DiscriminatedJsonUnion>(),
  'UNIONS.discriminated_with_date': NO_WIRE_DECODE,
  'UNIONS.nullable_object': () => typia.misc.createAssertClone<{id: number; name: string} | null>(),
  'WIRE_TYPES.date': NO_WIRE_DECODE,
  'WIRE_TYPES.bigint': NO_WIRE_DECODE,
  'WIRE_TYPES.url': NO_WIRE_DECODE,
  'WIRE_TYPES.set_strings': NO_WIRE_DECODE,
  'WIRE_TYPES.map_string_number': NO_WIRE_DECODE,
  'WIRE_TYPES.temporal_instant': NO_WIRE_DECODE,
  'FORMATS.account_signup': () => typia.misc.createAssertClone<AccountSignup>(),
  'FORMATS.bounded_numbers': () => typia.misc.createAssertClone<BoundedNumbers>(),
};
