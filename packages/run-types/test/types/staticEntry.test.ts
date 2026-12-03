// `@mionjs/run-types/static` is the one run-types import of an emitMode static build: types only. Its import closure
// type checks under the strictest flags a consumer may set and holds no `any` or `unknown` keyword.
import {describe, expect, it} from 'vitest';
import {readFileSync} from 'node:fs';
import {dirname, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import ts from 'typescript';

const PACKAGE = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const ENTRY = resolve(PACKAGE, 'src/static/index.ts');

const STRICTEST: ts.CompilerOptions = {
  target: ts.ScriptTarget.ES2022,
  module: ts.ModuleKind.ESNext,
  moduleResolution: ts.ModuleResolutionKind.Bundler,
  lib: ['lib.es2023.d.ts'],
  types: [],
  noEmit: true,
  strict: true,
  exactOptionalPropertyTypes: true,
  noUncheckedIndexedAccess: true,
  noPropertyAccessFromIndexSignature: true,
  noUnusedLocals: true,
  noUnusedParameters: true,
  verbatimModuleSyntax: true,
  isolatedModules: true,
  isolatedDeclarations: true,
  declaration: true,
  erasableSyntaxOnly: true,
  allowImportingTsExtensions: true,
};

/** Every `any` / `unknown` keyword of a file, as `file:line`. */
function untypedWords(file: string): string[] {
  const source = ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.ES2022, true);
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (node.kind === ts.SyntaxKind.AnyKeyword || node.kind === ts.SyntaxKind.UnknownKeyword) {
      found.push(`${file.slice(PACKAGE.length + 1)}:${source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1}`);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

describe('@mionjs/run-types/static', () => {
  const program = ts.createProgram([ENTRY], STRICTEST);
  const closure = program
    .getSourceFiles()
    .map((file) => file.fileName)
    .filter((name) => name.startsWith(PACKAGE) && !name.includes('/node_modules/'));

  it('type checks under the strictest tsconfig', () => {
    const errors = ts.getPreEmitDiagnostics(program).map((diag) => ts.flattenDiagnosticMessageText(diag.messageText, '\n'));
    expect(errors).toEqual([]);
  });

  it('holds no any or unknown keyword in its import closure', () => {
    expect(closure).toContain(ENTRY);
    expect(closure.flatMap(untypedWords)).toEqual([]);
  });
});

// A static build copies each built-in pure function's body into its own module, so the files holding them type check
// under the same flags. The registration code around the bodies is not copied: declaration flags stay off, and only
// errors inside these files count (their imports are checked where they are used).
describe('built-in pure functions a static build copies', () => {
  const files = [
    'src/formats/string/string-formats-pure-fns.ts',
    'src/formats/string/credit-card-pure-fns.ts',
    'src/formats/datetime/dateTime-pure-fns.ts',
  ].map((file) => resolve(PACKAGE, file));

  it('type check under the strictest tsconfig', () => {
    const program = ts.createProgram(files, {
      ...STRICTEST,
      isolatedDeclarations: false,
      declaration: false,
      customConditions: ['source'],
    });
    const errors = ts
      .getPreEmitDiagnostics(program)
      .filter((diag) => diag.file && files.includes(diag.file.fileName))
      .map((diag) => {
        const {line} = diag.file!.getLineAndCharacterOfPosition(diag.start ?? 0);
        return `${diag.file!.fileName.slice(PACKAGE.length + 1)}:${line + 1}: ${ts.flattenDiagnosticMessageText(diag.messageText, '\n')}`;
      });
    expect(errors).toEqual([]);
  });
});
