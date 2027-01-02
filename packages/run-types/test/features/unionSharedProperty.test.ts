// A property shared by all members of a union is checked once: every answer is the one each member alone would give.
import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createJsonDecoderFn,
  createJsonEncoderFn,
  createJsonParseFn,
  createValidateFn,
  overrideFormatTransform,
  overrideValidate,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

type Lower = TF.String<{transform: {lowercase: true}}>;
type SharedStep = {next?: SharedStep; op: string} | {next?: SharedStep; amount: number};
// `next` is read before `op`, so the first member builds it and is refused after.
type SharedBuilt =
  | {next: SharedBuilt | null; at: Date; op: string}
  | {next?: SharedBuilt | null; at: Date; amount: number; note?: Lower};
type SharedByTwo = {next?: SharedByTwo; op: string} | {next?: SharedByTwo; amount: number} | {flag: boolean};
// Two type ids for one name: nothing is shared.
type SharedMixed = {next?: SharedMixed; op: string} | {next: SharedMixed | null; amount: number};
type SharedLabelLast = {next?: SharedLabelLast; kind: 'op'} | {next?: SharedLabelLast; kind: 'amount'; amount: number};
interface SharedOp {
  prev?: SharedNamed[];
  op: string;
}
interface SharedAmount {
  prev?: SharedNamed[];
  amount: number;
}
type SharedNamed = SharedOp | SharedAmount;

type SharedJudged = {judged?: SharedJudged; score: number};
type HoldsJudged =
  | {item?: SharedJudged; left: string}
  | {item?: SharedJudged; right: number}
  | {item?: SharedJudged; up: boolean};
overrideValidate<SharedJudged>((value): value is SharedJudged => (value as SharedJudged).score === 7);

type JudgedMember = {trail?: JudgedStep; judgedOp: string};
type JudgedStep = JudgedMember | {trail?: JudgedStep; judgedAmount: number} | {trail?: JudgedStep; judgedFlag: boolean};
overrideValidate<JudgedMember>((value): value is JudgedMember => (value as JudgedMember).judgedOp === 'mine');

// Each rewrite edits `held` in place, which the other member also holds.
type EditingMember = {held?: EditedStep; editOp: string; more?: string};
type EditingAmount = {held?: EditedStep; editOp: string; editAmount?: number};
type EditedStep = EditingMember | EditingAmount;
overrideFormatTransform<EditingAmount>((value) => {
  if (value.held) value.held.editOp = `${value.held.editOp}?`;
  return value;
});
overrideFormatTransform<EditingMember>((value) => {
  if (value.held) value.held.editOp = `${value.held.editOp}!`;
  return value;
});

// A key only the second member has: a parser tries whether the first would drop it.
type KeptStep =
  | {next?: KeptStep; held: {a?: string}; op: string}
  | {next?: KeptStep; held: {a?: string; b?: string}; amount: number};

const day = new Date(0);
const iso = '1970-01-01T00:00:00.000Z';

describe('validate', () => {
  const isStep = createValidateFn<SharedStep>();

  it('takes each member, and a value that fits both', () => {
    expect(isStep({op: 'a'})).toBe(true);
    expect(isStep({next: {op: 'a'}, amount: 1})).toBe(true);
    expect(isStep({next: {next: {amount: 1}, op: 'a'}, op: 'a', amount: 1})).toBe(true);
    expect(isStep({next: undefined, amount: 1})).toBe(true);
  });

  it('refuses a wrong value in the shared property or beside it', () => {
    expect(isStep({next: {op: 1}, op: 'a'})).toBe(false);
    expect(isStep({next: {op: 1}, amount: 1})).toBe(false);
    expect(isStep({next: null, amount: 1})).toBe(false);
    expect(isStep({next: {op: 'a'}, amount: 'x'})).toBe(false);
    expect(isStep({next: {op: 'a'}})).toBe(false);
  });

  it('answers alike for a type taken from a value', () => {
    const sample = {op: 'a'} as SharedStep;
    const isSample = createValidateFn(sample);
    expect(isSample({next: {op: 'a'}, amount: 1})).toBe(true);
    expect(isSample({next: {op: 1}, amount: 1})).toBe(false);
  });

  it('keeps what only one member says of the property', () => {
    const isBuilt = createValidateFn<SharedBuilt>();
    expect(isBuilt({at: day, amount: 1})).toBe(true);
    expect(isBuilt({at: day, op: 'a'})).toBe(false);
    expect(isBuilt({next: null, at: day, op: 'a'})).toBe(true);
    const isMixed = createValidateFn<SharedMixed>();
    expect(isMixed({next: null, amount: 1})).toBe(true);
    expect(isMixed({next: null, op: 'a'})).toBe(false);
    expect(isMixed({amount: 1})).toBe(false);
    expect(isMixed({next: {op: 'a'}, amount: 1})).toBe(true);
  });

  it('shares between two of three members, named members and members with a label', () => {
    const isByTwo = createValidateFn<SharedByTwo>();
    expect(isByTwo({next: {flag: true}, amount: 1})).toBe(true);
    expect(isByTwo({next: {flag: 1}, amount: 1})).toBe(false);
    expect(isByTwo({next: {flag: 1}, flag: true})).toBe(true);
    expect(createValidateFn<SharedOp>()({prev: [{amount: 1}], op: 'a'})).toBe(true);
    const isNamed = createValidateFn<SharedNamed>();
    expect(isNamed({prev: [{prev: [{op: 'a'}], amount: 1}], amount: 1})).toBe(true);
    expect(isNamed({prev: [{prev: [{op: 1}], amount: 1}], amount: 1})).toBe(false);
    const isLabelled = createValidateFn<SharedLabelLast>();
    expect(isLabelled({next: {kind: 'op'}, kind: 'amount', amount: 1})).toBe(true);
    expect(isLabelled({next: {kind: 'amount'}, kind: 'op'})).toBe(false);
  });

  it('keeps an answer to its own options', () => {
    const value = {next: {op: 'a', more: 1}, amount: 1};
    expect(isStep(value)).toBe(true);
    expect(createValidateFn<SharedStep>(undefined, {checkUnknowns: true})(value)).toBe(false);
    expect(createValidateFn<SharedStep>(undefined, {checkUnionUnknowns: true})(value)).toBe(false);
    expect(createValidateFn<SharedStep>(undefined, {checkUnknowns: true})({next: {op: 'a'}, amount: 1})).toBe(true);
  });

  it('still refuses a value that holds itself', () => {
    const isOnce = createValidateFn<SharedStep>(undefined, {rejectCircularRefs: true});
    const looped: {next?: unknown; amount: number} = {amount: 1};
    looped.next = looped;
    expect(isOnce(looped)).toBe(false);
    expect(isOnce({next: {next: {op: 'a'}, amount: 1}, amount: 1})).toBe(true);
  });

  it('gives one error, at the union', () => {
    const errorsOf = createGetValidationErrorsFn<SharedStep>();
    expect(errorsOf({next: {next: {op: 1}, op: 'a'}, amount: 1})).toEqual([{path: [], expected: 'union'}]);
    expect(createGetValidationErrorsFn<{held: SharedStep}>()({held: {next: {op: 1}, amount: 1}} as never)).toEqual([
      {path: ['held'], expected: 'union'},
    ]);
    expect(errorsOf({next: {op: 'a'}, amount: 1})).toEqual([]);
  });
});

describe('overrides', () => {
  it('asks the one on the shared type once', () => {
    const isHolder = createValidateFn<HoldsJudged>();
    let asks = 0;
    const scored = (score: number) => ({
      get score() {
        asks++;
        return score;
      },
    });
    for (const [value, fits] of [
      [{item: scored(7), up: true}, true],
      [{item: scored(1), up: true}, false],
      [{item: scored(7), left: 'a'}, true],
    ] as const) {
      asks = 0;
      expect(isHolder(value)).toBe(fits);
      expect(asks).toBe(1);
    }
    expect(isHolder({up: true})).toBe(true);
  });

  it('still asks the one of a member', () => {
    const isJudged = createValidateFn<JudgedStep>();
    expect(isJudged({judgedOp: 'mine'})).toBe(true);
    expect(isJudged({judgedOp: 'other'})).toBe(false);
    expect(isJudged({trail: {judgedOp: 'mine'}, judgedAmount: 1})).toBe(true);
    expect(isJudged({trail: {judgedOp: 'other'}, judgedFlag: true})).toBe(false);
  });

  it('asks both for a type taken from a value', () => {
    const holder = {up: true} as HoldsJudged;
    const isHolder = createValidateFn(holder);
    expect(isHolder({item: {score: 7}, up: true})).toBe(true);
    expect(isHolder({item: {score: 1}, up: true})).toBe(false);
    const step = {judgedOp: 'mine'} as JudgedStep;
    const isJudged = createValidateFn(step);
    expect(isJudged({trail: {judgedOp: 'mine'}, judgedAmount: 1})).toBe(true);
    expect(isJudged({trail: {judgedOp: 'other'}, judgedAmount: 1})).toBe(false);
  });

  it('asks both in a parser', () => {
    const step = {judgedOp: 'mine'} as JudgedStep;
    for (const parse of [createJsonParseFn<JudgedStep>(), createJsonParseFn(step)]) {
      expect(parse('{"trail":{"judgedOp":"mine"},"judgedAmount":1}')).toStrictEqual({trail: {judgedOp: 'mine'}, judgedAmount: 1});
      expect(() => parse('{"trail":{"judgedOp":"other"},"judgedAmount":1}')).toThrow('expected union');
    }
    const holder = {up: true} as HoldsJudged;
    for (const parse of [createJsonParseFn<HoldsJudged>(), createJsonParseFn(holder)]) {
      expect(parse('{"item":{"score":7},"up":true}')).toStrictEqual({item: {score: 7}, up: true});
      expect(() => parse('{"item":{"score":1},"up":true}')).toThrow('expected union');
    }
  });
});

describe('parse', () => {
  const parsers = {
    clone: createJsonParseFn<SharedBuilt>(),
    mutate: createJsonParseFn<SharedBuilt>(undefined, {strategy: 'mutate'}),
    compact: createJsonParseFn<SharedBuilt>(undefined, {strategy: 'compact'}),
  };
  const encoders = {
    clone: createJsonEncoderFn<SharedBuilt>(),
    mutate: createJsonEncoderFn<SharedBuilt>(undefined, {strategy: 'mutate'}),
    compact: createJsonEncoderFn<SharedBuilt>(undefined, {strategy: 'compact'}),
  };

  for (const strategy of ['clone', 'mutate', 'compact'] as const) {
    it(`${strategy} keeps the property a refused member built`, () => {
      const value = (): SharedBuilt => ({
        next: {next: {next: null, at: day, op: 'a'}, at: day, amount: 1},
        at: day,
        amount: 2,
        note: 'n',
      });
      expect(parsers[strategy](encoders[strategy](value()) as string)).toStrictEqual(value());
    });
  }

  it('rewrites the property once for a value that fits both members', () => {
    const wire = `{"next":{"at":"${iso}","amount":1,"note":"ABC"},"at":"${iso}","op":"a","amount":2,"note":"DEF"}`;
    const built = {next: {at: day, amount: 1, note: 'abc'}, at: day, op: 'a', amount: 2, note: 'def'};
    expect(parsers.clone(wire)).toStrictEqual(built);
    expect(parsers.mutate(wire)).toStrictEqual(built);
  });

  it('names the place of a refused value', () => {
    const wrong = `{"held":{"next":{"next":{"at":"${iso}","amount":"x"},"at":"${iso}","amount":1},"at":"${iso}","amount":1}}`;
    for (const parse of [
      createJsonParseFn<{held: SharedBuilt}>(),
      createJsonParseFn<{held: SharedBuilt}>(undefined, {strategy: 'mutate'}),
    ]) {
      expect(() => parse(wrong)).toThrow(new Error('rt-parse-validation-error: expected union at $.held, got object'));
    }
    const wire = createJsonEncoderFn<SharedStep>(undefined, {strategy: 'compact'})({next: {amount: 77}, amount: 1}) as string;
    const parseCompact = createJsonParseFn<SharedStep>(undefined, {strategy: 'compact'});
    expect(parseCompact(wire)).toStrictEqual({next: {amount: 77}, amount: 1});
    expect(() => parseCompact(wire.replace('77', 'true'))).toThrow('expected union');
  });

  it('refuses an unknown key after the property is built', () => {
    const wire = '{"next":{"op":"a"},"amount":1}';
    const unknown = '{"next":{"op":"a"},"amount":1,"more":1}';
    for (const parse of [
      createJsonParseFn<SharedStep>(undefined, {checkUnknowns: true}),
      createJsonParseFn<SharedStep>(undefined, {checkUnionUnknowns: true}),
    ]) {
      expect(parse(wire)).toStrictEqual({next: {op: 'a'}, amount: 1});
      expect(() => parse(unknown)).toThrow('expected union');
    }
  });

  it('hands no member a value the rewrite of a refused one edited', () => {
    const parse = createJsonParseFn<EditedStep>(undefined, {checkUnionUnknowns: true});
    expect(parse('{"held":{"editOp":"a","editAmount":1},"editOp":"b","editAmount":2}')).toStrictEqual({
      held: {editOp: 'a?', editAmount: 1},
      editOp: 'b',
      editAmount: 2,
    });
    expect(parse('{"held":{"editOp":"a","more":"c"},"editOp":"b","more":"c"}')).toStrictEqual({
      held: {editOp: 'a!', more: 'c'},
      editOp: 'b',
      more: 'c',
    });
  });

  it('keeps the key only a later member has', () => {
    const parse = createJsonParseFn<KeptStep>();
    for (const value of [
      {next: {held: {a: 'a'}, op: 'a'}, held: {a: 'a', b: 'b'}, op: 'a', amount: 1},
      {next: {held: {b: 'b'}, amount: 1}, held: {a: 'a'}, op: 'a', amount: 1},
      {held: {b: 'b'}, amount: 1},
    ]) {
      expect(parse(JSON.stringify(value))).toStrictEqual(value);
    }
    expect(() => parse('{"next":{"held":{"b":1},"amount":1},"held":{"b":"b"},"op":"a","amount":1}')).toThrow('expected union');
  });

  it('decodes what it encodes', () => {
    const value: SharedNamed = {prev: [{prev: [{op: 'a'}], amount: 1}, {op: 'b'}], amount: 2};
    const wire = createJsonEncoderFn<SharedNamed>()(value) as string;
    expect(wire).toBe('{"prev":[{"prev":[{"op":"a"}],"amount":1},{"op":"b"}],"amount":2}');
    expect(createJsonDecoderFn<SharedNamed>()(wire)).toStrictEqual(value);
    expect(createJsonParseFn<SharedNamed>()(wire)).toStrictEqual(value);
  });
});
