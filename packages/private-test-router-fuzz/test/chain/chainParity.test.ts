// The build's chain.json equals the chain the running router builds, one router shape per case.
import fs from 'node:fs';
import path from 'node:path';
import {describe, expect, it} from 'vitest';
import {
  buildShape,
  compareChains,
  hasBinary,
  loadShape,
  readChainFile,
  removeShape,
  type Built,
  type RawMemberRow,
  type RouterRow,
  type Shape,
  type TypedMemberRow,
} from './chainParityHarness.ts';

const register = hasBinary() ? it : it.skip;
const ROUTER = `import {createMionRouter, addStartMiddlewares, addEndMiddlewares} from '@mionjs/router';\n`;

/** Builds, loads and compares one shape; hands back both sides for the case's own checks. */
async function parity(shape: Shape): Promise<{built: Built; row: RouterRow; diffs: string[]; thrown?: Error}> {
  const built = buildShape(shape);
  try {
    const runtime = await loadShape(built);
    const row = built.chain.routers.find((router) => router.file === 'src/routes.ts');
    if (!row) throw new Error(`no router entry for src/routes.ts in:\n${built.chainText}`);
    const diffs = runtime.thrown ? [] : compareChains(runtime.router, row, built.manifest);
    return {built, row, diffs, thrown: runtime.thrown};
  } finally {
    removeShape(built);
  }
}

async function expectParity(shape: Shape): Promise<RouterRow> {
  const {row, diffs, thrown} = await parity(shape);
  if (thrown) throw thrown;
  expect(diffs).toEqual([]);
  expect(row.unproven).toEqual([]);
  expect(row.complete).toBe(true);
  return row;
}

const MION_MODULE = `import {createMionRouter} from '@mionjs/router';\nexport const mion = createMionRouter();\n`;
const routes = (body: string, head = ''): Shape['files'] => ({'routes.ts': ROUTER + head + body});

describe('chain parity: the build chain equals the runtime chain', () => {
  register('every handler kind alone', async () => {
    const row = await expectParity({
      name: 'kinds',
      files: routes(`import {HeadersSubset, RpcError} from '@mionjs/core';
const mion = createMionRouter();
mion.initRoutes({
  priv: mion.middleware((ctx): void => {}),
  pub: mion.middleware((ctx, token: string): void => {}),
  head: mion.headersMiddleware((ctx, h: HeadersSubset<'authorization'>): void => {}),
  raw: mion.rawMiddleware((ctx): void => {}),
  get: mion.route((ctx, id: number): {id: number} => ({id})),
  q: mion.query((ctx): string => 'q'),
  m: mion.mutation((ctx, a?: string): RpcError<'no'> | void => undefined),
});
`),
    });
    expect(row.routes.get.methods).toEqual([
      'mionDeserializeRequest',
      'priv',
      'pub',
      'head',
      'raw',
      'get',
      'mionSerializeResponse',
    ]);
    expect((row.members.head as TypedMemberRow).headerNames).toEqual(['authorization']);
    expect(row.members.priv.isPublic).toBe(false);
    expect(row.members.m.returnsError).toBe(true);
    expect((row.members.raw as RawMemberRow).rawRequestType).toBe('none');
    expect(row.members.raw).not.toHaveProperty('paramsId');
  });

  register('three levels with pre and post middlewares at each', async () => {
    const row = await expectParity({
      name: 'nesting',
      files: routes(`const mion = createMionRouter();
const mw = (name: string) => mion.middleware((ctx, value?: string): void => {});
mion.initRoutes({
  a1: mion.middleware((ctx, a?: number): void => {}),
  l1: {
    b1: mion.middleware((ctx, b?: number): void => {}),
    l2: {
      c1: mion.middleware((ctx, c?: number): void => {}),
      leaf: mion.route((ctx): number => 1),
      c2: mion.middleware((ctx, c?: number): void => {}),
    },
    b2: mion.middleware((ctx, b?: number): void => {}),
  },
  a2: mion.middleware((ctx, a?: number): void => {}),
});
void mw;
`),
    });
    expect(row.routes['l1/l2/leaf'].methods).toEqual([
      'mionDeserializeRequest',
      'a1',
      'l1/b1',
      'l1/l2/c1',
      'l1/l2/leaf',
      'l1/l2/c2',
      'l1/b2',
      'a2',
      'mionSerializeResponse',
    ]);
  });

  register(
    'private middlewares the manifest leaves out as the router does: async ones too, never one returning an error',
    async () => {
      const row = await expectParity({
        name: 'privateForms',
        files: routes(`import type {RpcError} from '@mionjs/core';
const mion = createMionRouter();
mion.initRoutes({
  sync: mion.middleware((ctx): void => {}),
  lazy: mion.middleware(async (ctx): Promise<void> => {}, {alwaysRun: true}),
  fails: mion.middleware((ctx): RpcError<'no'> | void => undefined),
  lazyFails: mion.middleware(async (ctx): Promise<RpcError<'no'> | void> => undefined),
  data: mion.middleware((ctx): string => 's'),
  r: mion.route((ctx): number => 1),
});
`),
      });
      expect(['sync', 'lazy', 'fails', 'lazyFails', 'data'].map((id) => row.members[id].isPublic)).toEqual([
        false,
        false,
        true,
        true,
        true,
      ]);
    }
  );

  register('a middleware between two routes, a route between two middlewares', async () => {
    await expectParity({
      name: 'between',
      files: routes(`const mion = createMionRouter();
mion.initRoutes({
  r1: mion.route((ctx): number => 1),
  m1: mion.middleware((ctx, a?: number): void => {}),
  r2: mion.route((ctx): number => 2),
  m2: mion.middleware((ctx, b?: number): void => {}),
  r3: mion.route((ctx): number => 3),
  r4: mion.route((ctx): number => 4),
});
`),
    });
  });

  register('start and end middlewares: default and false flags, two calls each, a typed one with params', async () => {
    const row = await expectParity({
      name: 'globals',
      files: routes(`const mion = createMionRouter();
const s1 = mion.rawMiddleware((ctx): void => {}, {alwaysRun: true});
const s2 = mion.middleware((ctx, token?: string): void => {});
const e1 = mion.rawMiddleware((ctx): void => {});
const e2 = mion.middleware((ctx): void => {});
addStartMiddlewares({s1});
addStartMiddlewares({s2}, false);
addEndMiddlewares({e1});
addEndMiddlewares({e2}, false);
mion.initRoutes({hello: mion.route((ctx): string => 'hi')});
`),
    });
    expect(row.start).toEqual(['s1', 'mionDeserializeRequest', 's2']);
    expect(row.end).toEqual(['e2', 'mionSerializeResponse', 'e1']);
  });

  register("a user middleware under mion's own start and end keys replaces mion's", async () => {
    const row = await expectParity({
      name: 'globalsReplaceOwn',
      files: routes(`const mion = createMionRouter();
addStartMiddlewares({mionDeserializeRequest: mion.rawMiddleware((ctx): void => {})}, false);
addEndMiddlewares({mionSerializeResponse: mion.middleware((ctx): void => {})});
mion.initRoutes({hello: mion.route((ctx): string => 'hi')});
`),
    });
    expect(row.start).toEqual(['mionDeserializeRequest']);
    expect(row.members.mionDeserializeRequest.internal).toBeFalsy();
    expect(row.members.mionSerializeResponse.internal).toBeFalsy();
  });

  register('a global middleware imported from another module, in module order', async () => {
    const row = await expectParity({
      name: 'globalsImported',
      files: {
        'mion.ts': MION_MODULE,
        'a.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
export const a = mion.rawMiddleware((ctx): void => {});
addStartMiddlewares({a});
`,
        'b.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
import './a.ts';
export const b = mion.rawMiddleware((ctx): void => {});
addStartMiddlewares({b});
`,
        'routes.ts': `import {mion} from './mion.ts';
import './b.ts';
mion.initRoutes({hello: mion.route((ctx): string => 'hi')});
`,
      },
    });
    expect(row.start).toEqual(['b', 'a', 'mionDeserializeRequest']);
  });

  register('the docs example, as written', async () => {
    const source = fs.readFileSync(
      path.resolve(__dirname, '../../../private-examples/src/router/middlewares-failed-requests.ts'),
      'utf8'
    );
    const row = await expectParity({name: 'docsExample', files: {'routes.ts': source}});
    expect(row.start).toEqual(['rateLimit', 'loadSession', 'mionDeserializeRequest']);
    expect(row.end).toEqual(['mionSerializeResponse', 'accessLog']);
    expect(row.members.rateLimit.options.alwaysRun).toBe(true);
  });

  register('alwaysRun on each kind', async () => {
    const row = await expectParity({
      name: 'alwaysRun',
      files: routes(`import {HeadersSubset} from '@mionjs/core';
const mion = createMionRouter();
mion.initRoutes({
  m: mion.middleware((ctx): void => {}, {alwaysRun: true}),
  h: mion.headersMiddleware((ctx, h: HeadersSubset<'x-a'>): void => {}, {alwaysRun: true}),
  r: mion.rawMiddleware((ctx): void => {}, {alwaysRun: true}),
  route: mion.route((ctx): number => 1),
});
`),
    });
    for (const id of ['m', 'h', 'r']) expect(row.members[id].options.alwaysRun).toBe(true);
  });

  register('mion middlewares at the root: metadata (on demand), sync routes and a security middleware', async () => {
    const row = await expectParity({
      name: 'mionMiddlewares',
      files: routes(`import {mionFetchMetadata, mionSyncRoutes, mionSecurity} from '@mionjs/router/middlewares';
const mion = createMionRouter();
mion.initRoutes({
  mionFetchMetadata,
  mionSyncRoutes,
  security: mionSecurity({origins: ['https://a.example']}),
  hello: mion.route((ctx): string => 'hi'),
});
`),
    });
    expect(row.members.mionFetchMetadata.onDemand).toBe(true);
    expect(row.members.mionSyncRoutes.onDemand).toBe(false);
  });

  register('a spread copy of an on-demand middleware is not on demand, as at runtime', async () => {
    const row = await expectParity({
      name: 'onDemandCopy',
      files: routes(`import {mionFetchMetadata} from '@mionjs/router/middlewares';
const mion = createMionRouter();
const copied = {...mionFetchMetadata};
mion.initRoutes({inline: {...mionFetchMetadata}, copied, hello: mion.route((ctx): string => 'hi')});
`),
    });
    expect(row.members.inline.onDemand).toBe(false);
    expect(row.members.copied.onDemand).toBe(false);
  });

  register('routes built with spreads, local and imported, keep JS order (finding 1)', async () => {
    const row = await expectParity({
      name: 'spreads',
      files: {
        'mion.ts': MION_MODULE,
        'shared.ts': `import {mion} from './mion.ts';
export const a = {m1: mion.middleware((ctx, x?: number): void => {})};
`,
        'routes.ts': `import {mion} from './mion.ts';
import {a} from './shared.ts';
const b = {m2: mion.middleware((ctx, y?: number): void => {})};
const routes = {r: mion.route((ctx): number => 1)};
mion.initRoutes({...b, ...a, ...routes});
`,
      },
    });
    expect(row.routes.r.methods).toEqual(['mionDeserializeRequest', 'm2', 'm1', 'r', 'mionSerializeResponse']);
  });

  register('destructured helpers and a destructured initRoutes (finding 2)', async () => {
    const {built, row, diffs} = await parity({
      name: 'destructured',
      files: routes(`const {route, middleware, initRoutes} = createMionRouter();
initRoutes({m: middleware((ctx, a?: number): void => {}), r: route((ctx, id: number): number => id)});
`),
    });
    expect(diffs).toEqual([]);
    expect(row.complete).toBe(true);
    expect(built.manifestText).toBeDefined();
    expect(Object.keys(built.manifest!.methods).sort()).toEqual(['m', 'r']);
  });

  register('router options', async () => {
    const row = await expectParity({
      name: 'routerOptions',
      files: routes(`const mion = createMionRouter({
  basePath: 'api/v1',
  suffix: '.json',
  parser: {params: 'compact', return: 'compact'},
  sanitizeParams: true,
  alwaysAwait: false,
  maxBodySizeFactor: 3,
});
mion.initRoutes({
  m: mion.middleware((ctx, a: [number, number]): void => {}),
  r: mion.route((ctx, id: number, flag: boolean): number => id),
});
`),
    });
    expect(row.router).toMatchObject({basePath: 'api/v1', suffix: '.json', alwaysAwait: false, maxBodySizeFactor: 3});
    expect(row.routes.r.path).toBe('/api/v1/r.json');
    expect(row.routes.r.declaredBodySize).not.toBeNull();
  });

  register('a shared data factory: typed, or loose at its first level', async () => {
    const typed = await expectParity({
      name: 'sharedTyped',
      files: routes(`const mion = createMionRouter({sharedDataFactory: () => ({user: {name: ''}})});
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
    });
    expect(typed.router.sharedDataFactory).toBe(true);
    expect(typed.router.sharedLoose).toBe(false);
    const loose = await expectParity({
      name: 'sharedLoose',
      files: routes(`const mion = createMionRouter({sharedDataFactory: () => ({user: {} as any, id: 1})});
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
    });
    expect(loose.router.sharedLoose).toBe(true);
    expect(loose.complete).toBe(true);
  });

  register('route options: parser, maxBodySize and added handler keys', async () => {
    const row = await expectParity({
      name: 'routeOptions',
      files: routes(`import {createMionRouter as typed} from '@mionjs/router';
const mion = typed.withTypes<{handler: {cors?: boolean}}>()();
mion.initRoutes({
  r: mion.route((ctx, id: number): number => id, {parser: {params: 'compact', return: 'clone'}, maxBodySize: 512, cors: false}),
  s: mion.route((ctx, name: string): string => name),
});
`),
    });
    expect(row.routes.r.declaredBodySize).toBe(512);
    expect(row.members.r.options).toMatchObject({cors: false, maxBodySize: 512});
  });

  register('async forms of typed and raw members', async () => {
    const row = await expectParity({
      name: 'async',
      files: routes(`const mion = createMionRouter();
mion.initRoutes({
  rawAsync: mion.rawMiddleware(async (ctx): Promise<void> => {}),
  rawPromise: mion.rawMiddleware((ctx): Promise<void> => Promise.resolve()),
  rawSync: mion.rawMiddleware((ctx): void => {}),
  mAsync: mion.middleware(async (ctx, a?: number): Promise<void> => {}),
  mPromise: mion.middleware((ctx, a?: number): Promise<void> => Promise.resolve()),
  r: mion.route((ctx): number => 1),
});
`),
    });
    expect([row.members.rawAsync.isAsync, row.members.rawPromise.isAsync, row.members.rawSync.isAsync]).toEqual([
      true,
      true,
      false,
    ]);
    expect([row.members.mAsync.isAsync, row.members.mPromise.isAsync]).toEqual([true, true]);
  });

  register('raw request and response: class typed, or loose without an annotation', async () => {
    const row = await expectParity({
      name: 'rawParams',
      compilerOptions: {noImplicitAny: false},
      files: routes(`import {IncomingMessage, ServerResponse} from 'node:http';
const mion = createMionRouter();
mion.initRoutes({
  typed: mion.rawMiddleware((ctx, request: IncomingMessage, response: ServerResponse): void => {}),
  loose: mion.rawMiddleware((ctx, request): void => {
    void request.url;
  }),
  r: mion.route((ctx): number => 1),
});
`),
    });
    const typed = row.members.typed as RawMemberRow;
    expect([typed.rawRequestType, typed.rawResponseType, typed.loose]).toEqual(['class', 'class', []]);
    const loose = row.members.loose as RawMemberRow;
    expect([loose.rawRequestType, loose.rawResponseType]).toEqual(['loose', 'none']);
    expect(loose.loose.map((slot) => slot.slot)).toEqual(['rawRequest']);
  });

  register('a handler declaring CallContext<any> lists a loose context and stays complete', async () => {
    const row = await expectParity({
      name: 'looseContext',
      files: routes(`import type {CallContext} from '@mionjs/router';
const mion = createMionRouter();
mion.initRoutes({r: mion.route((ctx: CallContext<any>): number => 1), s: mion.route((ctx): number => 2)});
`),
    });
    expect(row.members.r.loose.map((slot) => slot.slot)).toEqual(['context']);
    expect(row.members.s.loose).toEqual([]);
  });

  register('a static build of a bare CallContext app with no factory lists no loose shared data', async () => {
    const built = buildShape({
      name: 'bareContextStatic',
      emitMode: 'static',
      files: routes(`import type {CallContext} from '@mionjs/router';
const mion = createMionRouter();
mion.initRoutes({r: mion.route((ctx: CallContext, id: number): number => id), m: mion.middleware((ctx: CallContext): void => {})});
`),
    });
    try {
      const row = built.chain.routers.find((router) => router.file === 'src/routes.ts')!;
      expect(built.diagnostics).not.toContain('static-');
      expect(row.complete).toBe(true);
      expect(row.router.sharedLoose).toBe(false);
      expect(row.members.r.loose).toEqual([]);
      expect(row.members.m.loose).toEqual([]);
    } finally {
      removeShape(built);
    }
  });

  register('a batch merges the build rows the way the runtime does', async () => {
    const built = buildShape({
      name: 'batch',
      files: routes(`const mion = createMionRouter();
addStartMiddlewares({s: mion.rawMiddleware((ctx): void => {})});
mion.initRoutes({
  a1: mion.middleware((ctx, a?: number): void => {}),
  users: {u1: mion.middleware((ctx, b?: number): void => {}), get: mion.route((ctx, id: number): number => id)},
  orders: {list: mion.route((ctx): number[] => [])},
});
`),
    });
    try {
      const {router} = await loadShape(built);
      router.registerBatches({b1: {routes: ['users/get', 'orders/list']}});
      const merged = router.getBatchExecutionChain(undefined, router.getRouterOptions(), 'id=b1');
      const row = built.chain.routers[0];
      const edges = new Set([...row.start, ...row.end]);
      const middle: string[] = [];
      for (const id of ['users/get', 'orders/list'])
        for (const method of row.routes[id].methods) if (!edges.has(method) && !middle.includes(method)) middle.push(method);
      expect(merged?.methods.map((method) => method.id)).toEqual([...row.start, ...middle, ...row.end]);
    } finally {
      removeShape(built);
    }
  });

  register("mion's own members: the two defaults, the two internal routes and the two throwers", async () => {
    const internal = await expectParity({
      name: 'internalTable',
      files: routes(`const mion = createMionRouter();
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
    });
    for (const id of [
      'mionDeserializeRequest',
      'mionSerializeResponse',
      'mion@notFound',
      'mion@batchNotFound',
      '@thrownErrors',
      'mion@platformError',
    ])
      expect(internal.members[id].internal).toBe(true);
    expect(Object.keys(internal.routes).sort()).toEqual(['@thrownErrors', 'mion@platformError', 'r']);
  });
});

describe('chain parity: what the build cannot prove', () => {
  const unproven = async (shape: Shape, code: string, absentRoute = 'r') => {
    const {built, row, diffs, thrown} = await parity(shape);
    if (thrown) throw thrown;
    expect(diffs).toEqual([]);
    expect(row.complete).toBe(false);
    expect(row.unproven.map((entry) => entry.code)).toContain(code);
    // the default build writes the finding but does not report it
    expect(built.diagnostics).not.toContain('static-chain-');
    expect(row.routes[absentRoute]).toBeUndefined();
  };

  register('an add call inside a function', () =>
    unproven(
      {
        name: 'addInFunction',
        files: routes(`const mion = createMionRouter();
function setup() {
  addStartMiddlewares({s: mion.rawMiddleware((ctx): void => {})});
}
setup();
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('an add call in a module only reached by a dynamic import', () =>
    unproven(
      {
        name: 'addAfterDynamicImport',
        files: {
          'mion.ts': MION_MODULE,
          'late.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
addStartMiddlewares({late: mion.rawMiddleware((ctx): void => {})});
`,
          'routes.ts': `import {mion} from './mion.ts';
await import('./late.ts');
mion.initRoutes({r: mion.route((ctx): number => 1)});
`,
        },
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('an add call in a module whose import the emitted JS drops (no binding used)', () =>
    unproven(
      {
        name: 'addInDroppedImport',
        files: {
          'mion.ts': MION_MODULE,
          'dropped.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
export const unused = 1;
addStartMiddlewares({never: mion.rawMiddleware((ctx): void => {})});
`,
          'routes.ts': `import {mion} from './mion.ts';
import {unused} from './dropped.ts';
mion.initRoutes({r: mion.route((ctx): number => 1)});
`,
        },
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('an outside module imports a start module first', () =>
    unproven(
      {
        name: 'outsideImportFirst',
        files: {
          'mion.ts': MION_MODULE,
          'g1.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
addStartMiddlewares({g1: mion.rawMiddleware((ctx): void => {})});
`,
          'g2.ts': `import {addStartMiddlewares} from '@mionjs/router';
import {mion} from './mion.ts';
addStartMiddlewares({g2: mion.rawMiddleware((ctx): void => {})});
`,
          'routes.ts': `import {mion} from './mion.ts';
import './g1.ts';
import './g2.ts';
mion.initRoutes({r: mion.route((ctx): number => 1)});
`,
          'main.ts': `import './g2.ts';
import './routes.ts';
`,
        },
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('a list built at runtime', () =>
    unproven(
      {
        name: 'runtimeList',
        files: routes(`const mion = createMionRouter();
const list: Record<string, ReturnType<typeof mion.rawMiddleware>> = {};
list['s'] = mion.rawMiddleware((ctx): void => {});
addStartMiddlewares(list);
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('a flag that is not a literal', () =>
    unproven(
      {
        name: 'nonLiteralFlag',
        files: routes(`const mion = createMionRouter();
const first = Math.random() > 2;
addStartMiddlewares({s: mion.rawMiddleware((ctx): void => {})}, first);
mion.initRoutes({r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-global-middlewares-unproven'
    )
  );

  register('routes from a function call at a level holding a middleware', () =>
    unproven(
      {
        name: 'routesFromCall',
        files: routes(`const mion = createMionRouter();
const make = () => ({m: mion.middleware((ctx, a?: number): void => {}), r: mion.route((ctx): number => 1)});
mion.initRoutes(make());
`),
      },
      'static-chain-order-unproven'
    )
  );

  register('a widened alwaysRun', () =>
    unproven(
      {
        name: 'widenedAlwaysRun',
        files: routes(`const mion = createMionRouter();
const always: boolean = Date.now() > 0;
const base = mion.middleware((ctx): void => {});
mion.initRoutes({m: {...base, options: {...base.options, alwaysRun: always}}, r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-option-widened'
    )
  );

  register('a raw middleware given a computed options value', () =>
    unproven(
      {
        name: 'computedRawOptions',
        files: routes(`import type {RawMiddlewareOptions} from '@mionjs/router';
const mion = createMionRouter();
const options: RawMiddlewareOptions = {alwaysRun: true};
mion.initRoutes({m: mion.rawMiddleware((ctx): void => {}, options), r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-option-widened'
    )
  );

  register('a generic wrapper around initRoutes', () =>
    unproven(
      {
        name: 'genericWrapper',
        files: routes(`import type {Routes} from '@mionjs/router';
const mion = createMionRouter();
function start<R extends Routes>(routes: R) {
  return mion.initRoutes(routes);
}
start({m: mion.middleware((ctx, a?: number): void => {}), r: mion.route((ctx): number => 1)});
`),
      },
      'static-chain-routes-unreadable'
    )
  );
});

describe('chain parity: routes the runtime refuses at start', () => {
  const refused = async (name: string, body: string) => {
    const {row, thrown} = await parity({name, files: routes(body)});
    expect(thrown).toBeInstanceOf(Error);
    expect(row.complete).toBe(false);
    expect(row.unproven.map((entry) => entry.code)).toContain('static-chain-routes-unreadable');
  };

  register('a numeric key', () =>
    refused('numericKey', `const mion = createMionRouter();\nmion.initRoutes({'12': mion.route((ctx): number => 1)});\n`)
  );
  register('a reserved name', () =>
    refused('reservedName', `const mion = createMionRouter();\nmion.initRoutes({then: mion.route((ctx): number => 1)});\n`)
  );
  register('an on-demand middleware below the root', () =>
    refused(
      'onDemandNested',
      `import {mionFetchMetadata} from '@mionjs/router/middlewares';
const mion = createMionRouter();
mion.initRoutes({users: {mionFetchMetadata, r: mion.route((ctx): number => 1)}});
`
    )
  );
});

describe('chain parity: the compare fails when the file is wrong', () => {
  register('negative control: two swapped ids in a chain', async () => {
    const built = buildShape({
      name: 'negative',
      files: routes(`const mion = createMionRouter();
mion.initRoutes({m1: mion.middleware((ctx, a?: number): void => {}), m2: mion.middleware((ctx, b?: number): void => {}), r: mion.route((ctx): number => 1)});
`),
    });
    try {
      const {router} = await loadShape(built);
      const row = readChainFile(built.chainText).routers[0];
      expect(compareChains(router, row, built.manifest)).toEqual([]);
      const methods = row.routes.r.methods;
      [methods[1], methods[2]] = [methods[2], methods[1]];
      expect(compareChains(router, row, built.manifest).join('\n')).toMatch(/route r methods/);
    } finally {
      removeShape(built);
    }
  });

  register('the strict reader refuses a missing or an extra key', async () => {
    const built = buildShape({
      name: 'strict',
      files: routes(`const mion = createMionRouter();\nmion.initRoutes({r: mion.route((ctx): number => 1)});\n`),
    });
    try {
      const file = JSON.parse(built.chainText);
      delete file.routers[0].members.r.paramsId;
      expect(() => readChainFile(JSON.stringify(file))).toThrow(/keys/);
      const extra = JSON.parse(built.chainText);
      extra.routers[0].members.r.extra = 1;
      expect(() => readChainFile(JSON.stringify(extra))).toThrow(/keys/);
    } finally {
      removeShape(built);
    }
  });
});
