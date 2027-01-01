// The union `[index, value]` rule, worked out apart from the emitter: each member is encoded through its OWN encoder,
// which gives its JSON kind and whether it reads back raw. When two members write one JSON kind and read it back
// differently, every member carries the index; else none does. The union encoder must write each member exactly so,
// and the decoder give the member back.
import {isDeepStrictEqual} from 'node:util';
import {describe, expect, it} from 'vitest';
import {createPrepareForJsonFn, createRestoreFromJsonFn} from '@mionjs/run-types';
import {deepCloneForRoundTrip} from '../util/equalsHelpers.ts';

type Encode = (value: any) => unknown;
type Decode = (json: unknown) => unknown;

interface Member {
  sample: () => unknown;
  clone: Encode;
  compact: Encode;
  /** The decoder a non-raw member reads back through; members sharing one never collide. **/
  decodes?: string;
  /** An object member: all of them write one merged arm, its index -1. **/
  object?: true;
}

interface OracleCase {
  name: string;
  members: Member[];
  clone: [Encode, Decode];
  /** Writes the clone JSON text; the members' own JSON is read off their clone encoders. **/
  mutate: [Encode, Decode];
  compact: [Encode, Decode];
}

type Form = 'clone' | 'compact';

interface Arm {
  /** The member's own JSON, as it travels. **/
  json: unknown;
  kind: string;
  decodes: string;
  object: boolean;
}

function isIndexPair(json: unknown): boolean {
  return Array.isArray(json) && typeof json[0] === 'number';
}

function jsonKind(json: unknown): string {
  if (json === null) return 'null';
  if (Array.isArray(json)) return 'array';
  return typeof json;
}

function armOf(member: Member, form: Form, index: number): Arm {
  const sample = member.sample();
  const written: unknown = member[form](sample);
  const json: unknown = written === undefined ? null : JSON.parse(JSON.stringify(written));
  const raw = written !== undefined && isDeepStrictEqual(json, sample);
  return {
    json,
    kind: jsonKind(json),
    decodes: member.object ? 'merged' : raw ? 'raw' : (member.decodes ?? `member ${index}`),
    object: !!member.object,
  };
}

/** Each member's written union JSON, and whether it carries the index. TypeScript orders the members, so the index
 *  value is only checked to be a distinct number, -1 for the merged object arm. **/
function writtenArms(oracle: OracleCase, form: Form): {json: unknown; tag: number | undefined}[] {
  const encode = oracle[form][0];
  return oracle.members.map((member, index) => {
    const json: unknown = JSON.parse(JSON.stringify(encode(member.sample())));
    const arm = armOf(member, form, index);
    const tagged =
      Array.isArray(json) && json.length === 2 && typeof json[0] === 'number' && isDeepStrictEqual(json[1], arm.json);
    if (tagged && !isDeepStrictEqual(json, arm.json)) return {json: json[1], tag: json[0] as number};
    return {json, tag: undefined};
  });
}

function checkCase(oracle: OracleCase, form: Form): void {
  const arms = oracle.members.map((member, index) => armOf(member, form, index));
  const written = writtenArms(oracle, form);
  const label = (index: number): string => `${oracle.name}, ${form}, member ${index}`;
  written.forEach((arm, index) => expect(arm.json, label(index)).toEqual(arms[index].json));
  // two decodes inside one kind: every member is tagged
  const collides = [...new Set(arms.map((arm) => arm.kind))].some(
    (kind) => new Set(arms.filter((arm) => arm.kind === kind).map((arm) => arm.decodes)).size > 1
  );
  const tags = new Set<number>();
  written.forEach((arm, index) => {
    expect(arm.tag !== undefined, `${label(index)} carries the index`).toBe(collides);
    if (arm.tag === undefined) return;
    if (arms[index].object) expect(arm.tag, label(index)).toBe(-1);
    else {
      expect(arm.tag >= 0 && !tags.has(arm.tag), `${label(index)} index ${arm.tag}`).toBe(true);
      tags.add(arm.tag);
    }
  });
  const [encode, decode] = oracle[form];
  oracle.members.forEach((member, index) => {
    const text = JSON.stringify(encode(member.sample()));
    expect(decode(JSON.parse(text)), `${label(index)} read back`).toEqual(member.sample());
  });
}

const compact = {strategy: 'compact'} as const;
const mutate = {strategy: 'mutate'} as const;
const when = new Date(0);
const whenText = '1970-01-01T00:00:00.000Z';
const site = new URL('https://mion.io/');

enum Tone {
  Warm = 'warm',
}

const cases: OracleCase[] = [
  {
    name: 'string | number',
    members: [
      {sample: () => 'a', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
      {sample: () => 1, clone: createPrepareForJsonFn<number>(), compact: createPrepareForJsonFn<number>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<string | number>(), createRestoreFromJsonFn<string | number>()],
    mutate: [
      createPrepareForJsonFn<string | number>(undefined, mutate),
      createRestoreFromJsonFn<string | number>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<string | number>(undefined, compact),
      createRestoreFromJsonFn<string | number>(undefined, compact),
    ],
  },
  {
    name: 'Date | number',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => 1, clone: createPrepareForJsonFn<number>(), compact: createPrepareForJsonFn<number>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date | number>(), createRestoreFromJsonFn<Date | number>()],
    mutate: [createPrepareForJsonFn<Date | number>(undefined, mutate), createRestoreFromJsonFn<Date | number>(undefined, mutate)],
    compact: [
      createPrepareForJsonFn<Date | number>(undefined, compact),
      createRestoreFromJsonFn<Date | number>(undefined, compact),
    ],
  },
  {
    name: 'Date | null',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => null, clone: createPrepareForJsonFn<null>(), compact: createPrepareForJsonFn<null>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date | null>(), createRestoreFromJsonFn<Date | null>()],
    mutate: [createPrepareForJsonFn<Date | null>(undefined, mutate), createRestoreFromJsonFn<Date | null>(undefined, mutate)],
    compact: [createPrepareForJsonFn<Date | null>(undefined, compact), createRestoreFromJsonFn<Date | null>(undefined, compact)],
  },
  {
    name: 'bigint | boolean',
    members: [
      {sample: () => 1n, clone: createPrepareForJsonFn<bigint>(), compact: createPrepareForJsonFn<bigint>(undefined, compact)},
      {
        sample: () => true,
        clone: createPrepareForJsonFn<boolean>(),
        compact: createPrepareForJsonFn<boolean>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<bigint | boolean>(), createRestoreFromJsonFn<bigint | boolean>()],
    mutate: [
      createPrepareForJsonFn<bigint | boolean>(undefined, mutate),
      createRestoreFromJsonFn<bigint | boolean>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<bigint | boolean>(undefined, compact),
      createRestoreFromJsonFn<bigint | boolean>(undefined, compact),
    ],
  },
  {
    name: 'enum | undefined',
    members: [
      {sample: () => Tone.Warm, clone: createPrepareForJsonFn<Tone>(), compact: createPrepareForJsonFn<Tone>(undefined, compact)},
      {
        sample: () => undefined,
        clone: createPrepareForJsonFn<undefined>(),
        compact: createPrepareForJsonFn<undefined>(undefined, compact),
        decodes: 'undefined',
      },
    ],
    clone: [createPrepareForJsonFn<Tone | undefined>(), createRestoreFromJsonFn<Tone | undefined>()],
    mutate: [
      createPrepareForJsonFn<Tone | undefined>(undefined, mutate),
      createRestoreFromJsonFn<Tone | undefined>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Tone | undefined>(undefined, compact),
      createRestoreFromJsonFn<Tone | undefined>(undefined, compact),
    ],
  },
  {
    name: 'string | null | undefined',
    members: [
      {sample: () => 'a', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
      {sample: () => null, clone: createPrepareForJsonFn<null>(), compact: createPrepareForJsonFn<null>(undefined, compact)},
      {
        sample: () => undefined,
        clone: createPrepareForJsonFn<undefined>(),
        compact: createPrepareForJsonFn<undefined>(undefined, compact),
        decodes: 'undefined',
      },
    ],
    clone: [createPrepareForJsonFn<string | null | undefined>(), createRestoreFromJsonFn<string | null | undefined>()],
    mutate: [
      createPrepareForJsonFn<string | null | undefined>(undefined, mutate),
      createRestoreFromJsonFn<string | null | undefined>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<string | null | undefined>(undefined, compact),
      createRestoreFromJsonFn<string | null | undefined>(undefined, compact),
    ],
  },
  {
    name: 'Date | string',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {
        sample: () => whenText,
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<Date | string>(), createRestoreFromJsonFn<Date | string>()],
    mutate: [createPrepareForJsonFn<Date | string>(undefined, mutate), createRestoreFromJsonFn<Date | string>(undefined, mutate)],
    compact: [
      createPrepareForJsonFn<Date | string>(undefined, compact),
      createRestoreFromJsonFn<Date | string>(undefined, compact),
    ],
  },
  {
    name: "Date | 'x'",
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => 'x', clone: createPrepareForJsonFn<'x'>(), compact: createPrepareForJsonFn<'x'>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date | 'x'>(), createRestoreFromJsonFn<Date | 'x'>()],
    mutate: [createPrepareForJsonFn<Date | 'x'>(undefined, mutate), createRestoreFromJsonFn<Date | 'x'>(undefined, mutate)],
    compact: [createPrepareForJsonFn<Date | 'x'>(undefined, compact), createRestoreFromJsonFn<Date | 'x'>(undefined, compact)],
  },
  {
    name: 'bigint | string',
    members: [
      {sample: () => 7n, clone: createPrepareForJsonFn<bigint>(), compact: createPrepareForJsonFn<bigint>(undefined, compact)},
      {sample: () => '7', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<bigint | string>(), createRestoreFromJsonFn<bigint | string>()],
    mutate: [
      createPrepareForJsonFn<bigint | string>(undefined, mutate),
      createRestoreFromJsonFn<bigint | string>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<bigint | string>(undefined, compact),
      createRestoreFromJsonFn<bigint | string>(undefined, compact),
    ],
  },
  {
    name: 'URL | string',
    members: [
      {
        sample: () => new URL(site),
        clone: createPrepareForJsonFn<URL>(),
        compact: createPrepareForJsonFn<URL>(undefined, compact),
      },
      {
        sample: () => site.href,
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<URL | string>(), createRestoreFromJsonFn<URL | string>()],
    mutate: [createPrepareForJsonFn<URL | string>(undefined, mutate), createRestoreFromJsonFn<URL | string>(undefined, mutate)],
    compact: [
      createPrepareForJsonFn<URL | string>(undefined, compact),
      createRestoreFromJsonFn<URL | string>(undefined, compact),
    ],
  },
  {
    name: 'Date | bigint',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => 7n, clone: createPrepareForJsonFn<bigint>(), compact: createPrepareForJsonFn<bigint>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date | bigint>(), createRestoreFromJsonFn<Date | bigint>()],
    mutate: [createPrepareForJsonFn<Date | bigint>(undefined, mutate), createRestoreFromJsonFn<Date | bigint>(undefined, mutate)],
    compact: [
      createPrepareForJsonFn<Date | bigint>(undefined, compact),
      createRestoreFromJsonFn<Date | bigint>(undefined, compact),
    ],
  },
  {
    name: 'Date | string | number',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => 'a', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
      {sample: () => 1, clone: createPrepareForJsonFn<number>(), compact: createPrepareForJsonFn<number>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date | string | number>(), createRestoreFromJsonFn<Date | string | number>()],
    mutate: [
      createPrepareForJsonFn<Date | string | number>(undefined, mutate),
      createRestoreFromJsonFn<Date | string | number>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Date | string | number>(undefined, compact),
      createRestoreFromJsonFn<Date | string | number>(undefined, compact),
    ],
  },
  {
    name: 'Date | string | number[]',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {sample: () => 'a', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
      {
        sample: () => [1],
        clone: createPrepareForJsonFn<number[]>(),
        compact: createPrepareForJsonFn<number[]>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<Date | string | number[]>(), createRestoreFromJsonFn<Date | string | number[]>()],
    mutate: [
      createPrepareForJsonFn<Date | string | number[]>(undefined, mutate),
      createRestoreFromJsonFn<Date | string | number[]>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Date | string | number[]>(undefined, compact),
      createRestoreFromJsonFn<Date | string | number[]>(undefined, compact),
    ],
  },
  {
    name: 'Date[] | number',
    members: [
      {
        sample: () => [new Date(0)],
        clone: createPrepareForJsonFn<Date[]>(),
        compact: createPrepareForJsonFn<Date[]>(undefined, compact),
      },
      {sample: () => 1, clone: createPrepareForJsonFn<number>(), compact: createPrepareForJsonFn<number>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Date[] | number>(), createRestoreFromJsonFn<Date[] | number>()],
    mutate: [
      createPrepareForJsonFn<Date[] | number>(undefined, mutate),
      createRestoreFromJsonFn<Date[] | number>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Date[] | number>(undefined, compact),
      createRestoreFromJsonFn<Date[] | number>(undefined, compact),
    ],
  },
  {
    name: 'Date[] | string[]',
    members: [
      {
        sample: () => [new Date(0)],
        clone: createPrepareForJsonFn<Date[]>(),
        compact: createPrepareForJsonFn<Date[]>(undefined, compact),
      },
      {
        sample: () => ['a'],
        clone: createPrepareForJsonFn<string[]>(),
        compact: createPrepareForJsonFn<string[]>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<Date[] | string[]>(), createRestoreFromJsonFn<Date[] | string[]>()],
    mutate: [
      createPrepareForJsonFn<Date[] | string[]>(undefined, mutate),
      createRestoreFromJsonFn<Date[] | string[]>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Date[] | string[]>(undefined, compact),
      createRestoreFromJsonFn<Date[] | string[]>(undefined, compact),
    ],
  },
  {
    name: 'Set<string> | null',
    members: [
      {
        sample: () => new Set(['a']),
        clone: createPrepareForJsonFn<Set<string>>(),
        compact: createPrepareForJsonFn<Set<string>>(undefined, compact),
      },
      {sample: () => null, clone: createPrepareForJsonFn<null>(), compact: createPrepareForJsonFn<null>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<Set<string> | null>(), createRestoreFromJsonFn<Set<string> | null>()],
    mutate: [
      createPrepareForJsonFn<Set<string> | null>(undefined, mutate),
      createRestoreFromJsonFn<Set<string> | null>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Set<string> | null>(undefined, compact),
      createRestoreFromJsonFn<Set<string> | null>(undefined, compact),
    ],
  },
  {
    name: '{a: bigint} | null',
    members: [
      {
        sample: () => ({a: 1n}),
        clone: createPrepareForJsonFn<{a: bigint}>(),
        compact: createPrepareForJsonFn<{a: bigint}>(undefined, compact),
        object: true,
      },
      {sample: () => null, clone: createPrepareForJsonFn<null>(), compact: createPrepareForJsonFn<null>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<{a: bigint} | null>(), createRestoreFromJsonFn<{a: bigint} | null>()],
    mutate: [
      createPrepareForJsonFn<{a: bigint} | null>(undefined, mutate),
      createRestoreFromJsonFn<{a: bigint} | null>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<{a: bigint} | null>(undefined, compact),
      createRestoreFromJsonFn<{a: bigint} | null>(undefined, compact),
    ],
  },
  {
    name: '{a: string} | string[] (both arrays on the compact wire)',
    members: [
      {
        sample: () => ({a: 'x'}),
        clone: createPrepareForJsonFn<{a: string}>(),
        compact: createPrepareForJsonFn<{a: string}>(undefined, compact),
        object: true,
      },
      {
        sample: () => ['y'],
        clone: createPrepareForJsonFn<string[]>(),
        compact: createPrepareForJsonFn<string[]>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<{a: string} | string[]>(), createRestoreFromJsonFn<{a: string} | string[]>()],
    mutate: [
      createPrepareForJsonFn<{a: string} | string[]>(undefined, mutate),
      createRestoreFromJsonFn<{a: string} | string[]>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<{a: string} | string[]>(undefined, compact),
      createRestoreFromJsonFn<{a: string} | string[]>(undefined, compact),
    ],
  },
  {
    name: '1n | 2n (two bigints read back the same way)',
    members: [
      {
        sample: () => 1n as const,
        clone: createPrepareForJsonFn<1n>(),
        compact: createPrepareForJsonFn<1n>(undefined, compact),
        decodes: 'bigint',
      },
      {
        sample: () => 2n as const,
        clone: createPrepareForJsonFn<2n>(),
        compact: createPrepareForJsonFn<2n>(undefined, compact),
        decodes: 'bigint',
      },
    ],
    clone: [createPrepareForJsonFn<1n | 2n>(), createRestoreFromJsonFn<1n | 2n>()],
    mutate: [createPrepareForJsonFn<1n | 2n>(undefined, mutate), createRestoreFromJsonFn<1n | 2n>(undefined, mutate)],
    compact: [createPrepareForJsonFn<1n | 2n>(undefined, compact), createRestoreFromJsonFn<1n | 2n>(undefined, compact)],
  },
  {
    name: 'Date | string | [number, string] (a pair-shaped tuple in a colliding union)',
    members: [
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {
        sample: () => 'x',
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
      {
        sample: () => [1, 'x'] as [number, string],
        clone: createPrepareForJsonFn<[number, string]>(),
        compact: createPrepareForJsonFn<[number, string]>(undefined, compact),
      },
    ],
    clone: [
      createPrepareForJsonFn<Date | string | [number, string]>(),
      createRestoreFromJsonFn<Date | string | [number, string]>(),
    ],
    mutate: [
      createPrepareForJsonFn<Date | string | [number, string]>(undefined, mutate),
      createRestoreFromJsonFn<Date | string | [number, string]>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<Date | string | [number, string]>(undefined, compact),
      createRestoreFromJsonFn<Date | string | [number, string]>(undefined, compact),
    ],
  },
  {
    name: '[number, string] | string (a pair-shaped tuple, no collision)',
    members: [
      {
        sample: () => [1, 'x'] as [number, string],
        clone: createPrepareForJsonFn<[number, string]>(),
        compact: createPrepareForJsonFn<[number, string]>(undefined, compact),
      },
      {
        sample: () => 'x',
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<[number, string] | string>(), createRestoreFromJsonFn<[number, string] | string>()],
    mutate: [
      createPrepareForJsonFn<[number, string] | string>(undefined, mutate),
      createRestoreFromJsonFn<[number, string] | string>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<[number, string] | string>(undefined, compact),
      createRestoreFromJsonFn<[number, string] | string>(undefined, compact),
    ],
  },
  {
    name: '[0, string] | Date | string (a tuple spelled like an index pair)',
    members: [
      {
        sample: () => [0, 'x'] as [0, string],
        clone: createPrepareForJsonFn<[0, string]>(),
        compact: createPrepareForJsonFn<[0, string]>(undefined, compact),
      },
      {
        sample: () => new Date(0),
        clone: createPrepareForJsonFn<Date>(),
        compact: createPrepareForJsonFn<Date>(undefined, compact),
      },
      {
        sample: () => 'x',
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<[0, string] | Date | string>(), createRestoreFromJsonFn<[0, string] | Date | string>()],
    mutate: [
      createPrepareForJsonFn<[0, string] | Date | string>(undefined, mutate),
      createRestoreFromJsonFn<[0, string] | Date | string>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<[0, string] | Date | string>(undefined, compact),
      createRestoreFromJsonFn<[0, string] | Date | string>(undefined, compact),
    ],
  },
  {
    name: '[0, string] | number (a tuple spelled like an index pair, no collision)',
    members: [
      {
        sample: () => [0, 'x'] as [0, string],
        clone: createPrepareForJsonFn<[0, string]>(),
        compact: createPrepareForJsonFn<[0, string]>(undefined, compact),
      },
      {
        sample: () => 5,
        clone: createPrepareForJsonFn<number>(),
        compact: createPrepareForJsonFn<number>(undefined, compact),
      },
    ],
    clone: [createPrepareForJsonFn<[0, string] | number>(), createRestoreFromJsonFn<[0, string] | number>()],
    mutate: [
      createPrepareForJsonFn<[0, string] | number>(undefined, mutate),
      createRestoreFromJsonFn<[0, string] | number>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<[0, string] | number>(undefined, compact),
      createRestoreFromJsonFn<[0, string] | number>(undefined, compact),
    ],
  },
  {
    name: '[Date | string, number] | string (a colliding union inside a tuple member)',
    members: [
      {
        sample: () => [new Date(0), 1] as [Date | string, number],
        clone: createPrepareForJsonFn<[Date | string, number]>(),
        compact: createPrepareForJsonFn<[Date | string, number]>(undefined, compact),
      },
      {
        sample: () => 'x',
        clone: createPrepareForJsonFn<string>(),
        compact: createPrepareForJsonFn<string>(undefined, compact),
      },
    ],
    clone: [
      createPrepareForJsonFn<[Date | string, number] | string>(),
      createRestoreFromJsonFn<[Date | string, number] | string>(),
    ],
    mutate: [
      createPrepareForJsonFn<[Date | string, number] | string>(undefined, mutate),
      createRestoreFromJsonFn<[Date | string, number] | string>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<[Date | string, number] | string>(undefined, compact),
      createRestoreFromJsonFn<[Date | string, number] | string>(undefined, compact),
    ],
  },
  {
    name: '[Date, number] | [string, number] (two tuples read back differently)',
    members: [
      {
        sample: () => [new Date(0), 1] as [Date, number],
        clone: createPrepareForJsonFn<[Date, number]>(),
        compact: createPrepareForJsonFn<[Date, number]>(undefined, compact),
      },
      {
        sample: () => ['x', 1] as [string, number],
        clone: createPrepareForJsonFn<[string, number]>(),
        compact: createPrepareForJsonFn<[string, number]>(undefined, compact),
      },
    ],
    clone: [
      createPrepareForJsonFn<[Date, number] | [string, number]>(),
      createRestoreFromJsonFn<[Date, number] | [string, number]>(),
    ],
    mutate: [
      createPrepareForJsonFn<[Date, number] | [string, number]>(undefined, mutate),
      createRestoreFromJsonFn<[Date, number] | [string, number]>(undefined, mutate),
    ],
    compact: [
      createPrepareForJsonFn<[Date, number] | [string, number]>(undefined, compact),
      createRestoreFromJsonFn<[Date, number] | [string, number]>(undefined, compact),
    ],
  },
];

class TextOwner {
  constructor(public name = '') {}
}

type ClassOrText = {a: TextOwner} | {a: string};
const classOrTextSample = (): ClassOrText[] => [{a: 'x'}, {a: new TextOwner('o')}];

describe('every union member carries the index once two members share a JSON kind with different decodes', () => {
  for (const oracle of cases) {
    it(`${oracle.name}: clone`, () => checkCase(oracle, 'clone'));
    it(`${oracle.name}: compact`, () => checkCase(oracle, 'compact'));
    it(`${oracle.name}: mutate writes the clone JSON and reads it back`, () => {
      const [encode, decode] = oracle.mutate;
      oracle.members.forEach((member, index) => {
        const json: unknown = JSON.parse(JSON.stringify(encode(deepCloneForRoundTrip(member.sample()))));
        expect(json, `${oracle.name}, member ${index}`).toEqual(JSON.parse(JSON.stringify(oracle.clone[0](member.sample()))));
        expect(decode(json), `${oracle.name}, member ${index} read back`).toEqual(member.sample());
      });
    });
  }

  // A merged prop's candidates follow the same rule; a named class can write any JSON kind but null.
  it('a named class candidate pairs its prop, and the in-place decoder reads it back', () => {
    const clone = createPrepareForJsonFn<ClassOrText[]>();
    const mutateDecode = createRestoreFromJsonFn<ClassOrText[]>(undefined, mutate);
    const json: unknown[] = JSON.parse(JSON.stringify(clone(classOrTextSample())));
    expect(json.map((item) => isIndexPair((item as Record<string, unknown>).a))).toEqual([true, true]);
    expect((mutateDecode(json) as ClassOrText[])[0]).toEqual({a: 'x'});
  });

  it('the in-place encoder writes a named class candidate as clone does, at any depth', () => {
    const clone = createPrepareForJsonFn<ClassOrText[]>();
    for (const mutateEncode of [
      createPrepareForJsonFn<ClassOrText[]>(undefined, mutate),
      createPrepareForJsonFn(classOrTextSample(), mutate),
    ]) {
      const json: unknown = JSON.parse(JSON.stringify(clone(classOrTextSample())));
      expect(JSON.parse(JSON.stringify(mutateEncode(classOrTextSample())))).toEqual(json);
    }
  });

  it('a raw object candidate beside a converted one is still rebuilt by the clone decoder', () => {
    type Nested = {a: {x: string}} | {a: Date};
    const decode = createRestoreFromJsonFn<Nested>();
    const encode = createPrepareForJsonFn<Nested>();
    const wire = JSON.parse(JSON.stringify(encode({a: {x: '1'}}))) as {a: {x: string; evil?: number}};
    wire.a.evil = 1;
    expect(decode(wire)).toEqual({a: {x: '1'}});
  });

  // Two raw candidates write the same JSON kind: the clone decoder picks the one that validates, keeping its keys.
  it('two raw candidates of one JSON kind each keep their keys in the clone decoder', () => {
    type Data = {data: {id: string}} | {data: {code: number}};
    type Lists = {data: {id: string}[]} | {data: {code: number}[]};
    const decodeData = createRestoreFromJsonFn<Data>();
    const decodeLists = createRestoreFromJsonFn<Lists>();
    expect(decodeData(JSON.parse('{"data":{"code":1}}'))).toEqual({data: {code: 1}});
    expect(decodeData(JSON.parse('{"data":{"id":"x"}}'))).toEqual({data: {id: 'x'}});
    expect(decodeData(JSON.parse('{"data":{"id":"x","evil":1}}'))).toEqual({data: {id: 'x'}});
    expect(decodeLists(JSON.parse('{"data":[{"code":1}]}'))).toEqual({data: [{code: 1}]});
    expect(decodeLists(JSON.parse('{"data":[{"id":"x"}]}'))).toEqual({data: [{id: 'x'}]});
  });

  // An `object` candidate decodes to itself (empty body); it still has to win in the encoder's order.
  it('an object candidate beside a typed one keeps the keys the encoder wrote', () => {
    type Loose = {a: object} | {a: {x: string}};
    const encode = createPrepareForJsonFn<Loose>();
    const decode = createRestoreFromJsonFn<Loose>();
    const value = {a: {x: 'a', y: 1}};
    expect(decode(JSON.parse(JSON.stringify(encode(value))))).toEqual(value);
  });

  // The same for atomic members: `unknown[]` decodes to itself and must win before `{x: string}[]` drops keys.
  it('an unknown array beside a typed array keeps the keys the encoder wrote', () => {
    type Items = unknown[] | {x: string}[];
    const encode = createPrepareForJsonFn<Items>();
    const decode = createRestoreFromJsonFn<Items>();
    const value = [{x: 'a', y: 1}];
    expect(decode(JSON.parse(JSON.stringify(encode(value))))).toEqual(value);
  });

  // A decode run apart from validation (sanitizeParams, mapped params) must refuse what parse refuses.
  it('a merged prop that pairs every candidate refuses a bare value in restore, clone and mutate', () => {
    type Stamped = {a: Date} | {a: string};
    for (const decode of [createRestoreFromJsonFn<Stamped>(), createRestoreFromJsonFn<Stamped>(undefined, mutate)]) {
      expect(() => decode(JSON.parse('{"a":"1970-01-01T00:00:00.000Z"}'))).toThrow();
      expect(decode(JSON.parse('{"a":[1,"x"]}'))).toEqual({a: 'x'});
    }
  });

  it('the same JSON text reads back as the member it was written for', () => {
    const [encode, decode] = cases.find((oracle) => oracle.name === 'Date | string')!.clone;
    expect(decode(JSON.parse(JSON.stringify(encode(when))))).toEqual(when);
    expect(decode(JSON.parse(JSON.stringify(encode(whenText))))).toBe(whenText);
  });
});
