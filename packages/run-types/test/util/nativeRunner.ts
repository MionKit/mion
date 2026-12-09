// Stands in for vitest when `pnpm miondevx core scriptc-suites` builds a suite as a scriptc binary: vitest cannot
// run inside the binary, node:test and node:assert can. Each test prints one `@@scriptc-test` line the lane reads.
import {describe as nodeDescribe, it as nodeIt} from 'node:test';
import assert from 'node:assert';

// Filled in by the lane in its copy of this file: the test-name endings, per-suite prefixes flagged `no-run`, and mode.
const NO_RUN_FORMS: string[] = [];
const NO_RUN_PREFIXES: [string, string[]][] = [];
const FIXED_TUPLES = false;

const RESULT_PREFIX = '@@scriptc-test';
const runSkipped = process.argv.includes('--run-skipped');
const suiteArgIndex = process.argv.indexOf('--suite');
const activeSuiteArg = suiteArgIndex !== -1 ? process.argv[suiteArgIndex + 1] : undefined;
const activeSuites = activeSuiteArg !== undefined ? new Set(activeSuiteArg.split(',')) : undefined;
const describeNames: string[] = [];

const afterEachScopes: (() => void)[][] = [[]];

export function afterEach(fn: () => void): void {
  afterEachScopes[afterEachScopes.length - 1].push(fn);
}

let currentSuite: string | undefined = undefined;

export function setCurrentSuite(suite: string): void {
  currentSuite = suite;
  describeNames.length = 0;
  afterEachScopes.length = 0;
  afterEachScopes.push([]);
}

function report(status: 'pass' | 'fail' | 'skip', fullName: string, suiteName?: string): void {
  if (suiteName !== undefined) console.log(RESULT_PREFIX + '\t' + status + '\t' + fullName + '\t' + suiteName);
  else console.log(RESULT_PREFIX + '\t' + status + '\t' + fullName);
}

function isNoRun(name: string, fullName: string): boolean {
  for (const form of NO_RUN_FORMS) if (name.endsWith(' — ' + form)) return true;
  for (const [suite, prefixes] of NO_RUN_PREFIXES) {
    if (currentSuite !== undefined) {
      if (suite !== currentSuite) continue;
    } else if (activeSuites !== undefined && !activeSuites.has(suite)) {
      continue;
    }
    for (const pattern of prefixes) {
      const target = pattern.includes(' > ') ? fullName : name;
      if (pattern.startsWith('=')) {
        if (target === pattern.slice(1)) return true;
      } else if (pattern.startsWith('$')) {
        if (target.endsWith(pattern.slice(1))) return true;
      } else if (target.startsWith(pattern)) {
        return true;
      }
    }
  }
  return false;
}

// Functions that call the node:test ones: re-exporting the node:test bindings does not compile.
export function describe(name: string, body: () => void): void {
  nodeDescribe(name, () => {
    describeNames.push(name);
    afterEachScopes.push([]);
    try {
      body();
    } finally {
      afterEachScopes.pop();
      describeNames.pop();
    }
  });
}

function runTestBody(scopes: (() => void)[][], body: () => void): void {
  try {
    body();
  } finally {
    for (let i = scopes.length - 1; i >= 0; i--) {
      for (const hook of scopes[i]) hook();
    }
  }
}

function formatEachTitle(template: string, args: readonly unknown[], index: number): string {
  let argIndex = 0;
  let out = '';
  for (let i = 0; i < template.length; i++) {
    if (template[i] === '%' && i + 1 < template.length) {
      const next = template[i + 1];
      if (next === '#') {
        out += String(index);
        i++;
        continue;
      }
      if (next === 's' || next === 'i' || next === 'd' || next === 'f') {
        const value = args[argIndex++];
        out += next === 'i' ? String(Math.trunc(Number(value))) : String(value);
        i++;
        continue;
      }
      if (next === 'j' || next === 'o') {
        out += show(args[argIndex++]);
        i++;
        continue;
      }
      if (next === '%') {
        out += '%';
        i++;
        continue;
      }
    }
    out += template[i];
  }
  return out;
}

export function it(name: string, body: () => void): void {
  const fullName = describeNames.concat([name]).join(' > ');
  const suiteName = currentSuite;
  if (isNoRun(name, fullName) && !runSkipped) {
    report('skip', fullName, suiteName);
    nodeIt(name, {skip: true}, body);
    return;
  }
  const activeScopes = afterEachScopes.slice();
  nodeIt(name, () => {
    try {
      runTestBody(activeScopes, body);
    } catch (error) {
      report('fail', fullName, suiteName);
      console.log(RESULT_PREFIX + '-error\t' + String(error instanceof Error ? error.message : error).replaceAll('\n', ' '));
      throw error;
    }
    report('pass', fullName, suiteName);
  });
}

it.skip = (name: string, body: () => void): void => {
  report('skip', describeNames.concat([name]).join(' > '), currentSuite);
  nodeIt(name, {skip: true}, body);
};

// A test skipped by its condition reports `skip`, as vitest does.
it.skipIf =
  (condition: unknown) =>
  (name: string, body: () => void): void => {
    if (!condition) return it(name, body);
    it.skip(name, body);
  };
it.runIf = (condition: unknown) => it.skipIf(!condition);

it.each =
  <Row extends readonly unknown[]>(cases: readonly Row[]) =>
  (name: string, body: (...args: Row) => void): void => {
    for (let i = 0; i < cases.length; i++) {
      const row = cases[i];
      const title = formatEachTitle(name, row, i);
      it(title, () => {
        body(...row);
      });
    }
  };

export const test = it;

export function inject(key: string): unknown {
  if (key === 'fixedTuples') return FIXED_TUPLES;
  return undefined;
}

// Type-only assertions from vitest are erased at runtime; keep a chainable no-op so mixed files compile and run.
interface TypeOfStub {
  toEqualTypeOf<T>(): void;
  toMatchTypeOf<T>(): void;
  toExtend<T>(): void;
  toBeNever(): void;
  not: TypeOfStub;
}

const typeOfStub: TypeOfStub = {
  toEqualTypeOf: () => {},
  toMatchTypeOf: () => {},
  toExtend: () => {},
  toBeNever: () => {},
  get not(): TypeOfStub {
    return typeOfStub;
  },
};

export function expectTypeOf<T>(_actual?: T): TypeOfStub {
  return typeOfStub;
}

function withMessage(message: string | undefined, detail: string): string {
  return message === undefined ? detail : message + ': ' + detail;
}

function show(value: unknown): string {
  if (typeof value === 'string') return JSON.stringify(value);
  if (typeof value === 'bigint') return String(value) + 'n';
  if (typeof value === 'symbol' || typeof value === 'function') return String(value);
  try {
    const text = JSON.stringify(value);
    return text === undefined ? String(value) : text;
  } catch {
    return String(value);
  }
}

function throws(body: unknown): {threw: boolean; error: unknown} {
  try {
    (body as () => unknown)();
  } catch (error) {
    return {threw: true, error};
  }
  return {threw: false, error: undefined};
}

function errorMatches(error: unknown, expected: unknown): boolean {
  if (expected === undefined) return true;
  const message = error instanceof Error ? error.message : String(error);
  if (typeof expected === 'string') return message.includes(expected);
  if (expected instanceof RegExp) return expected.test(message);
  if (typeof expected === 'function') return error instanceof (expected as new (...args: unknown[]) => unknown);
  if (expected instanceof Error) return message === expected.message;
  return false;
}

interface AsymmetricMatcher {
  __mionMatcher: 'array' | 'object' | 'string' | 'any';
  expected: unknown;
}

function isAsymmetricMatcher(value: unknown): value is AsymmetricMatcher {
  return value !== null && typeof value === 'object' && Object.prototype.hasOwnProperty.call(value, '__mionMatcher');
}

function matchesAny(actual: unknown, ctor: unknown): boolean {
  if (ctor === Number) return typeof actual === 'number' || actual instanceof Number;
  if (ctor === String) return typeof actual === 'string' || actual instanceof String;
  if (ctor === Boolean) return typeof actual === 'boolean' || actual instanceof Boolean;
  if (ctor === BigInt) return typeof actual === 'bigint';
  if (ctor === Function) return typeof actual === 'function';
  if (ctor === Object) return actual !== null && typeof actual === 'object';
  const name = typeof ctor === 'function' ? (ctor as {name?: string}).name : undefined;
  if (name === 'Symbol') return typeof actual === 'symbol';
  if (name === 'Array') return Array.isArray(actual);
  return typeof ctor === 'function' && actual instanceof (ctor as new (...args: unknown[]) => unknown);
}

function matchesArrayContaining(actual: unknown, expected: unknown[]): boolean {
  if (!Array.isArray(actual)) return false;
  for (const item of expected) {
    if (!actual.some((candidate) => isDeepEqual(candidate, item, false))) return false;
  }
  return true;
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return (
    value !== null &&
    typeof value === 'object' &&
    !Array.isArray(value) &&
    !(value instanceof Date) &&
    !(value instanceof RegExp) &&
    !(value instanceof Map) &&
    !(value instanceof Set)
  );
}

function matchesSubsetValue(actual: unknown, expected: unknown): boolean {
  if (isPlainObject(expected) && isPlainObject(actual) && !isAsymmetricMatcher(expected)) {
    return matchesObjectSubset(actual, expected);
  }
  if (Array.isArray(expected) && Array.isArray(actual)) {
    if (actual.length !== expected.length) return false;
    for (let i = 0; i < expected.length; i++) {
      if (!matchesSubsetValue(actual[i], expected[i])) return false;
    }
    return true;
  }
  return isDeepEqual(actual, expected, false);
}

function matchesObjectSubset(actual: unknown, expected: Record<string, unknown>): boolean {
  if (actual === null || typeof actual !== 'object') return false;
  const actualRec = actual as Record<string, unknown>;
  for (const key of Object.keys(expected)) {
    if (!(key in actualRec)) return false;
    if (!matchesSubsetValue(actualRec[key], expected[key])) return false;
  }
  return true;
}

function matchesAsymmetric(actual: unknown, matcher: unknown): boolean | undefined {
  if (!isAsymmetricMatcher(matcher)) return undefined;
  if (matcher.__mionMatcher === 'any') return matchesAny(actual, matcher.expected);
  if (matcher.__mionMatcher === 'array') return matchesArrayContaining(actual, matcher.expected as unknown[]);
  if (matcher.__mionMatcher === 'object') return matchesObjectSubset(actual, matcher.expected as Record<string, unknown>);
  if (matcher.__mionMatcher === 'string') return typeof actual === 'string' && actual.includes(matcher.expected as string);
  return undefined;
}

function isDeepEqual(actual: unknown, expected: unknown, strict = false): boolean {
  const asymExpected = matchesAsymmetric(actual, expected);
  if (asymExpected !== undefined) return asymExpected;
  const asymActual = matchesAsymmetric(expected, actual);
  if (asymActual !== undefined) return asymActual;
  if (Object.is(actual, expected)) return true;
  if (actual instanceof Date && expected instanceof Date) return Object.is(actual.getTime(), expected.getTime());
  if (actual instanceof Date || expected instanceof Date) return false;
  if (actual instanceof RegExp && expected instanceof RegExp) {
    return actual.source === expected.source && actual.flags === expected.flags;
  }
  if (actual instanceof RegExp || expected instanceof RegExp) return false;
  if (Array.isArray(actual) && Array.isArray(expected)) {
    if (actual.length !== expected.length) return false;
    for (let i = 0; i < actual.length; i++) if (!isDeepEqual(actual[i], expected[i], strict)) return false;
    return true;
  }
  if (actual instanceof Map && expected instanceof Map) {
    if (actual.size !== expected.size) return false;
    const expectedEntries: [unknown, unknown][] = [];
    for (const entry of expected.entries()) expectedEntries.push(entry);
    const matched: boolean[] = [];
    for (let i = 0; i < expectedEntries.length; i++) matched.push(false);
    for (const [k, v] of actual.entries()) {
      let found = false;
      for (let i = 0; i < expectedEntries.length; i++) {
        if (!matched[i] && isDeepEqual(k, expectedEntries[i][0], strict) && isDeepEqual(v, expectedEntries[i][1], strict)) {
          matched[i] = true;
          found = true;
          break;
        }
      }
      if (!found) return false;
    }
    return true;
  }
  if (actual instanceof Map || expected instanceof Map) return false;
  if (actual instanceof Set && expected instanceof Set) {
    if (actual.size !== expected.size) return false;
    const expectedValues: unknown[] = [];
    for (const v of expected.values()) expectedValues.push(v);
    const matched: boolean[] = [];
    for (let i = 0; i < expectedValues.length; i++) matched.push(false);
    for (const v of actual.values()) {
      let found = false;
      for (let i = 0; i < expectedValues.length; i++) {
        if (!matched[i] && isDeepEqual(v, expectedValues[i], strict)) {
          matched[i] = true;
          found = true;
          break;
        }
      }
      if (!found) return false;
    }
    return true;
  }
  if (actual instanceof Set || expected instanceof Set) return false;
  if (
    actual !== null &&
    expected !== null &&
    typeof actual === 'object' &&
    typeof expected === 'object' &&
    !Array.isArray(actual) &&
    !Array.isArray(expected)
  ) {
    const aRec = actual as Record<string, unknown>;
    const bRec = expected as Record<string, unknown>;
    const aKeys = strict ? Object.keys(actual) : Object.keys(actual).filter((key) => aRec[key] !== undefined);
    const bKeys = strict ? Object.keys(expected) : Object.keys(expected).filter((key) => bRec[key] !== undefined);
    if (aKeys.length !== bKeys.length) return false;
    for (const key of aKeys) {
      if (!Object.prototype.hasOwnProperty.call(bRec, key)) return false;
      if (!isDeepEqual(aRec[key], bRec[key], strict)) return false;
    }
    return true;
  }
  try {
    assert.deepStrictEqual(actual, expected);
    return true;
  } catch {
    return false;
  }
}

const NO_EXPECTED_VALUE = {};

function hasProperty(actual: unknown, keyPath: string | readonly string[], hasValue: boolean, value: unknown): boolean {
  if (actual === null || (typeof actual !== 'object' && typeof actual !== 'function')) return false;
  const parts: readonly string[] = typeof keyPath === 'string' ? keyPath.split('.') : keyPath;
  let current: unknown = actual;
  for (let i = 0; i < parts.length; i++) {
    if (current === null || (typeof current !== 'object' && typeof current !== 'function')) return false;
    const key = parts[i];
    if (!(key in (current as Record<string, unknown>))) return false;
    current = (current as Record<string, unknown>)[key];
  }
  return hasValue ? isDeepEqual(current, value, false) : true;
}

export interface NegatedMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toStrictEqual(expected: unknown): void;
  toThrow(expected?: unknown): void;
  toMatch(expected: string | RegExp): void;
  toBeDefined(): void;
  toBeUndefined(): void;
  toBeNull(): void;
  toBeTruthy(): void;
  toBeFalsy(): void;
  toBeInstanceOf(expected: unknown): void;
  toContain(expected: unknown): void;
  toContainEqual(expected: unknown): void;
  toHaveProperty(keyPath: string | readonly string[], value?: unknown): void;
  toMatchObject(expected: Record<string, unknown>): void;
}

/** The matchers the covered suites use, same meaning as vitest's. */
export interface NativeMatchers extends NegatedMatchers {
  toBeGreaterThan(expected: number | bigint): void;
  toBeGreaterThanOrEqual(expected: number | bigint): void;
  toBeLessThan(expected: number | bigint): void;
  toBeLessThanOrEqual(expected: number | bigint): void;
  toBeCloseTo(expected: number, precision?: number): void;
  toHaveLength(expected: number): void;
  toBeTypeOf(expected: string): void;
  not: NegatedMatchers;
}

export function expect(actual: unknown, message?: string): NativeMatchers {
  const check = (pass: boolean, detail: string): void => {
    if (!pass) throw new assert.AssertionError({message: withMessage(message, detail)});
  };
  // Each compare reads `actual` as a number only when called: the binary checks a cast, and `actual` is often no number.
  const compare = (expected: number | bigint, pass: () => boolean, word: string): void =>
    check(pass(), 'expected ' + show(actual) + ' to be ' + word + ' ' + show(expected));
  const contains = (expected: unknown): boolean =>
    typeof actual === 'string' ? actual.includes(expected as string) : (actual as unknown[]).includes(expected);
  const containsEqual = (expected: unknown): boolean =>
    Array.isArray(actual) && actual.some((item) => isDeepEqual(item, expected, false));
  const isCloseTo = (expected: number, precision = 2): boolean =>
    typeof actual === 'number' && Math.abs(actual - expected) < Math.pow(10, -precision) / 2;
  return {
    toBe: (expected) => check(Object.is(actual, expected), 'expected ' + show(actual) + ' to be ' + show(expected)),
    toEqual: (expected) =>
      check(isDeepEqual(actual, expected, false), 'expected ' + show(actual) + ' to equal ' + show(expected)),
    toStrictEqual: (expected) =>
      check(isDeepEqual(actual, expected, true), 'expected ' + show(actual) + ' to strictly equal ' + show(expected)),
    toThrow: (expected) => {
      const result = throws(actual);
      check(result.threw, 'expected the function to throw');
      check(errorMatches(result.error, expected), 'the thrown error ' + show(String(result.error)) + ' does not match');
    },
    toBeDefined: () => check(actual !== undefined, 'expected a defined value'),
    toBeUndefined: () => check(actual === undefined, 'expected undefined, got ' + show(actual)),
    toBeNull: () => check(actual === null, 'expected null, got ' + show(actual)),
    toBeTruthy: () => check(Boolean(actual), 'expected ' + show(actual) + ' to be truthy'),
    toBeFalsy: () => check(!actual, 'expected ' + show(actual) + ' to be falsy'),
    toBeGreaterThan: (expected) => compare(expected, () => (actual as number | bigint) > expected, 'greater than'),
    toBeGreaterThanOrEqual: (expected) => compare(expected, () => (actual as number | bigint) >= expected, 'at least'),
    toBeLessThan: (expected) => compare(expected, () => (actual as number | bigint) < expected, 'less than'),
    toBeLessThanOrEqual: (expected) => compare(expected, () => (actual as number | bigint) <= expected, 'at most'),
    toBeCloseTo: (expected, precision = 2) =>
      check(isCloseTo(expected, precision), 'expected ' + show(actual) + ' to be close to ' + show(expected)),
    toHaveLength: (expected) => check(lengthOf(actual) === expected, 'expected length ' + String(expected)),
    toBeInstanceOf: (expected) =>
      check(actual instanceof (expected as new (...args: unknown[]) => unknown), 'expected an instance'),
    toBeTypeOf: (expected) => check(typeof actual === expected, 'expected typeof ' + expected),
    toMatch: (expected) => check(matchesText(actual, expected), 'expected ' + show(actual) + ' to match'),
    toContain: (expected) => check(contains(expected), 'expected ' + show(actual) + ' to contain ' + show(expected)),
    toContainEqual: (expected) =>
      check(containsEqual(expected), 'expected ' + show(actual) + ' to contain equal ' + show(expected)),
    toHaveProperty: (keyPath, value = NO_EXPECTED_VALUE) =>
      check(
        hasProperty(actual, keyPath, value !== NO_EXPECTED_VALUE, value),
        'expected ' + show(actual) + ' to have property ' + show(keyPath)
      ),
    toMatchObject: (expected) =>
      check(matchesObjectSubset(actual, expected), 'expected ' + show(actual) + ' to match object ' + show(expected)),
    not: {
      toBe: (expected) => check(!Object.is(actual, expected), 'expected a value other than ' + show(expected)),
      toEqual: (expected) => check(!isDeepEqual(actual, expected, false), 'expected values to differ'),
      toStrictEqual: (expected) => check(!isDeepEqual(actual, expected, true), 'expected values to strictly differ'),
      toThrow: (expected) => {
        const result = throws(actual);
        check(!result.threw || !errorMatches(result.error, expected), 'expected the function not to throw');
      },
      toMatch: (expected) => check(!matchesText(actual, expected), 'expected ' + show(actual) + ' not to match'),
      toBeDefined: () => check(actual === undefined, 'expected undefined, got ' + show(actual)),
      toBeUndefined: () => check(actual !== undefined, 'expected a defined value'),
      toBeNull: () => check(actual !== null, 'expected a non-null value'),
      toBeTruthy: () => check(!actual, 'expected ' + show(actual) + ' not to be truthy'),
      toBeFalsy: () => check(Boolean(actual), 'expected ' + show(actual) + ' not to be falsy'),
      toBeInstanceOf: (expected) =>
        check(!(actual instanceof (expected as new (...args: unknown[]) => unknown)), 'expected not to be an instance'),
      toContain: (expected) => check(!contains(expected), 'expected ' + show(actual) + ' not to contain ' + show(expected)),
      toContainEqual: (expected) =>
        check(!containsEqual(expected), 'expected ' + show(actual) + ' not to contain equal ' + show(expected)),
      toHaveProperty: (keyPath, value = NO_EXPECTED_VALUE) =>
        check(
          !hasProperty(actual, keyPath, value !== NO_EXPECTED_VALUE, value),
          'expected ' + show(actual) + ' not to have property ' + show(keyPath)
        ),
      toMatchObject: (expected) =>
        check(!matchesObjectSubset(actual, expected), 'expected ' + show(actual) + ' not to match object ' + show(expected)),
    },
  };
}

expect.unreachable = (message?: string): never => {
  throw new assert.AssertionError({message: message ?? 'expected code to be unreachable'});
};
expect.arrayContaining = (expected: unknown[]): AsymmetricMatcher => ({__mionMatcher: 'array', expected});
expect.objectContaining = (expected: Record<string, unknown>): AsymmetricMatcher => ({__mionMatcher: 'object', expected});
expect.stringContaining = (expected: string): AsymmetricMatcher => ({__mionMatcher: 'string', expected});
expect.any = (ctor: unknown): AsymmetricMatcher => ({__mionMatcher: 'any', expected: ctor});

function lengthOf(actual: unknown): number {
  if (typeof actual === 'string') return actual.length;
  if (Array.isArray(actual)) return actual.length;
  return (actual as {length: number}).length;
}

function matchesText(actual: unknown, expected: string | RegExp): boolean {
  const text = String(actual);
  return typeof expected === 'string' ? text.includes(expected) : expected.test(text);
}
