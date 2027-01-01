// Not under `suites/`: that tree is run again through `mion convert`, which keeps only the format of such a type.
import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';
import type {TypeFormat} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid} from '../util/mockSeeds.ts';
import type * as TF from '@mionjs/run-types/formats';
import {expectValidationError} from '../suites/parse/oracle.ts';
import {rewriteFn} from '../util/rewriteFn.ts';

type ShortId = `id-${string}` & TF.String<{maxLength: 6}>;
type ShortHolder = {id: ShortId; state: ShortId | 0};

describe('a template literal joined to a string format', () => {
  it('checks both rules (static & reflection)', () => {
    const alone = 'id-1' as ShortId;
    const holder = {id: alone, state: alone} as ShortHolder;
    const forms = [
      {
        isShort: createValidateFn<ShortId>(),
        errorsOf: createGetValidationErrorsFn<ShortId>(),
        parseShort: createParseFn<ShortId>(),
        isHolder: createValidateFn<ShortHolder>(),
        holderErrorsOf: createGetValidationErrorsFn<ShortHolder>(),
        parseHolder: createParseFn<ShortHolder>(),
      },
      {
        isShort: createValidateFn(alone),
        errorsOf: createGetValidationErrorsFn(alone),
        parseShort: createParseFn(alone),
        isHolder: createValidateFn(holder),
        holderErrorsOf: createGetValidationErrorsFn(holder),
        parseHolder: createParseFn(holder),
      },
    ];
    const tooLong = {expected: 'string', format: {name: 'stringFormat', formatPath: ['maxLength'], val: 6}};
    const refused = [
      {bad: 'id-1234', rule: 'stringFormat', error: tooLong},
      {bad: 'zz', rule: 'templateLiteral', error: {expected: 'templateLiteral'}},
      {bad: 5, rule: 'string', error: {expected: 'templateLiteral'}},
    ];
    for (const {isShort, errorsOf, parseShort, isHolder, holderErrorsOf, parseHolder} of forms) {
      expect(isShort('id-1')).toBe(true);
      expect(errorsOf('id-1')).toEqual([]);
      expect(parseShort('id-1')).toBe('id-1');
      for (const good of [
        {id: 'id-1', state: 'id-1'},
        {id: 'id-1', state: 0},
      ]) {
        expect(isHolder(good)).toBe(true);
        expect(holderErrorsOf(good)).toEqual([]);
        expect(parseHolder({...good})).toEqual(good);
      }
      for (const {bad, rule, error} of refused) {
        expect(isShort(bad)).toBe(false);
        expect(errorsOf(bad)).toEqual([{path: [], ...error}]);
        expectValidationError(parseShort, bad, rule);
        expect(isHolder({id: bad, state: 0})).toBe(false);
        expect(holderErrorsOf({id: bad, state: 0})).toEqual([{path: ['id'], ...error}]);
        expectValidationError(parseHolder, {id: bad, state: 0}, rule);
        expect(isHolder({id: 'id-1', state: bad})).toBe(false);
        expect(holderErrorsOf({id: 'id-1', state: bad})).toEqual([{path: ['state'], expected: 'union'}]);
        expectValidationError(parseHolder, {id: 'id-1', state: bad}, 'union');
      }
    }
  });
});

type MinId = `id-${string}` & TF.String<{minLength: 6}>;
type ExactId = `id-${string}` & TF.String<{length: 6}>;
type PatternId = `id-${string}` & TF.String<{pattern: {source: '^[a-z0-9-]+$'; flags: ''; mockSamples: ['id-a', 'id-bb']}}>;
type ValueId = `id-${string}` & TF.String<{allowedValues: {val: ['id-a', 'zz']}}>;
type CharId = `id-${string}` & TF.String<{allowedChars: {val: 'id-abc'}}>;
type TwoFormats = `id-${string}` & TF.String<{maxLength: 8}> & TF.String<{minLength: 5}>;
type SiteEmail = `${string}@example.com` & TF.Email;
type BobEmail = `bob@${string}` & TF.Email<{mockSamples: ['bob@example.com']}>;
type DashedUuid = `a${string}-${string}` & TF.UUID;
type ShortVersion = `v${number}` & TF.String<{maxLength: 3}>;
type BrandedId = `id-${string}` & TF.String<{maxLength: 6}, 'ShortId'>;
type TaggedId = ShortId & {__tag?: 'Id'};
type NoRules = `id-${string}` & TF.String;
type FixedText = 'abc' & TF.String<{maxLength: 6}>;
type FixedNumber = 5 & TF.Number<{max: 6}>;
type FixedBigInt = 5n & TF.BigInt<{max: 6n}>;
type Nested = {id: ShortId; list: ShortId[]; either: ShortId | number; byId: Map<ShortId, ExactId>; text: FixedText};
type NeverDrawn = `ada@${string}` & TypeFormat<string, 'email', {pattern: {source: '^bob'; mockSamples: ['bob']}}>;

type Mock = (options: {mock: {seed: number}}) => unknown;
type Check = (value: unknown) => boolean;

describe('a mock of a template literal joined to a string format', () => {
  it('fits both rules for 2000 seeds (static & reflection)', () => {
    const id = 'id-1' as ShortId;
    const rows: [Mock, Check][] = [
      [createMockDataFn<ShortId>(), createValidateFn<ShortId>()],
      [createMockDataFn(id), createValidateFn(id)],
    ];
    for (const [mock, isValid] of rows) {
      const drawn = new Set<unknown>();
      for (let seed = 0; seed < 2000; seed++) {
        const text = mock({mock: {seed}});
        drawn.add(text);
        if (!isValid(text)) expect(`seed ${seed}: ${String(text)}`).toBe('valid');
      }
      expect(drawn.size).toBeGreaterThan(100);
    }
  });

  it('fits both rules of every format', () => {
    expectSeedsValid(createMockDataFn<MinId>(), createValidateFn<MinId>());
    expectSeedsValid(createMockDataFn<ExactId>(), createValidateFn<ExactId>());
    expectSeedsValid(createMockDataFn<PatternId>(), createValidateFn<PatternId>());
    expectSeedsValid(createMockDataFn<ValueId>(), createValidateFn<ValueId>());
    expectSeedsValid(createMockDataFn<CharId>(), createValidateFn<CharId>());
    expectSeedsValid(createMockDataFn<TwoFormats>(), createValidateFn<TwoFormats>());
    expectSeedsValid(createMockDataFn<SiteEmail>(), createValidateFn<SiteEmail>());
    expectSeedsValid(createMockDataFn<BobEmail>(), createValidateFn<BobEmail>());
    expectSeedsValid(createMockDataFn<DashedUuid>(), createValidateFn<DashedUuid>());
    expectSeedsValid(createMockDataFn<ShortVersion>(), createValidateFn<ShortVersion>());
    expectSeedsValid(createMockDataFn<BrandedId>(), createValidateFn<BrandedId>());
    expectSeedsValid(createMockDataFn<TaggedId>(), createValidateFn<TaggedId>());
    expectSeedsValid(createMockDataFn<NoRules>(), createValidateFn<NoRules>());
    expectSeedsValid(createMockDataFn<FixedText>(), createValidateFn<FixedText>());
    expectSeedsValid(createMockDataFn<FixedNumber>(), createValidateFn<FixedNumber>());
    expectSeedsValid(createMockDataFn<FixedBigInt>(), createValidateFn<FixedBigInt>());
    expectSeedsValid(createMockDataFn<Nested>(), createValidateFn<Nested>());
    expect(createMockDataFn<FixedText>()({mock: {seed: 1}})).toBe('abc');
  });

  it('throws when no drawn text fits both', () => {
    expect(() => createMockDataFn<NeverDrawn>()({mock: {seed: 1}})).toThrow(
      'Cannot mock `ada@${string}`: none of 2000 texts fits both the template and its format.'
    );
  });
});

describe('the rewrite of a template literal joined to a string format', () => {
  type CleanId = `id-${string}` & TF.String<{maxLength: 6; transform: {trim: true; lowercase: true}}>;
  type Holder = {id: CleanId; list: CleanId[]; either: CleanId | 0; byKey: Record<string, CleanId>};

  it('is applied before the template is checked (static & reflection)', () => {
    const id = 'id-1' as CleanId;
    for (const clean of [rewriteFn<CleanId>(), rewriteFn(id)]) {
      expect(clean('  id-AB ' as CleanId)).toBe('id-ab');
      expect(clean(' ID-A' as CleanId)).toBe('id-a');
    }
  });

  it('is done by parse, never by validate', () => {
    expect(createValidateFn<CleanId>()(' id-1 ')).toBe(false);
    expect(createParseFn<CleanId>()(' id-1 ')).toBe('id-1');
    expect(() => createParseFn<CleanId>()(' ab-1 ')).toThrow();
  });

  it('reaches every place a value can be', () => {
    const raw = {id: ' id-A', list: ['id-B '], either: ' id-C ', byKey: {' K ': ' id-D'}} as unknown as Holder;
    const clean = {id: 'id-a', list: ['id-b'], either: 'id-c', byKey: {' K ': 'id-d'}};
    expect(createParseFn<Holder>()(raw)).toEqual(clean);
    expect(rewriteFn<Holder>()(raw)).toEqual(clean);
  });

  it('is the form a mock has', () => {
    const isValid = createValidateFn<CleanId>();
    expectSeedsValid(createMockDataFn<CleanId>(), (text) => isValid(text) && text === text.trim().toLowerCase());
  });
});

describe('a template literal and a string format that cannot both hold', () => {
  // Each downgrade proves its error: an unused one prints comment-downgrade-error-unused.
  it('is a build error when a rewrite can change the fixed text (static & reflection)', () => {
    // @mion-downgrade-error format-invalid-params
    const cleanStatic = rewriteFn<`ID-${string}` & TF.Lowercase>();
    const id = 'ID-A' as `ID-${string}` & TF.Lowercase;
    // @mion-downgrade-error format-invalid-params
    const cleanReflected = rewriteFn(id);
    expect([cleanStatic(id), cleanReflected(id)]).toEqual(['id-a', 'id-a']);
  });

  it('is a build error when no text passes both (static & reflection)', () => {
    // @mion-downgrade-error format-invalid-params
    const isStatic = createValidateFn<`id-${string}` & TF.String<{maxLength: 2}>>();
    const id = 'id-' as `id-${string}` & TF.String<{maxLength: 2}>;
    // @mion-downgrade-error format-invalid-params
    const isReflected = createValidateFn(id);
    expect([isStatic('id-'), isStatic('id'), isReflected('id-'), isReflected('id')]).toEqual([false, false, false, false]);
  });
});
