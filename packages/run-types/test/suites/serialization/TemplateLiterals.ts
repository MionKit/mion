import * as TF from '@mionjs/run-types/formats';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import type {SerializationCaseRun, SerializationData} from './types.ts';
import {defineSerializationCase} from '../../util/serializationAsserts.ts';

export const TEMPLATE_LITERALS: Readonly<Record<string, SerializationCaseRun>> = {
  url_string: defineSerializationCase<`api/users/${number}`>({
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
  }),
  url_in_object: defineSerializationCase<{url: `api/user/${number}`; method: string}>({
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
  }),
  url_index_key: defineSerializationCase<{[key: `api/${string}`]: number}>({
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
    getTestData: (): SerializationData<{[key: `api/${string}`]: number}> => ({
      values: [{}, {'api/users': 1, 'api/posts': 2}, {'api/v1/users': 7, 'api/admin': 0}],
    }),
  }),
  url_index_key_with_named: defineSerializationCase<{meta: string; [key: `api/${string}`]: string | number}>({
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
    getTestData: (): SerializationData<{meta: string; [key: `api/${string}`]: string | number}> => ({
      values: [{meta: 'a'}, {meta: 'b', 'api/users': 1}, {meta: 'c', 'api/users': 1, 'api/posts': 2}],
    }),
  }),
};
