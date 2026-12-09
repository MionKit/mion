// Stands in for vitest when `pnpm miondevx core scriptc-suites` builds a suite as a scriptc binary: vitest cannot
// run inside the binary, node:test and node:assert can. Each test prints one `@@scriptc-test` line the lane reads.
import {
  after as nodeAfter,
  afterEach as nodeAfterEach,
  before as nodeBefore,
  beforeEach as nodeBeforeEach,
  describe as nodeDescribe,
  it as nodeIt,
} from 'node:test';
import assert from 'node:assert';

// Filled in by the lane in its copy of this file: the test-name endings and per-suite test-name prefixes flagged `no-run`.
const NO_RUN_FORMS: string[] = [];
const NO_RUN_PREFIXES: [string, string[]][] = [];
const FIXED_TUPLES = false;

const RESULT_PREFIX = '@@scriptc-test';
const NO_VALUE = '__mionNoValue__';
const runSkipped = process.argv.includes('--run-skipped');
const suiteArgIndex = process.argv.indexOf('--suite');
const activeSuiteArg = suiteArgIndex !== -1 ? process.argv[suiteArgIndex + 1] : undefined;
const activeSuites = activeSuiteArg !== undefined ? new Set(activeSuiteArg.split(',')) : undefined;
const describeNames: string[] = [];

function report(status: 'pass' | 'fail' | 'skip', fullName: string): void {
  console.log(RESULT_PREFIX + '\t' + status + '\t' + fullName);
}

function isNoRun(name: string, fullName: string): boolean {
  for (const form of NO_RUN_FORMS) if (name.endsWith(' — ' + form)) return true;
  for (const [suite, prefixes] of NO_RUN_PREFIXES) {
    if (activeSuites !== undefined && !activeSuites.has(suite)) continue;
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
    try {
      body();
    } finally {
      describeNames.pop();
    }
  });
}

export function beforeAll(body: () => void | Promise<void>): void {
  nodeBefore(body);
}

export function afterAll(body: () => void | Promise<void>): void {
  nodeAfter(body);
}

export function beforeEach(body: () => void | Promise<void>): void {
  nodeBeforeEach(body);
}

export function afterEach(body: () => void | Promise<void>): void {
  nodeAfterEach(body);
}

export function it(name: string, body: () => void): void {
  const fullName = describeNames.concat([name]).join(' > ');
  if (isNoRun(name, fullName) && !runSkipped) {
    report('skip', fullName);
    nodeIt(name, {skip: true}, body);
    return;
  }
  nodeIt(name, () => {
    try {
      body();
    } catch (error) {
      report('fail', fullName);
      console.log(RESULT_PREFIX + '-error\t' + String(error instanceof Error ? error.message : error).replaceAll('\n', ' '));
      throw error;
    }
    report('pass', fullName);
  });
}

it.skip = (name: string, body: () => void): void => {
  report('skip', describeNames.concat([name]).join(' > '));
  nodeIt(name, {skip: true}, body);
};

// A test skipped by its condition reports `skip`, as vitest does.
it.skipIf =
  (condition: unknown) =>
  (name: string, body: () => void): void => {
    if (!condition) return it(name, body);
    report('skip', describeNames.concat([name]).join(' > '));
    nodeIt(name, {skip: true}, body);
  };
it.runIf = (condition: unknown) => it.skipIf(!condition);

function formatEachTitle(template: string, row: unknown): string {
  const args = Array.isArray(row) ? row : [row];
  let index = 0;
  return template.replace(/%[sdifoOj]/g, (specifier) => {
    if (index >= args.length) return specifier;
    const value = args[index++];
    if (specifier === '%j' || specifier === '%o' || specifier === '%O') return show(value);
    if (specifier === '%d' || specifier === '%i' || specifier === '%f') return String(Number(value));
    return String(value);
  });
}

it.each =
  <Row extends readonly unknown[]>(rows: readonly Row[]) =>
  (titleTemplate: string, body: (...args: Row) => void): void => {
    for (const row of rows) {
      const title = formatEachTitle(titleTemplate, row);
      it(title, () => {
        if (Array.isArray(row)) (body as unknown as (...args: unknown[]) => void)(...row);
        else (body as unknown as (arg: unknown) => void)(row);
      });
    }
  };

export const test = it;

export function inject(key: string): unknown {
  if (key === 'fixedTuples') return FIXED_TUPLES ? true : undefined;
  return undefined;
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
  __mionAsymmetric: 'objectContaining' | 'arrayContaining' | 'stringContaining' | 'any';
  expected: unknown;
}

function isAsymmetric(value: unknown): value is AsymmetricMatcher {
  return value !== null && typeof value === 'object' && typeof (value as Record<string, unknown>).__mionAsymmetric === 'string';
}

function matchesAsymmetric(actual: unknown, matcher: AsymmetricMatcher): boolean {
  if (matcher.__mionAsymmetric === 'objectContaining') return matchesObject(actual, matcher.expected);
  if (matcher.__mionAsymmetric === 'arrayContaining') {
    if (!Array.isArray(actual) || !Array.isArray(matcher.expected)) return false;
    for (const item of matcher.expected) {
      if (!actual.some((candidate) => isDeepEqual(candidate, item, false))) return false;
    }
    return true;
  }
  if (matcher.__mionAsymmetric === 'stringContaining') {
    return typeof actual === 'string' && actual.includes(String(matcher.expected));
  }
  if (matcher.__mionAsymmetric === 'any') {
    const ctor = matcher.expected;
    const ctorName = typeof ctor === 'function' ? (ctor as {name?: string}).name : undefined;
    if (ctorName === 'String') return typeof actual === 'string' || actual instanceof String;
    if (ctorName === 'Number') return typeof actual === 'number' || actual instanceof Number;
    if (ctorName === 'Boolean') return typeof actual === 'boolean' || actual instanceof Boolean;
    if (ctorName === 'BigInt') return typeof actual === 'bigint';
    if (ctorName === 'Function') return typeof actual === 'function';
    if (ctorName === 'Object') return actual !== null && typeof actual === 'object';
    if (ctorName === 'Array') return Array.isArray(actual);
    if (typeof ctor === 'function') return actual instanceof (ctor as new (...args: unknown[]) => unknown);
    return false;
  }
  return false;
}

function matchesObject(actual: unknown, expected: unknown): boolean {
  if (isAsymmetric(expected)) return matchesAsymmetric(actual, expected);
  if (actual === null || expected === null || typeof actual !== 'object' || typeof expected !== 'object') {
    return isDeepEqual(actual, expected, false);
  }
  if (Array.isArray(expected)) {
    if (!Array.isArray(actual) || actual.length !== expected.length) return false;
    for (let i = 0; i < expected.length; i++) if (!matchesObject(actual[i], expected[i])) return false;
    return true;
  }
  const actualRec = actual as Record<string, unknown>;
  const expectedRec = expected as Record<string, unknown>;
  for (const key of Object.keys(expectedRec)) {
    if (!(key in actualRec)) return false;
    if (!matchesObject(actualRec[key], expectedRec[key])) return false;
  }
  return true;
}

function isDeepEqual(actual: unknown, expected: unknown, strict = false): boolean {
  if (isAsymmetric(expected)) return matchesAsymmetric(actual, expected);
  if (isAsymmetric(actual)) return matchesAsymmetric(expected, actual);
  if (Object.is(actual, expected)) return true;
  if (actual instanceof Date && expected instanceof Date) return Object.is(actual.getTime(), expected.getTime());
  if (actual instanceof Date || expected instanceof Date) return false;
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
  if (
    actual !== null &&
    expected !== null &&
    typeof actual === 'object' &&
    typeof expected === 'object' &&
    !Array.isArray(actual) &&
    !Array.isArray(expected)
  ) {
    const aKeys = Object.keys(actual);
    const bKeys = Object.keys(expected);
    const aRec = actual as Record<string, unknown>;
    const bRec = expected as Record<string, unknown>;
    if (!strict) {
      const aDefined = aKeys.filter((key) => aRec[key] !== undefined);
      const bDefined = bKeys.filter((key) => bRec[key] !== undefined);
      if (aDefined.length !== bDefined.length) return false;
      for (const key of aDefined) {
        if (!Object.prototype.hasOwnProperty.call(bRec, key)) return false;
        if (!isDeepEqual(aRec[key], bRec[key], false)) return false;
      }
      return true;
    }
    if (aKeys.length !== bKeys.length) return false;
    for (const key of aKeys) {
      if (!Object.prototype.hasOwnProperty.call(bRec, key)) return false;
      if (!isDeepEqual(aRec[key], bRec[key], true)) return false;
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

function hasProperty(actual: unknown, keyPath: string | (string | number)[], hasValue: boolean, expectedValue: unknown): boolean {
  const parts = Array.isArray(keyPath) ? keyPath.map(String) : keyPath.split('.');
  let current: unknown = actual;
  for (const part of parts) {
    if (current === null || current === undefined || (typeof current !== 'object' && typeof current !== 'function')) return false;
    const rec = current as Record<string, unknown>;
    if (!(part in rec)) return false;
    current = rec[part];
  }
  return hasValue ? isDeepEqual(current, expectedValue, false) : true;
}

function containsEqual(actual: unknown, expected: unknown): boolean {
  if (!Array.isArray(actual)) return false;
  return actual.some((item) => isDeepEqual(item, expected, false));
}

function isCloseTo(actual: unknown, expected: number, precision = 2): boolean {
  if (typeof actual !== 'number') return false;
  return Math.abs(actual - expected) < Math.pow(10, -precision) / 2;
}

/** The matchers the covered suites use, same meaning as vitest's. */
export interface NativeMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toStrictEqual(expected: unknown): void;
  toMatchObject(expected: Record<string, unknown>): void;
  toThrow(expected?: unknown): void;
  toBeDefined(): void;
  toBeUndefined(): void;
  toBeTruthy(): void;
  toBeFalsy(): void;
  toBeGreaterThan(expected: number | bigint): void;
  toBeGreaterThanOrEqual(expected: number | bigint): void;
  toBeLessThan(expected: number | bigint): void;
  toBeLessThanOrEqual(expected: number | bigint): void;
  toBeCloseTo(expected: number, precision?: number): void;
  toHaveLength(expected: number): void;
  toBeInstanceOf(expected: unknown): void;
  toBeTypeOf(expected: string): void;
  toBeNull(): void;
  toMatch(expected: string | RegExp): void;
  toContain(expected: unknown): void;
  toContainEqual(expected: unknown): void;
  toHaveProperty(keyPath: string | (string | number)[], value?: unknown): void;
  not: NegatedMatchers;
}

export interface NegatedMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toStrictEqual(expected: unknown): void;
  toMatchObject(expected: Record<string, unknown>): void;
  toThrow(expected?: unknown): void;
  toBeDefined(): void;
  toBeUndefined(): void;
  toBeNull(): void;
  toBeTruthy(): void;
  toBeFalsy(): void;
  toBeInstanceOf(expected: unknown): void;
  toBeTypeOf(expected: string): void;
  toHaveLength(expected: number): void;
  toMatch(expected: string | RegExp): void;
  toContain(expected: unknown): void;
  toContainEqual(expected: unknown): void;
  toHaveProperty(keyPath: string | (string | number)[], value?: unknown): void;
  toBeCloseTo(expected: number, precision?: number): void;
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
  return {
    toBe: (expected) => check(Object.is(actual, expected), 'expected ' + show(actual) + ' to be ' + show(expected)),
    toEqual: (expected) =>
      check(isDeepEqual(actual, expected, false), 'expected ' + show(actual) + ' to equal ' + show(expected)),
    toStrictEqual: (expected) =>
      check(isDeepEqual(actual, expected, true), 'expected ' + show(actual) + ' to strictly equal ' + show(expected)),
    toMatchObject: (expected) =>
      check(matchesObject(actual, expected), 'expected ' + show(actual) + ' to match object ' + show(expected)),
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
    toBeCloseTo: (expected, precision) =>
      check(isCloseTo(actual, expected, precision), 'expected ' + show(actual) + ' to be close to ' + show(expected)),
    toHaveLength: (expected) => check(lengthOf(actual) === expected, 'expected length ' + String(expected)),
    toBeInstanceOf: (expected) =>
      check(actual instanceof (expected as new (...args: unknown[]) => unknown), 'expected an instance'),
    toBeTypeOf: (expected) => check(typeof actual === expected, 'expected typeof ' + expected),
    toMatch: (expected) => check(matchesText(actual, expected), 'expected ' + show(actual) + ' to match'),
    toContain: (expected) => check(contains(expected), 'expected ' + show(actual) + ' to contain ' + show(expected)),
    toContainEqual: (expected) =>
      check(containsEqual(actual, expected), 'expected ' + show(actual) + ' to contain equal ' + show(expected)),
    toHaveProperty: (keyPath, value = NO_VALUE) =>
      check(hasProperty(actual, keyPath, value !== NO_VALUE, value), 'expected property ' + show(keyPath)),
    not: {
      toBe: (expected) => check(!Object.is(actual, expected), 'expected a value other than ' + show(expected)),
      toEqual: (expected) => check(!isDeepEqual(actual, expected, false), 'expected values to differ'),
      toStrictEqual: (expected) => check(!isDeepEqual(actual, expected, true), 'expected values to strictly differ'),
      toMatchObject: (expected) => check(!matchesObject(actual, expected), 'expected ' + show(actual) + ' not to match object'),
      toThrow: (expected) => {
        const result = throws(actual);
        check(!result.threw || !errorMatches(result.error, expected), 'expected the function not to throw');
      },
      toBeDefined: () => check(actual === undefined, 'expected undefined, got ' + show(actual)),
      toBeUndefined: () => check(actual !== undefined, 'expected a defined value'),
      toBeNull: () => check(actual !== null, 'expected a non-null value'),
      toBeTruthy: () => check(!actual, 'expected ' + show(actual) + ' not to be truthy'),
      toBeFalsy: () => check(Boolean(actual), 'expected ' + show(actual) + ' not to be falsy'),
      toBeInstanceOf: (expected) =>
        check(!(actual instanceof (expected as new (...args: unknown[]) => unknown)), 'expected not to be an instance'),
      toBeTypeOf: (expected) => check(typeof actual !== expected, 'expected typeof not to be ' + expected),
      toHaveLength: (expected) => check(lengthOf(actual) !== expected, 'expected length not to be ' + String(expected)),
      toMatch: (expected) => check(!matchesText(actual, expected), 'expected ' + show(actual) + ' not to match'),
      toContain: (expected) => check(!contains(expected), 'expected ' + show(actual) + ' not to contain ' + show(expected)),
      toContainEqual: (expected) =>
        check(!containsEqual(actual, expected), 'expected ' + show(actual) + ' not to contain equal ' + show(expected)),
      toHaveProperty: (keyPath, value = NO_VALUE) =>
        check(!hasProperty(actual, keyPath, value !== NO_VALUE, value), 'expected not to have property ' + show(keyPath)),
      toBeCloseTo: (expected, precision) =>
        check(!isCloseTo(actual, expected, precision), 'expected ' + show(actual) + ' not to be close to ' + show(expected)),
    },
  };
}

expect.unreachable = (message?: string): never => {
  throw new assert.AssertionError({message: message ?? 'expected code to be unreachable'});
};
expect.objectContaining = (expected: Record<string, unknown>): AsymmetricMatcher => ({
  __mionAsymmetric: 'objectContaining',
  expected,
});
expect.arrayContaining = (expected: unknown[]): AsymmetricMatcher => ({
  __mionAsymmetric: 'arrayContaining',
  expected,
});
expect.stringContaining = (expected: string): AsymmetricMatcher => ({
  __mionAsymmetric: 'stringContaining',
  expected,
});
expect.any = (expected: unknown): AsymmetricMatcher => ({
  __mionAsymmetric: 'any',
  expected,
});

function lengthOf(actual: unknown): number {
  if (typeof actual === 'string') return actual.length;
  if (Array.isArray(actual)) return actual.length;
  return (actual as {length: number}).length;
}

function matchesText(actual: unknown, expected: string | RegExp): boolean {
  const text = String(actual);
  return typeof expected === 'string' ? text.includes(expected) : expected.test(text);
}
