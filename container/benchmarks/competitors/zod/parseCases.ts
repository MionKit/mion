// Zod v4 parse benchmark entries: compiled `schema.parse(v)` over wire inputs.
// TOTAL over every ParseCaseKey.

import {z} from 'zod';
import type {ParseCompetitorCases} from '../../shared/harness/parseTypes.ts';

const wireDate = () => z.iso.datetime().transform((raw) => new Date(raw));
const wireBigInt = () =>
  z
    .string()
    .regex(/^-?\d+$/)
    .transform((raw) => BigInt(raw));
const wireUrl = () => z.url().transform((raw) => new URL(raw));

const compileParse = (schema: z.ZodType) => {
  const compiled = z.compile(schema);
  return (value: unknown) => compiled.parse(value);
};

export const parseCases: ParseCompetitorCases = {
  'REALWORLD.user': () =>
    compileParse(
      z.object({
        id: z.number(),
        email: z.string(),
        name: z.string(),
        age: z.number().optional(),
        roles: z.array(z.union([z.literal('admin'), z.literal('editor'), z.literal('user')])),
        active: z.boolean(),
        createdAt: z.string(),
      })
    ),
  'REALWORLD.order': () =>
    compileParse(
      z.object({
        id: z.string(),
        customer: z.object({id: z.number(), email: z.string()}),
        items: z.array(z.object({sku: z.string(), name: z.string(), qty: z.number(), price: z.number()})),
        shipping: z.object({
          street: z.string(),
          city: z.string(),
          state: z.string(),
          zip: z.string(),
          country: z.string(),
        }),
        status: z.union([
          z.literal('pending'),
          z.literal('paid'),
          z.literal('shipped'),
          z.literal('delivered'),
          z.literal('cancelled'),
        ]),
        total: z.number(),
        note: z.string().optional(),
      })
    ),
  'REALWORLD.blog_post': () =>
    compileParse(
      z.object({
        id: z.number(),
        title: z.string(),
        slug: z.string(),
        body: z.string(),
        tags: z.array(z.string()),
        author: z.object({name: z.string(), email: z.string()}),
        published: z.boolean(),
        publishedAt: z.string().optional(),
        meta: z.object({views: z.number(), likes: z.number()}),
      })
    ),
  'REALWORLD.product_page': () =>
    compileParse(
      z.object({
        data: z.array(
          z.object({
            id: z.string(),
            name: z.string(),
            description: z.string(),
            price: z.number(),
            currency: z.union([z.literal('USD'), z.literal('EUR'), z.literal('GBP')]),
            inStock: z.boolean(),
            categories: z.array(z.string()),
            dimensions: z.object({width: z.number(), height: z.number(), depth: z.number()}).optional(),
          })
        ),
        page: z.number(),
        pageSize: z.number(),
        total: z.number(),
        hasMore: z.boolean(),
      })
    ),
  'REALWORLD.to_be_checked': () =>
    compileParse(
      z.object({
        number: z.number(),
        negNumber: z.number(),
        maxNumber: z.number(),
        string: z.string(),
        longString: z.string(),
        boolean: z.boolean(),
        deeplyNested: z.object({foo: z.string(), num: z.number(), bool: z.boolean()}),
      })
    ),
  'REALWORLD.user_with_dates': () =>
    compileParse(
      z.object({
        id: z.number(),
        name: z.string(),
        createdAt: wireDate(),
        updatedAt: wireDate().optional(),
        lastLogin: z.object({at: wireDate(), ip: z.string()}),
      })
    ),
  'REALWORLD.event_payload': () =>
    compileParse(
      z.object({
        id: wireBigInt(),
        type: z.union([z.literal('signup'), z.literal('purchase'), z.literal('refund')]),
        occurredAt: wireDate(),
        source: wireUrl(),
        tags: z.array(z.string()).transform((arr) => new Set(arr)),
      })
    ),
  'OBJECTS.simple': () =>
    compileParse(z.object({id: z.number(), name: z.string(), active: z.boolean()})),
  'OBJECTS.extra_keys': () =>
    compileParse(z.object({id: z.number(), name: z.string(), active: z.boolean()})),
  'OBJECTS.nested': () =>
    compileParse(
      z.object({
        id: z.string(),
        meta: z.object({version: z.number(), flags: z.object({beta: z.boolean(), strict: z.boolean()})}),
        items: z.array(z.object({key: z.string(), value: z.number()})),
      })
    ),
  'OBJECTS.optional_fields': () =>
    compileParse(
      z.object({
        id: z.number(),
        label: z.string().optional(),
        count: z.number().optional(),
        note: z.string().optional(),
      })
    ),
  'OBJECTS.record_numbers': () => compileParse(z.record(z.string(), z.number())),
  'UNIONS.primitive_union': () => compileParse(z.union([z.string(), z.number(), z.boolean()])),
  'UNIONS.discriminated_json': () =>
    compileParse(
      z.discriminatedUnion('kind', [
        z.object({kind: z.literal('text'), body: z.string()}),
        z.object({kind: z.literal('number'), value: z.number(), unit: z.string().optional()}),
        z.object({kind: z.literal('flag'), enabled: z.boolean()}),
      ])
    ),
  'UNIONS.discriminated_with_date': () =>
    compileParse(
      z.discriminatedUnion('kind', [
        z.object({kind: z.literal('created'), id: z.number(), at: wireDate()}),
        z.object({kind: z.literal('deleted'), id: z.number(), reason: z.string()}),
      ])
    ),
  'UNIONS.nullable_object': () =>
    compileParse(z.object({id: z.number(), name: z.string()}).nullable()),
  'WIRE_TYPES.date': () => compileParse(wireDate()),
  'WIRE_TYPES.bigint': () => compileParse(wireBigInt()),
  'WIRE_TYPES.url': () => compileParse(wireUrl()),
  'WIRE_TYPES.set_strings': () => compileParse(z.array(z.string()).transform((arr) => new Set(arr))),
  'WIRE_TYPES.map_string_number': () =>
    compileParse(z.array(z.tuple([z.string(), z.number()])).transform((entries) => new Map(entries))),
  'WIRE_TYPES.temporal_instant': () =>
    compileParse(z.string().transform((raw) => Temporal.Instant.from(raw))),
  'FORMATS.account_signup': () =>
    compileParse(
      z.object({
        id: z.uuid({version: 'v4'}),
        email: z.email(),
        username: z.string().min(3).max(32),
        age: z.number().int().min(18).max(120),
      })
    ),
  'FORMATS.bounded_numbers': () =>
    compileParse(
      z.object({
        score: z.number().min(0).max(100),
        ratio: z.number().min(0).max(1),
        count: z.number().int().min(1),
      })
    ),
};
