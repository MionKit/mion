// sechttp: hostile requests through the mion router in process, plus raw HTTP
// against the node adapter. Every response must be a well-formed envelope, never
// a 5xx, never carry engine text, and the router must keep answering.

import {describe, it, expect} from 'vitest';
import {createServer, type AddressInfo, type Socket} from 'net';
import {PARSER_STRATEGIES} from '@mionjs/core';
import {
  runHttpFuzz,
  runHttpFuzzBudgeted,
  runSocketAttacks,
  renderHttpViolations,
  rawSocketRequest,
  checkSocketAnswer,
  runGateFuzz,
  checkGate,
  runTupleWireFuzz,
  checkTuple,
  TUPLE_ATTACK_NAMES,
  runParseParityFuzz,
  checkParseParity,
  PARSE_PARITY_ATTACK_NAMES,
} from './httpFuzzRunner.ts';
import {budgetTestTimeout, laneBudget, pathologyReport} from '../../../../run-types/test/fuzz/core/soakBudget.ts';
import {entrySeed} from '../../../../run-types/test/fuzz/core/fuzzPolicy.ts';
import {renderCrashes} from '../../../../run-types/test/fuzz/core/crashGuard.ts';

describe('fuzz / security / http — hostile requests never crash, hang, leak or 5xx', () => {
  it('finds no oracle violations across a batch of attacks in process', async () => {
    // Each family is a 1 in 9 draw at worst: 60 attacks miss one in 1 run of 200, 300 never do.
    const iterations = 300;
    const report = await runHttpFuzz({seed: entrySeed('sechttp'), iterations});
    if (report.violations.length > 0 || report.crashes.length > 0) {
      throw new Error(
        `${report.violations.length} oracle violation(s) + ${report.crashes.length} crash(es) over ${report.runs} attacks ` +
          `(statuses ${JSON.stringify(report.statuses)}):\n` +
          renderHttpViolations(report.violations) +
          (report.crashes.length > 0 ? `\n${renderCrashes(report.crashes)}` : '')
      );
    }
    expect(report.runs).toBe(iterations);
    // every attack family fired
    const families = new Set(Object.keys(report.applied).map((id) => id.split('.')[0]));
    expect([...families].sort()).toEqual(['batch', 'compact', 'headers', 'json', 'path', 'query', 'text']);
  }, 240_000);

  it('the node adapter answers every raw-socket attack with a typed response and keeps serving', async () => {
    const report = await runSocketAttacks(entrySeed('sechttp'));
    try {
      if (report.violations.length > 0)
        throw new Error(`${report.violations.length} violation(s):\n${renderHttpViolations(report.violations)}`);
      expect(Object.keys(report.applied).length).toBeGreaterThan(10);
    } finally {
      await report.close();
    }
  }, 120_000);

  const HEAD_REQUEST = 'HEAD /echoUser HTTP/1.1\r\nHost: x\r\nContent-Length: 0\r\n\r\n';

  it('reads a HEAD answer as headers only, without waiting for a body it never gets', async () => {
    const report = await runSocketAttacks(0, 1, () => [{id: 'sock.method', request: HEAD_REQUEST}]);
    try {
      expect(renderHttpViolations(report.violations)).toBe('');
      expect(report.applied).toEqual({'sock.method': 1});
    } finally {
      await report.close();
    }
  }, 30_000);

  it('flags a HEAD answer that sends a body after its headers', async () => {
    const sockets: Socket[] = [];
    const server = createServer((socket) => {
      sockets.push(socket);
      socket.write('HTTP/1.1 200 OK\r\ncontent-type: application/json\r\ncontent-length: 2\r\n\r\n');
      setTimeout(() => socket.write('{}'), 10);
    });
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    try {
      const answer = await rawSocketRequest((server.address() as AddressInfo).port, HEAD_REQUEST);
      expect(answer.body).toBe('{}');
      expect(checkSocketAnswer(HEAD_REQUEST, answer)).toEqual([['SH-ENVELOPE', 'a HEAD answer carries a body']]);
    } finally {
      for (const socket of sockets) socket.destroy();
      await new Promise<void>((resolve) => server.close(() => resolve()));
    }
  });

  it('behind mionSecurity, a route runs only for its intent, a same-origin or trusted caller and no form content type', async () => {
    const report = await runGateFuzz(entrySeed('sechttp'), 400);
    if (report.violations.length > 0)
      throw new Error(`${report.violations.length} SH-GATE violation(s):\n${renderHttpViolations(report.violations)}`);
    // both sides of the rule were exercised, or a clean run would prove nothing
    expect(report.outcomes.ran).toBeGreaterThan(20);
    expect(report.outcomes.refused).toBeGreaterThan(20);
  }, 120_000);

  it('a params tuple runs only in a valid form: every wrong shape is a 4xx and never a handler call', async () => {
    const report = await runTupleWireFuzz(entrySeed('sechttp'), 200);
    if (report.violations.length > 0)
      throw new Error(`${report.violations.length} SH-TUPLE violation(s):\n${renderHttpViolations(report.violations)}`);
    // the valid form and every wrong shape were sent, or a clean run would prove nothing
    expect(Object.keys(report.outcomes).sort()).toEqual([...TUPLE_ATTACK_NAMES, 'valid'].sort());
  }, 120_000);

  it('SH-TUPLE fires on a forged observation, both ways', () => {
    const valid = {route: 'restSum', attack: 'valid', params: [1, [2]]} as const;
    expect(checkTuple({...valid, params: [1, [2]]}, 400, false)).toBe('the valid form was refused (status 400)');
    const short = {route: 'restSum', attack: 'short', params: [1]} as const;
    expect(checkTuple({...short, params: [1]}, 200, true)).toBe('the handler ran on a short params array (status 200)');
    expect(checkTuple({...short, params: [1]}, 500, false)).toBe('a short params array answered 500, not a 4xx');
    expect(checkTuple({...short, params: [1]}, 400, false)).toBeNull();
  });

  it('SH-GATE fires on a forged observation, both ways', () => {
    const plain = {contentType: 'application/json', secFetchSite: undefined, origin: undefined, carrier: 'body'} as const;
    expect(checkGate({...plain, route: 'save', method: 'GET'}, true)).toBe('the route ran although the gate must refuse it');
    const formPost = {...plain, route: 'read', method: 'POST', contentType: 'Text/Plain; charset=utf-8'} as const;
    expect(checkGate(formPost, true)).toBe('the route ran although the gate must refuse it');
    const crossSite = {
      ...plain,
      route: 'ping',
      method: 'POST',
      secFetchSite: 'cross-site',
      origin: 'https://evil.example',
    } as const;
    expect(checkGate(crossSite, true)).toBe('the route ran although the gate must refuse it');
    const headOnRead = {...plain, route: 'read', method: 'HEAD', contentType: undefined} as const;
    expect(checkGate(headOnRead, false)).toBe('the route was refused although its methods and content type allow it');
    expect(checkGate({...plain, route: 'save', method: 'POST', origin: 'https://app.example.com'}, true)).toBeNull();
  });

  it('parseFailFast true and false agree on accept/reject, output, and error shapes across all 4 strategies', async () => {
    const report = await runParseParityFuzz(entrySeed('sechttp'), 200);
    if (report.violations.length > 0)
      throw new Error(`${report.violations.length} SH-PARSE-PARITY violation(s):\n${renderHttpViolations(report.violations)}`);
    // every strategy and attack kind ran, or a clean run would prove nothing
    for (const strategy of PARSER_STRATEGIES) expect(report.strategies[strategy], strategy).toBeGreaterThan(10);
    expect(Object.keys(report.outcomes).sort()).toEqual([...PARSE_PARITY_ATTACK_NAMES].sort());
  }, 120_000);

  it('SH-PARSE-PARITY fires on forged observations for every broken invariant', () => {
    const okRes = (id: string, val: unknown) => ({statusCode: 200, hasErrors: false, body: {[id]: val}}) as any;
    const errRes = (id: string, err: Record<string, unknown>, statusCode = 422) =>
      ({statusCode, hasErrors: true, body: {'@thrownErrors': {[id]: err}}}) as any;

    expect(checkParseParity('f', 'u', okRes('f', 'a'), okRes('u', 'a'))).toBeNull();
    expect(checkParseParity('f', 'u', okRes('f', 'a'), okRes('u', 'b'))).toContain('success output mismatch');
    expect(checkParseParity('f', 'u', okRes('f', 'a'), errRes('u', {type: 'validation-error'}))).toContain(
      'accept/reject mismatch'
    );
    expect(
      checkParseParity('f', 'u', errRes('f', {type: 'validation-error'}), errRes('u', {type: 'validation-error'}))
    ).toContain('leaked validation-error');
    expect(checkParseParity('f', 'u', errRes('f', {type: 'parse-error'}), errRes('u', {type: 'parse-error'}))).toContain(
      'full mode returned parse-error'
    );
    expect(
      checkParseParity(
        'f',
        'u',
        errRes('f', {type: 'parse-error', errorData: {x: 1}}),
        errRes('u', {type: 'validation-error', errorData: {typeErrors: [{path: [0], expected: 'string'}]}})
      )
    ).toContain('carried errorData');
    expect(
      checkParseParity(
        'f',
        'u',
        errRes('f', {type: 'parse-error'}),
        errRes('u', {type: 'validation-error', errorData: {typeErrors: []}})
      )
    ).toContain('empty or missing typeErrors');
    expect(
      checkParseParity(
        'f',
        'u',
        errRes('f', {type: 'parse-error'}),
        errRes('u', {type: 'validation-error', errorData: {typeErrors: [{path: [0], expected: 'string'}]}})
      )
    ).toBeNull();
  });

  // ROUNDS is the --quick tier, SOAK_MS the opt-in soak.
  const budget = laneBudget('MION_FUZZ_SECHTTP_ROUNDS', 'MION_FUZZ_SECHTTP_SOAK_MS');
  it.runIf(budget !== undefined)(
    'budgeted run — keep attacking the router and log every finding',
    async () => {
      const report = await runHttpFuzzBudgeted(budget!, {seed: entrySeed('sechttp')}, (v) => {
        console.error(`[sechttp-fuzz][${v.oracle}] ${v.attack} (seed=0x${v.seed.toString(16)}): ${v.message}\n    ${v.input}`);
      });
      console.error(
        `[sechttp-fuzz] soak finished: ${report.runs} attacks, ${report.violations.length} violation(s); ` +
          `statuses ${JSON.stringify(report.statuses)}; applied ${JSON.stringify(report.applied)}`
      );
      expect(pathologyReport(report.slowestIterationMs, report.slowestIterationRound)).toBeNull();
      if (report.crashes.length > 0) throw new Error(renderCrashes(report.crashes));
      expect(report.violations).toHaveLength(0);
    },
    budgetTestTimeout(budget)
  );
});
