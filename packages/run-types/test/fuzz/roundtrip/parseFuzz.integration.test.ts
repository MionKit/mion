// Property fuzz test: compares generated `parse` (clone, mutate, compact) and `jsonParse` against the
// reference oracle (`restoreFromJson` + `validate`) across generated types and valid + hostile wire inputs.

import {describe, expect, it} from 'vitest';
import {isDeepStrictEqual} from 'node:util';
import {
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  isParseValidationError,
  PARSE_VALIDATION_ERROR_PREFIX,
} from '@mionjs/run-types';
import {MARKER_PACKAGE_OVERLAY, evalEntryModules, instantiateRunTypes} from '../../../../devtools/test/helpers/inline.ts';
import {Severity} from '../../../../devtools/src/core/protocol.ts';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';
import {withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {renderCrashes} from '../core/crashGuard.ts';
import {genType, renderGenerated, describeType, isRecursive, DATA_GEN_OPTIONS, type GeneratedType} from '../core/typeGen.ts';
import {genValidValue, valueOracleSafe} from '../value/shapeValue.ts';
import {isValidTypeScript} from '../type/tsValidate.ts';
import {openClient, hasBinary, SRC_OVERLAY} from '../type/typeFuzzHarness.ts';
import {classifyByTag} from './roundtripHarness.ts';
import {snapshot} from './roundtripOracle.ts';

type ParseOutcome = {kind: 'ok'; value: unknown} | {kind: 'validation'} | {kind: 'throw'; ctor: unknown; message: string};

interface ParseViolation {
  strategy: string;
  target: string;
  seed: number;
  message: string;
  input: string;
}

function runOutcome(fn: (v: unknown) => unknown, input: unknown): ParseOutcome {
  try {
    return {kind: 'ok', value: fn(input)};
  } catch (err) {
    if (isParseValidationError(err)) return {kind: 'validation'};
    if (err instanceof Error) return {kind: 'throw', ctor: err.constructor, message: err.message};
    return {kind: 'throw', ctor: typeof err, message: String(err)};
  }
}

export function checkParseMatchesReference(
  parseFn: (v: unknown) => unknown,
  restoreFn: (v: unknown) => unknown,
  validateFn: (v: unknown) => boolean,
  input: unknown,
  allowMutation: boolean
): string | null {
  const inputCopy = deepCloneForRoundTrip(input);
  const actual = runOutcome(parseFn, inputCopy);
  if (!allowMutation && !isDeepStrictEqual(inputCopy, input)) {
    return 'parse mutated input under clone strategy';
  }
  const expected = runOutcome((raw) => {
    const restored = restoreFn(deepCloneForRoundTrip(raw));
    if (!validateFn(restored)) throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
    return restored;
  }, input);

  if (actual.kind !== expected.kind) {
    return `outcome mismatch: parse=${actual.kind}${actual.kind === 'throw' ? `(${actual.message})` : ''}, ref=${expected.kind}${expected.kind === 'throw' ? `(${expected.message})` : ''}`;
  }
  if (actual.kind === 'ok' && expected.kind === 'ok') {
    if (!isDeepStrictEqual(actual.value, expected.value)) {
      return `value mismatch: parse=${snapshot(actual.value)} vs ref=${snapshot(expected.value)}`;
    }
  } else if (actual.kind === 'throw' && expected.kind === 'throw') {
    if (actual.ctor !== expected.ctor || actual.message !== expected.message) {
      return `throw mismatch: parse=${actual.message} vs ref=${expected.message}`;
    }
  }
  return null;
}

function renderParseFixture(gen: GeneratedType): string {
  const {decls, rootExpr} = renderGenerated(gen);
  return `import {
  createValidateFn,
  createJsonEncoderFn,
  createRestoreFromJsonFn,
  createParseFn,
  createJsonParseFn,
} from '@mionjs/run-types';
${decls}
type T = ${rootExpr};
createValidateFn<T>();
createJsonEncoderFn<T>(undefined, {strategy: 'clone'});
createJsonEncoderFn<T>(undefined, {strategy: 'compact'});
createRestoreFromJsonFn<T>(undefined, {strategy: 'clone'});
createRestoreFromJsonFn<T>(undefined, {strategy: 'mutate'});
createRestoreFromJsonFn<T>(undefined, {strategy: 'compact'});
createParseFn<T>(undefined, {strategy: 'clone'});
createParseFn<T>(undefined, {strategy: 'mutate'});
createParseFn<T>(undefined, {strategy: 'compact'});
createJsonParseFn<T>(undefined, {strategy: 'clone'});
`;
}

const HOSTILE_INPUTS: readonly unknown[] = [null, 42, 'not-a-valid-wire', true, [], {}, {__extra: 1}, [99, 'bad']];

describe('fuzz / parse oracle negative controls', () => {
  it('detects value mismatch, missing validation error, wrong decode throw, and input mutation', () => {
    const idRestore = (v: unknown) => v;
    const isNum = (v: unknown) => typeof v === 'number';
    expect(checkParseMatchesReference((v) => v, idRestore, isNum, 5, false)).toBeNull();
    expect(checkParseMatchesReference((v) => (v as number) + 1, idRestore, isNum, 5, false)).toMatch(/value mismatch/);
    expect(checkParseMatchesReference((v) => v, idRestore, isNum, 'bad', false)).toMatch(/outcome mismatch/);
    expect(
      checkParseMatchesReference(
        (v) => {
          (v as {a: number}).a = 2;
          return v;
        },
        idRestore,
        () => true,
        {a: 1},
        false
      )
    ).toMatch(/mutated input/);
  });
});

describe('fuzz / parse property test — parse(raw) matches referenceParse(raw)', () => {
  const register = hasBinary() ? it : it.skip;

  register(
    'matches referenceParse across generated types and random wire inputs',
    async () => {
      const client = openClient('both', false);
      const violations: ParseViolation[] = [];
      let checked = 0;
      let skipped = 0;
      const ITERATIONS = 60;
      try {
        const loop = await runFuzzLoop<ParseViolation>(
          {seed: entrySeed('parse'), defaultSeed: 0x9a45e, rounds: ITERATIONS},
          (round) =>
            round.run('parse', round.round, async (iterSeed) => {
              const gen = withSeededRandom(iterSeed, () => genType(DATA_GEN_OPTIONS));
              if (isRecursive(gen)) {
                skipped++;
                return;
              }
              const source = renderParseFixture(gen);
              const title = describeType(gen);
              await client.setSources({...SRC_OVERLAY, ...MARKER_PACKAGE_OVERLAY, 'g.ts': source});
              const resp = await client.scanFiles(['g.ts'], {includeEntryModules: true});
              const errors = (resp.diagnostics ?? []).filter((d) => d.severity === Severity.Error);
              if (errors.length > 0) {
                skipped++;
                return;
              }
              let tuples: Record<string, readonly unknown[]>;
              try {
                tuples = evalEntryModules(resp.entryModules ?? {});
                instantiateRunTypes(tuples);
              } catch {
                skipped++;
                return;
              }
              const byTag = classifyByTag(
                (resp.sites ?? []).filter((s) => s.fnId),
                tuples
              );
              if (!byTag.val || !byTag.jeCL || !byTag.rjs || !byTag.prs || !byTag.jpCL) {
                skipped++;
                return;
              }
              const wire = <R>(fn: () => R): R | undefined => {
                try {
                  return fn();
                } catch {
                  return undefined;
                }
              };
              const validate = wire(() => createValidateFn(undefined, undefined, byTag.val as never) as (v: unknown) => boolean);
              const encodeClone = wire(
                () => createJsonEncoderFn(undefined, undefined, byTag.jeCL as never) as (v: unknown) => string | undefined
              );
              const encodeCompact = byTag.jeCO
                ? wire(() => createJsonEncoderFn(undefined, undefined, byTag.jeCO as never) as (v: unknown) => string | undefined)
                : undefined;
              const restoreClone = wire(
                () => createRestoreFromJsonFn(undefined, undefined, byTag.rjs as never) as (v: unknown) => unknown
              );
              const restoreMutate = byTag.rj
                ? wire(() => createRestoreFromJsonFn(undefined, undefined, byTag.rj as never) as (v: unknown) => unknown)
                : undefined;
              const restoreCompact = byTag.cjr
                ? wire(() => createRestoreFromJsonFn(undefined, undefined, byTag.cjr as never) as (v: unknown) => unknown)
                : undefined;
              const parseClone = wire(() => createParseFn(undefined, undefined, byTag.prs as never) as (v: unknown) => unknown);
              const parseMutate = byTag.prm
                ? wire(() => createParseFn(undefined, undefined, byTag.prm as never) as (v: unknown) => unknown)
                : undefined;
              const parseCompact = byTag.prc
                ? wire(() => createParseFn(undefined, undefined, byTag.prc as never) as (v: unknown) => unknown)
                : undefined;
              const jsonParseClone = wire(
                () => createJsonParseFn(undefined, undefined, byTag.jpCL as never) as (s: string) => unknown
              );
              if (!validate || !encodeClone || !restoreClone || !parseClone || !jsonParseClone) {
                skipped++;
                return;
              }

              const validInputs: unknown[] = [];
              const compactValidInputs: unknown[] = [];
              if (valueOracleSafe(gen)) {
                try {
                  const sample = withSeededRandom(iterSeed ^ 0x55aa, () => genValidValue(gen));
                  if (sample !== undefined) {
                    const wireStr = encodeClone(deepCloneForRoundTrip(sample));
                    if (wireStr !== undefined) validInputs.push(JSON.parse(wireStr));
                    if (encodeCompact) {
                      const compactStr = encodeCompact(deepCloneForRoundTrip(sample));
                      if (compactStr !== undefined) compactValidInputs.push(JSON.parse(compactStr));
                    }
                  }
                } catch {
                  /* non-encodable sample */
                }
              }

              const before = violations.length;
              // On valid wire inputs, every strategy (clone, mutate, compact) and jsonParse must match referenceParse 1:1.
              for (const raw of validInputs) {
                const msg = checkParseMatchesReference(parseClone, restoreClone, validate, raw, false);
                if (msg) violations.push({strategy: 'clone', target: title, seed: iterSeed, message: msg, input: snapshot(raw)});
                if (parseMutate && restoreMutate) {
                  const mutMsg = checkParseMatchesReference(parseMutate, restoreMutate, validate, raw, true);
                  if (mutMsg)
                    violations.push({strategy: 'mutate', target: title, seed: iterSeed, message: mutMsg, input: snapshot(raw)});
                }
              }
              if (parseCompact && restoreCompact) {
                for (const raw of compactValidInputs) {
                  const cmpMsg = checkParseMatchesReference(parseCompact, restoreCompact, validate, raw, false);
                  if (cmpMsg)
                    violations.push({strategy: 'compact', target: title, seed: iterSeed, message: cmpMsg, input: snapshot(raw)});
                }
              }

              // On hostile wire inputs: clone and jsonParse match referenceParse (fail-fast validation before a later
              // property's decode throw is expected); mutate and compact never accept anything that fails validate.
              for (const raw of [...validInputs, ...HOSTILE_INPUTS]) {
                const msg = checkParseMatchesReference(parseClone, restoreClone, validate, raw, false);
                if (msg && !msg.startsWith('outcome mismatch: parse=validation, ref=throw(')) {
                  violations.push({strategy: 'clone', target: title, seed: iterSeed, message: msg, input: snapshot(raw)});
                }

                const jsonStr = JSON.stringify(raw);
                const fromJson = runOutcome((s) => jsonParseClone(s as string), jsonStr);
                const fromVal = runOutcome(parseClone, deepCloneForRoundTrip(raw));
                if (
                  fromJson.kind !== fromVal.kind ||
                  (fromJson.kind === 'ok' && fromVal.kind === 'ok' && !isDeepStrictEqual(fromJson.value, fromVal.value))
                ) {
                  violations.push({
                    strategy: 'jsonParse',
                    target: title,
                    seed: iterSeed,
                    message: `jsonParse diverged from parse: ${fromJson.kind} vs ${fromVal.kind}`,
                    input: jsonStr,
                  });
                }

                if (parseMutate && restoreMutate) {
                  const actual = runOutcome(parseMutate, deepCloneForRoundTrip(raw));
                  if (actual.kind === 'ok' && !validate(actual.value)) {
                    violations.push({
                      strategy: 'mutate',
                      target: title,
                      seed: iterSeed,
                      message: 'parseMutate accepted a value that failed validate',
                      input: snapshot(raw),
                    });
                  }
                }
              }
              if (parseCompact) {
                for (const raw of HOSTILE_INPUTS) {
                  const actual = runOutcome(parseCompact, deepCloneForRoundTrip(raw));
                  if (actual.kind === 'ok' && !validate(actual.value)) {
                    violations.push({
                      strategy: 'compact',
                      target: title,
                      seed: iterSeed,
                      message: 'parseCompact accepted a value that failed validate',
                      input: snapshot(raw),
                    });
                  }
                }
              }

              if (violations.length > before && !isValidTypeScript(gen)) {
                violations.length = before;
                skipped++;
                return;
              }
              checked++;
            })
        );

        if (violations.length > 0 || loop.crashes.length > 0) {
          const summary = violations
            .slice(0, 20)
            .map((v) => `  [${v.strategy}] ${v.target} (seed=0x${v.seed.toString(16)}): ${v.message} | input=${v.input}`)
            .join('\n');
          throw new Error(
            `${violations.length} parse oracle violation(s) + ${loop.crashes.length} crash(es) over ${loop.runs} types ` +
              `(${checked} checked, ${skipped} skipped):\n${summary}` +
              (loop.crashes.length > 0 ? `\n${renderCrashes(loop.crashes)}` : '')
          );
        }
        expect(loop.runs).toBe(ITERATIONS);
        expect(checked).toBeGreaterThan(0);
      } finally {
        client.close();
      }
    },
    180_000
  );
});
