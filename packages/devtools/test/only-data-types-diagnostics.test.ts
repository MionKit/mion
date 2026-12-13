// A type holding a function: the devtools `onlyDataTypes` option reports it when on or unset and stays quiet when off,
// in both marker call shapes.
import {describe, expect, it} from 'vitest';
import {Severity, type Diagnostic} from '../src/core/protocol.ts';
import {ResolverClient} from '../src/core/resolver-client.ts';
import {BARE_CWD, BIN, MARKER_PACKAGE_OVERLAY, hasBinary} from './helpers/inline.ts';

function nonData(response: {diagnostics?: Diagnostic[]}): Diagnostic[] {
  return (response.diagnostics ?? []).filter((d) => d.code === 'data-only-types-non-data');
}

async function scan(source: string, onlyDataTypes: boolean | undefined) {
  const client = new ResolverClient(BIN, BARE_CWD, '', {serverMode: true, onlyDataTypes});
  try {
    await client.setSources({...MARKER_PACKAGE_OVERLAY, 'site.ts': source});
    return await client.scanFiles(['site.ts'], {includeEntryModules: true});
  } finally {
    client.close();
  }
}

async function expectOption(source: string): Promise<void> {
  for (const onlyDataTypes of [true, undefined]) {
    const diagnostics = nonData(await scan(source, onlyDataTypes));
    expect(diagnostics).toHaveLength(1);
    expect(diagnostics[0].severity).toBe(Severity.Error);
    expect(diagnostics[0].args).toEqual(['`User`', '`onSave` (a function)']);
  }
  expect(nonData(await scan(source, false))).toHaveLength(0);
}

describe('@mionjs/devtools / onlyDataTypes', () => {
  const register = hasBinary() ? it : it.skip;

  register('reports a function member unless the option is false (static form)', () =>
    expectOption(`import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; onSave: () => void }
export const isUser = createValidateFn<User>();
`)
  );

  register('reports a function member unless the option is false (value form)', () =>
    expectOption(`import {createValidateFn} from '@mionjs/run-types';
interface User { name: string; onSave: () => void }
declare const user: User;
export const isUser = createValidateFn(user);
`)
  );
});
