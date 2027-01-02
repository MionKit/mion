// An override runs in every call that matches its type: each option, each strategy, at the root and inside another type.

import {it, expect} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
  overrideGetValidationErrors,
  overrideJsonEncoder,
  overrideParse,
  overrideValidate,
} from '@mionjs/run-types';

// The generated body accepts `{name: 'no'}`; only `{name: 'ok'}` passes the user's function.
type Checked = {name: string; everyCallChecked?: true};
type CheckedParent = {inner: Checked};
overrideValidate<Checked>((v): v is Checked => (v as {name?: unknown} | null)?.name === 'ok');
overrideGetValidationErrors<Checked>((value, path, errors) => {
  const out = errors ?? [];
  if ((value as Checked).name !== 'ok') out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
const checked: Checked = {name: 'ok'};
const refused: Checked = {name: 'no'};
const checkedParent: CheckedParent = {inner: checked};

type Parsed = {text: string; everyCallParsed?: true};
type ParsedParent = {inner: Parsed};
overrideParse<Parsed>((v) => ({text: 'parsed ' + String((v as {text?: unknown}).text)}) as Parsed);
const parsed: Parsed = {text: 'x'};
const parsedParent: ParsedParent = {inner: parsed};

type ParsedText = string & {readonly __brand: 'everyCallParsedText'};
overrideParse<ParsedText>((v) => ('parsed ' + String(v)) as ParsedText);

type Linked = {name: string; next?: Linked; everyCallLinked?: true};
overrideValidate<Linked>((v): v is Linked => (v as Linked).name === 'ok');
overrideGetValidationErrors<Linked>((_value, path, errors) => {
  const out = errors ?? [];
  out.push({path: path ?? [], expected: 'override'} as never);
  return out;
});
overrideJsonEncoder<Linked>((v) => 'OVR' + v.name);
const linked: Linked = {name: 'ok'};

type ParsedLinked = {name: string; next?: ParsedLinked; everyCallParsedLinked?: true};
overrideParse<ParsedLinked>((v) => ({name: 'parsed ' + (v as ParsedLinked).name}) as ParsedLinked);
const parsedLinked: ParsedLinked = {name: 'x'};

const CYCLE = 'Circular reference detected at next';
const refusedAt = (path: string, got: string) => `rt-parse-validation-error: expected object at ${path}, got ${got}`;

/** Call inside a describe. */
export function registerEveryCallCase(): void {
  it('EveryCall — typedInput runs the validate override', () => {
    for (const validate of [
      createValidateFn<Checked>(undefined, {typedInput: true}),
      createValidateFn(checked, {typedInput: true}),
    ]) {
      expect(validate(checked)).toBe(true);
      expect(validate(refused)).toBe(false);
    }
    for (const validate of [
      createValidateFn<CheckedParent>(undefined, {typedInput: true}),
      createValidateFn(checkedParent, {typedInput: true}),
    ]) {
      expect(validate({inner: checked})).toBe(true);
      expect(validate({inner: refused})).toBe(false);
    }
  });

  it('EveryCall — typedInput runs the validation errors override', () => {
    for (const errorsOf of [
      createGetValidationErrorsFn<Checked>(undefined, {typedInput: true}),
      createGetValidationErrorsFn(checked, {typedInput: true}),
    ]) {
      expect(errorsOf(checked)).toEqual([]);
      expect(errorsOf(refused)).toEqual([{path: [], expected: 'override'}]);
    }
    for (const errorsOf of [
      createGetValidationErrorsFn<CheckedParent>(undefined, {typedInput: true}),
      createGetValidationErrorsFn(checkedParent, {typedInput: true}),
    ]) {
      expect(errorsOf({inner: refused})).toEqual([{path: ['inner'], expected: 'override'}]);
    }
  });

  it('EveryCall — rejectCircularRefs runs the override after the cycle check', () => {
    const cyclic: Linked = {name: 'ok'};
    cyclic.next = cyclic;
    for (const validate of [
      createValidateFn<Linked>(undefined, {rejectCircularRefs: true}),
      createValidateFn(linked, {rejectCircularRefs: true}),
    ]) {
      expect(validate(linked)).toBe(true);
      expect(validate({name: 'no'})).toBe(false);
      expect(validate(cyclic)).toBe(false);
    }
    for (const errorsOf of [
      createGetValidationErrorsFn<Linked>(undefined, {rejectCircularRefs: true}),
      createGetValidationErrorsFn(linked, {rejectCircularRefs: true}),
    ]) {
      expect(errorsOf(linked)).toEqual([{path: [], expected: 'override'}]);
      expect(errorsOf(cyclic)).toEqual([{path: ['next'], expected: 'circular'}]);
    }
    for (const encode of [
      createJsonEncoderFn<Linked>(undefined, {rejectCircularRefs: true}),
      createJsonEncoderFn(linked, {rejectCircularRefs: true}),
    ]) {
      expect(encode(linked)).toBe('OVRok');
      expect(() => encode(cyclic)).toThrow(CYCLE);
    }
  });

  it('EveryCall — rejectCircularRefs runs the parse override after the cycle check', () => {
    const cyclic: ParsedLinked = {name: 'x'};
    cyclic.next = cyclic;
    for (const parse of [
      createParseFn<ParsedLinked>(undefined, {rejectCircularRefs: true}),
      createParseFn(parsedLinked, {rejectCircularRefs: true}),
    ]) {
      expect(parse({name: 'x'}).name).toBe('parsed x');
      expect(() => parse(cyclic)).toThrow(CYCLE);
    }
  });

  it('EveryCall — rejectCircularRefs on a type with no cycle runs the override', () => {
    expect(createValidateFn<Checked>(undefined, {rejectCircularRefs: true})(refused)).toBe(false);
    expect(createParseFn<Parsed>(undefined, {rejectCircularRefs: true})({text: 'x'}).text).toBe('parsed x');
  });

  it('EveryCall — a parse override inside another type runs in every strategy', () => {
    for (const parse of [
      createParseFn<ParsedParent>(),
      createParseFn(parsedParent),
      createParseFn<ParsedParent>(undefined, {strategy: 'mutate'}),
    ]) {
      expect(parse({inner: {text: 1}}).inner.text).toBe('parsed 1');
    }
    expect(createParseFn<ParsedParent>(undefined, {strategy: 'compact'})([{text: 1}]).inner.text).toBe('parsed 1');
    expect(createJsonParseFn<ParsedParent>(undefined, {strategy: 'compact'})('[{"text":1}]').inner.text).toBe('parsed 1');
  });

  it('EveryCall — createJsonParseFn runs a parse override inside another type', () => {
    for (const parse of [
      createJsonParseFn<ParsedParent>(),
      createJsonParseFn(parsedParent),
      createJsonParseFn<ParsedParent>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<ParsedParent>(undefined, {checkUnknowns: true}),
    ]) {
      expect(parse('{"inner":{"text":1}}').inner.text).toBe('parsed 1');
    }
    expect(createJsonParseFn<ParsedText[]>()('["x"]')).toEqual(['parsed x']);
  });

  it('EveryCall — a parse override of a union member runs', () => {
    expect(createParseFn<ParsedText | number>()('x')).toBe('parsed x');
    expect(createParseFn<{k: ParsedText | number}>()({k: 'x'}).k).toBe('parsed x');
    expect(createParseFn<{k: ParsedText | number}>()({k: 5}).k).toBe(5);
    const parse = createParseFn<Parsed | {count: number}>();
    expect(parse({text: 'x'})).toEqual({text: 'parsed x'});
    expect(parse({count: 1})).toEqual({count: 1});
  });

  it('EveryCall — parse runs the validate override', () => {
    for (const parse of [
      createParseFn<Checked>(),
      createParseFn(checked),
      createParseFn<Checked>(undefined, {strategy: 'mutate'}),
      createParseFn<Checked>(undefined, {checkUnknowns: true}),
      createParseFn<Checked>(undefined, {rejectCircularRefs: true}),
    ]) {
      expect(parse({name: 'ok'}).name).toBe('ok');
      expect(() => parse({name: 'no'})).toThrow(refusedAt('$', 'object'));
    }
  });

  it('EveryCall — parse runs a validate override inside another type', () => {
    for (const parse of [
      createParseFn<CheckedParent>(),
      createParseFn(checkedParent),
      createParseFn<CheckedParent>(undefined, {strategy: 'mutate'}),
      createParseFn<CheckedParent>(undefined, {checkUnknowns: true}),
    ]) {
      expect(parse({inner: {name: 'ok'}}).inner.name).toBe('ok');
      expect(() => parse({inner: {name: 'no'}})).toThrow(refusedAt('$.inner', 'object'));
    }
  });

  it('EveryCall — createJsonParseFn runs the validate override', () => {
    for (const parse of [
      createJsonParseFn<CheckedParent>(),
      createJsonParseFn(checkedParent),
      createJsonParseFn<CheckedParent>(undefined, {strategy: 'mutate'}),
    ]) {
      expect(parse('{"inner":{"name":"ok"}}').inner.name).toBe('ok');
      expect(() => parse('{"inner":{"name":"no"}}')).toThrow(refusedAt('$.inner', 'object'));
    }
    expect(() => createJsonParseFn<Checked>()('{"name":"no"}')).toThrow(refusedAt('$', 'object'));
  });
}
