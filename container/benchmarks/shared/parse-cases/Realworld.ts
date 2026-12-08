// Real-world wire DTO scenarios for parse benchmarks (zero library imports).

import type {SharedParseCase} from './types.ts';

export type {
  User as ParseUser,
  Order as ParseOrder,
  BlogPost as ParseBlogPost,
  ProductPage as ParseProductPage,
  ToBeChecked as ParseToBeChecked,
} from '../cases/realworld/index.ts';

export interface ParseUserWithDates {
  id: number;
  name: string;
  createdAt: Date;
  updatedAt?: Date;
  lastLogin: {at: Date; ip: string};
}

export interface ParseEventPayload {
  id: bigint;
  type: 'signup' | 'purchase' | 'refund';
  occurredAt: Date;
  source: URL;
  tags: Set<string>;
}

const ISO_A = '2026-07-01T12:00:00.000Z';
const ISO_B = '2026-07-02T15:30:00.000Z';

const wireUser = (over: Record<string, unknown> = {}) => ({
  id: 1,
  email: 'ann@example.com',
  name: 'Ann',
  roles: ['user'],
  active: true,
  createdAt: ISO_A,
  ...over,
});

const wireOrder = (over: Record<string, unknown> = {}) => ({
  id: 'ord-1001',
  customer: {id: 42, email: 'buyer@example.com'},
  items: [
    {sku: 'SKU-1', name: 'Keyboard', qty: 1, price: 99.5},
    {sku: 'SKU-2', name: 'Mouse', qty: 2, price: 35},
  ],
  shipping: {street: '123 Main', city: 'Austin', state: 'TX', zip: '78701', country: 'US'},
  status: 'paid',
  total: 169.5,
  ...over,
});

const wireBlogPost = (over: Record<string, unknown> = {}) => ({
  id: 7,
  title: 'Fused Parse',
  slug: 'fused-parse',
  body: 'Single-pass wire decode and validation.',
  tags: ['ts', 'perf'],
  author: {name: 'Ada', email: 'ada@example.com'},
  published: true,
  meta: {views: 1200, likes: 85},
  ...over,
});

const wireProduct = (id: string, over: Record<string, unknown> = {}) => ({
  id,
  name: `Product ${id}`,
  description: 'A sturdy gadget for everyday use.',
  price: 49.99,
  currency: 'USD',
  inStock: true,
  categories: ['hardware', 'office'],
  ...over,
});

const wireToBeChecked = (over: Record<string, unknown> = {}) => ({
  number: 1,
  negNumber: -1,
  maxNumber: Number.MAX_VALUE,
  string: 'string',
  longString: 'Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore.',
  boolean: true,
  deeplyNested: {foo: 'bar', num: 1, bool: false},
  ...over,
});

export const REALWORLD = {
  user: {
    getSamples: () => ({
      valid: [
        wireUser(),
        wireUser({age: 30, roles: ['admin', 'editor'], extraWireField: 'ignored-or-stripped'}),
      ],
      invalid: [
        wireUser({roles: ['superuser']}),
        wireUser({id: '1'}),
        null,
      ],
    }),
  },
  order: {
    getSamples: () => ({
      valid: [
        wireOrder(),
        wireOrder({note: 'Leave at door', status: 'shipped'}),
      ],
      invalid: [
        wireOrder({status: 'unknown'}),
        wireOrder({items: [{sku: 'SKU-1', name: 'Keyboard', qty: '1', price: 99.5}]}),
        wireOrder({shipping: {street: '123 Main'}}),
      ],
    }),
  },
  blog_post: {
    getSamples: () => ({
      valid: [
        wireBlogPost(),
        wireBlogPost({publishedAt: ISO_A, tags: []}),
      ],
      invalid: [
        wireBlogPost({meta: {views: '1200', likes: 85}}),
        wireBlogPost({author: {name: 'Ada'}}),
      ],
    }),
  },
  product_page: {
    getSamples: () => ({
      valid: [
        {
          data: [
            wireProduct('p-1'),
            wireProduct('p-2', {currency: 'EUR', dimensions: {width: 10, height: 5, depth: 3}}),
            wireProduct('p-3', {inStock: false}),
          ],
          page: 1,
          pageSize: 20,
          total: 3,
          hasMore: false,
        },
      ],
      invalid: [
        {
          data: [wireProduct('p-1', {currency: 'JPY'})],
          page: 1,
          pageSize: 20,
          total: 1,
          hasMore: false,
        },
        {data: 'not-array', page: 1, pageSize: 20, total: 0, hasMore: false},
      ],
    }),
  },
  to_be_checked: {
    getSamples: () => ({
      valid: [wireToBeChecked()],
      invalid: [
        wireToBeChecked({deeplyNested: {foo: 'bar', num: '1', bool: false}}),
        wireToBeChecked({number: '1'}),
      ],
    }),
  },
  user_with_dates: {
    getSamples: () => ({
      valid: [
        {id: 1, name: 'Ada', createdAt: ISO_A, lastLogin: {at: ISO_B, ip: '10.0.0.1'}},
        {id: 2, name: 'Grace', createdAt: ISO_A, updatedAt: ISO_B, lastLogin: {at: ISO_B, ip: '10.0.0.2'}},
      ],
      invalid: [
        {id: 1, name: 'Ada', createdAt: 'not-a-date', lastLogin: {at: ISO_B, ip: '10.0.0.1'}},
        {id: 1, name: 'Ada', createdAt: ISO_A, lastLogin: {at: 12345, ip: '10.0.0.1'}},
      ],
    }),
    verifyDecoded: (decoded: unknown) => {
      const user = decoded as ParseUserWithDates;
      return (
        user != null &&
        typeof user === 'object' &&
        user.createdAt instanceof Date &&
        !Number.isNaN(user.createdAt.getTime()) &&
        user.lastLogin?.at instanceof Date &&
        !Number.isNaN(user.lastLogin.at.getTime()) &&
        (user.updatedAt === undefined || (user.updatedAt instanceof Date && !Number.isNaN(user.updatedAt.getTime())))
      );
    },
  },
  event_payload: {
    getSamples: () => ({
      valid: [
        {
          id: '9007199254740993',
          type: 'purchase',
          occurredAt: ISO_A,
          source: 'https://mion.io/checkout',
          tags: ['web', 'promo'],
        },
        {
          id: '42',
          type: 'signup',
          occurredAt: ISO_B,
          source: 'https://mion.io/signup',
          tags: [],
        },
      ],
      invalid: [
        {id: 'not-bigint', type: 'purchase', occurredAt: ISO_A, source: 'https://mion.io', tags: ['web']},
        {id: '42', type: 'purchase', occurredAt: ISO_A, source: 'not a url', tags: ['web']},
        {id: '42', type: 'other', occurredAt: ISO_A, source: 'https://mion.io', tags: ['web']},
      ],
    }),
    verifyDecoded: (decoded: unknown) => {
      const event = decoded as ParseEventPayload;
      return (
        event != null &&
        typeof event === 'object' &&
        typeof event.id === 'bigint' &&
        event.occurredAt instanceof Date &&
        !Number.isNaN(event.occurredAt.getTime()) &&
        event.source instanceof URL &&
        event.tags instanceof Set
      );
    },
  },
} satisfies Record<string, SharedParseCase>;
