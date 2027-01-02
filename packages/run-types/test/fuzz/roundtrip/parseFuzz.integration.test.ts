// Fuzzes parse (clone/mutate/compact) and jsonParse against restoreFromJson + the rewrite + validate + the `undefined` rule.

import {describe, expect, it} from 'vitest';
import {isDeepStrictEqual} from 'node:util';
import {
  createJsonEncoderFn,
  createJsonParseFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  PARSE_VALIDATION_ERROR_PREFIX,
} from '@mionjs/run-types';
import {MARKER_PACKAGE_OVERLAY, evalEntryModules, instantiateRunTypes} from '../../../../devtools/test/helpers/inline.ts';
import {Severity} from '../../../../devtools/src/core/protocol.ts';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';
import {runParse} from '../../suites/parse/oracle.ts';
import {withSeededRandom} from '../core/seededRng.ts';
import {runFuzzLoop} from '../core/runLoop.ts';
import {entrySeed} from '../core/fuzzPolicy.ts';
import {renderCrashes} from '../core/crashGuard.ts';
import {
  genType,
  renderGenerated,
  describeType,
  isRecursive,
  DATA_GEN_OPTIONS,
  type GenOptions,
  type GeneratedType,
} from '../core/typeGen.ts';
import {genValidValue, valueOracleSafe} from '../value/shapeValue.ts';
import {isValidTypeScript} from '../type/tsValidate.ts';
import {openClient, hasBinary} from '../type/typeFuzzHarness.ts';
import {getRTFunction} from '@mionjs/run-types/runtime';
import {REWRITE_DECL} from '../core/fnSites.ts';
import {classifyByTag} from './roundtripHarness.ts';
import {snapshot} from './roundtripOracle.ts';
import {plantAtUndefined, undefinedWireHolds} from './undefinedWire.ts';

interface ParseViolation {
  strategy: 'clone' | 'mutate' | 'compact' | 'jsonParse';
  target: string;
  seed: number;
  message: string;
  input: string;
}

function checkParseMatchesReference(
  parseFn: (v: unknown) => unknown,
  restoreFn: (v: unknown) => unknown,
  rewriteFn: (v: unknown) => unknown,
  validateFn: (v: unknown) => boolean,
  input: unknown,
  allowMutation: boolean,
  encodeFn: (v: unknown) => string | undefined,
  /** The valid value `input` is planted from: a restore may leave out a declared key it reads as `undefined`. **/
  sample?: {value: unknown}
): string | null {
  const inputCopy = deepCloneForRoundTrip(input);
  const actual = runParse(parseFn, inputCopy);
  if (!allowMutation && !isDeepStrictEqual(inputCopy, input)) {
    return 'parse mutated input under clone strategy';
  }
  const expected = runParse((raw) => {
    const restored = rewriteFn(restoreFn(deepCloneForRoundTrip(raw)));
    if (!validateFn(restored)) throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
    const json = encodeFn(deepCloneForRoundTrip(restored));
    const encoded = json === undefined ? undefined : JSON.parse(json);
    const read = sample ? [restored, sample.value] : [restored];
    if (!read.every((value) => undefinedWireHolds(raw, encoded, value))) throw new Error(PARSE_VALIDATION_ERROR_PREFIX);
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
${REWRITE_DECL}
${decls}
type T = ${rootExpr};
rewriteFn<T>();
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

/** The rounds take turns. In the second, half the formats drawn rewrite their value. **/
const GEN_TURNS: readonly GenOptions[] = [
  DATA_GEN_OPTIONS,
  {...DATA_GEN_OPTIONS, formatLeafPool: ['mixedCase', 'email']},
  {...DATA_GEN_OPTIONS, sharedKeyUnions: true},
];

const HOSTILE_INPUTS: readonly unknown[] = [null, 42, 'not-a-valid-wire', true, [], {}, {__extra: 1}, [99, 'bad']];
/** A member can have every key optional: TypeScript refuses `{__extra: 1}` and so does parse, but the reference drops the key first. **/
const ALL_OPTIONAL_HOSTILE_INPUTS = HOSTILE_INPUTS.filter((raw) => !Object.keys(raw ?? {}).includes('__extra'));

describe('fuzz / parse oracle negative controls', () => {
  it('detects value mismatch, missing validation error, wrong decode throw, and input mutation', () => {
    const idRestore = (v: unknown) => v;
    const isNum = (v: unknown) => typeof v === 'number';
    const toJson = (v: unknown) => JSON.stringify(v);
    expect(checkParseMatchesReference((v) => v, idRestore, idRestore, isNum, 5, false, toJson)).toBeNull();
    expect(checkParseMatchesReference((v) => (v as number) + 1, idRestore, idRestore, isNum, 5, false, toJson)).toMatch(
      /value mismatch/
    );
    expect(checkParseMatchesReference((v) => v, idRestore, idRestore, isNum, 'bad', false, toJson)).toMatch(/outcome mismatch/);
    expect(
      checkParseMatchesReference(
        (v) => {
          (v as {a: number}).a = 2;
          return v;
        },
        idRestore,
        idRestore,
        () => true,
        {a: 1},
        false,
        toJson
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
              const options = GEN_TURNS[round.round % GEN_TURNS.length];
              const hostileInputs = options.sharedKeyUnions ? ALL_OPTIONAL_HOSTILE_INPUTS : HOSTILE_INPUTS;
              const gen = withSeededRandom(iterSeed, () => genType(options));
              if (isRecursive(gen)) {
                skipped++;
                return;
              }
              const source = renderParseFixture(gen);
              const title = describeType(gen);
              await client.setSources({...MARKER_PACKAGE_OVERLAY, 'g.ts': source});
              const resp = await client.scanFiles(['g.ts'], {includeEntryModules: true});
              const errors = (resp.diagnostics ?? []).filter((diag) => diag.severity === Severity.Error);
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
                (resp.sites ?? []).filter((site) => site.fnId),
                tuples
              );
              if (!byTag.val || !byTag.jeCL || !byTag.rjs || !byTag.fmt || !byTag.prs || !byTag.jpCL) {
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
              const rewrite = wire(() => getRTFunction<'formatTransform'>(byTag.fmt));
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
                () => createJsonParseFn(undefined, undefined, byTag.jpCL as never) as (json: string) => unknown
              );
              if (!validate || !rewrite || !encodeClone || !restoreClone || !parseClone || !jsonParseClone) {
                skipped++;
                return;
              }

              const validInputs: unknown[] = [];
              const compactValidInputs: unknown[] = [];
              const planted = new Map<unknown, {value: unknown}>();
              if (valueOracleSafe(gen)) {
                try {
                  const sample = withSeededRandom(iterSeed ^ 0x55aa, () => genValidValue(gen)).value;
                  if (sample !== undefined) {
                    const wireStr = encodeClone(deepCloneForRoundTrip(sample));
                    if (wireStr !== undefined) {
                      validInputs.push(JSON.parse(wireStr));
                      for (const wrong of plantAtUndefined(JSON.parse(wireStr), sample)) planted.set(wrong, {value: sample});
                    }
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
              for (const raw of validInputs) {
                const msg = checkParseMatchesReference(parseClone, restoreClone, rewrite, validate, raw, false, encodeClone);
                if (msg) violations.push({strategy: 'clone', target: title, seed: iterSeed, message: msg, input: snapshot(raw)});
                if (parseMutate && restoreMutate) {
                  const mutMsg = checkParseMatchesReference(
                    parseMutate,
                    restoreMutate,
                    rewrite,
                    validate,
                    raw,
                    true,
                    encodeClone
                  );
                  if (mutMsg)
                    violations.push({strategy: 'mutate', target: title, seed: iterSeed, message: mutMsg, input: snapshot(raw)});
                }
              }
              if (parseCompact && restoreCompact && encodeCompact) {
                for (const raw of compactValidInputs) {
                  const cmpMsg = checkParseMatchesReference(
                    parseCompact,
                    restoreCompact,
                    rewrite,
                    validate,
                    raw,
                    false,
                    encodeCompact
                  );
                  if (cmpMsg)
                    violations.push({strategy: 'compact', target: title, seed: iterSeed, message: cmpMsg, input: snapshot(raw)});
                }
              }

              // Fail-fast validation before a later property's decode throw is expected.
              for (const raw of [...validInputs, ...planted.keys(), ...hostileInputs]) {
                const msg = checkParseMatchesReference(
                  parseClone,
                  restoreClone,
                  rewrite,
                  validate,
                  raw,
                  false,
                  encodeClone,
                  planted.get(raw)
                );
                if (msg && !msg.startsWith('outcome mismatch: parse=validation, ref=throw(')) {
                  violations.push({strategy: 'clone', target: title, seed: iterSeed, message: msg, input: snapshot(raw)});
                }

                const jsonStr = JSON.stringify(raw);
                const fromJson = runParse((json) => jsonParseClone(json as string), jsonStr);
                const fromVal = runParse(parseClone, deepCloneForRoundTrip(raw));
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
                  const actual = runParse(parseMutate, deepCloneForRoundTrip(raw));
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
                  const actual = runParse(parseCompact, deepCloneForRoundTrip(raw));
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
