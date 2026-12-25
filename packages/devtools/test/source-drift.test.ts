// A file another plugin edited before mion sees it: only that file changes, the rest of the project stays compiled.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import ts from 'typescript';
import type {UnpluginContextMeta} from 'unplugin';
import {unplugin} from '../src/core/unplugin.ts';
import {BIN, createMarkerProject, hasBinary, type TestPlugin} from './helpers/inline.ts';

const register = hasBinary() ? it : it.skip;

const TSCONFIG = JSON.stringify({
  compilerOptions: {target: 'ES2022', module: 'ESNext', moduleResolution: 'bundler', strict: true, skipLibCheck: true, types: []},
  include: ['src'],
});

const STATIC_SOURCE = `import {getRunTypeId} from '@mionjs/run-types';
import type {Account} from './models';
export const accountId = getRunTypeId<Account>();
`;
const REFLECT_SOURCE = `import {getRunTypeId} from '@mionjs/run-types';
import type {Account} from './models';
const account: Account = {id: 1, label: 'a'};
export const accountId = getRunTypeId(account);
`;
const MODELS_SOURCE = `export interface Account {id: number; label: string}
export interface Invoice {id: number; total: number}
`;
const EDITED_MODELS_SOURCE = `export interface Account {id: number; label: string; nickname: string}
export interface Invoice {id: number; total: number}
`;
const FILES: Record<string, string> = {
  'src/models.ts': MODELS_SOURCE,
  'src/invoice.ts': `import {getRunTypeId} from '@mionjs/run-types';
import type {Invoice} from './models';
export const invoiceId = getRunTypeId<Invoice>();
`,
  'src/plain.ts': 'export const nothing = 1;\n',
  'src/static.ts': STATIC_SOURCE,
  'src/reflect.ts': REFLECT_SOURCE,
  // Outside the tsconfig's include: nothing here may ever be generated.
  'test/outside.ts': `import {getRunTypeId} from '@mionjs/run-types';
import {registerPureFnFactory} from '@mionjs/run-types/runtime';
export const outsideId = getRunTypeId<{onlyInTests: string}>();
export const outsideFn = registerPureFnFactory(function () {
  return function _f(x: number) { return x + 41; };
});
`,
};
const DRIFT = '// added by an earlier plugin\n';

interface Project {
  plugin: TestPlugin;
  ctx: unknown;
  root: string;
  write: (file: string, content: string) => void;
  transform: (file: string, code?: string) => Promise<string | undefined>;
  modules: () => string[];
  warnings: string[];
}

async function withProject(run: (project: Project) => Promise<void>): Promise<void> {
  const root = createMarkerProject('rt-source-drift-');
  const write = (file: string, content: string): void => {
    fs.mkdirSync(path.dirname(path.join(root, file)), {recursive: true});
    fs.writeFileSync(path.join(root, file), content);
  };
  write('tsconfig.json', TSCONFIG);
  write('package.json', '{"name": "drift-app", "type": "module"}');
  for (const [file, content] of Object.entries(FILES)) write(file, content);
  const read = (file: string): string => fs.readFileSync(path.join(root, file), 'utf8');

  const raw = unplugin.raw({binary: BIN, cwd: root, tsconfig: 'tsconfig.json', genDir: '.mion'}, {
    framework: 'webpack',
    versions: {},
  } as UnpluginContextMeta);
  const plugin = (Array.isArray(raw) ? raw[0] : raw) as TestPlugin;
  const warnings: string[] = [];
  const ctx = {
    warn: (message: unknown) => warnings.push(String(message)),
    error: (message: unknown) => {
      throw new Error(String(message));
    },
  };
  const transform = async (file: string, code = read(file)): Promise<string | undefined> =>
    (await plugin.transform?.call(ctx, code, path.join(root, file)))?.code;
  const modules = (): string[] =>
    (fs.readdirSync(path.join(root, '.mion/types'), {recursive: true}) as string[]).filter((name) => name.endsWith('.js')).sort();

  try {
    await plugin.buildStart?.call(ctx);
    await run({plugin, ctx, root, write, transform, modules, warnings});
  } finally {
    plugin.buildEnd?.call(ctx);
    fs.rmSync(root, {recursive: true, force: true});
  }
}

const parse = (code: string): ts.SourceFile => ts.createSourceFile('out.ts', code, ts.ScriptTarget.ESNext, true);

// The id a rewrite injected into `export const <name> = getRunTypeId(...)`, undefined when the call was left alone.
function injectedId(code: string | undefined, name: string): string | undefined {
  for (const statement of parse(code ?? '').statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const {name: declared, initializer} of statement.declarationList.declarations) {
      if (declared.getText() !== name || !initializer || !ts.isCallExpression(initializer)) continue;
      return initializer.arguments.length === 2 ? initializer.arguments[1].getText() : undefined;
    }
  }
  return undefined;
}

// Whether the rewritten file's import of `id` names a generated module that exists and declares it.
function isGenerated(root: string, file: string, code: string, id: string): boolean {
  return parse(code).statements.some((statement) => {
    if (!ts.isImportDeclaration(statement) || !ts.isStringLiteral(statement.moduleSpecifier)) return false;
    const named = statement.importClause?.namedBindings;
    if (!named || !ts.isNamedImports(named) || !named.elements.some((element) => element.name.text === id)) return false;
    const target = path.resolve(root, path.dirname(file), statement.moduleSpecifier.text);
    if (!fs.existsSync(target)) return false;
    let found = false;
    const visit = (node: ts.Node): void => {
      if (ts.isIdentifier(node) && node.text === id) found = true;
      else ts.forEachChild(node, visit);
    };
    visit(parse(fs.readFileSync(target, 'utf8')));
    return found;
  });
}

describe('@mionjs/devtools / a drifted source keeps the rest of the program', () => {
  register('static getRunTypeId<T>(): the other files still transform and keep their modules', async () => {
    await withProject(async ({transform, modules}) => {
      const before = modules();
      const drifted = await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      expect(drifted).toContain(DRIFT);
      expect(injectedId(drifted, 'accountId')).toBeDefined();
      expect(injectedId(await transform('src/invoice.ts'), 'invoiceId')).toBeDefined();
      expect(injectedId(await transform('src/reflect.ts'), 'accountId')).toBe(injectedId(drifted, 'accountId'));
      expect(modules()).toEqual(before);
    });
  });

  register('reflect getRunTypeId(value): the other files still transform and keep their modules', async () => {
    await withProject(async ({transform, modules}) => {
      const before = modules();
      const drifted = await transform('src/reflect.ts', DRIFT + REFLECT_SOURCE);
      expect(drifted).toContain(DRIFT);
      expect(injectedId(drifted, 'accountId')).toBeDefined();
      expect(injectedId(await transform('src/invoice.ts'), 'invoiceId')).toBeDefined();
      expect(injectedId(await transform('src/static.ts'), 'accountId')).toBe(injectedId(drifted, 'accountId'));
      expect(modules()).toEqual(before);
    });
  });

  // `modules()` unchanged is what proves test/outside.ts stayed out: it would add its own modules.
  register('static getRunTypeId<T>(): a type the drift added is generated, nothing outside the include is', async () => {
    await withProject(async ({root, transform, modules}) => {
      const before = modules();
      const code = await transform('src/static.ts', `${STATIC_SOURCE}export const extraId = getRunTypeId<{extra: boolean}>();\n`);
      const id = injectedId(code, 'extraId');
      expect(id).toBeDefined();
      expect(isGenerated(root, 'src/static.ts', code!, id!)).toBe(true);
      expect(modules()).toEqual(before);
    });
  });

  register('reflect getRunTypeId(value): a type the drift added is generated, nothing outside the include is', async () => {
    await withProject(async ({root, transform, modules}) => {
      const before = modules();
      const code = await transform(
        'src/reflect.ts',
        `${REFLECT_SOURCE}const extra: {extra: boolean} = {extra: true};\nexport const extraId = getRunTypeId(extra);\n`
      );
      const id = injectedId(code, 'extraId');
      expect(id).toBeDefined();
      expect(isGenerated(root, 'src/reflect.ts', code!, id!)).toBe(true);
      expect(modules()).toEqual(before);
    });
  });

  register('two files drifting at once both keep their own text', async () => {
    await withProject(async ({transform, warnings}) => {
      const [first, second] = await Promise.all([
        transform('src/static.ts', DRIFT + STATIC_SOURCE),
        transform('src/reflect.ts', DRIFT + REFLECT_SOURCE),
      ]);
      expect(first).toContain(DRIFT);
      expect(second).toContain(DRIFT);
      expect(injectedId(first, 'accountId')).toBeDefined();
      expect(injectedId(second, 'accountId')).toBe(injectedId(first, 'accountId'));
      // No new drift warning: the second upload did not put the first file back to its old text.
      const warned = warnings.length;
      await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      await transform('src/reflect.ts', DRIFT + REFLECT_SOURCE);
      expect(warnings.length).toBe(warned);
    });
  });

  register('an edit generates nothing for a file outside the include', async () => {
    await withProject(async ({plugin, ctx, root, write, transform, modules}) => {
      const before = modules();
      write('src/static.ts', DRIFT + STATIC_SOURCE);
      await plugin.rtHotUpdate?.(ctx, [{file: path.join(root, 'src/static.ts'), content: DRIFT + STATIC_SOURCE}]);
      expect(modules()).toEqual(before);
      const id = injectedId(await transform('src/static.ts'), 'accountId');
      expect(id).toBeDefined();
      expect(injectedId(await transform('src/reflect.ts'), 'accountId')).toBe(id);
    });
  });

  register('a file that exists only in memory survives a later upload', async () => {
    await withProject(async ({plugin, ctx, root, transform}) => {
      await plugin.rtHotUpdate?.(ctx, [
        {file: path.join(root, 'src/Static.vue.ts'), content: STATIC_SOURCE},
        {file: path.join(root, 'src/Reflect.vue.ts'), content: REFLECT_SOURCE},
      ]);
      await transform('src/invoice.ts', DRIFT + FILES['src/invoice.ts']);
      const id = injectedId(await transform('src/Static.vue.ts', STATIC_SOURCE), 'accountId');
      expect(id).toBeDefined();
      expect(injectedId(await transform('src/Reflect.vue.ts', REFLECT_SOURCE), 'accountId')).toBe(id);
    });
  });

  register('a file created or deleted on disk is followed by the next upload', async () => {
    await withProject(async ({plugin, ctx, root, write, transform}) => {
      // Uploaded first, so its text must be dropped with the file.
      await plugin.rtHotUpdate?.(ctx, [{file: path.join(root, 'src/invoice.ts'), content: FILES['src/invoice.ts']}]);
      fs.rmSync(path.join(root, 'src/invoice.ts'));
      write('src/created-static.ts', STATIC_SOURCE);
      write('src/created-reflect.ts', REFLECT_SOURCE);
      await transform('src/static.ts', DRIFT + STATIC_SOURCE);
      const id = injectedId(await transform('src/created-static.ts'), 'accountId');
      expect(id).toBeDefined();
      expect(injectedId(await transform('src/created-reflect.ts'), 'accountId')).toBe(id);
      await expect(transform('src/invoice.ts', FILES['src/invoice.ts'])).rejects.toThrow('source file not in program');
    });
  });

  register('a new build after an edit reads the project from disk again', async () => {
    await withProject(async ({plugin, ctx, root, write, transform}) => {
      await plugin.rtHotUpdate?.(ctx, [{file: path.join(root, 'src/models.ts'), content: MODELS_SOURCE}]);
      const before = injectedId(await transform('src/static.ts', DRIFT + STATIC_SOURCE), 'accountId');
      plugin.buildEnd?.call(ctx);
      write('src/models.ts', EDITED_MODELS_SOURCE);
      await plugin.buildStart?.call(ctx);
      const after = injectedId(await transform('src/static.ts', DRIFT + STATIC_SOURCE), 'accountId');
      expect(after).toBeDefined();
      expect(after).not.toBe(before);
      expect(injectedId(await transform('src/reflect.ts'), 'accountId')).toBe(after);
    });
  });
});

describe('@mionjs/devtools / a marker call an earlier plugin added is rewritten', () => {
  register('static getRunTypeId<T>()', async () => {
    await withProject(async ({transform}) => {
      expect(injectedId(await transform('src/plain.ts', STATIC_SOURCE), 'accountId')).toBeDefined();
    });
  });

  register('reflect getRunTypeId(value)', async () => {
    await withProject(async ({transform}) => {
      expect(injectedId(await transform('src/plain.ts', REFLECT_SOURCE), 'accountId')).toBeDefined();
    });
  });
});
