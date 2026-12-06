// The marker slot types are the entry the build injects, intersected with the brand. The plugin must still read `T`
// from them exactly, `undefined` included: a slot type that split into a union once turned `T = undefined` into
// `never`. Paired static and reflect calls, per the marker test rule in ts-go-runtypes/AGENTS.md.

import {describe, expect} from 'vitest';
import {ReflectionKind} from '../src/core/protocol.ts';
import {evalCacheFor, getTypeFor, runTest} from './helpers/inline.ts';

const WRAPPER = `import {type InjectRunTypeId} from '@mionjs/run-types';
export function idOf<T>(_value?: T, id?: InjectRunTypeId<T>): unknown { return id; }
`;

describe('@mionjs/devtools / marker slot types', () => {
  runTest(
    'a wrapper slot, static',
    {'wrapper.ts': WRAPPER, 'a.ts': `import {idOf} from './wrapper.ts';\nidOf<undefined>();\n`},
    async (sources) => {
      const cache = await evalCacheFor(sources);
      expect(getTypeFor(cache, 'a.ts').kind).toBe(ReflectionKind.undefined);
    }
  );

  runTest(
    'a wrapper slot, reflect',
    {'wrapper.ts': WRAPPER, 'a.ts': `import {idOf} from './wrapper.ts';\nconst u: undefined = undefined;\nidOf(u);\n`},
    async (sources) => {
      const cache = await evalCacheFor(sources);
      expect(getTypeFor(cache, 'a.ts').kind).toBe(ReflectionKind.undefined);
    }
  );

  runTest(
    'a wrapper slot, both call shapes resolve one id',
    {
      'wrapper.ts': WRAPPER,
      'static.ts': `import {idOf} from './wrapper.ts';\nidOf<undefined>();\n`,
      'reflect.ts': `import {idOf} from './wrapper.ts';\nconst u: undefined = undefined;\nidOf(u);\n`,
    },
    async (sources) => {
      const cache = await evalCacheFor(sources);
      expect(getTypeFor(cache, 'static.ts').id).toBe(getTypeFor(cache, 'reflect.ts').id);
    }
  );

  // A type-fn site builds no runtype graph, so its id is checked against the plain `getRunTypeId<undefined>()` one.
  const UNDEFINED_REF = `import {getRunTypeId} from '@mionjs/run-types';\ngetRunTypeId<undefined>();\n`;
  const siteId = (cache: {sites: {file: string; id: string}[]}, file: string): string | undefined =>
    cache.sites.find((site) => site.file === file)?.id;

  runTest(
    'a function-family slot, static',
    {'ref.ts': UNDEFINED_REF, 'a.ts': `import {createValidateFn} from '@mionjs/run-types';\ncreateValidateFn<undefined>();\n`},
    async (sources) => {
      const cache = await evalCacheFor(sources);
      expect(getTypeFor(cache, 'ref.ts').kind).toBe(ReflectionKind.undefined);
      expect(siteId(cache, 'a.ts')).toBe(siteId(cache, 'ref.ts'));
    }
  );

  runTest(
    'a function-family slot, reflect',
    {
      'ref.ts': UNDEFINED_REF,
      'a.ts': `import {createValidateFn} from '@mionjs/run-types';\nconst u: undefined = undefined;\ncreateValidateFn(u);\n`,
    },
    async (sources) => {
      const cache = await evalCacheFor(sources);
      expect(getTypeFor(cache, 'ref.ts').kind).toBe(ReflectionKind.undefined);
      expect(siteId(cache, 'a.ts')).toBe(siteId(cache, 'ref.ts'));
    }
  );
});
