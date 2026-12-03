package testfixtures

// RouterChainDTS is an ambient `@mionjs/router` (and the `@mionjs/core` error class it names) for the chain pass
// tests: `initRoutes` and the two global middleware functions carry the type-only `chainTypes` parameter, and
// `ChainApi` keeps every member kind with its handler as declared. RouterChainPins pins its spellings to the real
// packages/rpc-router/src/types/chainApi.ts.
const RouterChainDTS = `declare module '@mionjs/core' {
  export class RpcError<T extends string = string> extends Error { type: T }
}
declare module '@mionjs/router' {
  export interface CallContext<SharedData extends Record<string, any> = any> { shared: SharedData; path: string }
  type Handler = (...args: any[]) => any;
  type IsPromiseArm<T> = T extends PromiseLike<any> ? true : false;
  type HandlerIsAsync<H extends Handler> = true extends IsPromiseArm<ReturnType<H>> ? true : false;
  type Named<Opts, K extends PropertyKey> = Opts extends {[P in K]: infer V} ? V : undefined;
  type AlwaysRunOf<RO> =
    'alwaysRun' extends keyof RO
    ? Record<never, never> extends Pick<RO, 'alwaysRun' & keyof RO>
      ? ([RO extends {alwaysRun?: infer V} ? V : never] extends [false | undefined] ? false : boolean)
      : [Named<RO, 'alwaysRun'>] extends [true] ? true
      : [Named<RO, 'alwaysRun'>] extends [false] ? false
      : boolean
    : false;
  type Params<H> = H extends (ctx: any, ...rest: infer P) => any ? P : [];
  type HeaderParams<H> = H extends (ctx: any, headers: any, ...rest: infer P) => any ? P : [];
  type Headers<H> = H extends (ctx: any, headers: infer HS, ...rest: any[]) => any ? HS : never;
  type Parser = {params: 'clone'; return: 'clone'};
  type RouteOpts<RO> = {alwaysRun: false; parser: Parser; maxBodySize: Named<RO, 'maxBodySize'>};
  type MiddlewareOpts<RO> = {alwaysRun: AlwaysRunOf<RO>; parser: Parser; maxBodySize: Named<RO, 'maxBodySize'>};
  type OnDemandOf<Definition> = 'onDemand' extends keyof Definition ? true : false;
  export interface ChainMember<Type, H, Opts, Types, OnDemand extends boolean> {
    type: Type;
    handler: H;
    options: Opts;
    readonly types?: Types;
    onDemand: OnDemand;
  }
  export type ChainApi<Type> = {[Property in keyof Type]: ChainEntry<Type[Property]>};
  type ChainEntry<Entry> = Entry extends {type: 1; handler: infer H extends Handler; options?: infer RO}
    ? ChainMember<1, H, RouteOpts<RO>, {params: Params<H>; return: Awaited<ReturnType<H>>; headers: never; isAsync: HandlerIsAsync<H>}, OnDemandOf<Entry>>
    : Entry extends {type: 3; handler: infer H extends Handler; options?: infer RO}
    ? ChainMember<3, H, MiddlewareOpts<RO>, {params: HeaderParams<H>; return: Awaited<ReturnType<H>>; headers: Headers<H>; isAsync: HandlerIsAsync<H>}, OnDemandOf<Entry>>
    : Entry extends {type: 2; handler: infer H extends Handler; options?: infer RO}
    ? ChainMember<2, H, MiddlewareOpts<RO>, {params: Params<H>; return: Awaited<ReturnType<H>>; headers: never; isAsync: HandlerIsAsync<H>}, OnDemandOf<Entry>>
    : Entry extends {type: 4; handler: infer H extends Handler; options?: infer RO}
    ? ChainMember<4, H, {alwaysRun: AlwaysRunOf<RO>}, {params: []; return: ReturnType<H>; headers: never; isAsync: HandlerIsAsync<H>}, OnDemandOf<Entry>>
    : ChainApi<Entry>;
  export interface ChainTypes<R, O, T> {
    readonly routes?: ChainApi<R>;
    readonly router?: O;
    readonly shared?: SharedOf<T>;
  }
  // the stub's routers carry the shared data type itself, the real one a {shared} wrapper
  type SharedOf<T> = T;
  export type PublicApi<R> = {
    [K in keyof R]: R[K] extends {type: infer T; handler: infer H extends Handler}
      ? {type: T; handler: H; options: {alwaysRun: false}; types?: {params: Params<H>; return: Awaited<ReturnType<H>>; headers: never; isAsync: false}}
      : PublicApi<R[K]>;
  };
  export interface MionRouter<O, T> {
    initRoutes<R>(routes: R, buildVersion?: string, chainTypes?: ChainTypes<R, O, T>): PublicApi<R>;
  }
  export function createMionRouter<const O = {}, S = never>(opts?: O): MionRouter<O, S>;
  export function addStartMiddlewares<const M>(middlewaresDef: M, appendBeforeExisting?: boolean, chainTypes?: ChainTypes<M, never, never>): void;
  export function addEndMiddlewares<const M>(middlewaresDef: M, prependAfterExisting?: boolean, chainTypes?: ChainTypes<M, never, never>): void;
  export function markOnDemand<Def extends object>(def: Def): Def & {readonly onDemand?: true};
}
`

// RouterChainPins are the spellings RouterChainDTS shares with the real chain types, checked by a test.
var RouterChainPins = []struct{ File, Spelling string }{
	{"packages/rpc-router/src/types/mionRouter.ts", "chainTypes?: ChainTypes<R, O, T>"},
	{"packages/rpc-router/src/router.ts", "chainTypes?: ChainTypes<M, never, never>"},
	{"packages/rpc-router/src/types/chainApi.ts", "readonly routes?: ChainApi<R>;"},
	{"packages/rpc-router/src/types/chainApi.ts", "{[Property in keyof Type]: ChainEntry<Type[Property]>};"},
	{"packages/rpc-router/src/types/chainApi.ts", "type ChainEntry<Entry> = Entry extends {"},
	{"packages/rpc-router/src/types/chainApi.ts", "readonly router?: O;"},
	{"packages/rpc-router/src/types/chainApi.ts", "readonly shared?: SharedOf<T>;"},
	{"packages/rpc-router/src/types/resolvedOptions.ts", "? Record<never, never> extends Pick<RO, 'alwaysRun' & keyof RO>"},
	{"packages/rpc-router/src/types/chainApi.ts", "readonly types?: Types;"},
	{"packages/rpc-router/src/types/chainApi.ts", "onDemand: OnDemand;"},
	{"packages/rpc-router/src/types/chainApi.ts", "type OnDemandOf<Definition> = 'onDemand' extends keyof Definition ? true : false;"},
	{"packages/rpc-router/src/types/chainApi.ts", "params: [];"},
	{"packages/rpc-router/src/types/mionRouter.ts", "chainTypes?: ChainTypes<R, O, T>"},
	{"packages/rpc-router/src/router.ts", "chainTypes?: ChainTypes<M, never, never>"},
}
