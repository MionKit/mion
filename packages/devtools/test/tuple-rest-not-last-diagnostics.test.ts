// A tuple whose rest is not its last element is unsupported by design: the build refuses it with
// marker-tuple-rest-not-last and makes no function for it, in both marker call shapes.
import {describe, expect, it} from 'vitest';
import {Severity, type Diagnostic} from '../src/core/protocol.ts';
import {hasBinary, withInlineSources} from './helpers/inline.ts';

function restNotLast(response: {diagnostics?: Diagnostic[]}): Diagnostic[] {
  return (response.diagnostics ?? []).filter((d) => d.code === 'marker-tuple-rest-not-last');
}

describe('@mionjs/devtools / marker-tuple-rest-not-last', () => {
  const register = hasBinary() ? it : it.skip;

  register('refuses a leading rest (static form)', async () => {
    const sources = {
      'lead.ts': `import {createValidateFn} from '@mionjs/run-types';
export const isLead = createValidateFn<[...string[], number]>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = restNotLast(response);
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].severity).toBe(Severity.Error);
      expect(diagnostics[0].args).toEqual(['[...string[], number]']);
      expect(response.sites.length).toBe(0);
    });
  });

  register('refuses a nested middle rest (value form)', async () => {
    const sources = {
      'middle.ts': `import {createJsonEncoderFn} from '@mionjs/run-types';
declare const round: {scores: [boolean, ...string[], number]};
export const encode = createJsonEncoderFn(round, {strategy: 'clone'});
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      const diagnostics = restNotLast(response);
      expect(diagnostics).toHaveLength(1);
      expect(diagnostics[0].args).toEqual(['[boolean, ...string[], number]']);
      expect(response.sites.length).toBe(0);
    });
  });

  register('builds a trailing rest', async () => {
    const sources = {
      'trailing.ts': `import {createValidateFn} from '@mionjs/run-types';
export const isTrailing = createValidateFn<[number, string?, ...boolean[]]>();
`,
    };
    await withInlineSources(sources, async ({client}) => {
      const response = await client.scanFiles(Object.keys(sources));
      expect(restNotLast(response)).toHaveLength(0);
      expect(response.sites.length).toBe(1);
    });
  });
});
