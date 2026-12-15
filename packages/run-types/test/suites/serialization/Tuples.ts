import * as TF from '@mionjs/run-types/formats';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import type {SerializationCaseRun} from './types.ts';
import {defineSerializationCase} from '../../util/serializationAsserts.ts';

export const TUPLES: Readonly<Record<string, SerializationCaseRun>> = {
  tuple: defineSerializationCase<[Date, number, string, null, string[], bigint]>({
    title: 'tuple',
    description:
      'Fixed-length mixed tuple [Date, number, string, null, string[], bigint] where the Date slot encodes to an ISO string and the bigint slot to a decimal string, while number, string, null and the string[] slot pass through unchanged.',
    serializeNotes:
      'Per-slot wire transforms: Date↔ISO string and bigint↔decimal string; the decoder restores each slot from its scalar form.',
    mutateEncoder: () => createJsonEncoderFn<[Date, number, string, null, string[], bigint]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<[Date, number, string, null, string[], bigint]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<[Date, number, string, null, string[], bigint]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<[Date, number, string, null, string[], bigint]>(),
    mutateDecoder: () => createJsonDecoderFn<[Date, number, string, null, string[], bigint]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<[Date, number, string, null, string[], bigint]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.tuple({required: [TF.date(), TF.number(), TF.string(), RT.literal(null), RT.array(TF.string()), TF.bigInt()]})
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.tuple({required: [TF.date(), TF.number(), TF.string(), RT.literal(null), RT.array(TF.string()), TF.bigInt()]})
      ),
    getTestData: () => ({
      values: [[new Date('2000-08-06T02:13:00.000Z'), 123, 'hello', null, ['a', 'b', 'c'], BigInt(123)]],
    }),
  }),
  tuple_with_optional: defineSerializationCase<[number, bigint?, boolean?, number?]>({
    title: 'tuple with optionals',
    description:
      'Tuple [number, bigint?, boolean?, number?] with one required leading slot and three trailing optional slots that may be absent and round-trip symmetrically through JSON.',
    serializeNotes:
      'Samples cover the optional bigint slot both present (exercising the bigint-to-decimal-string transform in a tuple slot) and absent; all round-trip with no shape asymmetry.',
    mutateEncoder: () => createJsonEncoderFn<[number, bigint?, boolean?, number?]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<[number, bigint?, boolean?, number?]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<[number, bigint?, boolean?, number?]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<[number, bigint?, boolean?, number?]>(),
    mutateDecoder: () => createJsonDecoderFn<[number, bigint?, boolean?, number?]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<[number, bigint?, boolean?, number?]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () =>
      createJsonEncoderFn(RT.tuple({required: [TF.number()], optional: [TF.bigInt(), RT.boolean(), TF.number()]})),
    schemaDecoder: () =>
      createJsonDecoderFn(RT.tuple({required: [TF.number()], optional: [TF.bigInt(), RT.boolean(), TF.number()]})),
    getTestData: () => ({
      values: [
        [3, undefined, true, 4],
        [446, undefined, undefined, undefined],
        [7, 9007199254740993n, false, 2],
      ],
    }),
    scriptc: {
      skip: 'no-compile',
      reason: 'scriptc cannot compile optional tuple elements (SC2009)',
      version: '0.5.1',
    },
  }),
  tuple_rest_parameter: defineSerializationCase<[number, ...bigint[]]>({
    title: 'tuple rest',
    description:
      'Tuple [number, ...bigint[]] with one fixed number slot and a possibly-empty trailing bigint rest segment, where each rest bigint encodes to a decimal string and rebuilds with BigInt(...) on decode.',
    serializeNotes:
      'Rest bigint elements serialize to decimal strings on the JSON wire and rebuild to bigints on decode; samples cover the rest segment populated and empty.',
    mutateEncoder: () => createJsonEncoderFn<[number, ...bigint[]]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<[number, ...bigint[]]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<[number, ...bigint[]]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<[number, ...bigint[]]>(),
    mutateDecoder: () => createJsonDecoderFn<[number, ...bigint[]]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<[number, ...bigint[]]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.tuple({required: [TF.number()], rest: TF.bigInt()})),
    schemaDecoder: () => createJsonDecoderFn(RT.tuple({required: [TF.number()], rest: TF.bigInt()})),
    getTestData: () => ({values: [[34567, 1n, 2n, 3n], [3]]}),
    scriptc: {
      skip: 'no-run',
      forms: ['mutate - mutate', 'mutate - clone'],
      reason: 'mutate encoder writes wire values into typed slots (generated-code typing work, mutate forms)',
      version: '0.5.1',
    },
  }),
  tuple_bigint_literal: defineSerializationCase<[1n, 2n]>({
    title: 'Bigint literal tuple',
    description: '`[1n, 2n]` encodes both slots to decimal strings, the same transform a plain `bigint` slot takes.',
    serializeNotes:
      'The clone strategy shared an all-literal tuple by reference, so `JSON.stringify` threw on the raw bigints; the per-slot transform now applies on every strategy.',
    mutateEncoder: () => createJsonEncoderFn<[1n, 2n]>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<[1n, 2n]>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<[1n, 2n]>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<[1n, 2n]>(),
    mutateDecoder: () => createJsonDecoderFn<[1n, 2n]>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<[1n, 2n]>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(RT.tuple({required: [RT.literal(1n), RT.literal(2n)]})),
    schemaDecoder: () => createJsonDecoderFn(RT.tuple({required: [RT.literal(1n), RT.literal(2n)]})),
    getTestData: () => ({values: [[1n, 2n]]}),
  }),
  tuple_with_non_serializable: defineSerializationCase<[number, () => any]>({
    title: 'tuple non-serializable slot',
    description:
      'Function-typed tuple slots are unsupported at every serialization family because tuple positions are structural, so rather than silently dropping to lossy null/undefined output the factory is rendered as alwaysThrow.',
    // @mion-downgrade-error json-prepare-function-root
    mutateEncoder: () => createJsonEncoderFn<[number, () => any]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-prepare-clone-function-root
    cloneEncoder: () => createJsonEncoderFn<[number, () => any]>(undefined, {strategy: 'clone'}),
    // @mion-downgrade-error json-prepare-clone-function-root
    compactEncoder: () => createJsonEncoderFn<[number, () => any]>(undefined, {strategy: 'compact'}),
    // @mion-downgrade-error json-restore-function-root
    cloneDecoder: () => createJsonDecoderFn<[number, () => any]>(),
    // @mion-downgrade-error json-restore-function-root
    mutateDecoder: () => createJsonDecoderFn<[number, () => any]>(undefined, {strategy: 'mutate'}),
    // @mion-downgrade-error json-restore-function-root
    compactDecoder: () => createJsonDecoderFn<[number, () => any]>(undefined, {strategy: 'compact'}),
    // Expressible value-first (mirrors validation TUPLE.tuple_with_non_serializable),
    // but a function-typed tuple slot resolves the same alwaysThrow factory — each
    // thunk throws like the type-first form (factoryThrows below); adapter asserts it.
    // @mion-downgrade-error json-prepare-clone-function-root
    schemaEncoder: () => createJsonEncoderFn(RT.tuple({required: [TF.number(), RT.func({ret: RT.any()})]})),
    // @mion-downgrade-error json-restore-function-root
    schemaDecoder: () => createJsonDecoderFn(RT.tuple({required: [TF.number(), RT.func({ret: RT.any()})]})),
    factoryThrows: true,
    getTestData: () => ({values: []}),
  }),
  tuple_circular: defineSerializationCase({
    title: 'tuple circular',
    description:
      'Self-referential root tuple [Date, number, string, null, string[], bigint, TupleCircular?] whose last optional slot recurses into the same tuple, with the Date slot encoding to an ISO string, the bigint slot to a decimal string, and the nested tuple round-tripping recursively through JSON.',
    serializeNotes:
      'A root-level recursive tuple cannot be authored value-first, so all four schema variants are marked not-supported (the object-to-tuple cycle is covered value-first by interface_circular_tuple); the type-first path round-trips with Date-to-ISO-string and bigint-to-decimal-string per-slot transforms.',
    mutateEncoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonEncoderFn<TupleCircular>(undefined, {strategy: 'mutate'});
    },
    cloneEncoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonEncoderFn<TupleCircular>(undefined, {strategy: 'clone'});
    },
    compactEncoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonEncoderFn<TupleCircular>(undefined, {strategy: 'compact'});
    },
    cloneDecoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonDecoderFn<TupleCircular>();
    },
    mutateDecoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonDecoderFn<TupleCircular>(undefined, {strategy: 'mutate'});
    },
    compactDecoder: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      return createJsonDecoderFn<TupleCircular>(undefined, {strategy: 'compact'});
    },
    // A ROOT-level recursive tuple can't be authored value-first — `circular(self =>
    // tuple({required: [...], optional: [self]}))` hits TS2589 (TS can't build a recursive tuple type via
    // the mapping). Covered type-first here; the object→tuple cycle is covered
    // value-first by interface_circular_tuple. Mirrors validation TUPLE.tuple_circular.
    schemaEncoder: 'not-supported',
    schemaDecoder: 'not-supported',
    getTestData: () => {
      type TupleCircular = [Date, number, string, null, string[], bigint, TupleCircular?];
      const tDeep: TupleCircular = [
        new Date('2000-08-06T02:13:00.000Z'),
        456,
        'world',
        null,
        ['x', 'y', 'z'],
        BigInt(456),
        undefined,
      ];
      const typeValue: TupleCircular = [
        new Date('2000-08-06T02:13:00.000Z'),
        123,
        'hello',
        null,
        ['a', 'b', 'c'],
        BigInt(123),
        tDeep,
      ];
      return {values: [typeValue]};
    },
    scriptc: {
      skip: 'no-compile',
      reason: 'scriptc cannot compile optional tuple elements (SC2009)',
      version: '0.5.1',
    },
  }),
  interface_circular_tuple: defineSerializationCase({
    title: 'interface circular tuple',
    description:
      'Recursive interface whose optional `parent` is a [string, ICircularTuple] tuple forming an object-to-tuple cycle where every slot is serializable, so the whole graph round-trips symmetrically through JSON with the value-first schema mirroring the type via RT.circular.',
    mutateEncoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonEncoderFn<ICircularTuple>(undefined, {strategy: 'mutate'});
    },
    cloneEncoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonEncoderFn<ICircularTuple>(undefined, {strategy: 'clone'});
    },
    compactEncoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonEncoderFn<ICircularTuple>(undefined, {strategy: 'compact'});
    },
    cloneDecoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonDecoderFn<ICircularTuple>();
    },
    mutateDecoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonDecoderFn<ICircularTuple>(undefined, {strategy: 'mutate'});
    },
    compactDecoder: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      return createJsonDecoderFn<ICircularTuple>(undefined, {strategy: 'compact'});
    },
    schemaEncoder: () =>
      createJsonEncoderFn(
        RT.circular(RT.object({name: TF.string(), parent: RT.optional(RT.tuple({required: [TF.string(), RT.self()]}))}))
      ),
    schemaDecoder: () =>
      createJsonDecoderFn(
        RT.circular(RT.object({name: TF.string(), parent: RT.optional(RT.tuple({required: [TF.string(), RT.self()]}))}))
      ),
    getTestData: () => {
      interface ICircularTuple {
        name: string;
        parent?: [string, ICircularTuple];
      }
      const obj1: ICircularTuple = {name: 'hello', parent: ['world', {name: 'world'}]};
      const obj2: ICircularTuple = {name: 'hello', parent: ['world', {name: 'world', parent: ['hello', obj1]}]};
      return {values: [obj1, obj2]};
    },
  }),
};
