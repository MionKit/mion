// The build refuses a format rule that can never run. Downgraded here, the functions still show why it never runs.
import {expect, it} from 'vitest';
import {createParseFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

it('a fixed value that breaks its format is refused, in both call shapes and from a builder', () => {
  type Short = 'abc' & TF.String<{maxLength: 2}>;
  const short = 'abc' as Short;
  // @mion-downgrade-error format-invalid-params
  const shortSchema = RT.intersection([RT.literal('abc'), TF.string({maxLength: 2})]);
  // @mion-downgrade-error format-invalid-params
  const checks = [createValidateFn<Short>(), createValidateFn(short), createValidateFn(shortSchema)];
  for (const isShort of checks) expect(isShort('ab')).toBe(false);
  // @mion-downgrade-error format-invalid-params
  const ids = [getRunTypeId<Short>(), getRunTypeId(short)];
  expect(ids[0]).toBe(ids[1]);
});

it('a fixed value that its rewrite would change is refused, in both call shapes and from a builder', () => {
  type Low = 'ABC' & TF.Lowercase;
  const low = 'ABC' as Low;
  // @mion-downgrade-error format-invalid-params
  const lowSchema = RT.intersection([RT.literal('ABC'), TF.lowercase()]);
  // @mion-downgrade-error format-invalid-params
  const parsers = [createParseFn<Low>(), createParseFn(low), createParseFn(lowSchema)];
  for (const parse of parsers) expect(parse('ABC')).toBe('ABC');
});

it('a rewrite beside a plain member is refused, in both call shapes and from a builder', () => {
  type Name = TF.Lowercase | string;
  const name = 'ADA' as Name;
  // @mion-downgrade-error format-invalid-params
  const nameSchema = RT.union([TF.lowercase(), TF.string()]);
  // @mion-downgrade-error format-invalid-params
  const parsers = [createParseFn<Name>(), createParseFn(name), createParseFn(nameSchema)];
  for (const parse of parsers) expect(parse('ADA')).toBe('ADA');
});

it('a fixed value that fits its format builds', () => {
  type Code = 'abc' & TF.String<{maxLength: 3; transform: {lowercase: true}}>;
  const code = 'abc' as Code;
  const codeSchema = RT.intersection([RT.literal('abc'), TF.string({maxLength: 3, transform: {lowercase: true}})]);
  for (const isCode of [createValidateFn<Code>(), createValidateFn(code), createValidateFn(codeSchema)]) {
    expect([isCode('abc'), isCode('ab')]).toEqual([true, false]);
  }
});
