/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {BUILD_VERSION_HEADER, FatalError, StatusCodes} from '@mionjs/core';
import {middleware} from '../lib/handlers.ts';
import {endChain} from '../lib/dispatchError.ts';
import {MION_SERVER_NAME} from '../constants.ts';
import type {CallContext} from '../types/context.ts';
import type {HeadersMethod, MethodsExecutionChain} from '../types/remoteMethods.ts';
import type {MionCorsSettings, MionSecurityHandlerOptions, MionSecurityOptions} from '../types/general.ts';

/** mion's own response headers the client reads */
const MION_EXPOSED_HEADERS = ['x-rpc-error', BUILD_VERSION_HEADER];
const QUERY_METHODS: readonly string[] = ['GET', 'HEAD', 'POST'];
const POST_ONLY: readonly string[] = ['POST'];

/** Place it first: a preflight carries none of the app's headers.
 *  `alwaysRun`, so an error answer still carries the CORS headers. */
export function mionSecurity(options?: MionSecurityOptions & {origins?: OriginsList}): ReturnType<typeof listSecurity>;
export function mionSecurity(options: MionSecurityOptions & {origins: OriginsLookup}): ReturnType<typeof lookupSecurity>;
export function mionSecurity(options: MionSecurityOptions): ReturnType<typeof listSecurity | typeof lookupSecurity>;
export function mionSecurity(options: MionSecurityOptions = {}) {
  const {origins} = options;
  const parts = securityParts(options);
  return typeof origins === 'function' ? lookupSecurity(origins, parts) : listSecurity(origins, parts);
}

type OriginsList = Exclude<MionSecurityOptions['origins'], OriginsLookup>;
type OriginsLookup = Extract<MionSecurityOptions['origins'], (...args: never[]) => unknown>;
type SecurityParts = ReturnType<typeof securityParts>;

/** Only a lookup may be async: a list never pays for a promise. */
function lookupSecurity(origins: OriginsLookup, {prepare, respond}: SecurityParts) {
  return middleware(
    async (ctx: CallContext): Promise<ReturnType<SecurityParts['respond']>> => {
      const {origin, sameOrigin, ask} = prepare(ctx);
      const trusted = ask ? await origins(ctx, ask) : false;
      return respond(ctx, origin, trusted, sameOrigin);
    },
    {alwaysRun: true}
  );
}

function listSecurity(origins: OriginsList, {prepare, respond}: SecurityParts) {
  const allowed = new Set(origins === '*' || origins === undefined ? [] : origins);
  return middleware(
    (ctx: CallContext): ReturnType<SecurityParts['respond']> => {
      const {origin, sameOrigin, ask} = prepare(ctx);
      const trusted = !!ask && (origins === '*' || allowed.has(ask));
      return respond(ctx, origin, trusted, sameOrigin);
    },
    {alwaysRun: true}
  );
}

function securityParts(options: MionSecurityOptions) {
  const {origins} = options;
  const cors = options.cors || undefined;
  // `!== false`, so a missing config value never turns a check off
  const csrfOptions = options.csrf;
  const csrf =
    csrfOptions === false
      ? undefined
      : {
          crossOrigin: csrfOptions?.crossOrigin !== false,
          methodByIntent: csrfOptions?.methodByIntent !== false,
        };
  if (cors && origins === undefined) throw new Error('mionSecurity: `cors` needs the `origins` allowed to read answers.');
  // any origin echoed with cookies would let every site read the user's answers
  if (cors?.credentials && origins === '*')
    throw new Error("mionSecurity: `cors.credentials` needs the allowed origins listed, never '*'.");
  const maxAge = cors?.maxAge === undefined ? undefined : String(cors.maxAge);
  // a preflight's answer depends only on the origin; the headers a chain reads change only a real answer
  const preflightVary: readonly string[] = cors ? ['Origin'] : [];
  // built on a chain's first request; keyed by the chain itself: not-found and batch chains carry no id
  const chainRules = new WeakMap<MethodsExecutionChain, ReturnType<typeof describeChain>>();

  /** Asks only when the answer matters: always with CORS, else a cross-site request with no error yet.
   *  `null` is a sandboxed page's origin: never trusted. */
  function prepare(ctx: CallContext) {
    const {headers, method} = ctx.request;
    const origin = headers.get('origin');
    const sameOrigin =
      !csrf?.crossOrigin || method === 'GET' || method === 'HEAD' || method === 'OPTIONS' || isPlainlySameOrigin(headers);
    const matters = !!cors || (!sameOrigin && !ctx.response.hasErrors);
    const ask = origin && origin !== 'null' && matters ? origin : undefined;
    return {origin, sameOrigin, ask};
  }

  function respond(ctx: CallContext, origin: string | null | undefined, trusted: boolean, sameOrigin: boolean) {
    const {request, response, executionChain} = ctx;
    const method = request.method;
    let rules = chainRules.get(executionChain);
    if (!rules) chainRules.set(executionChain, (rules = describeChain(executionChain, cors)));
    // mion answers only JSON: a browser must never guess another type from the body
    response.headers.set('x-content-type-options', 'nosniff');
    // the default names the framework to anyone scanning for it
    if (response.headers.get('server') === MION_SERVER_NAME) response.headers.delete('server');

    // a shared cache missing a request header the answer depends on serves one user's answer to another
    const vary = method === 'OPTIONS' ? preflightVary : rules.vary;
    if (vary.length) addVary(response.headers, vary);

    if (cors) {
      if (origin && trusted) {
        response.headers.set('access-control-allow-origin', origin);
        if (cors.credentials) response.headers.set('access-control-allow-credentials', 'true');
        if (method !== 'OPTIONS') {
          response.headers.set('access-control-expose-headers', rules.exposeHeaders);
        } else if (request.headers.has('access-control-request-method')) {
          response.headers.set('access-control-allow-methods', rules.allowMethods);
          response.headers.set('access-control-allow-headers', rules.allowHeaders);
          if (maxAge !== undefined) response.headers.set('access-control-max-age', maxAge);
        }
      }
    }
    // RFC 9112: answer 400 and close, or a proxy reading the length another way sends the leftover bytes as a request
    if (hasUnclearLength(request.headers)) {
      response.headers.set('connection', 'close');
      return new FatalError({
        statusCode: StatusCodes.BAD_REQUEST,
        type: 'unclear-body-length',
        publicMessage: 'Bad Request: invalid content-length or transfer-encoding.',
      });
    }
    // a preflight never reaches a route; a disallowed one gets no CORS headers, so the browser blocks the call
    if (method === 'OPTIONS') return endChain(ctx);
    if (!csrf || response.hasErrors) return;

    if (csrf.methodByIntent && rules.acceptedMethods && !rules.acceptedMethods.includes(method)) {
      const allowed = rules.acceptedMethods.join(', ');
      response.headers.set('allow', allowed);
      return new FatalError({
        statusCode: StatusCodes.METHOD_NOT_ALLOWED,
        type: 'method-not-allowed',
        publicMessage: `The route accepts only ${allowed}.`,
      });
    }
    if (method === 'GET' || method === 'HEAD') return;
    if (!sameOrigin && !trusted)
      return new FatalError({
        statusCode: StatusCodes.FORBIDDEN,
        type: 'cross-origin-request-refused',
        publicMessage: 'Cross-origin request refused.',
      });
    // mion reads every body as JSON: a form or a typeless fetch another site sends could parse as a call
    if (!isJsonContentType(request.headers.get('content-type')))
      return new FatalError({
        statusCode: StatusCodes.UNSUPPORTED_MEDIA_TYPE,
        type: 'unsupported-media-type',
        publicMessage: 'Unsupported Media Type: send the body as application/json.',
      });
  }

  return {prepare, respond};
}

/** Mirrors Go 1.25 CrossOriginProtection; a caller sending neither header is no browser: no cookie to abuse */
function isPlainlySameOrigin(headers: CallContext['request']['headers']): boolean {
  const site = headers.get('sec-fetch-site');
  if (site) return site === 'same-origin' || site === 'none';
  const origin = headers.get('origin');
  if (!origin) return true;
  if (origin === 'null') return false;
  try {
    return new URL(origin).host === headers.get('host');
  } catch {
    return false;
  }
}

function addVary(headers: CallContext['response']['headers'], names: readonly string[]): void {
  const vary = headers.get('vary');
  if (!vary) return headers.set('vary', names.join(', '));
  const present = vary
    .toLowerCase()
    .split(',')
    .map((name) => name.trim());
  if (present.includes('*')) return;
  const missing = names.filter((name) => !present.includes(name.toLowerCase()));
  if (missing.length) headers.set('vary', `${vary}, ${missing.join(', ')}`);
}

/** A repeated or non-numeric content-length, or a transfer-encoding other than chunked: some servers (uWS) read
 *  these loosely, taking the first length or treating any coding as chunked */
function hasUnclearLength(headers: CallContext['request']['headers']): boolean {
  const length = headers.get('content-length');
  if (length != null && !DECIMAL_LENGTH.test(length)) return true;
  const coding = headers.get('transfer-encoding');
  return coding != null && coding.toLowerCase() !== 'chunked';
}
const DECIMAL_LENGTH = /^\d+$/;

function isJsonContentType(contentType: string | null | undefined): boolean {
  if (!contentType) return false;
  // what the mion client sends, without the parse below
  if (contentType === 'application/json; charset=utf-8' || contentType === 'application/json') return true;
  const end = contentType.indexOf(';');
  return (end === -1 ? contentType : contentType.slice(0, end)).trim().toLowerCase() === 'application/json';
}

function describeChain(chain: MethodsExecutionChain, cors: MionCorsSettings | undefined) {
  const route = chain.routeIndex === -1 ? undefined : chain.methods[chain.routeIndex];
  // a batch is one POST; a query reads, so it may come as GET; a mutation and an intent-less route only POST
  const acceptedMethods = !route ? undefined : !chain.batchId && route.options.isMutation === false ? QUERY_METHODS : POST_ONLY;
  // lower case, so an `origin` a chain reads is not listed twice next to the CORS one
  const varyNames = new Set<string>();
  for (const member of chain.methods)
    (member as HeadersMethod).headersParam?.headerNames.forEach((name) => varyNames.add(name.toLowerCase()));
  if (cors) varyNames.delete('origin');
  const vary: readonly string[] = cors ? ['Origin', ...varyNames] : [...varyNames];
  if (!cors) return {acceptedMethods, vary, allowHeaders: '', exposeHeaders: '', allowMethods: ''};
  const allowHeaders = new Set<string>(['content-type']);
  const exposeHeaders = new Set<string>(MION_EXPOSED_HEADERS);
  const excluded = new Set<string>(cors.excludeHeaders?.map((name) => name.toLowerCase()));
  for (const member of chain.methods) {
    // a `cors: false` handler's headers are excluded like `excludeHeaders`, whoever else declares them
    const corsOff = (member.options as MionSecurityHandlerOptions).cors === false;
    const allowed = corsOff ? excluded : allowHeaders;
    const exposed = corsOff ? excluded : exposeHeaders;
    (member as HeadersMethod).headersParam?.headerNames.forEach((name) => allowed.add(name.toLowerCase()));
    member.headersReturn?.headerNames.forEach((name) => exposed.add(name.toLowerCase()));
  }
  cors.allowHeaders?.forEach((name) => allowHeaders.add(name.toLowerCase()));
  cors.exposeHeaders?.forEach((name) => exposeHeaders.add(name.toLowerCase()));
  // last, so no other source adds an excluded name back
  excluded.forEach((name) => {
    allowHeaders.delete(name);
    exposeHeaders.delete(name);
  });
  return {
    acceptedMethods,
    vary,
    allowHeaders: [...allowHeaders].join(', '),
    exposeHeaders: [...exposeHeaders].join(', '),
    allowMethods: acceptedMethods === QUERY_METHODS ? 'GET, POST' : 'POST',
  };
}
