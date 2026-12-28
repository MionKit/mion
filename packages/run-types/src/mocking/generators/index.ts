import type {CustomMockGenerators} from '../../formats/index.ts';
import type {BuiltinMockGenerators} from '../../go-generated/builtinMockGenerators.generated.ts';
import type {StringParams} from '../../formats/string/stringFormats.ts';
import {getRTUtils} from '../../runtypes/rtUtils.ts';
import type {PureFnId} from '../../runtypes/pureFn.ts';
import type {MockRandom} from '../mockRandom.ts';
import {
  cityShapes,
  companyNameShapes,
  countryShapes,
  emailShapes,
  firstNameShapes,
  fitGenerated,
  fullNameShapes,
  jobTitleShapes,
  lastNameShapes,
  loremIpsumShapes,
  mockGenerated,
  phoneCountryCodeShapes,
  phoneNumberLocalShapes,
  phoneNumberShapes,
  postcodeShapes,
  stateShapes,
  streetAddressShapes,
  stringAccepts,
} from './mockGenerators-pure-fns.ts';
import type {FitGenerated, MockGenerated, ShapesOf, StringAccepts, StringRules} from './mockGenerators-pure-fns.ts';
import type {GeneratorFn} from './types.ts';

export type {GeneratorContext, GeneratorFn} from './types.ts';

/** The one table from name to function, for a name only known at run time. **/
export const BUILTIN_SHAPES: Record<keyof BuiltinMockGenerators, PureFnId> = {
  city: cityShapes,
  companyName: companyNameShapes,
  country: countryShapes,
  email: emailShapes,
  firstName: firstNameShapes,
  fullName: fullNameShapes,
  jobTitle: jobTitleShapes,
  lastName: lastNameShapes,
  loremIpsum: loremIpsumShapes,
  phoneCountryCode: phoneCountryCodeShapes,
  phoneNumber: phoneNumberShapes,
  phoneNumberLocal: phoneNumberLocalShapes,
  postcode: postcodeShapes,
  state: stateShapes,
  streetAddress: streetAddressShapes,
};

/** The params `stringAccepts` tests, and those that constrain no value: `{x: 1}` in a hook's call is neither. **/
const KNOWN_PARAMS: Record<keyof StringParams | 'isRegex', true> = {
  maxLength: true,
  minLength: true,
  length: true,
  pattern: true,
  allowedChars: true,
  disallowedChars: true,
  allowedValues: true,
  disallowedValues: true,
  isRegex: true,
  contentMediaType: true,
  contentEncoding: true,
  mockSamples: true,
  generator: true,
  transform: true,
};

const customGenerators = new Map<string, GeneratorFn>();

/** Declare the name on CustomMockGenerators first. A built-in name throws; registering a name again replaces it, so a
 *  reloaded setup module (Vite HMR, a shared test worker) can register again. **/
export function registerMockGenerator(customName: Extract<keyof CustomMockGenerators, string>, generator: GeneratorFn): void {
  const name: string = customName;
  if (isBuiltin(name)) throw new Error(`registerMockGenerator: \`${name}\` is a built-in generator; pick another name.`);
  if (typeof generator !== 'function') throw new Error(`registerMockGenerator: \`${name}\` needs a function.`);
  customGenerators.set(name, generator);
}

/** A value the format's rules accept, by the generator's name. **/
export function mockFromGenerator(name: string, params: StringParams, random: MockRandom): string {
  const utl = getRTUtils();
  const draw = isBuiltin(name) ? undefined : customDraw(name, params, random);
  const {rules, test} = rulesOf(name, params);
  if (isBuiltin(name)) {
    const shapes = utl.getPureFn(BUILTIN_SHAPES[name]) as ShapesOf;
    return (utl.getPureFn(mockGenerated) as MockGenerated)(name, shapes(), rules, random, test);
  }
  return (utl.getPureFn(fitGenerated) as FitGenerated)(name, draw!, rules, random, test);
}

/** One value of a registered generator; an unregistered name throws before any draw. **/
export function customDraw(name: string, params: StringParams, random: MockRandom): (bounded: boolean) => string {
  const generator = customGenerators.get(name);
  if (!generator) {
    throw new Error(
      `Mock generator \`${name}\` is not registered; call registerMockGenerator('${name}', fn) before creating the mock.`
    );
  }
  const lo = params.length ?? params.minLength;
  const hi = params.length ?? params.maxLength;
  return (bounded) => {
    const value = generator(bounded ? {random, lo, hi, params} : {random, params});
    if (typeof value !== 'string') throw new Error(`Mock generator \`${name}\` returned a ${typeof value}, not a string.`);
    return value;
  };
}

function isBuiltin(name: string): name is keyof BuiltinMockGenerators {
  return Object.prototype.hasOwnProperty.call(BUILTIN_SHAPES, name);
}

/** `test` is set only when a param has no test: it throws, once a value passed the rules written before that param. **/
function rulesOf(name: string, params: StringParams): {rules: StringRules; test?: (value: string) => boolean} {
  const keys = Object.keys(params);
  const hasPattern = typeof params.pattern?.source === 'string';
  const rules = pickRules(params, (key) => key !== 'pattern' || hasPattern);
  const untested = keys.findIndex((key) =>
    key === 'pattern' ? !hasPattern : !Object.prototype.hasOwnProperty.call(KNOWN_PARAMS, key)
  );
  if (untested < 0) return {rules};
  const before = pickRules(params, (key) => key === 'contentEncoding' || keys.indexOf(key) < untested);
  const accepts = getRTUtils().getPureFn(stringAccepts) as StringAccepts;
  return {
    rules,
    test: (value) => {
      if (!accepts(value, before)) return false;
      throw new Error(`Mock generator \`${name}\`: no run-time test for the string param '${keys[untested]}'.`);
    },
  };
}

// Field by field: a cast would make a native build copy the params, which it reports.
function pickRules(params: StringParams, has: (key: string) => boolean): StringRules {
  const {pattern, allowedChars, disallowedChars, allowedValues, disallowedValues} = params;
  return {
    length: has('length') ? params.length : undefined,
    minLength: has('minLength') ? params.minLength : undefined,
    maxLength: has('maxLength') ? params.maxLength : undefined,
    pattern: pattern && has('pattern') ? {source: pattern.source, flags: pattern.flags} : undefined,
    allowedChars: allowedChars && has('allowedChars') ? {val: allowedChars.val, ignoreCase: allowedChars.ignoreCase} : undefined,
    disallowedChars:
      disallowedChars && has('disallowedChars') ? {val: disallowedChars.val, ignoreCase: disallowedChars.ignoreCase} : undefined,
    allowedValues:
      allowedValues && has('allowedValues') ? {val: allowedValues.val, ignoreCase: allowedValues.ignoreCase} : undefined,
    disallowedValues:
      disallowedValues && has('disallowedValues')
        ? {val: disallowedValues.val, ignoreCase: disallowedValues.ignoreCase}
        : undefined,
    isRegex: has('isRegex') && Reflect.get(params, 'isRegex') === true,
    contentMediaType: has('contentMediaType') ? params.contentMediaType : undefined,
    contentEncoding: has('contentEncoding') ? params.contentEncoding : undefined,
  };
}
