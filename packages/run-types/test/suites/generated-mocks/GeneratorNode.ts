// A `URL` format with bounds, apart from Generator.ts: natively its value is no `URL` object the runner can read.

import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const url = new URL('https://example.com');
type UrlRedrawn = TF.UrlHttp<{minLength: 14; maxLength: 21}>;
type UrlEscaped = TF.UrlHttp<{mockSamples: ['https://a.io', 'https://a.io/éé']; maxLength: 13}>;
type UrlNever = TF.UrlHttp<{mockSamples: ['https://a.io']; maxLength: 12}>;
type UrlOrNull = UrlNever | null;

export const REDRAWN_URL: Record<string, GeneratedMockCase> = {
  redrawn_object: {
    title: 'URL objects between two lengths',
    kind: 'class',
    static: () => ({mock: createMockDataFn<UrlRedrawn>(), runType: getRunType<UrlRedrawn>()}),
    value: () => ({mock: createMockDataFn(url as UrlRedrawn), runType: getRunType(url as UrlRedrawn)}),
  },
  redrawn_href: {
    title: 'bounds on the text of the URL object',
    kind: 'class',
    static: () => ({mock: createMockDataFn<UrlEscaped>(), runType: getRunType<UrlEscaped>()}),
    value: () => ({mock: createMockDataFn(url as UrlEscaped), runType: getRunType(url as UrlEscaped)}),
  },
  redrawn_object_never: {
    title: 'URL objects that never fit',
    throws: true,
    kind: 'class',
    static: () => ({mock: createMockDataFn<UrlNever>(), runType: getRunType<UrlNever>()}),
    value: () => ({mock: createMockDataFn(url as UrlNever), runType: getRunType(url as UrlNever)}),
  },
  redrawn_object_union: {
    title: 'a URL object that never fits, in a union',
    kind: 'union',
    static: () => ({mock: createMockDataFn<UrlOrNull>(), runType: getRunType<UrlOrNull>()}),
    value: () => ({mock: createMockDataFn(url as UrlOrNull), runType: getRunType(url as UrlOrNull)}),
  },
};
