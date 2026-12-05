// A tuple whose rest is not its last element is unsupported by design: the build refuses it with
// marker-tuple-rest-not-last and makes no function for it, in both marker call shapes.
import {describe, expect, it} from 'vitest';
import {Severity, type Diagnostic} from '../src/core/protocol.ts';
import {hasBinary, withInlineSources} from './helpers/inline.ts';

function restNotLast(response: {diagnostics?: Diagnostic[]}): Diagnostic[] {
  return (response.diagnostics ?? []).filter((d) => d.code === 'marker-tuple-rest-not-last');
}

async function expectRefused(source: string, tuple: string): Promise<void> {
  const sources = {'site.ts': source};
  await withInlineSources(sources, async ({client}) => {
    const response = await client.scanFiles(Object.keys(sources));
    const diagnostics = restNotLast(response);
    expect(diagnostics).toHaveLength(1);
    expect(diagnostics[0].severity).toBe(Severity.Error);
    expect(diagnostics[0].args).toEqual([tuple]);
    expect(response.sites.length).toBe(0);
  });
}

async function expectBuilt(source: string): Promise<void> {
  const sources = {'site.ts': source};
  await withInlineSources(sources, async ({client}) => {
    const response = await client.scanFiles(Object.keys(sources));
    expect(restNotLast(response)).toHaveLength(0);
    expect(response.sites.length).toBe(1);
  });
}

describe('@mionjs/devtools / marker-tuple-rest-not-last', () => {
  const register = hasBinary() ? it : it.skip;

  register('refuses a leading rest (static form)', () =>
    expectRefused(
      `import {createValidateFn} from '@mionjs/run-types';
export const isLead = createValidateFn<[...string[], number]>();
`,
      '[...string[], number]'
    )
  );

  register('refuses a leading rest (value form)', () =>
    expectRefused(
      `import {createValidateFn} from '@mionjs/run-types';
declare const lead: [...string[], number];
export const isLead = createValidateFn(lead);
`,
      '[...string[], number]'
    )
  );

  register('refuses a nested middle rest (static form)', () =>
    expectRefused(
      `import {createJsonEncoderFn} from '@mionjs/run-types';
export const encode = createJsonEncoderFn<{scores: [boolean, ...string[], number]}>(undefined, {strategy: 'clone'});
`,
      '[boolean, ...string[], number]'
    )
  );

  register('refuses a nested middle rest (value form)', () =>
    expectRefused(
      `import {createJsonEncoderFn} from '@mionjs/run-types';
declare const round: {scores: [boolean, ...string[], number]};
export const encode = createJsonEncoderFn(round, {strategy: 'clone'});
`,
      '[boolean, ...string[], number]'
    )
  );

  register('builds a trailing rest (static form)', () =>
    expectBuilt(`import {createValidateFn} from '@mionjs/run-types';
export const isTrailing = createValidateFn<[number, string?, ...boolean[]]>();
`)
  );

  register('builds a trailing rest (value form)', () =>
    expectBuilt(`import {createValidateFn} from '@mionjs/run-types';
declare const trailing: [number, string?, ...boolean[]];
export const isTrailing = createValidateFn(trailing);
`)
  );
});
