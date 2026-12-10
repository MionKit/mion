/* ########
 * 2022 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {RouterOptions} from './types/general.ts';

export const DEFAULT_ROUTE_OPTIONS = {
  basePath: '',
  suffix: '',
  pathTransform: undefined,
  /** set to true to generate router spec for clients; GENERATE_ROUTER_SPEC=true also enables it  */
  getPublicRoutesData: false,
  autoGenerateErrorId: false,
  /** Every chain step is awaited by default, so the chain keeps yielding between steps */
  alwaysAwait: true,
  /** A type-derived request limit is the JSON maximum times this factor */
  maxBodySizeFactor: 2,
  releaseRawBody: true,
  responseHeaders: {},
  apiVersionCheck: true,
  getAllRemoteMethodsMaxNumber: 100,
  parseFailFast: true,
} as Readonly<RouterOptions>;

export const MAX_ROUTE_NESTING = 10;

export const JSON_CONTENT_TYPE = 'application/json; charset=utf-8';
/** The default `server` response header; mionSecurity removes it */
export const MION_SERVER_NAME = 'mionjs';
