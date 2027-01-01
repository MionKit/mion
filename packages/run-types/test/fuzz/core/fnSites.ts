// One list for the type fuzz fixture and the base against head behaviour check, so neither can miss a function family.

import type {JsonValueStrategy} from '../../../src/createRTFunctions.ts';

export const STRATEGIES = ['clone', 'mutate', 'compact'] as const satisfies readonly JsonValueStrategy[];

/** How a function is fed: `schema` takes nothing, `decode` a JSON string, the rest a value. **/
export type SiteKind = 'validate' | 'copy' | 'prepare' | 'restore' | 'parse' | 'encode' | 'decode' | 'schema';

export interface FnSite {
  id: string;
  kind: SiteKind;
  factory: string;
  /** The JSON layout it reads or writes. **/
  strategy?: JsonValueStrategy;
  /** Source text of the options argument. **/
  options?: string;
  /** Built over `DataOnly<T>` instead of `T`. **/
  dataOnly?: true;
  /** Any other function fills the stack on a value that holds itself. **/
  rejectsCycles?: true;
}

const site = (id: string, kind: SiteKind, factory: string, options?: string, strategy?: JsonValueStrategy): FnSite => ({
  id,
  kind,
  factory,
  ...(options ? {options: `{${options}}`} : {}),
  ...(strategy ? {strategy} : {}),
});

/** `clone` is the default, so its sites name no strategy. **/
const strategyOption = (strategy: JsonValueStrategy): string[] => (strategy === 'clone' ? [] : [`strategy: '${strategy}'`]);

const jsonSites = (
  idPrefix: string,
  kind: SiteKind,
  factory: string,
  strategy: JsonValueStrategy,
  extra: string[] = []
): FnSite => site(`${idPrefix}:${strategy}`, kind, factory, [...strategyOption(strategy), ...extra].join(', '), strategy);

const encoderPair = (strategy: JsonValueStrategy): FnSite[] => [
  jsonSites('encode', 'encode', 'createJsonEncoderFn', strategy),
  jsonSites('decode', 'decode', 'createJsonDecoderFn', strategy),
];

const REJECT_CYCLES = 'rejectCircularRefs: true';
const rejecting = (fnSite: FnSite): FnSite => ({...fnSite, rejectsCycles: true});

const parseForms = (idPrefix: string, kind: SiteKind, factory: string): FnSite[] =>
  STRATEGIES.flatMap((strategy) => [
    jsonSites(idPrefix, kind, factory, strategy),
    // Compact writes no keys outside a union member, so it has no strict form.
    ...(strategy === 'compact' ? [] : [jsonSites(`${idPrefix}Strict`, kind, factory, strategy, ['checkUnknowns: true'])]),
    jsonSites(`${idPrefix}UnionKeys`, kind, factory, strategy, ['checkUnionUnknowns: true']),
  ]);

export const VALIDATE_DATA_ONLY: FnSite = {...site('validateDataOnly', 'validate', 'createValidateFn'), dataOnly: true};

const REWRITE_FN = 'rewriteFn';
/** What the fixture of a `formatTransform` site declares: that function has no factory to import. **/
export const REWRITE_DECL = `import type {InjectTypeFnArgs} from '@mionjs/run-types';
import {getRTFunction} from '@mionjs/run-types/runtime';
const ${REWRITE_FN} = <T>(id?: InjectTypeFnArgs<T, 'formatTransform'>) => getRTFunction<'formatTransform'>(id);`;

/** ⚠️ In call order: `compileType` tells sites apart by position. **/
export const FIXTURE_SITES: readonly FnSite[] = [
  site('validate', 'validate', 'createValidateFn'),
  site('errors', 'validate', 'createGetValidationErrorsFn'),
  ...encoderPair('clone'),
  ...encoderPair('compact'),
  ...encoderPair('mutate'),
  ...parseForms('parse', 'parse', 'createParseFn'),
  ...parseForms('jsonParse', 'decode', 'createJsonParseFn'),
  site('removeUnknownKeys', 'copy', 'createRemoveUnknownKeysFn'),
  site('validateStrict', 'validate', 'createValidateFn', 'checkUnknowns: true'),
  site('validateUnionKeys', 'validate', 'createValidateFn', 'checkUnionUnknowns: true'),
  site('removeUnknownKeysShare', 'copy', 'createRemoveUnknownKeysFn', "sharedValues: 'share'"),
  site('removeUnknownKeysRefuse', 'copy', 'createRemoveUnknownKeysFn', "sharedValues: 'refuse'"),
  site('formatTransform', 'copy', REWRITE_FN),
];

/** Holds every public function family. **/
export const ALL_SITES: readonly FnSite[] = [
  ...FIXTURE_SITES,
  VALIDATE_DATA_ONLY,
  rejecting(site('validateCircular', 'validate', 'createValidateFn', REJECT_CYCLES)),
  site('validateTyped', 'validate', 'createValidateFn', 'typedInput: true'),
  site('validateNotNaN', 'validate', 'createValidateFn', "numberMode: 'notNaN'"),
  site('errorsNotNaN', 'validate', 'createGetValidationErrorsFn', "numberMode: 'notNaN'"),
  site('errorsStrict', 'validate', 'createGetValidationErrorsFn', 'checkUnknowns: true'),
  site('errorsUnionKeys', 'validate', 'createGetValidationErrorsFn', 'checkUnionUnknowns: true'),
  rejecting(site('errorsCircular', 'validate', 'createGetValidationErrorsFn', REJECT_CYCLES)),
  site('errorsTyped', 'validate', 'createGetValidationErrorsFn', 'typedInput: true'),
  ...STRATEGIES.flatMap((strategy) => [
    rejecting(jsonSites('encodeCircular', 'encode', 'createJsonEncoderFn', strategy, [REJECT_CYCLES])),
    rejecting(jsonSites('parseCircular', 'parse', 'createParseFn', strategy, [REJECT_CYCLES])),
    jsonSites('prepare', 'prepare', 'createPrepareForJsonFn', strategy),
    jsonSites('restore', 'restore', 'createRestoreFromJsonFn', strategy),
  ]),
  site('jsonSchema', 'schema', 'createJsonSchemaFn'),
];

/** The check's row for an input itself. When it differs, the answers to that input were not compared. **/
export const INPUTS_ROW = 'input (its answers are not compared)';

/** The call as source, over the fixture's `T`. **/
export function renderSite({factory, options, dataOnly}: FnSite, dataOnlyName = 'DataOnly'): string {
  return `${factory}<${dataOnly ? `${dataOnlyName}<T>` : 'T'}>(${options ? `undefined, ${options}` : ''})`;
}

/** The factories to import from run-types. **/
export const siteFactories = (sites: readonly FnSite[]): string[] => [
  ...new Set(sites.map(({factory}) => factory).filter((factory) => factory !== REWRITE_FN)),
];
