import {
  CLIENT_ROUTES_BUNDLE,
  CLIENT_ROUTES_FETCH,
  MODULE_MODE_ALL_MODULES,
  MODULE_MODE_ALL_SINGLE,
  MODULE_MODE_DEFAULT,
} from './go-generated/runtypes-constants.generated.ts';

export const MODULE_MODES = [MODULE_MODE_DEFAULT, MODULE_MODE_ALL_SINGLE, MODULE_MODE_ALL_MODULES] as const;
const CLIENT_ROUTES = [CLIENT_ROUTES_BUNDLE, CLIENT_ROUTES_FETCH] as const;
const TARGETS = ['js', 'scriptc'] as const;

/** Configs are often plain JS, so an unknown value is refused at the host boundary. **/
function assertOneOf(label: string, allowed: readonly string[], value: unknown): void {
  if (value === undefined || allowed.includes(value as string)) return;
  const expected = allowed.map((option) => `'${option}'`).join(' | ');
  throw new Error(`[mion] unknown ${label} ${JSON.stringify(value)}, expected ${expected}`);
}

export const assertValidModuleMode = (moduleMode: unknown): void => assertOneOf('moduleMode', MODULE_MODES, moduleMode);
export const assertValidClientRoutes = (routes: unknown): void => assertOneOf('client routes', CLIENT_ROUTES, routes);
export const assertValidTarget = (target: unknown): void => assertOneOf('target', TARGETS, target);

/** Fail fast when target 'scriptc' conflicts with an explicit emitMode or fixedTuples. **/
export function assertValidTargetOptions(target: unknown, emitMode: unknown, fixedTuples: unknown): void {
  assertValidTarget(target);
  if (target !== 'scriptc') return;
  if (emitMode !== undefined && emitMode !== 'ts') {
    throw new Error(`[mion] target 'scriptc' requires emitMode 'ts', got ${JSON.stringify(emitMode)}`);
  }
  if (fixedTuples === false) {
    throw new Error(`[mion] target 'scriptc' requires fixedTuples to be enabled`);
  }
}
