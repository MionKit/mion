// A type with a validate override is parsed as decode, rewrite, then the user's check alone.

import {it, expect} from 'vitest';
import {
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createValidateFn,
  overrideParse,
  overrideValidate,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

type Live = {at: Date; totals: Map<string, bigint>; parseValidateLive?: true};
overrideValidate<Live>((v): v is Live => {
  const live = v as Live | null;
  return live?.at instanceof Date && live.at.getTime() === 0 && live.totals instanceof Map && live.totals.get('a') === 5n;
});
const live: Live = {at: new Date(0), totals: new Map([['a', 5n]])};
const LIVE_JSON = '{"at":"1970-01-01T00:00:00.000Z","totals":[["a","5"]]}';

type Tagged = {tags: TF.Lowercase[]; parseValidateTagged?: true};
overrideValidate<Tagged>((v): v is Tagged => (v as Tagged | null)?.tags?.[0] === 'ab');

type Both = {text: string; parseValidateBoth?: true};
overrideParse<Both>((v) => ({text: 'parsed ' + (v as Both).text}) as Both);
overrideValidate<Both>((_v): _v is Both => false);

type Part = {text: string; parseValidatePart?: true};
type Whole = {part: Part; parseValidateWhole?: true};
overrideParse<Part>((v) => ({text: 'parsed ' + (v as Part).text}) as Part);
overrideValidate<Whole>((v): v is Whole => (v as Whole).part.text === 'parsed ok');

type Left = {kind: string; parseValidateLeft?: true};
overrideValidate<Left>((v): v is Left => (v as Left).kind === 'left');
type Side = Left | {kind: string; size: number};

type Throws = {score: number; parseValidateThrows?: true};
overrideValidate<Throws>((v): v is Throws => {
  if ((v as Throws).score === 1) throw new Error('from the override');
  return true;
});

type LeafText = string & {readonly __brand: 'parseValidateLeaf'};
overrideValidate<LeafText>((v): v is LeafText => v === 'ok');

type Loose = {code: string; parseValidateLoose?: true};
overrideValidate<Loose>((_v): _v is Loose => true);
type LooseDate = {at: Date; parseValidateLooseDate?: true};
overrideValidate<LooseDate>((_v): _v is LooseDate => true);

type Pair = [TF.Lowercase[], 'parseValidatePair'];
overrideValidate<Pair>((v): v is Pair => (v as Pair).length === 2);
type Shared = {list: string[]; any: unknown; parseValidateShared?: true};
overrideValidate<Shared>((_v): _v is Shared => true);

// Each override counts its calls in the value itself.
type Counted = {calls: number; parseValidateCounted?: true};
overrideValidate<Counted>((v): v is Counted => {
  (v as Counted).calls = (v as Counted).calls + 1;
  return true;
});
type Chain = {item: Counted; next?: Chain};
type Nested = {calls: number; next?: Nested | 'end'; parseValidateNested?: true};
overrideValidate<Nested>((v): v is Nested => {
  (v as Nested).calls = (v as Nested).calls + 1;
  return true;
});
const DEPTH = 20;
const chainOf = (): Chain => {
  let chain: Chain = {item: {calls: 0}};
  for (let level = 1; level < DEPTH; level++) chain = {item: {calls: 0}, next: chain};
  return chain;
};
const nestedOf = (): Nested => {
  let nested: Nested = {calls: 0, next: 'end'};
  for (let level = 1; level < DEPTH; level++) nested = {calls: 0, next: nested};
  return nested;
};
const chainCalls = (chain: Chain | undefined): number[] => (chain ? [chain.item.calls, ...chainCalls(chain.next)] : []);
const nestedCalls = (nested: Nested | 'end' | undefined): number[] =>
  nested && nested !== 'end' ? [nested.calls, ...nestedCalls(nested.next)] : [];

/** Call inside a describe. */
export function registerParseValidateCase(): void {
  it('ParseValidate — the override takes the live value', () => {
    for (const parse of [
      createJsonParseFn<Live>(),
      createJsonParseFn(live),
      createJsonParseFn<Live>(undefined, {strategy: 'mutate'}),
    ]) {
      const value = parse(LIVE_JSON);
      expect(value.at.getTime()).toBe(0);
      expect(value.totals.get('a')).toBe(5n);
      expect(() => parse('{"at":"1971-01-01T00:00:00.000Z","totals":[["a","5"]]}')).toThrow('expected object at $, got object');
    }
    const wire = createJsonEncoderFn<Live>(undefined, {strategy: 'compact'})(live);
    expect(createJsonParseFn<Live>(undefined, {strategy: 'compact'})(wire!).totals.get('a')).toBe(5n);
  });

  it('ParseValidate — the override takes the rewritten value and the input stays as it was', () => {
    const input = {tags: ['AB']};
    expect(createParseFn<Tagged>()(input)).toEqual({tags: ['ab']});
    expect(input).toEqual({tags: ['AB']});
    const compactInput = JSON.parse(
      createJsonEncoderFn<Tagged>(undefined, {strategy: 'compact'})({tags: ['AB' as TF.Lowercase]})!
    );
    const before = JSON.stringify(compactInput);
    expect(createParseFn<Tagged>(undefined, {strategy: 'compact'})(compactInput)).toEqual({tags: ['ab']});
    expect(JSON.stringify(compactInput)).toBe(before);
    expect(createParseFn<Tagged>(undefined, {strategy: 'mutate'})({tags: ['AB']})).toEqual({tags: ['ab']});
    expect(() => createParseFn<Tagged>()({tags: ['CD']})).toThrow('expected object at $, got object');
  });

  it('ParseValidate — the override answers for the extra keys of its own type, as in validate', () => {
    const strict = createParseFn<{loose: Loose}>(undefined, {checkUnknowns: true});
    expect(strict({loose: {code: 'a', extra: 1}})).toEqual({loose: {code: 'a'}});
    expect(() => strict({loose: {code: 'a'}, extra: 1})).toThrow('rt-parse-validation-error');
  });

  it('ParseValidate — a looser override accepts what the type refuses, decoded or not', () => {
    expect(createParseFn<Loose>()({code: 7}) as unknown).toEqual({code: 7});
    expect(createParseFn<{loose: Loose}>()({loose: {code: 7}}) as unknown).toEqual({loose: {code: 7}});
    expect(createParseFn<LooseDate>()({at: 5}) as unknown).toEqual({at: 5});
  });

  it('ParseValidate — clone and compact share no list with the input, mutate writes into it', () => {
    for (const parse of [createParseFn<Pair>(), createParseFn<Pair>(undefined, {strategy: 'compact'})]) {
      const input = [['AB'], 'parseValidatePair'];
      expect(parse(input)[0]).toEqual(['ab']);
      expect(input).toEqual([['AB'], 'parseValidatePair']);
    }
    const mutated = [['AB'], 'parseValidatePair'];
    expect(createParseFn<Pair>(undefined, {strategy: 'mutate'})(mutated)[0]).toEqual(['ab']);
    expect(mutated[0]).toEqual(['ab']);
    const shared = {list: ['a'], any: null};
    const parsed = createParseFn<Shared>()(shared);
    parsed.list.push('b');
    expect(shared.list).toEqual(['a']);
  });

  it('ParseValidate — a value that is not JSON stays what it is', () => {
    const any = createParseFn<Shared>()({list: [], any: [new Map([['a', 1]]), new Date(5)]}).any as unknown[];
    expect((any[0] as Map<string, number>).get('a')).toBe(1);
    expect((any[1] as Date).getTime()).toBe(5);
  });

  it('ParseValidate — one object used twice is copied once', () => {
    const twice = {deep: ['x']};
    const any = createParseFn<Shared>()({list: [], any: [twice, twice]}).any as unknown[];
    expect(any[0]).toEqual({deep: ['x']});
    expect(any[0] === any[1]).toBe(true);
    expect(any[0] === twice).toBe(false);
  });

  it('ParseValidate — a wrong shape is a parse error in every strategy, and names the JSON it got', () => {
    for (const parse of [
      createJsonParseFn<Tagged>(),
      createJsonParseFn<Tagged>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<Live>(undefined, {strategy: 'mutate'}),
      createJsonParseFn<Live>(undefined, {strategy: 'compact'}),
    ]) {
      for (const [text, got] of [
        ['null', 'null'],
        ['5', 'number'],
        ['"x"', 'string'],
      ] as const) {
        expect(() => parse(text)).toThrow(`rt-parse-validation-error: expected object at $, got ${got}`);
      }
    }
  });

  it('ParseValidate — a part the type does not know is copied too, whatever its depth and keys', () => {
    const input = JSON.parse('{"tags":["AB"],"more":{"__proto__":["x"]}}');
    let deep: unknown[] = [];
    for (let level = 0; level < 20000; level++) deep = [deep];
    input.deep = deep;
    expect(createParseFn<Tagged>()(input).tags).toEqual(['ab']);
    expect(input.tags).toEqual(['AB']);
    expect(Object.keys(input.more)).toEqual(['__proto__']);
  });

  it('ParseValidate — a parse override of the same type wins', () => {
    expect(createParseFn<Both>()({text: 'x'}).text).toBe('parsed x');
    expect(createParseFn<{both: Both}>()({both: {text: 'x'}}).both.text).toBe('parsed x');
  });

  it('ParseValidate — a parse override inside the type runs before its check', () => {
    for (const parse of [createParseFn<Whole>(), createParseFn<Whole>(undefined, {strategy: 'mutate'})]) {
      expect(parse({part: {text: 'ok'}}).part.text).toBe('parsed ok');
      expect(() => parse({part: {text: 'no'}})).toThrow('expected object at $, got object');
    }
  });

  it('ParseValidate — the override picks the member of a union', () => {
    const parse = createParseFn<Side>();
    expect(parse({kind: 'left'})).toEqual({kind: 'left'});
    expect(parse({kind: 'right', size: 1})).toEqual({kind: 'right', size: 1});
    expect(() => parse({kind: 'right'})).toThrow('expected union at $, got object');
    const compact = createJsonParseFn<Side>(undefined, {strategy: 'compact'});
    const wire = createJsonEncoderFn<Side>(undefined, {strategy: 'compact'});
    expect(compact(wire({kind: 'right', size: 1})!)).toEqual({kind: 'right', size: 1});
    expect(compact(wire({kind: 'left'})!)).toEqual({kind: 'left'});
  });

  it('ParseValidate — the override of a text picks the member of a union', () => {
    const parse = createParseFn<{at: LeafText | number}>();
    expect(parse({at: 'ok'}).at).toBe('ok');
    expect(parse({at: 2}).at).toBe(2);
    expect(() => parse({at: 'no'})).toThrow('expected union at $.at, got string');
  });

  it('ParseValidate — the JSON encoder asks the override of a text which member a value is', () => {
    const encode = createJsonEncoderFn<{at: LeafText | bigint}>();
    expect(encode({at: 'ok' as LeafText})).toContain('ok');
    expect(() => encode({at: 'no' as LeafText})).toThrow('item does not belong to the union');
  });

  it('ParseValidate — inside a recursive type the override runs once per value', () => {
    const once = new Array<number>(DEPTH).fill(1);
    const validated = chainOf();
    expect(createValidateFn<Chain>()(validated)).toBe(true);
    expect(chainCalls(validated)).toEqual(once);
    expect(chainCalls(createParseFn<Chain>()(chainOf()))).toEqual(once);
    expect(chainCalls(createParseFn<Chain>(undefined, {strategy: 'mutate'})(chainOf()))).toEqual(once);
  });

  it('ParseValidate — a recursive union member with an override answers once, for all it holds', () => {
    const outermost = [1, ...new Array<number>(DEPTH - 1).fill(0)];
    const validated = nestedOf();
    expect(createValidateFn<Nested | 'end'>()(validated)).toBe(true);
    expect(nestedCalls(validated)).toEqual(outermost);
    expect(nestedCalls(createParseFn<Nested | 'end'>()(nestedOf()) as Nested)).toEqual(outermost);
    expect(nestedCalls(createParseFn<Nested | 'end'>(undefined, {strategy: 'mutate'})(nestedOf()) as Nested)).toEqual(outermost);
  });

  it('ParseValidate — an error the override throws passes through', () => {
    expect(() => createParseFn<Throws>()({score: 1})).toThrow('from the override');
    expect(createParseFn<Throws>()({score: 2}).score).toBe(2);
  });

  it('ParseValidate — parse accepts what decode, rewrite and validate accept', () => {
    const parse = createParseFn<Left>();
    const validate = createValidateFn<Left>();
    for (const kind of ['left', 'right', '']) {
      let accepted = true;
      try {
        parse({kind});
      } catch {
        accepted = false;
      }
      expect(accepted).toBe(validate({kind}));
    }
  });
}
