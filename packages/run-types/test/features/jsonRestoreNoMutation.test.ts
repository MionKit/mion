import {describe, expect, it} from 'vitest';
import {createJsonEncoderFn, type InjectTypeFnArgs} from '@mionjs/run-types';
import {getRTFunction} from '@mionjs/run-types/runtime';

function cloneRestore<T>(_val?: T, id?: InjectTypeFnArgs<T, 'restoreFromJsonClone'>) {
  return getRTFunction<'restoreFromJsonClone'>(id);
}

function compactRestore<T>(_val?: T, id?: InjectTypeFnArgs<T, 'compactFromJson'>) {
  return getRTFunction<'compactFromJson'>(id);
}

describe('clone and compact JSON restore never mutate their input', () => {
  it('leaves nested objects with Date, bigint, optional props, and extras untouched (clone + compact)', () => {
    interface Payload {
      id: number;
      when: Date;
      big: bigint;
      opt?: Date;
      nested: {tag: string; count: bigint};
    }
    const sample: Payload = {
      id: 1,
      when: new Date('2026-01-02T03:04:05.000Z'),
      big: 99n,
      opt: new Date('2026-06-07T08:09:10.000Z'),
      nested: {tag: 'ok', count: 42n},
    };
    const encClone = createJsonEncoderFn<Payload>(undefined, {strategy: 'clone'});
    const decClone = cloneRestore<Payload>();
    const wireClone = JSON.parse(encClone(sample)!);
    wireClone.extra = 'ignored';
    const cloneSnapshot = structuredClone(wireClone);
    const restoredClone = decClone(wireClone) as Payload;
    expect(wireClone).toEqual(cloneSnapshot);
    expect(restoredClone).toEqual(sample);

    const encCompact = createJsonEncoderFn<Payload>(undefined, {strategy: 'compact'});
    const decCompact = compactRestore<Payload>();
    const wireCompact = JSON.parse(encCompact(sample)!);
    const compactSnapshot = structuredClone(wireCompact);
    const restoredCompact = decCompact(wireCompact) as Payload;
    expect(wireCompact).toEqual(compactSnapshot);
    expect(restoredCompact).toEqual(sample);
  });

  it('leaves arrays, tuples, Maps, Sets, records, and unions untouched (clone + compact)', () => {
    interface Collection {
      dates: Date[];
      tup: [string, Date?, ...bigint[]];
      map: Map<string, Date>;
      set: Set<bigint>;
      rec: Record<string, Date>;
      uni: {kind: 'a'; when: Date} | {kind: 'b'; count: bigint};
    }
    const sample: Collection = {
      dates: [new Date('2026-01-01T00:00:00.000Z')],
      tup: ['hi', new Date('2026-02-02T00:00:00.000Z'), 1n, 2n],
      map: new Map([['k', new Date('2026-03-03T00:00:00.000Z')]]),
      set: new Set([10n, 20n]),
      rec: {first: new Date('2026-04-04T00:00:00.000Z')},
      uni: {kind: 'a', when: new Date('2026-05-05T00:00:00.000Z')},
    };

    const wireClone = JSON.parse(createJsonEncoderFn<Collection>(undefined, {strategy: 'clone'})(sample)!);
    const cloneSnapshot = structuredClone(wireClone);
    expect(cloneRestore<Collection>()(wireClone)).toEqual(sample);
    expect(wireClone).toEqual(cloneSnapshot);

    const wireCompact = JSON.parse(createJsonEncoderFn<Collection>(undefined, {strategy: 'compact'})(sample)!);
    const compactSnapshot = structuredClone(wireCompact);
    expect(compactRestore<Collection>()(wireCompact)).toEqual(sample);
    expect(wireCompact).toEqual(compactSnapshot);
  });

  it('leaves value-first reflected restore inputs untouched (clone + compact)', () => {
    const sample = {when: new Date('2026-01-02T00:00:00.000Z'), big: 7n};
    const wireClone = JSON.parse(createJsonEncoderFn(sample, {strategy: 'clone'})(sample)!);
    const cloneSnapshot = structuredClone(wireClone);
    expect(cloneRestore(sample)(wireClone)).toEqual(sample);
    expect(wireClone).toEqual(cloneSnapshot);

    const wireCompact = JSON.parse(createJsonEncoderFn(sample, {strategy: 'compact'})(sample)!);
    const compactSnapshot = structuredClone(wireCompact);
    expect(compactRestore(sample)(wireCompact)).toEqual(sample);
    expect(wireCompact).toEqual(compactSnapshot);
  });
});
