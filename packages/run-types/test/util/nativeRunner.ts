// Stands in for vitest when `pnpm miondevx core scriptc-suites` builds a suite as a scriptc binary: vitest cannot
// run inside the binary, node:test and node:assert can. Each test prints one `@@scriptc-test` line the lane reads.
import {describe as nodeDescribe, it as nodeIt} from 'node:test';
import assert from 'node:assert';

// Filled in by the lane in its copy of this file: the test-name endings and per-suite test-name prefixes flagged `no-run`.
const NO_RUN_FORMS: string[] = [];
const NO_RUN_PREFIXES: [string, string[]][] = [];

const RESULT_PREFIX = '@@scriptc-test';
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

// A test skipped by its condition reports `skip`, as vitest does.
it.skipIf =
  (condition: unknown) =>
  (name: string, body: () => void): void => {
    if (!condition) return it(name, body);
    report('skip', describeNames.concat([name]).join(' > '));
    nodeIt(name, {skip: true}, body);
  };
it.runIf = (condition: unknown) => it.skipIf(!condition);

export function inject(_key: string): unknown {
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

interface ArrayContainingMatcher {
  __mionArrayContaining: unknown[];
}

function isArrayContaining(value: unknown): value is ArrayContainingMatcher {
  return value !== null && typeof value === 'object' && Array.isArray((value as Record<string, unknown>).__mionArrayContaining);
}

function matchesArrayContaining(actual: unknown, expected: unknown[]): boolean {
  if (!Array.isArray(actual)) return false;
  for (const item of expected) {
    if (!actual.some((candidate) => isDeepEqual(candidate, item))) return false;
  }
  return true;
}

function isDeepEqual(actual: unknown, expected: unknown): boolean {
  if (isArrayContaining(expected)) return matchesArrayContaining(actual, expected.__mionArrayContaining);
  if (isArrayContaining(actual)) return matchesArrayContaining(expected, actual.__mionArrayContaining);
  if (Object.is(actual, expected)) return true;
  if (actual instanceof Date && expected instanceof Date) return Object.is(actual.getTime(), expected.getTime());
  if (actual instanceof Date || expected instanceof Date) return false;
  if (Array.isArray(actual) && Array.isArray(expected)) {
    if (actual.length !== expected.length) return false;
    for (let i = 0; i < actual.length; i++) if (!isDeepEqual(actual[i], expected[i])) return false;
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
        if (!matched[i] && isDeepEqual(k, expectedEntries[i][0]) && isDeepEqual(v, expectedEntries[i][1])) {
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
        if (!matched[i] && isDeepEqual(v, expectedValues[i])) {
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
    const aRec = actual as Record<string, unknown>;
    const bRec = expected as Record<string, unknown>;
    const aDefined = Object.keys(actual).filter((key) => aRec[key] !== undefined);
    const bDefined = Object.keys(expected).filter((key) => bRec[key] !== undefined);
    if (aDefined.length !== bDefined.length) return false;
    for (const key of aDefined) {
      if (!Object.prototype.hasOwnProperty.call(bRec, key)) return false;
      if (!isDeepEqual(aRec[key], bRec[key])) return false;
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

export interface NegatedMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toThrow(expected?: unknown): void;
  toMatch(expected: string | RegExp): void;
  toBeDefined(): void;
  toBeUndefined(): void;
  toBeNull(): void;
}

/** The matchers the covered suites use, same meaning as vitest's. */
export interface NativeMatchers extends NegatedMatchers {
  toBeGreaterThan(expected: number | bigint): void;
  toBeGreaterThanOrEqual(expected: number | bigint): void;
  toBeLessThan(expected: number | bigint): void;
  toBeLessThanOrEqual(expected: number | bigint): void;
  toHaveLength(expected: number): void;
  toBeInstanceOf(expected: unknown): void;
  toBeTypeOf(expected: string): void;
  toContain(expected: unknown): void;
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
  return {
    toBe: (expected) => check(Object.is(actual, expected), 'expected ' + show(actual) + ' to be ' + show(expected)),
    toEqual: (expected) => check(isDeepEqual(actual, expected), 'expected ' + show(actual) + ' to equal ' + show(expected)),
    toThrow: (expected) => {
      const result = throws(actual);
      check(result.threw, 'expected the function to throw');
      check(errorMatches(result.error, expected), 'the thrown error ' + show(String(result.error)) + ' does not match');
    },
    toBeDefined: () => check(actual !== undefined, 'expected a defined value'),
    toBeUndefined: () => check(actual === undefined, 'expected undefined, got ' + show(actual)),
    toBeNull: () => check(actual === null, 'expected null, got ' + show(actual)),
    toBeGreaterThan: (expected) => compare(expected, () => (actual as number | bigint) > expected, 'greater than'),
    toBeGreaterThanOrEqual: (expected) => compare(expected, () => (actual as number | bigint) >= expected, 'at least'),
    toBeLessThan: (expected) => compare(expected, () => (actual as number | bigint) < expected, 'less than'),
    toBeLessThanOrEqual: (expected) => compare(expected, () => (actual as number | bigint) <= expected, 'at most'),
    toHaveLength: (expected) => check(lengthOf(actual) === expected, 'expected length ' + String(expected)),
    toBeInstanceOf: (expected) =>
      check(actual instanceof (expected as new (...args: unknown[]) => unknown), 'expected an instance'),
    toBeTypeOf: (expected) => check(typeof actual === expected, 'expected typeof ' + expected),
    toMatch: (expected) => check(matchesText(actual, expected), 'expected ' + show(actual) + ' to match'),
    toContain: (expected) => check(contains(expected), 'expected ' + show(actual) + ' to contain ' + show(expected)),
    not: {
      toBe: (expected) => check(!Object.is(actual, expected), 'expected a value other than ' + show(expected)),
      toEqual: (expected) => check(!isDeepEqual(actual, expected), 'expected values to differ'),
      toThrow: (expected) => {
        const result = throws(actual);
        check(!result.threw || !errorMatches(result.error, expected), 'expected the function not to throw');
      },
      toMatch: (expected) => check(!matchesText(actual, expected), 'expected ' + show(actual) + ' not to match'),
      toBeDefined: () => check(actual === undefined, 'expected undefined, got ' + show(actual)),
      toBeUndefined: () => check(actual !== undefined, 'expected a defined value'),
      toBeNull: () => check(actual !== null, 'expected a non-null value'),
    },
  };
}

expect.unreachable = (message?: string): never => {
  throw new assert.AssertionError({message: message ?? 'expected code to be unreachable'});
};
expect.arrayContaining = (expected: unknown[]): ArrayContainingMatcher => ({__mionArrayContaining: expected});

function lengthOf(actual: unknown): number {
  if (typeof actual === 'string') return actual.length;
  if (Array.isArray(actual)) return actual.length;
  return (actual as {length: number}).length;
}

function matchesText(actual: unknown, expected: string | RegExp): boolean {
  const text = String(actual);
  return typeof expected === 'string' ? text.includes(expected) : expected.test(text);
}
