/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, afterEach, beforeEach, vi} from 'vitest';
import {FETCH_METADATA_MODE_ABSENT, HeadersSubset} from '@mionjs/core';
import type {TestServerApi} from '@mionjs/test-server';
import {initClient} from './lib/fetchingClient.ts';
import {batch, inputFrom} from '../src/batch.ts';
import {FIXED_TUPLES_SERVER_BASE_URL, TEST_SERVER_BASE_URL} from '../globalSetup.ts';
import {fixedTuples, wire} from './support/fixedTuples.ts';
import {useCsrf} from './lib/csrf.client.ts';
import {useMethodFns} from '../src/lib/methods.ts';

// Default: a params tuple goes out as JSON.stringify writes it, short and with a flat rest.
// fixedTuples: at full length, a missing optional is its slot's absent marker, a rest one array.

const baseURL = fixedTuples ? FIXED_TUPLES_SERVER_BASE_URL : TEST_SERVER_BASE_URL;
const day = '2026-01-02T03:04:05.006Z';
const authHeaders = new HeadersSubset({Authorization: 'XWYZ-TOKEN'});

type Sent = {url: string; body: Record<string, any>};

async function spyOnFetch(run: () => Promise<void>): Promise<Sent[]> {
  const realFetch = globalThis.fetch;
  const sent: Sent[] = [];
  const spy = vi.spyOn(globalThis, 'fetch').mockImplementation((input: any, init?: RequestInit) => {
    const url = String(input);
    if (typeof init?.body === 'string') sent.push({url, body: JSON.parse(init.body)});
    return realFetch(input, init);
  });
  try {
    await run();
  } finally {
    spy.mockRestore();
  }
  return sent.filter((call) => !call.url.includes('mionFetchMetadata'));
}

describe('tuple params on the wire', () => {
  let client: ReturnType<typeof initClient<TestServerApi>>;
  beforeEach(() => {
    client = initClient<TestServerApi>({baseURL});
    client.middlewares.auth.onRequest((auth) => auth(authHeaders));
  });
  afterEach(() => client.client.destroy());

  it('a first send without metadata: one request, or with fixedTuples refused for its flat rest and resent', async () => {
    const calls = await spyOnFetch(async () => {
      const [text, error] = await client.routes.tupleWire.restClone(1, 'a', 'b').call();
      expect(error).toBeUndefined();
      expect(text).toBe('1:[a,b]');
    });
    const bodies = calls.map((call) => call.body['tupleWire/restClone']).filter(Boolean);
    // fixedTuples: the first send learns the server's mode, the second gets the rows, the third is encoded
    expect(bodies).toEqual(
      wire(
        [[1, 'a', 'b']],
        [
          [1, 'a', 'b'],
          [1, 'a', 'b'],
          [1, ['a', 'b']],
        ]
      )
    );
  });

  // a flat `[1, [5, 6]]` has the folded form's length and an array in its rest slot, so only the refusal tells them apart
  it('a first send of rest params: one request, or with fixedTuples refused by the metadata middleware', async () => {
    const calls = await spyOnFetch(async () => {
      const [text, error] = await client.routes.tupleWire.restUnknown(1, [5, 6]).call();
      expect(error).toBeUndefined();
      expect(text).toBe('1:[[5,6]]');
    });
    expect(calls.map((call) => call.body['tupleWire/restUnknown'])).toEqual(
      wire(
        [[1, [5, 6]]],
        [
          [1, [5, 6]],
          [1, [[5, 6]]],
        ]
      )
    );
  });

  for (const id of ['restClone', 'restCompact', 'restMutate'] as const) {
    it(`${id}: the encoder writes the rest flat, or with fixedTuples as one array, empty included`, async () => {
      await client.routes.tupleWire[id](0).call();
      const calls = await spyOnFetch(async () => {
        const [many] = await client.routes.tupleWire[id](1, 'a', 'b').call();
        expect(many).toBe('1:[a,b]');
        const [none] = await client.routes.tupleWire[id](2).call();
        expect(none).toBe('2:[]');
      });
      expect(calls.map((call) => call.body[`tupleWire/${id}`])).toEqual(
        wire(
          [[1, 'a', 'b'], [2]],
          [
            [1, ['a', 'b']],
            [2, []],
          ]
        )
      );
    });
  }

  for (const id of ['pairClone', 'pairMutate', 'pairMutateStrict', 'pairCompact'] as const) {
    it(`${id}: an undefined slot reaches the handler and comes back as undefined, a null it holds stays`, async () => {
      const [answer, error] = await client.routes.tupleWire[id]([1, undefined, null]).call();
      expect(error).toBeUndefined();
      expect(answer).toStrictEqual({got: 'undefined,null', pair: [1, undefined, null]});
      const [filled] = await client.routes.tupleWire[id]([1, 2, 'a']).call();
      expect(filled).toStrictEqual({got: '2,a', pair: [1, 2, 'a']});
    });
  }

  // fixedTuples: the client writes its first metadata request's `mode` as this constant, before it has the row
  it("the metadata request's absent `mode` is the marker its fetched row holds", async () => {
    await client.routes.greetUser('Ana').call();
    expect(useMethodFns('mionFetchMetadata').paramsAbsent?.[1]).toBe(wire(undefined, FETCH_METADATA_MODE_ABSENT));
  });

  it('a missing optional param is left out, or with fixedTuples goes out as its absent marker', async () => {
    await client.routes.greetUser('Ana').call();
    const calls = await spyOnFetch(async () => {
      const [text] = await client.routes.greetUser('Ana').call();
      expect(text).toBe('Hello Ana');
    });
    expect(calls[0].body.greetUser).toEqual(wire(['Ana'], ['Ana', 0]));
  });

  it('a batch placeholder into a rest item lands in the rest', async () => {
    await client.routes.tupleWire.restClone(0).call();
    const calls = await spyOnFetch(async () => {
      const source = client.routes.tupleWire.restCompact(5, 'x');
      const [[first], [second, error]] = await batch([
        source,
        client.routes.tupleWire.restClone(1, 'a', inputFrom(source, (text) => text!).asArg()),
      ]).call();
      expect(error).toBeUndefined();
      expect(first).toBe('5:[x]');
      expect(second).toBe('1:[a,5:[x]]');
    });
    expect(Object.values(calls.at(-1)!.body)).toContainEqual(wire([1, 'a', null], [1, ['a', null]]));
  });

  // The mapped `{at: Date}` cannot hold `null`: the encoder lets the placeholder through, the nested tuple still encoded.
  async function expectPlaced(id: string, run: () => Promise<[unknown, readonly unknown[]]>) {
    const calls = await spyOnFetch(async () => {
      const [, [text, error]] = await run();
      expect(error).toBeUndefined();
      expect(text).toBe(`${day}|s:[${day}]`);
    });
    expect(calls.at(-1)!.body[`tupleWire/${id}`]).toEqual([null, wire(['s', day], ['s', [day]])]);
  }

  it('clone: a batch placeholder in one param leaves a nested tuple in another encoded', async () => {
    await client.routes.tupleWire.placed({at: new Date(day)}, ['w']).call();
    const source = client.routes.tupleWire.when(day);
    await expectPlaced('placed', () =>
      batch([source, client.routes.tupleWire.placed(inputFrom(source, (when) => when!).asArg(), ['s', new Date(day)])]).call()
    );
  });

  it('compact: a batch placeholder in one param leaves a nested tuple in another encoded', async () => {
    await client.routes.tupleWire.placedCompact({at: new Date(day)}, ['w']).call();
    const source = client.routes.tupleWire.when(day);
    await expectPlaced('placedCompact', () =>
      batch([
        source,
        client.routes.tupleWire.placedCompact(inputFrom(source, (when) => when!).asArg(), ['s', new Date(day)]),
      ]).call()
    );
  });

  it('mutate: a batch placeholder in one param leaves a nested tuple in another encoded', async () => {
    await client.routes.tupleWire.placedMutate({at: new Date(day)}, ['w']).call();
    const source = client.routes.tupleWire.when(day);
    await expectPlaced('placedMutate', () =>
      batch([
        source,
        client.routes.tupleWire.placedMutate(inputFrom(source, (when) => when!).asArg(), ['s', new Date(day)]),
      ]).call()
    );
  });

  it('a batch placeholder into a rest item that cannot hold null', async () => {
    await client.routes.tupleWire.restDates('w').call();
    const calls = await spyOnFetch(async () => {
      const source = client.routes.tupleWire.when(day);
      const [, [text, error]] = await batch([
        source,
        client.routes.tupleWire.restDates('a', new Date(day), inputFrom(source, (when) => when!.at).asArg()),
      ]).call();
      expect(error).toBeUndefined();
      expect(text).toBe(`a:[${day},${day}]`);
    });
    expect(Object.values(calls.at(-1)!.body)).toContainEqual(wire(['a', day, null], ['a', [day, null]]));
  });

  it('an early send lays out a route whose metadata is known, beside one still unknown', async () => {
    await client.routes.tupleWire.restClone(0).call();
    const calls = await spyOnFetch(async () => {
      const [[text], [sum]] = await batch([client.routes.tupleWire.restClone(1, 'a', 'b'), client.routes.utils.sumTwo(1)]).call();
      expect(text).toBe('1:[a,b]');
      expect(sum).toBe(3);
    });
    expect(calls[0].body['tupleWire/restClone']).toEqual(wire([1, 'a', 'b'], [1, ['a', 'b']]));
  });

  it('an early send encodes a known route, its nested tuple included', async () => {
    await client.routes.tupleWire.placed({at: new Date(day)}, ['w']).call();
    const calls = await spyOnFetch(async () => {
      const [[text], [sum]] = await batch([
        client.routes.tupleWire.placed({at: new Date(day)}, ['s', new Date(day)]),
        client.routes.utils.sumTwo(1),
      ]).call();
      expect(text).toBe(`${day}|s:[${day}]`);
      expect(sum).toBe(3);
    });
    expect(calls[0].body['tupleWire/placed']).toEqual([{at: day}, wire(['s', day], ['s', [day]])]);
  });

  describe('with local validation off', () => {
    beforeEach(() => {
      client.client.destroy();
      client = initClient<TestServerApi>({baseURL, validateParams: false});
      client.middlewares.auth.onRequest((auth) => auth(authHeaders));
    });

    it('a wrong-typed value is still encoded, for the server to refuse', async () => {
      await client.routes.greetUser('Ana').call();
      const calls = await spyOnFetch(async () => {
        const [, error] = await client.routes.greetUser(5 as any).call();
        expect(error?.type).toBe('validation-error');
      });
      expect(calls[0].body.greetUser).toEqual(wire([5], [5, 0]));
    });

    it('a batch placeholder skips the local type check and still encodes', async () => {
      await client.routes.tupleWire.placed({at: new Date(day)}, ['w']).call();
      await client.routes.tupleWire.when(day).call();
      const source = client.routes.tupleWire.when(day);
      await expectPlaced('placed', () =>
        batch([source, client.routes.tupleWire.placed(inputFrom(source, (when) => when!).asArg(), ['s', new Date(day)])]).call()
      );
    });

    it('extra arguments go out as written, for the server to refuse', async () => {
      await client.routes.greetUser('Ana').call();
      const calls = await spyOnFetch(async () => {
        const [, , response] = await (client.routes.greetUser as any)('Ana', 'Hi', 'extra').call();
        // fixedTuples: the decoder refuses another length; else validation refuses the extra item
        const refusal = fixedTuples ? response['@thrownErrors']?.[0] : response.greetUser;
        expect(refusal?.type).toBe(wire('validation-error', 'serialization-error'));
      });
      expect(calls[0].body.greetUser).toEqual(['Ana', 'Hi', 'extra']);
    });
  });

  /** Holds a token the server then rotates: csrf refuses the first attempt and the client retries the same params. */
  async function staleCsrf(warm: () => Promise<unknown>) {
    const token = async () => (await client.routes.csrfToken().call())[0] as string;
    let current = await token();
    useCsrf(client.middlewares.notes.csrf, {
      getToken: () => current,
      refreshToken: async () => {
        current = await token();
      },
    });
    await warm();
    await client.routes.rotateCsrfToken().call();
  }

  it('a retry encodes the same mutate params again: the rest and a union param are written once', async () => {
    await staleCsrf(() => client.routes.notes.tagNote('warm').call());
    const calls = await spyOnFetch(async () => {
      const [text, error] = await client.routes.notes.tagNote(1n, 'a', 'b').call();
      expect(error).toBeUndefined();
      expect(text).toBe('bigint:1 [a,b]');
    });
    const sent = calls.map((call) => call.body['notes/tagNote']).filter(Boolean);
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
  });
});
