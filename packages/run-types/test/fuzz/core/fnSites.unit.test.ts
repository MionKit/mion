import {describe, it, expect} from 'vitest';
import * as runTypes from '../../../src/index.ts';
import {renderFixture} from '../type/typeFuzzHarness.ts';
import {ALL_SITES, FIXTURE_SITES, renderSite, siteFactories} from './fnSites.ts';

describe('fnSites', () => {
  it('has a site for every public create*Fn', () => {
    const exported = Object.keys(runTypes).filter((name) => name.startsWith('create') && name.endsWith('Fn'));
    expect(siteFactories(ALL_SITES).sort()).toEqual(exported.sort());
  });

  it('names every site and every call once', () => {
    expect(new Set(ALL_SITES.map(({id}) => id)).size).toBe(ALL_SITES.length);
    expect(new Set(ALL_SITES.map((site) => renderSite(site))).size).toBe(ALL_SITES.length);
    expect(ALL_SITES.slice(0, FIXTURE_SITES.length)).toEqual(FIXTURE_SITES);
  });

  it('keeps the calls of the type fuzz fixture in order', () => {
    const [, calls] = renderFixture({decls: [], root: {kind: 'string'}}, {name: 'Mine'}).split('type T = string;\n');
    expect(calls).toBe(`createValidateFn<T>();
createGetValidationErrorsFn<T>();
createJsonEncoderFn<T>();
createJsonDecoderFn<T>();
createJsonEncoderFn<T>(undefined, {strategy: 'compact'});
createJsonDecoderFn<T>(undefined, {strategy: 'compact'});
createJsonEncoderFn<T>(undefined, {strategy: 'mutate'});
createJsonDecoderFn<T>(undefined, {strategy: 'mutate'});
createParseFn<T>();
createParseFn<T>(undefined, {checkUnknowns: true});
createParseFn<T>(undefined, {checkUnionUnknowns: true});
createParseFn<T>(undefined, {strategy: 'mutate'});
createParseFn<T>(undefined, {strategy: 'mutate', checkUnknowns: true});
createParseFn<T>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
createParseFn<T>(undefined, {strategy: 'compact'});
createParseFn<T>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
createJsonParseFn<T>();
createJsonParseFn<T>(undefined, {checkUnknowns: true});
createJsonParseFn<T>(undefined, {checkUnionUnknowns: true});
createJsonParseFn<T>(undefined, {strategy: 'mutate'});
createJsonParseFn<T>(undefined, {strategy: 'mutate', checkUnknowns: true});
createJsonParseFn<T>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
createJsonParseFn<T>(undefined, {strategy: 'compact'});
createJsonParseFn<T>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
createRemoveUnknownKeysFn<T>();
createValidateFn<T>(undefined, {checkUnknowns: true});
createValidateFn<T>(undefined, {checkUnionUnknowns: true});
createRemoveUnknownKeysFn<T>(undefined, {sharedValues: 'share'});
createRemoveUnknownKeysFn<T>(undefined, {sharedValues: 'refuse'});
createFormatTransformFn<T>();
getRunTypeId<T>();
createValidateFn<Mine<T>>();
getRunTypeId<Mine<T>>();
`);
  });
});
