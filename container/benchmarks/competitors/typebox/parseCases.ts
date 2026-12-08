// TypeBox 1.x parse benchmark entries: compiled `Compile(schema).Decode(v)` with Type.Codec
// for wire-decoded runtime types (Date, bigint, URL, Set, Map, Temporal.Instant).
// TOTAL over every ParseCaseKey.

import {Type} from 'typebox';
import {Compile} from 'typebox/compile';
import type {ParseCompetitorCases, ParseFn} from '../../shared/harness/parseTypes.ts';

const wireDate = () =>
  Type.Codec(Type.String({format: 'date-time'}))
    .Decode((raw) => new Date(raw))
    .Encode((date) => date.toISOString());

const wireBigInt = () =>
  Type.Codec(Type.String({pattern: '^-?\\d+$'}))
    .Decode((raw) => BigInt(raw))
    .Encode((bigint) => bigint.toString());

const wireUrl = () =>
  Type.Codec(Type.String({format: 'uri'}))
    .Decode((raw) => new URL(raw))
    .Encode((url) => url.href);

const wireSetStrings = () =>
  Type.Codec(Type.Array(Type.String()))
    .Decode((arr) => new Set(arr))
    .Encode((set) => [...set]);

const wireMapStringNumber = () =>
  Type.Codec(Type.Array(Type.Tuple([Type.String(), Type.Number()])))
    .Decode((entries) => new Map(entries))
    .Encode((map) => [...map.entries()]);

const wireTemporalInstant = () =>
  Type.Codec(Type.String({format: 'date-time'}))
    .Decode((raw) => Temporal.Instant.from(raw))
    .Encode((instant) => instant.toString());

function compileDecode(schema: Parameters<typeof Compile>[0]): ParseFn {
  const compiled = Compile(schema);
  return (value: unknown) => compiled.Decode(value);
}

export const parseCases: ParseCompetitorCases = {
  'REALWORLD.user': () =>
    compileDecode(
      Type.Object({
        id: Type.Number(),
        email: Type.String(),
        name: Type.String(),
        age: Type.Optional(Type.Number()),
        roles: Type.Array(Type.Union([Type.Literal('admin'), Type.Literal('editor'), Type.Literal('user')])),
        active: Type.Boolean(),
        createdAt: Type.String(),
      })
    ),
  'REALWORLD.order': () =>
    compileDecode(
      Type.Object({
        id: Type.String(),
        customer: Type.Object({id: Type.Number(), email: Type.String()}),
        items: Type.Array(
          Type.Object({sku: Type.String(), name: Type.String(), qty: Type.Number(), price: Type.Number()})
        ),
        shipping: Type.Object({
          street: Type.String(),
          city: Type.String(),
          state: Type.String(),
          zip: Type.String(),
          country: Type.String(),
        }),
        status: Type.Union([
          Type.Literal('pending'),
          Type.Literal('paid'),
          Type.Literal('shipped'),
          Type.Literal('delivered'),
          Type.Literal('cancelled'),
        ]),
        total: Type.Number(),
        note: Type.Optional(Type.String()),
      })
    ),
  'REALWORLD.blog_post': () =>
    compileDecode(
      Type.Object({
        id: Type.Number(),
        title: Type.String(),
        slug: Type.String(),
        body: Type.String(),
        tags: Type.Array(Type.String()),
        author: Type.Object({name: Type.String(), email: Type.String()}),
        published: Type.Boolean(),
        publishedAt: Type.Optional(Type.String()),
        meta: Type.Object({views: Type.Number(), likes: Type.Number()}),
      })
    ),
  'REALWORLD.product_page': () =>
    compileDecode(
      Type.Object({
        data: Type.Array(
          Type.Object({
            id: Type.String(),
            name: Type.String(),
            description: Type.String(),
            price: Type.Number(),
            currency: Type.Union([Type.Literal('USD'), Type.Literal('EUR'), Type.Literal('GBP')]),
            inStock: Type.Boolean(),
            categories: Type.Array(Type.String()),
            dimensions: Type.Optional(Type.Object({width: Type.Number(), height: Type.Number(), depth: Type.Number()})),
          })
        ),
        page: Type.Number(),
        pageSize: Type.Number(),
        total: Type.Number(),
        hasMore: Type.Boolean(),
      })
    ),
  'REALWORLD.to_be_checked': () =>
    compileDecode(
      Type.Object({
        number: Type.Number(),
        negNumber: Type.Number(),
        maxNumber: Type.Number(),
        string: Type.String(),
        longString: Type.String(),
        boolean: Type.Boolean(),
        deeplyNested: Type.Object({foo: Type.String(), num: Type.Number(), bool: Type.Boolean()}),
      })
    ),
  'REALWORLD.user_with_dates': () =>
    compileDecode(
      Type.Object({
        id: Type.Number(),
        name: Type.String(),
        createdAt: wireDate(),
        updatedAt: Type.Optional(wireDate()),
        lastLogin: Type.Object({at: wireDate(), ip: Type.String()}),
      })
    ),
  'REALWORLD.event_payload': () =>
    compileDecode(
      Type.Object({
        id: wireBigInt(),
        type: Type.Union([Type.Literal('signup'), Type.Literal('purchase'), Type.Literal('refund')]),
        occurredAt: wireDate(),
        source: wireUrl(),
        tags: wireSetStrings(),
      })
    ),
  'OBJECTS.simple': () =>
    compileDecode(Type.Object({id: Type.Number(), name: Type.String(), active: Type.Boolean()})),
  'OBJECTS.extra_keys': () =>
    compileDecode(Type.Object({id: Type.Number(), name: Type.String(), active: Type.Boolean()})),
  'OBJECTS.nested': () =>
    compileDecode(
      Type.Object({
        id: Type.String(),
        meta: Type.Object({
          version: Type.Number(),
          flags: Type.Object({beta: Type.Boolean(), strict: Type.Boolean()}),
        }),
        items: Type.Array(Type.Object({key: Type.String(), value: Type.Number()})),
      })
    ),
  'OBJECTS.optional_fields': () =>
    compileDecode(
      Type.Object({
        id: Type.Number(),
        label: Type.Optional(Type.String()),
        count: Type.Optional(Type.Number()),
        note: Type.Optional(Type.String()),
      })
    ),
  'OBJECTS.record_numbers': () => compileDecode(Type.Record(Type.String(), Type.Number())),
  'UNIONS.primitive_union': () => compileDecode(Type.Union([Type.String(), Type.Number(), Type.Boolean()])),
  'UNIONS.discriminated_json': () =>
    compileDecode(
      Type.Union([
        Type.Object({kind: Type.Literal('text'), body: Type.String()}),
        Type.Object({kind: Type.Literal('number'), value: Type.Number(), unit: Type.Optional(Type.String())}),
        Type.Object({kind: Type.Literal('flag'), enabled: Type.Boolean()}),
      ])
    ),
  'UNIONS.discriminated_with_date': () =>
    compileDecode(
      Type.Union([
        Type.Object({kind: Type.Literal('created'), id: Type.Number(), at: wireDate()}),
        Type.Object({kind: Type.Literal('deleted'), id: Type.Number(), reason: Type.String()}),
      ])
    ),
  'UNIONS.nullable_object': () =>
    compileDecode(Type.Union([Type.Object({id: Type.Number(), name: Type.String()}), Type.Null()])),
  'WIRE_TYPES.date': () => compileDecode(wireDate()),
  'WIRE_TYPES.bigint': () => compileDecode(wireBigInt()),
  'WIRE_TYPES.url': () => compileDecode(wireUrl()),
  'WIRE_TYPES.set_strings': () => compileDecode(wireSetStrings()),
  'WIRE_TYPES.map_string_number': () => compileDecode(wireMapStringNumber()),
  'WIRE_TYPES.temporal_instant': () => compileDecode(wireTemporalInstant()),
  'FORMATS.account_signup': () =>
    compileDecode(
      Type.Object({
        id: Type.String({pattern: '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-4[0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$'}),
        email: Type.String({format: 'email'}),
        username: Type.String({minLength: 3, maxLength: 32}),
        age: Type.Integer({minimum: 18, maximum: 120}),
      })
    ),
  'FORMATS.bounded_numbers': () =>
    compileDecode(
      Type.Object({
        score: Type.Number({minimum: 0, maximum: 100}),
        ratio: Type.Number({minimum: 0, maximum: 1}),
        count: Type.Integer({minimum: 1}),
      })
    ),
};
