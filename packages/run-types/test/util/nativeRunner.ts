// Stands in for vitest when `pnpm miondevx core scriptc-suites` builds a suite as a scriptc binary: vitest cannot
// run inside the binary, node:test and node:assert can. Each test prints one `@@scriptc-test` line the lane reads.
import {describe as nodeDescribe, it as nodeIt} from 'node:test';
import assert from 'node:assert';

// Filled in by the lane in its copy of this file: the test-name endings and the test-name starts flagged `no-run`.
const NO_RUN_FORMS: string[] = [];
const NO_RUN_PREFIXES: string[] = [];

const RESULT_PREFIX = '@@scriptc-test';
const runSkipped = process.argv.includes('--run-skipped');
const describeNames: string[] = [];

function report(status: 'pass' | 'fail' | 'skip', fullName: string): void {
  console.log(RESULT_PREFIX + '\t' + status + '\t' + fullName);
}

function isNoRun(name: string): boolean {
  for (const form of NO_RUN_FORMS) if (name.endsWith(' — ' + form)) return true;
  for (const prefix of NO_RUN_PREFIXES) if (name.startsWith(prefix)) return true;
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
  if (isNoRun(name) && !runSkipped) {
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

function isDeepEqual(actual: unknown, expected: unknown): boolean {
  try {
    assert.deepStrictEqual(actual, expected);
    return true;
  } catch {
    return false;
  }
}

/** The matchers the covered suites use, same meaning as vitest's. */
export interface NativeMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toThrow(expected?: unknown): void;
  toBeDefined(): void;
  toBeUndefined(): void;
  toBeGreaterThan(expected: number | bigint): void;
  toBeGreaterThanOrEqual(expected: number | bigint): void;
  toBeLessThan(expected: number | bigint): void;
  toBeLessThanOrEqual(expected: number | bigint): void;
  toHaveLength(expected: number): void;
  toBeInstanceOf(expected: unknown): void;
  toBeTypeOf(expected: string): void;
  toBeNull(): void;
  toMatch(expected: string | RegExp): void;
  toContain(expected: unknown): void;
  not: NegatedMatchers;
}

export interface NegatedMatchers {
  toBe(expected: unknown): void;
  toEqual(expected: unknown): void;
  toThrow(expected?: unknown): void;
  toMatch(expected: string | RegExp): void;
}

export function expect(actual: unknown, message?: string): NativeMatchers {
  const check = (pass: boolean, detail: string): void => {
    if (!pass) throw new assert.AssertionError({message: withMessage(message, detail)});
  };
  // Each compare reads `actual` as a number only when called: the binary checks a cast, and `actual` is often no number.
  const compare = (expected: number | bigint, pass: () => boolean, word: string): void =>
    check(pass(), 'expected ' + show(actual) + ' to be ' + word + ' ' + show(expected));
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
    toHaveLength: (expected) => check((actual as {length: number}).length === expected, 'expected length ' + String(expected)),
    toBeInstanceOf: (expected) =>
      check(actual instanceof (expected as new (...args: unknown[]) => unknown), 'expected an instance'),
    toBeTypeOf: (expected) => check(typeof actual === expected, 'expected typeof ' + expected),
    toMatch: (expected) => check(matchesText(actual, expected), 'expected ' + show(actual) + ' to match'),
    toContain: (expected) =>
      check(
        typeof actual === 'string' ? actual.includes(expected as string) : (actual as unknown[]).includes(expected),
        'expected ' + show(actual) + ' to contain ' + show(expected)
      ),
    not: {
      toBe: (expected) => check(!Object.is(actual, expected), 'expected a value other than ' + show(expected)),
      toEqual: (expected) => check(!isDeepEqual(actual, expected), 'expected values to differ'),
      toThrow: (expected) => {
        const result = throws(actual);
        check(!result.threw || !errorMatches(result.error, expected), 'expected the function not to throw');
      },
      toMatch: (expected) => check(!matchesText(actual, expected), 'expected ' + show(actual) + ' not to match'),
    },
  };
}

expect.unreachable = (message?: string): never => {
  throw new assert.AssertionError({message: message ?? 'expected code to be unreachable'});
};

function matchesText(actual: unknown, expected: string | RegExp): boolean {
  const text = String(actual);
  return typeof expected === 'string' ? text.includes(expected) : expected.test(text);
}
