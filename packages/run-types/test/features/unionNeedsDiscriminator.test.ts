// The union `[index, value]` rule, worked out apart from the emitter: each member is encoded through its OWN encoder,
// which gives its JSON kind and whether it reads back raw. Inside one JSON kind, one decode stays bare (the raw one,
// else one picked by member order, which TypeScript sets); every other decode of that kind carries the index, and once
// one does, so does every array. The union encoder must write each member exactly so, and the decoder give the member back.
import {isDeepStrictEqual} from 'node:util';
import {describe, expect, it} from 'vitest';
import {createPrepareForJsonFn, createRestoreFromJsonFn} from '@mionjs/run-types';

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
  // inside one kind: the raw decode stays bare, else exactly one decode does; every other decode is tagged
  const tagged = arms.map(() => false);
  for (const kind of new Set(arms.map((arm) => arm.kind))) {
    const members = arms.map((arm, index) => ({arm, index})).filter(({arm}) => arm.kind === kind);
    const decodes = new Set(members.map(({arm}) => arm.decodes));
    const bare = decodes.has('raw')
      ? 'raw'
      : (members.find(({index}) => written[index].tag === undefined)?.arm.decodes ?? members[0].arm.decodes);
    for (const {arm, index} of members) tagged[index] = arm.decodes !== bare;
  }
  if (tagged.some(Boolean)) arms.forEach((arm, index) => (tagged[index] ||= arm.kind === 'array'));
  const tags = new Set<number>();
  written.forEach((arm, index) => {
    expect(arm.tag !== undefined, `${label(index)} carries the index`).toBe(tagged[index]);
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
    compact: [createPrepareForJsonFn<Date | 'x'>(undefined, compact), createRestoreFromJsonFn<Date | 'x'>(undefined, compact)],
  },
  {
    name: 'bigint | string',
    members: [
      {sample: () => 7n, clone: createPrepareForJsonFn<bigint>(), compact: createPrepareForJsonFn<bigint>(undefined, compact)},
      {sample: () => '7', clone: createPrepareForJsonFn<string>(), compact: createPrepareForJsonFn<string>(undefined, compact)},
    ],
    clone: [createPrepareForJsonFn<bigint | string>(), createRestoreFromJsonFn<bigint | string>()],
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
    compact: [
      createPrepareForJsonFn<{a: string} | string[]>(undefined, compact),
      createRestoreFromJsonFn<{a: string} | string[]>(undefined, compact),
    ],
  },
];

describe('a union member carries the index only where it shares its JSON kind with another decode', () => {
  for (const oracle of cases) {
    it(`${oracle.name}: clone`, () => checkCase(oracle, 'clone'));
    it(`${oracle.name}: compact`, () => checkCase(oracle, 'compact'));
  }

  it('the same JSON text reads back as the member it was written for', () => {
    const [encode, decode] = cases.find((oracle) => oracle.name === 'Date | string')!.clone;
    expect(decode(JSON.parse(JSON.stringify(encode(when))))).toEqual(when);
    expect(decode(JSON.parse(JSON.stringify(encode(whenText))))).toBe(whenText);
  });
});
