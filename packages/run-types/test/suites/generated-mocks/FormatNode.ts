import {getRunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
import type {GeneratedMockCase} from '../../util/generatedMockCase.ts';

const url = new URL('https://example.com');
type UrlSamples = TF.UrlHttp<{mockSamples: ['https://A.io', 'https://b.io/X']; maxLength: 500}>;

export const FORMAT_URL: Record<string, GeneratedMockCase> = {
  url: {
    title: 'a plain URL format',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TF.Url>(), runType: getRunType<TF.Url>()}),
    value: () => ({mock: createMockDataFn(url as TF.Url), runType: getRunType(url as TF.Url)}),
  },
  url_http: {
    title: 'an http URL',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TF.UrlHttp>(), runType: getRunType<TF.UrlHttp>()}),
    value: () => ({mock: createMockDataFn(url as TF.UrlHttp), runType: getRunType(url as TF.UrlHttp)}),
  },
  url_file: {
    title: 'a file URL',
    kind: 'class',
    static: () => ({mock: createMockDataFn<TF.UrlFile>(), runType: getRunType<TF.UrlFile>()}),
    value: () => ({mock: createMockDataFn(url as TF.UrlFile), runType: getRunType(url as TF.UrlFile)}),
  },
  url_samples: {
    title: 'own URL object samples',
    kind: 'class',
    static: () => ({mock: createMockDataFn<UrlSamples>(), runType: getRunType<UrlSamples>()}),
    value: () => ({mock: createMockDataFn(url as UrlSamples), runType: getRunType(url as UrlSamples)}),
  },
};
