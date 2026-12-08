// AJV parse benchmark entries: compiled JSON Schema validator returning value or throwing.
// Wire-decoded JS runtime types (Date, bigint, URL, Set, Map, Temporal) are NOT_SUPPORTED:
// AJV validates JSON Schema shapes and has no wire-to-JS-object decoding pipeline.
// TOTAL over every ParseCaseKey.

import Ajv from 'ajv';
import addFormats from 'ajv-formats';
import {NOT_SUPPORTED, type ParseCompetitorCases, type ParseFn} from '../../shared/harness/parseTypes.ts';

function compileParse(schema: object, {formats = false, discriminator = false} = {}): ParseFn {
  const ajv = new Ajv({allErrors: false, discriminator});
  if (formats) addFormats(ajv, {mode: 'full'});
  const validate = ajv.compile(schema);
  return (value: unknown) => {
    if (!validate(value)) throw new Error('validation failed');
    return value;
  };
}

const NO_WIRE_DECODE = NOT_SUPPORTED; // AJV has no wire-to-JS-object decoding (Date, bigint, URL, Set, Map, Temporal)

export const parseCases: ParseCompetitorCases = {
  'REALWORLD.user': () =>
    compileParse({
      type: 'object',
      properties: {
        id: {type: 'number'},
        email: {type: 'string'},
        name: {type: 'string'},
        age: {type: 'number'},
        roles: {type: 'array', items: {enum: ['admin', 'editor', 'user']}},
        active: {type: 'boolean'},
        createdAt: {type: 'string'},
      },
      required: ['id', 'email', 'name', 'roles', 'active', 'createdAt'],
    }),
  'REALWORLD.order': () =>
    compileParse({
      type: 'object',
      properties: {
        id: {type: 'string'},
        customer: {
          type: 'object',
          properties: {id: {type: 'number'}, email: {type: 'string'}},
          required: ['id', 'email'],
        },
        items: {
          type: 'array',
          items: {
            type: 'object',
            properties: {
              sku: {type: 'string'},
              name: {type: 'string'},
              qty: {type: 'number'},
              price: {type: 'number'},
            },
            required: ['sku', 'name', 'qty', 'price'],
          },
        },
        shipping: {
          type: 'object',
          properties: {
            street: {type: 'string'},
            city: {type: 'string'},
            state: {type: 'string'},
            zip: {type: 'string'},
            country: {type: 'string'},
          },
          required: ['street', 'city', 'state', 'zip', 'country'],
        },
        status: {enum: ['pending', 'paid', 'shipped', 'delivered', 'cancelled']},
        total: {type: 'number'},
        note: {type: 'string'},
      },
      required: ['id', 'customer', 'items', 'shipping', 'status', 'total'],
    }),
  'REALWORLD.blog_post': () =>
    compileParse({
      type: 'object',
      properties: {
        id: {type: 'number'},
        title: {type: 'string'},
        slug: {type: 'string'},
        body: {type: 'string'},
        tags: {type: 'array', items: {type: 'string'}},
        author: {
          type: 'object',
          properties: {name: {type: 'string'}, email: {type: 'string'}},
          required: ['name', 'email'],
        },
        published: {type: 'boolean'},
        publishedAt: {type: 'string'},
        meta: {
          type: 'object',
          properties: {views: {type: 'number'}, likes: {type: 'number'}},
          required: ['views', 'likes'],
        },
      },
      required: ['id', 'title', 'slug', 'body', 'tags', 'author', 'published', 'meta'],
    }),
  'REALWORLD.product_page': () =>
    compileParse({
      type: 'object',
      properties: {
        data: {
          type: 'array',
          items: {
            type: 'object',
            properties: {
              id: {type: 'string'},
              name: {type: 'string'},
              description: {type: 'string'},
              price: {type: 'number'},
              currency: {enum: ['USD', 'EUR', 'GBP']},
              inStock: {type: 'boolean'},
              categories: {type: 'array', items: {type: 'string'}},
              dimensions: {
                type: 'object',
                properties: {width: {type: 'number'}, height: {type: 'number'}, depth: {type: 'number'}},
                required: ['width', 'height', 'depth'],
              },
            },
            required: ['id', 'name', 'description', 'price', 'currency', 'inStock', 'categories'],
          },
        },
        page: {type: 'number'},
        pageSize: {type: 'number'},
        total: {type: 'number'},
        hasMore: {type: 'boolean'},
      },
      required: ['data', 'page', 'pageSize', 'total', 'hasMore'],
    }),
  'REALWORLD.to_be_checked': () =>
    compileParse({
      type: 'object',
      properties: {
        number: {type: 'number'},
        negNumber: {type: 'number'},
        maxNumber: {type: 'number'},
        string: {type: 'string'},
        longString: {type: 'string'},
        boolean: {type: 'boolean'},
        deeplyNested: {
          type: 'object',
          properties: {foo: {type: 'string'}, num: {type: 'number'}, bool: {type: 'boolean'}},
          required: ['foo', 'num', 'bool'],
        },
      },
      required: ['number', 'negNumber', 'maxNumber', 'string', 'longString', 'boolean', 'deeplyNested'],
    }),
  'REALWORLD.user_with_dates': NO_WIRE_DECODE,
  'REALWORLD.event_payload': NO_WIRE_DECODE,
  'OBJECTS.simple': () =>
    compileParse({
      type: 'object',
      properties: {id: {type: 'number'}, name: {type: 'string'}, active: {type: 'boolean'}},
      required: ['id', 'name', 'active'],
    }),
  'OBJECTS.extra_keys': () =>
    compileParse({
      type: 'object',
      properties: {id: {type: 'number'}, name: {type: 'string'}, active: {type: 'boolean'}},
      required: ['id', 'name', 'active'],
    }),
  'OBJECTS.nested': () =>
    compileParse({
      type: 'object',
      properties: {
        id: {type: 'string'},
        meta: {
          type: 'object',
          properties: {
            version: {type: 'number'},
            flags: {
              type: 'object',
              properties: {beta: {type: 'boolean'}, strict: {type: 'boolean'}},
              required: ['beta', 'strict'],
            },
          },
          required: ['version', 'flags'],
        },
        items: {
          type: 'array',
          items: {
            type: 'object',
            properties: {key: {type: 'string'}, value: {type: 'number'}},
            required: ['key', 'value'],
          },
        },
      },
      required: ['id', 'meta', 'items'],
    }),
  'OBJECTS.optional_fields': () =>
    compileParse({
      type: 'object',
      properties: {id: {type: 'number'}, label: {type: 'string'}, count: {type: 'number'}, note: {type: 'string'}},
      required: ['id'],
    }),
  'OBJECTS.record_numbers': () =>
    compileParse({type: 'object', additionalProperties: {type: 'number'}}),
  'UNIONS.primitive_union': () =>
    compileParse({type: ['string', 'number', 'boolean']}),
  'UNIONS.discriminated_json': () =>
    compileParse(
      {
        type: 'object',
        discriminator: {propertyName: 'kind'},
        oneOf: [
          {
            type: 'object',
            properties: {kind: {const: 'text'}, body: {type: 'string'}},
            required: ['kind', 'body'],
          },
          {
            type: 'object',
            properties: {kind: {const: 'number'}, value: {type: 'number'}, unit: {type: 'string'}},
            required: ['kind', 'value'],
          },
          {
            type: 'object',
            properties: {kind: {const: 'flag'}, enabled: {type: 'boolean'}},
            required: ['kind', 'enabled'],
          },
        ],
      },
      {discriminator: true}
    ),
  'UNIONS.discriminated_with_date': NO_WIRE_DECODE,
  'UNIONS.nullable_object': () =>
    compileParse({
      anyOf: [
        {type: 'null'},
        {type: 'object', properties: {id: {type: 'number'}, name: {type: 'string'}}, required: ['id', 'name']},
      ],
    }),
  'WIRE_TYPES.date': NO_WIRE_DECODE,
  'WIRE_TYPES.bigint': NO_WIRE_DECODE,
  'WIRE_TYPES.url': NO_WIRE_DECODE,
  'WIRE_TYPES.set_strings': NO_WIRE_DECODE,
  'WIRE_TYPES.map_string_number': NO_WIRE_DECODE,
  'WIRE_TYPES.temporal_instant': NO_WIRE_DECODE,
  'FORMATS.account_signup': () =>
    compileParse(
      {
        type: 'object',
        properties: {
          id: {type: 'string', pattern: '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-4[0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$'},
          email: {type: 'string', format: 'email'},
          username: {type: 'string', minLength: 3, maxLength: 32},
          age: {type: 'integer', minimum: 18, maximum: 120},
        },
        required: ['id', 'email', 'username', 'age'],
      },
      {formats: true}
    ),
  'FORMATS.bounded_numbers': () =>
    compileParse({
      type: 'object',
      properties: {
        score: {type: 'number', minimum: 0, maximum: 100},
        ratio: {type: 'number', minimum: 0, maximum: 1},
        count: {type: 'integer', minimum: 1},
      },
      required: ['score', 'ratio', 'count'],
    }),
};
