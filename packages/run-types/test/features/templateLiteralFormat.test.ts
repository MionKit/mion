// Not under `suites/`: that tree is run again through `mion convert`, which keeps only the format of such a type.
import {describe, expect, it} from 'vitest';
import {createGetValidationErrorsFn, createParseFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {expectValidationError} from '../suites/parse/oracle.ts';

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
