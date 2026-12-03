import * as TF from '@mionjs/run-types/formats';
import type {SerializationCase} from './types.ts';
import '@mionjs/run-types/formats';
import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';
import {LARGE_BIGINTS, largeBigintFormatSamples, withLargeBigints} from '../largeNumbers.ts';

export const BIGINT_FORMAT = {
  bigint_positive_string: {
    title: 'TF.BigPositive',
    description:
      'JSON (de)serialization of TF.BigPositive (TF.BigInt<{min:0n}>, lower bound only); JSON serializes the bigint as a decimal string.',
    serializeNotes: [
      'JSON carries the decimal string form (no bigint primitive); the >64-bit sample proves the string form is lossless beyond the native int widths.',
    ],
    mutateEncoder: () => createJsonEncoderFn<TF.BigPositive>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<TF.BigPositive>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<TF.BigPositive>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<TF.BigPositive>(),
    mutateDecoder: () => createJsonDecoderFn<TF.BigPositive>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<TF.BigPositive>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(TF.bigPositive()),
    schemaDecoder: () => createJsonDecoderFn(TF.bigPositive()),
    getTestData: () =>
      withLargeBigints(
        [0n, 42n, 123456789012345678901234567890n],
        (sample) => sample,
        LARGE_BIGINTS.filter((sample) => sample >= 0n)
      ),
  },
  bigint_int64: {
    title: 'TF.BigInt64',
    description: 'JSON (de)serialization of TF.BigInt64 (signed 64-bit range); JSON serializes the bigint as a decimal string.',
    mutateEncoder: () => createJsonEncoderFn<TF.BigInt64>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<TF.BigInt64>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<TF.BigInt64>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<TF.BigInt64>(),
    mutateDecoder: () => createJsonDecoderFn<TF.BigInt64>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<TF.BigInt64>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(TF.bigInt64()),
    schemaDecoder: () => createJsonDecoderFn(TF.bigInt64()),
    getTestData: () => withLargeBigints([0n], (sample) => sample, largeBigintFormatSamples('int64').valid),
  },
  bigint_uint64: {
    title: 'TF.BigUInt64',
    description:
      'JSON (de)serialization of TF.BigUInt64 (unsigned 64-bit range); JSON serializes the bigint as a decimal string.',
    mutateEncoder: () => createJsonEncoderFn<TF.BigUInt64>(undefined, {strategy: 'mutate'}),
    cloneEncoder: () => createJsonEncoderFn<TF.BigUInt64>(undefined, {strategy: 'clone'}),
    compactEncoder: () => createJsonEncoderFn<TF.BigUInt64>(undefined, {strategy: 'compact'}),
    cloneDecoder: () => createJsonDecoderFn<TF.BigUInt64>(),
    mutateDecoder: () => createJsonDecoderFn<TF.BigUInt64>(undefined, {strategy: 'mutate'}),
    compactDecoder: () => createJsonDecoderFn<TF.BigUInt64>(undefined, {strategy: 'compact'}),
    schemaEncoder: () => createJsonEncoderFn(TF.bigUInt64()),
    schemaDecoder: () => createJsonDecoderFn(TF.bigUInt64()),
    getTestData: () => withLargeBigints([0n], (sample) => sample, largeBigintFormatSamples('uint64').valid),
  },
} as const satisfies Record<string, SerializationCase>;
