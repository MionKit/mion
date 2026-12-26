import * as TF from '@mionjs/run-types/formats';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import type {SerializationCase} from './types.ts';

export const TEMPLATE_LITERALS = {
  url_string: {
    title: 'Root template literal',
    description:
      'Root template-literal type `` `api/users/${number}` `` round-trips identically through JSON as a plain string, with samples covering integer, negative, fractional, and max-safe-integer interpolations.',
    serializeNotes:
      'A template literal is a string subtype on the wire — no pattern-specific transform applies; it serializes exactly like a `string`.',
    mutateEncoder: () => createJsonEncoderFn<`api/users/${number}`>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<`api/users/${number}`>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<`api/users/${number}`>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<`api/users/${number}`>(),
    mutateDecoder: () => createJsonDecoderFn<`api/users/${number}`>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<`api/users/${number}`>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.templateLiteral(['api/users/', TF.number()])),
    schemaDecoder: () => createJsonDecoderFn(RT.templateLiteral(['api/users/', TF.number()])),
    getTestData: () => ({
      values: [
        'api/users/0',
        'api/users/1',
        'api/users/42',
        'api/users/-7',
        'api/users/3.14',
        `api/users/${Number.MAX_SAFE_INTEGER}`,
      ],
    }),
  },
  url_in_object: {
    title: 'Template literal property',
    description:
      'Object with a template-literal-typed `url` property plus a plain `method: string` round-trips identically through JSON as plain strings.',
    mutateEncoder: () => createJsonEncoderFn<{url: `api/user/${number}`; method: string}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{url: `api/user/${number}`; method: string}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{url: `api/user/${number}`; method: string}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{url: `api/user/${number}`; method: string}>(),
    mutateDecoder: () => createJsonDecoderFn<{url: `api/user/${number}`; method: string}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{url: `api/user/${number}`; method: string}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(RT.object({url: RT.templateLiteral(['api/user/', TF.number()]), method: TF.string()})),
    schemaDecoder: () =>
      createJsonDecoderFn(RT.object({url: RT.templateLiteral(['api/user/', TF.number()]), method: TF.string()})),
    getTestData: () => ({
      values: [
        {url: 'api/user/1', method: 'GET'},
        {url: 'api/user/42', method: 'POST'},
        {url: 'api/user/-7', method: 'DELETE'},
      ],
    }),
  },
  url_index_key: {
    title: 'Template literal index key',
    description:
      'Record whose index-signature key is a template literal `` `api/${string}` `` with `number` values round-trips as a plain key/value object through JSON, including the empty-object case.',
    serializeNotes:
      'The template-literal key constrains which property names are valid but is not encoded separately — entries serialize as ordinary string-keyed members.',
    scriptc: {
      skip: 'no-compile',
      reason: 'scriptc cannot compile template-literal index signature in JsonEncoderFn<T> (SC2009)',
      version: '0.5.1',
    },
    mutateEncoder: () => createJsonEncoderFn<{[key: `api/${string}`]: number}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{[key: `api/${string}`]: number}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{[key: `api/${string}`]: number}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{[key: `api/${string}`]: number}>(),
    mutateDecoder: () => createJsonDecoderFn<{[key: `api/${string}`]: number}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{[key: `api/${string}`]: number}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.record(RT.templateLiteral(['api/', TF.string()]), TF.number())),
    schemaDecoder: () => createJsonDecoderFn(RT.record(RT.templateLiteral(['api/', TF.string()]), TF.number())),
    getTestData: () => ({values: [{}, {'api/users': 1, 'api/posts': 2}, {'api/v1/users': 7, 'api/admin': 0}]}),
  },
  url_index_key_with_named: {
    title: 'Index key with named sibling',
    description:
      'Object combining a template-literal-keyed index signature (`` `api/${string}` `` → `string | number`) with a sibling named `meta: string` resolves to an intersection of the keyed record and an object carrying the named prop, round-tripping as a plain object through JSON.',
    scriptc: {
      skip: 'no-compile',
      reason: 'scriptc cannot compile template-literal index signature in JsonEncoderFn<T> (SC2009)',
      version: '0.5.1',
    },
    mutateEncoder: () =>
      createJsonEncoderFn<{meta: string; [key: `api/${string}`]: string | number}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<{meta: string; [key: `api/${string}`]: string | number}>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<{meta: string; [key: `api/${string}`]: string | number}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{meta: string; [key: `api/${string}`]: string | number}>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{meta: string; [key: `api/${string}`]: string | number}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<{meta: string; [key: `api/${string}`]: string | number}>(undefined, {strategy: 'compact'}),
    // Index signature + sibling named prop = intersection of the template-literal-keyed
    // record with an object carrying the named props (mirrors validation Object.ts
    // index_signature_named_props composed with the template-literal index key).
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.intersection(
          RT.record(RT.templateLiteral(['api/', TF.string()]), RT.union([TF.string(), TF.number()])),
          RT.object({meta: TF.string()})
        )
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.intersection(
          RT.record(RT.templateLiteral(['api/', TF.string()]), RT.union([TF.string(), TF.number()])),
          RT.object({meta: TF.string()})
        )
      ),
    getTestData: () => ({
      values: [{meta: 'a'}, {meta: 'b', 'api/users': 1}, {meta: 'c', 'api/users': 1, 'api/posts': 2}],
    }),
  },
  branded: {
    title: 'Branded template literal',
    description: 'A branded template literal round-trips as the plain string, not as an object of its characters.',
    mutateEncoder: () => createJsonEncoderFn<`id-${string}` & {readonly __brand: 'Id'}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<`id-${string}` & {readonly __brand: 'Id'}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<`id-${string}` & {readonly __brand: 'Id'}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<`id-${string}` & {readonly __brand: 'Id'}>(),
    mutateDecoder: () => createJsonDecoderFn<`id-${string}` & {readonly __brand: 'Id'}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<`id-${string}` & {readonly __brand: 'Id'}>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')})))
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')})))
      ),
    getTestData: () => ({values: ['id-1', 'id-']}),
  },
  branded_nested: {
    title: 'Branded template literals, nested',
    description: 'Branded template literals as a property, an array item and a union member round-trip as plain strings.',
    mutateEncoder: () =>
      createJsonEncoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(undefined, {strategy: 'compact'}),
    cloneDecoder: () =>
      createJsonDecoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(),
    mutateDecoder: () =>
      createJsonDecoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<{
        id: `id-${string}` & {readonly __brand: 'Id'};
        list: (`n-${number}` & {readonly __brand: 'Num'})[];
        state: (`id-${string}` & {readonly __brand: 'Id'}) | 'none';
      }>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.object({
          id: RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
          list: RT.array(
            RT.intersection(RT.templateLiteral(['n-', TF.number()]), RT.readonly(RT.object({__brand: RT.literal('Num')})))
          ),
          state: RT.union([
            RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
            RT.literal('none'),
          ]),
        })
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.object({
          id: RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
          list: RT.array(
            RT.intersection(RT.templateLiteral(['n-', TF.number()]), RT.readonly(RT.object({__brand: RT.literal('Num')})))
          ),
          state: RT.union([
            RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
            RT.literal('none'),
          ]),
        })
      ),
    getTestData: () => ({
      values: [
        {id: 'id-1', list: ['n-1'], state: 'none'},
        {id: 'id-1', list: [], state: 'id-2'},
      ],
    }),
  },
  branded_index_key: {
    title: 'Branded template literal index key',
    description: 'A record keyed by a branded template literal round-trips its entries like the same record without the brand.',
    mutateEncoder: () =>
      createJsonEncoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () =>
      createJsonEncoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(undefined, {strategy: 'clone'}),
    compactEncoder: () =>
      createJsonEncoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(),
    mutateDecoder: () =>
      createJsonDecoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(undefined, {strategy: 'mutate'}),
    compactDecoder: () =>
      createJsonDecoderFn<Record<`id-${string}` & {readonly __brand: 'Id'}, number>>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.record(
          RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
          TF.number()
        )
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.record(
          RT.intersection(RT.templateLiteral(['id-', TF.string()]), RT.readonly(RT.object({__brand: RT.literal('Id')}))),
          TF.number()
        )
      ),
    getTestData: () => ({values: [{}, {'id-1': 1, 'id-2': 2}]}),
  },
} as const satisfies Record<string, SerializationCase>;
