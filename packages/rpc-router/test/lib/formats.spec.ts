/* ########
 * 2025 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect, beforeEach} from 'vitest';
import {createMionRouter, resetRouter, getRouteExecutable} from '../../src/router.ts';
import {dispatchRoute} from '../../src/dispatch.ts';
import {CallContext, MionHeaders} from '../../src/types/context.ts';
import {Routes} from '../../src/types/general.ts';
import {MION_ROUTES, CompiledFnData, PureFnsDataCache, RunTypeError} from '@mionjs/core';
import {headersFromRecord} from '../../src/lib/headers.ts';
import {getSerializableMethod, serializeMethodDeps} from '../../src/lib/remoteMethods.ts';
// Import format types (regular import to ensure JIT functions are created)
import {String} from '@mionjs/run-types/formats';
import {Number} from '@mionjs/run-types/formats';

const mion = createMionRouter();

type RawRequest = {
  headers: MionHeaders;
  body: string;
};

// Types with format validation
type UserWithFormats = {
  name: String<{minLength: 2; maxLength: 50}>;
  age: Number<{min: 13; max: 120; integer: true}>;
  email: string;
};

// Type for validation error data returned by routes
type ValidationErrorData = {
  typeErrors: RunTypeError[];
};

// Explicit routes type for refactoring support
type FormatTestRoutes = {
  createUser: ReturnType<typeof mion.route<(ctx: CallContext, user: UserWithFormats) => UserWithFormats>>;
} & Routes;

type ValidateNameRoutes = {
  validateName: ReturnType<typeof mion.route<(ctx: CallContext, name: String<{minLength: 2; maxLength: 20}>) => string>>;
} & Routes;

describe('Dispatch routes with format types', () => {
  const getDefaultRequest = (path: string, params?: unknown): RawRequest => ({
    headers: headersFromRecord({}),
    body: JSON.stringify({[path]: params}),
  });

  beforeEach(() => resetRouter());

  describe('format validation should', () => {
    it('pass validation with valid format data', async () => {
      const createUser = mion.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mion.initRoutes(routes);

      const validUser = {name: 'John', age: 25, email: 'john@test.com'};
      const request = getDefaultRequest('createUser', [validUser]);

      const response = await dispatchRoute('/createUser', request.body, request.headers, headersFromRecord({}), request, {});

      expect(response.body.createUser).toEqual(validUser);
    });

    it('fail fast with parse-error by default when format validation fails', async () => {
      const createUser = mion.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mion.initRoutes(routes);

      const invalidUser = {name: 'A', age: 5, email: 'test@test.com'};
      const request = getDefaultRequest('createUser', [invalidUser]);

      const response = await dispatchRoute('/createUser', request.body, request.headers, headersFromRecord({}), request, {});

      const error = response.body[MION_ROUTES.thrownErrors]?.createUser;
      expect(error).toBeDefined();
      expect(error?.type).toBe('parse-error');
      expect(error?.errorData).toBeUndefined();
    });

    it('return format validation error for string too short when parseFailFast is false', async () => {
      const mionFullErrors = createMionRouter({parseFailFast: false});
      const createUser = mionFullErrors.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mionFullErrors.initRoutes(routes);

      const invalidUser = {name: 'A', age: 25, email: 'test@test.com'}; // name too short
      const request = getDefaultRequest('createUser', [invalidUser]);

      const response = await dispatchRoute('/createUser', request.body, request.headers, headersFromRecord({}), request, {});

      const error = response.body[MION_ROUTES.thrownErrors]?.createUser;
      expect(error).toBeDefined();
      expect(error?.type).toBe('validation-error');
      expect(error?.errorData).toBeDefined();
      // errorData contains typeErrors array
      const errorData = error?.errorData as ValidationErrorData;
      const typeErrors: RunTypeError[] = errorData?.typeErrors || [];
      expect(typeErrors.length).toBeGreaterThan(0);
      // Should have format error info
      const nameError = typeErrors.find((e: RunTypeError) => e.path.includes('name'));
      expect(nameError).toBeDefined();
      expect(nameError?.format?.name).toBe('stringFormat');
    });

    it('return format validation error for number out of range when parseFailFast is false', async () => {
      const mionFullErrors = createMionRouter({parseFailFast: false});
      const createUser = mionFullErrors.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mionFullErrors.initRoutes(routes);

      const invalidUser = {name: 'John', age: 10, email: 'test@test.com'}; // age < 13
      const request = getDefaultRequest('createUser', [invalidUser]);

      const response = await dispatchRoute('/createUser', request.body, request.headers, headersFromRecord({}), request, {});

      const error = response.body[MION_ROUTES.thrownErrors]?.createUser;
      expect(error).toBeDefined();
      expect(error?.type).toBe('validation-error');
      const errorData = error?.errorData as ValidationErrorData;
      const typeErrors: RunTypeError[] = errorData?.typeErrors || [];
      const ageError = typeErrors.find((e: RunTypeError) => e.path.includes('age'));
      expect(ageError).toBeDefined();
      expect(ageError?.format?.name).toBe('numberFormat');
    });

    it('return multiple format validation errors when parseFailFast is false', async () => {
      const mionFullErrors = createMionRouter({parseFailFast: false});
      const createUser = mionFullErrors.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mionFullErrors.initRoutes(routes);

      const invalidUser = {name: 'A', age: 5, email: 'test@test.com'}; // both invalid
      const request = getDefaultRequest('createUser', [invalidUser]);

      const response = await dispatchRoute('/createUser', request.body, request.headers, headersFromRecord({}), request, {});

      const error = response.body[MION_ROUTES.thrownErrors]?.createUser;
      expect(error).toBeDefined();
      expect(error?.type).toBe('validation-error');
      const errorData = error?.errorData as ValidationErrorData;
      const typeErrors: RunTypeError[] = errorData?.typeErrors || [];
      expect(typeErrors.length).toBeGreaterThanOrEqual(2);
    });

    it('validate simple string format param', async () => {
      const validateName = mion.route((_ctx, name: String<{minLength: 2; maxLength: 20}>): string => `Name: ${name}`);
      const routes: ValidateNameRoutes = {validateName};
      mion.initRoutes(routes);

      // Valid name
      const validRequest = getDefaultRequest('validateName', ['John']);
      const validResponse = await dispatchRoute(
        '/validateName',
        validRequest.body,
        validRequest.headers,
        headersFromRecord({}),
        validRequest,
        {}
      );
      expect(validResponse.body.validateName).toBe('Name: John');

      // Invalid name (too short)
      const invalidRequest = getDefaultRequest('validateName', ['A']);
      const invalidResponse = await dispatchRoute(
        '/validateName',
        invalidRequest.body,
        invalidRequest.headers,
        headersFromRecord({}),
        invalidRequest,
        {}
      );
      const error = invalidResponse.body[MION_ROUTES.thrownErrors]?.validateName;
      expect(error).toBeDefined();
      expect(error?.type).toBe('parse-error');
    });
  });

  describe('format JIT serialization should', () => {
    it('serialize method deps for format routes without stack overflow', async () => {
      const createUser = mion.route((_ctx, user: UserWithFormats): UserWithFormats => user);
      const routes: FormatTestRoutes = {createUser};
      mion.initRoutes(routes);

      const executable = getRouteExecutable('createUser')!;
      expect(executable).toBeDefined();

      const method = getSerializableMethod(executable);
      expect(method).toBeDefined();

      const deps: Record<string, CompiledFnData> = {};
      const purFnDeps: PureFnsDataCache = {};

      // This should NOT throw "Maximum call stack size exceeded"
      expect(() => serializeMethodDeps(method, deps, purFnDeps)).not.toThrow();

      // Should have some dependencies serialized
      expect(Object.keys(deps).length).toBeGreaterThan(0);
    });
  });
});
