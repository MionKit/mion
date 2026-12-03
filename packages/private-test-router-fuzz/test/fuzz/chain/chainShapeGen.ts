// Random router shapes the runtime accepts, written as a project the real build compiles. Draws use Math.random:
// wrap a call in withSeededRandom to replay it.
import type {LooseSlot, Shape} from '../../chain/chainParityHarness.ts';

type Slot = LooseSlot['slot'];
type Kind = 'route' | 'middleware' | 'private' | 'headers' | 'raw';

interface Member {
  kind: Kind;
  key: string;
  /** The definition expression. */
  source: string;
  /** Where it is written: inline in the level, or a named const the level points at. */
  named: boolean;
  /** The loose slots the handler declares, `any` / `unknown` written on purpose. */
  planted: Slot[];
}
interface Group {
  kind: 'group';
  key: string;
  entries: Entry[];
}
type Entry = Member | Group;

interface GlobalCall {
  start: boolean;
  /** `undefined` writes no second argument. */
  flag: boolean | undefined;
  members: Member[];
  /** In `shared.ts`, which the routes module imports, or in `routes.ts` before `initRoutes`. */
  imported: boolean;
}

export interface ChainShape {
  root: Entry[];
  globals: GlobalCall[];
  /** Which levels are written with spreads, by level path and run start index. */
  spreads: Map<string, {at: number; length: number; imported: boolean}>;
}

const pick = <T>(list: readonly T[]): T => list[Math.floor(Math.random() * list.length)];
const chance = (p: number) => Math.random() < p;
const between = (min: number, max: number) => min + Math.floor(Math.random() * (max - min + 1));

const RETURNS = [
  {type: 'number', value: '1'},
  {type: 'string', value: "'s'"},
  {type: '{a: number}', value: '({a: 1})'},
  {type: 'void', value: '{}'},
] as const;
const ROUTE_PARAMS = ['', 'id: number', 'name: string, n?: number', 'flags: boolean[]'] as const;
const MIDDLEWARE_PARAMS = ['a?: number', 'token: string'] as const;
const HEADER_NAMES = ['x-a', 'authorization', 'x-tenant'] as const;
const LOOSE = ['any', 'unknown'] as const;

/** A handler's first parameter: inferred from the helper, or a planted `CallContext<any>`. */
function context(planted: Slot[]): string {
  if (!chance(0.15)) return 'ctx';
  planted.push('context');
  return 'ctx: CallContext<any>';
}

function arrow(params: string[], returns: string, value: string, async: boolean): string {
  const list = params.filter(Boolean).join(', ');
  return async ? `async (${list}): Promise<${returns}> => ${value}` : `(${list}): ${returns} => ${value}`;
}

function drawMember(kind: Kind, key: string): Member {
  const planted: Slot[] = [];
  const async = chance(0.3);
  const always = chance(0.3) ? ', {alwaysRun: true}' : '';
  let source: string;
  switch (kind) {
    case 'route': {
      const returned = pick(RETURNS);
      const options = chance(0.2) ? ', {maxBodySize: 512}' : '';
      source = `mion.route(${arrow([context(planted), pick(ROUTE_PARAMS)], returned.type, returned.value, async)}${options})`;
      break;
    }
    case 'middleware': {
      const returns = chance(0.3) ? "RpcError<'no'> | void" : 'void';
      source = `mion.middleware(${arrow([context(planted), pick(MIDDLEWARE_PARAMS)], returns, 'undefined', async)}${always})`;
      break;
    }
    case 'private':
      source = `mion.middleware(${arrow([context(planted)], 'void', '{}', async)}${always})`;
      break;
    case 'headers':
      source = `mion.headersMiddleware(${arrow([context(planted), `h: HeadersSubset<'${pick(HEADER_NAMES)}'>`], 'void', '{}', async)}${always})`;
      break;
    case 'raw': {
      const params = [context(planted)];
      const count = between(0, 2);
      for (const [index, slot] of (['rawRequest', 'rawResponse'] as const).entries()) {
        if (index >= count) break;
        params.push(`${slot === 'rawRequest' ? 'request' : 'response'}: ${pick(LOOSE)}`);
        planted.push(slot);
      }
      source = `mion.rawMiddleware(${arrow(params, 'void', '{}', async)}${always})`;
      break;
    }
  }
  return {kind, key, source, named: chance(0.3), planted};
}

const MEMBER_KINDS: Kind[] = ['route', 'route', 'middleware', 'private', 'headers', 'raw'];

function drawLevel(depth: number, mustRoute: boolean): Entry[] {
  const entries: Entry[] = [];
  const count = between(1, 5);
  for (let index = 0; index < count; index++) {
    const key = `k${index}`;
    if (index === 0 && mustRoute) entries.push(drawMember('route', key));
    else if (depth < 3 && chance(0.25)) entries.push({kind: 'group', key, entries: drawLevel(depth + 1, true)});
    else entries.push(drawMember(pick(MEMBER_KINDS), key));
  }
  return entries;
}

function drawSpreads(level: Entry[], path: string, spreads: ChainShape['spreads']): void {
  if (level.length > 1 && chance(0.35)) {
    const at = between(0, level.length - 1);
    spreads.set(path, {at, length: between(1, level.length - at), imported: chance(0.5)});
  }
  for (const entry of level) if (entry.kind === 'group') drawSpreads(entry.entries, `${path}/${entry.key}`, spreads);
}

export function drawChainShape(): ChainShape {
  const root = drawLevel(0, true);
  const spreads: ChainShape['spreads'] = new Map();
  drawSpreads(root, '', spreads);
  const globals: GlobalCall[] = [];
  let next = 0;
  for (const start of [true, false]) {
    for (let call = between(0, 2); call > 0; call--) {
      const members = Array.from({length: between(1, 2)}, () =>
        drawMember(pick(['raw', 'private', 'middleware'] as const), `g${next++}`)
      );
      globals.push({start, flag: chance(0.33) ? undefined : chance(0.5), members, imported: chance(0.4)});
    }
  }
  return {root, globals, spreads};
}

// ####### rendering #######

const HEAD = `import {addStartMiddlewares, addEndMiddlewares} from '@mionjs/router';
import type {CallContext} from '@mionjs/router';
import type {HeadersSubset, RpcError} from '@mionjs/core';
import {mion} from './mion.ts';
`;

/** Keeps only what a public client sees: no private or raw member, no group they alone filled. */
function publicOnly(entries: Entry[]): Entry[] {
  const out: Entry[] = [];
  for (const entry of entries) {
    if (entry.kind === 'group') {
      const kept = publicOnly(entry.entries);
      if (kept.length) out.push({...entry, entries: kept});
    } else if (entry.kind !== 'private' && entry.kind !== 'raw') out.push(entry);
  }
  return out;
}

/** Writes the shape as files; `stripped` drops its private and raw members (rule C3). */
export function renderChainShape(shape: ChainShape, name: string, stripped = false): Shape {
  const local: string[] = [];
  const shared: string[] = [];
  let counter = 0;
  const value = (member: Member, into: string[]): string => {
    if (!member.named) return member.source;
    const constName = `d${counter++}`;
    into.push(`const ${constName} = ${member.source};`);
    return constName;
  };
  const level = (entries: Entry[], path: string, outer: string[]): string => {
    const spread = shape.spreads.get(path);
    const items: string[] = [];
    const written = stripped ? publicOnly(entries) : entries;
    const kept = new Set(written.map((entry) => entry.key));
    const rendered = new Map(written.map((entry) => [entry.key, entry]));
    for (let index = 0; index < entries.length; index++) {
      if (spread && index === spread.at) {
        const run = entries.slice(spread.at, spread.at + spread.length).filter((entry) => kept.has(entry.key));
        if (run.length) {
          // a spread inside `shared.ts` stays there: it cannot reach a const of the routes module
          const imported = spread.imported || outer === shared;
          const into = imported ? shared : outer;
          const body = run.map((entry) => `${entry.key}: ${item(rendered.get(entry.key)!, `${path}/${entry.key}`, into)}`);
          const constName = `s${counter++}`;
          into.push(`${imported && outer !== shared ? 'export ' : ''}const ${constName} = {${body.join(', ')}};`);
          items.push(`...${constName}`);
        }
        index += spread.length - 1;
        continue;
      }
      const entry = rendered.get(entries[index].key);
      if (entry) items.push(`${entry.key}: ${item(entry, `${path}/${entry.key}`, outer)}`);
    }
    return `{${items.join(', ')}}`;
  };
  const item = (entry: Entry, path: string, into: string[]): string =>
    entry.kind === 'group' ? level(entry.entries, path, into) : value(entry, into);

  const routesObject = level(shape.root, '', local);
  const callsIn = (imported: boolean) =>
    shape.globals
      .filter((call) => call.imported === imported)
      .map((call) => {
        const members = stripped ? call.members.filter((member) => member.kind === 'middleware') : call.members;
        if (!members.length) return '';
        const list = `{${members.map((member) => `${member.key}: ${member.source}`).join(', ')}}`;
        const callee = call.start ? 'addStartMiddlewares' : 'addEndMiddlewares';
        return `${callee}(${list}${call.flag === undefined ? '' : `, ${call.flag}`});`;
      })
      .filter(Boolean);
  const sharedImports = shared.filter((line) => line.startsWith('export const s')).map((line) => line.split(' ')[2]);
  return {
    name,
    files: {
      'mion.ts': `import {createMionRouter} from '@mionjs/router';\nexport const mion = createMionRouter();\n`,
      'shared.ts': `${HEAD}${shared.join('\n')}\n${callsIn(true).join('\n')}\nexport {};\n`,
      'routes.ts': `${HEAD}import './shared.ts';\n${sharedImports.length ? `import {${sharedImports.join(', ')}} from './shared.ts';\n` : ''}${local.join('\n')}\n${callsIn(false).join('\n')}\nmion.initRoutes(${routesObject});\n`,
    },
  };
}

/** Every planted loose slot by member id: what rule C4 expects the file's `loose` lists to hold. */
export function plantedSlots(shape: ChainShape): Map<string, Slot[]> {
  const out = new Map<string, Slot[]>();
  const walk = (entries: Entry[], pointer: string[]) => {
    for (const entry of entries) {
      if (entry.kind === 'group') walk(entry.entries, [...pointer, entry.key]);
      else out.set([...pointer, entry.key].join('/'), entry.planted);
    }
  };
  walk(shape.root, []);
  for (const call of shape.globals) for (const member of call.members) out.set(member.key, member.planted);
  return out;
}
