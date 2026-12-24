// Every function a type can get, with the call that asks for it: one list for the type fuzz fixture and the
// base against head behaviour check, so neither can miss a family.

export type Strategy = 'clone' | 'mutate' | 'compact';

/** How a function is fed: `schema` takes nothing, `decode` a JSON string, the rest a value. **/
export type SiteKind = 'validate' | 'copy' | 'prepare' | 'restore' | 'parse' | 'encode' | 'decode' | 'schema';

export interface FnSite {
  id: string;
  kind: SiteKind;
  factory: string;
  /** The JSON layout it reads or writes. **/
  strategy?: Strategy;
  /** Source text of the options argument. **/
  options?: string;
  /** Built over `DataOnly<T>` instead of `T`. **/
  dataOnly?: true;
}

const site = (id: string, kind: SiteKind, factory: string, options?: string, strategy?: Strategy): FnSite => ({
  id,
  kind,
  factory,
  ...(options ? {options: `{${options}}`} : {}),
  ...(strategy ? {strategy} : {}),
});

/** `clone` is the default, so its sites name no strategy. **/
const strategyOption = (strategy: Strategy): string[] => (strategy === 'clone' ? [] : [`strategy: '${strategy}'`]);

const jsonSites = (idPrefix: string, kind: SiteKind, factory: string, strategy: Strategy, extra: string[] = []): FnSite =>
  site(`${idPrefix}:${strategy}`, kind, factory, [...strategyOption(strategy), ...extra].join(', '), strategy);

const encoderPair = (strategy: Strategy): FnSite[] => [
  jsonSites('encode', 'encode', 'createJsonEncoderFn', strategy),
  jsonSites('decode', 'decode', 'createJsonDecoderFn', strategy),
];

const parseForms = (idPrefix: string, kind: SiteKind, factory: string): FnSite[] =>
  (['clone', 'mutate', 'compact'] as const).flatMap((strategy) => [
    jsonSites(idPrefix, kind, factory, strategy),
    // Compact writes no keys outside a union member, so it has no strict form.
    ...(strategy === 'compact' ? [] : [jsonSites(`${idPrefix}Strict`, kind, factory, strategy, ['checkUnknowns: true'])]),
    jsonSites(`${idPrefix}UnionKeys`, kind, factory, strategy, ['checkUnionUnknowns: true']),
  ]);

export const VALIDATE_DATA_ONLY: FnSite = {...site('validateDataOnly', 'validate', 'createValidateFn'), dataOnly: true};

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
  site('formatTransform', 'copy', 'createFormatTransformFn'),
];

/** Every public function family in every option set. **/
export const ALL_SITES: readonly FnSite[] = [
  ...FIXTURE_SITES,
  VALIDATE_DATA_ONLY,
  site('validateCircular', 'validate', 'createValidateFn', 'rejectCircularRefs: true'),
  site('validateTyped', 'validate', 'createValidateFn', 'typedInput: true'),
  site('validateNotNaN', 'validate', 'createValidateFn', "numberMode: 'notNaN'"),
  site('errorsNotNaN', 'validate', 'createGetValidationErrorsFn', "numberMode: 'notNaN'"),
  site('errorsStrict', 'validate', 'createGetValidationErrorsFn', 'checkUnknowns: true'),
  site('errorsUnionKeys', 'validate', 'createGetValidationErrorsFn', 'checkUnionUnknowns: true'),
  site('errorsCircular', 'validate', 'createGetValidationErrorsFn', 'rejectCircularRefs: true'),
  site('errorsTyped', 'validate', 'createGetValidationErrorsFn', 'typedInput: true'),
  ...(['clone', 'mutate', 'compact'] as const).flatMap((strategy) => [
    jsonSites('encodeCircular', 'encode', 'createJsonEncoderFn', strategy, ['rejectCircularRefs: true']),
    jsonSites('prepare', 'prepare', 'createPrepareForJsonFn', strategy),
    jsonSites('restore', 'restore', 'createRestoreFromJsonFn', strategy),
  ]),
  site('jsonSchema', 'schema', 'createJsonSchemaFn'),
];

/** The call as source, over the fixture's `T`; `dataOnly` is the name of its `DataOnly` type. **/
export function renderSite({factory, options, dataOnly}: FnSite, dataOnlyName = 'DataOnly'): string {
  return `${factory}<${dataOnly ? `${dataOnlyName}<T>` : 'T'}>(${options ? `undefined, ${options}` : ''})`;
}

/** The factories the sites call, each once. **/
export const siteFactories = (sites: readonly FnSite[]): string[] => [...new Set(sites.map(({factory}) => factory))];
