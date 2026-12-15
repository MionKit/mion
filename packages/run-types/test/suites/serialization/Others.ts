import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import type {SerializationCaseRun} from './types.ts';
import {defineSerializationCase} from '../../util/serializationAsserts.ts';

export const OTHERS: Readonly<Record<string, SerializationCaseRun>> = {
  promise_jsonStringify_error: defineSerializationCase<Promise<string>>({
    title: 'Root Promise',
    description:
      'A root `Promise<string>` is non-serializable, so the Go pipeline renders the factory as alwaysThrow and every encoder / decoder invocation throws.',
    serializeNotes: [
      'No value-first builder exists for Promise, so all schema variants are not-supported.',
      'Test data is empty since the factory throws before any round-trip.',
    ],
    // @mion-downgrade-error json-prepare-non-data-root
    mutateEncoder: () => createJsonEncoderFn<Promise<string>>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    cloneEncoder: () => createJsonEncoderFn<Promise<string>>(undefined, {strategy: 'clone'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    compactEncoder: () => createJsonEncoderFn<Promise<string>>(undefined, {strategy: 'compact'}),
    // @mion-downgrade-error json-restore-non-data-root
    cloneDecoder: () => createJsonDecoderFn<Promise<string>>(),
    // @mion-downgrade-error json-restore-non-data-root
    mutateDecoder: () => createJsonDecoderFn<Promise<string>>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-restore-non-data-root
    compactDecoder: () => createJsonDecoderFn<Promise<string>>(undefined, {strategy: 'compact'}),
    // Promise has no value-first builder and is non-serializable.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    factoryThrows: true,
    getTestData: () => ({values: []}),
  }),
  non_serializable: defineSerializationCase<Int8Array>({
    title: 'Root Int8Array',
    description:
      'A root `Int8Array` is non-serializable, so the factory renders as alwaysThrow and every encoder / decoder invocation throws for JSON.',
    serializeNotes:
      'No value-first builder exists for Int8Array, so all schema variants are not-supported and test data is empty.',
    // @mion-downgrade-error json-prepare-non-data-root
    mutateEncoder: () => createJsonEncoderFn<Int8Array>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    cloneEncoder: () => createJsonEncoderFn<Int8Array>(undefined, {strategy: 'clone'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    compactEncoder: () => createJsonEncoderFn<Int8Array>(undefined, {strategy: 'compact'}),
    // @mion-downgrade-error json-restore-non-data-root
    cloneDecoder: () => createJsonDecoderFn<Int8Array>(),
    // @mion-downgrade-error json-restore-non-data-root
    mutateDecoder: () => createJsonDecoderFn<Int8Array>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-restore-non-data-root
    compactDecoder: () => createJsonDecoderFn<Int8Array>(undefined, {strategy: 'compact'}),
    // Int8Array has no value-first builder and is non-serializable.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    factoryThrows: true,
    getTestData: () => ({values: []}),
  }),
  non_serializable_interface: defineSerializationCase<{a: Int8Array; b: string}, {b: string}>({
    title: 'Int8Array in interface',
    description:
      'An interface member of a non-serializable type (`Int8Array`) is DROPPED, matching `DataOnly<{a: Int8Array; b: string}>` = `{b: string}`: every encoder serializes the remaining shape and the member round-trips away (a build-time `-non-data-property-dropped` Warning flags the drop). A ROOT array or tuple of them cannot drop anything and alwaysThrows; an object whose every member drops alwaysThrows too (`-all-members-skipped-root`).',
    serializeNotes: [
      'The `a` member is directly DataOnly-stripped, so it is dropped from the serialized form across every strategy. The mutate path `delete`s it so `JSON.stringify` cannot leak the typed array as a plain object — its output matches clone.',
      'No value-first builder can express the `Int8Array` member, so the schema variants stay not-supported.',
    ],
    mutateEncoder: () => createJsonEncoderFn<{a: Int8Array; b: string}>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<{a: Int8Array; b: string}>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<{a: Int8Array; b: string}>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<{a: Int8Array; b: string}>(),
    mutateDecoder: () => createJsonDecoderFn<{a: Int8Array; b: string}>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<{a: Int8Array; b: string}>(undefined, {strategy: 'compact'}),
    // No value-first builder for Int8Array, so the enclosing object is inexpressible.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    // `a` is dropped, so every value round-trips to its `b` alone (the data-only projection).
    getTestData: () => ({values: [{a: new Int8Array([1, 2, 3]), b: 'x'}], deserializedValues: [{b: 'x'}]}),
    scriptc: {
      skip: 'no-run',
      forms: ['mutate - mutate', 'mutate - clone', 'clone - mutate', 'clone - clone', 'compact'],
      reason: 'scriptc rejects Int8Array values passed through generic object types',
      version: '0.5.1',
    },
  }),
  non_serializable_array: defineSerializationCase<Int8Array[]>({
    title: 'Int8Array in array',
    description:
      'An array of non-serializable `Int8Array` elements renders the factory as alwaysThrow because a non-serializable element is a propagating position, so every encoder / decoder invocation throws for JSON.',
    serializeNotes:
      'No value-first builder can express the enclosing array, so all schema variants are not-supported and test data is empty.',
    // @mion-downgrade-error json-prepare-non-data-root
    mutateEncoder: () => createJsonEncoderFn<Int8Array[]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    cloneEncoder: () => createJsonEncoderFn<Int8Array[]>(undefined, {strategy: 'clone'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    compactEncoder: () => createJsonEncoderFn<Int8Array[]>(undefined, {strategy: 'compact'}),
    // @mion-downgrade-error json-restore-non-data-root
    cloneDecoder: () => createJsonDecoderFn<Int8Array[]>(),
    // @mion-downgrade-error json-restore-non-data-root
    mutateDecoder: () => createJsonDecoderFn<Int8Array[]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-restore-non-data-root
    compactDecoder: () => createJsonDecoderFn<Int8Array[]>(undefined, {strategy: 'compact'}),
    // No value-first builder for Int8Array, so the enclosing array is inexpressible.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    factoryThrows: true,
    getTestData: () => ({values: []}),
  }),
  non_serializable_tuple: defineSerializationCase<[Int8Array]>({
    title: 'Int8Array in tuple',
    description:
      'A tuple with a non-serializable `Int8Array` slot renders the factory as alwaysThrow because a non-serializable tuple slot is a propagating position, so every encoder / decoder invocation throws for JSON.',
    serializeNotes:
      'No value-first builder can express the enclosing tuple, so all schema variants are not-supported and test data is empty.',
    // @mion-downgrade-error json-prepare-non-data-root
    mutateEncoder: () => createJsonEncoderFn<[Int8Array]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    cloneEncoder: () => createJsonEncoderFn<[Int8Array]>(undefined, {strategy: 'clone'}),
    // @mion-downgrade-error json-prepare-clone-non-data-root
    compactEncoder: () => createJsonEncoderFn<[Int8Array]>(undefined, {strategy: 'compact'}),
    // @mion-downgrade-error json-restore-non-data-root
    cloneDecoder: () => createJsonDecoderFn<[Int8Array]>(),
    // @mion-downgrade-error json-restore-non-data-root
    mutateDecoder: () => createJsonDecoderFn<[Int8Array]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-restore-non-data-root
    compactDecoder: () => createJsonDecoderFn<[Int8Array]>(undefined, {strategy: 'compact'}),
    // No value-first builder for Int8Array, so the enclosing tuple is inexpressible.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    factoryThrows: true,
    getTestData: () => ({values: []}),
  }),
};
