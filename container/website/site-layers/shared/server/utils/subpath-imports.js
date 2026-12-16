// Twoslash mounts each package's .d.ts files in a virtual file system that resolves no package.json `imports`.
// Plain JS typed in JSDoc: host tests load it, and the site's generated tsconfig only exists in its image.
import {existsSync, readFileSync} from 'fs';
import {dirname, join, relative, resolve} from 'path';

/** Maps each `#name` subpath import with a plain-TypeScript `.d.ts` to that file: classic node resolution skips `imports`.
 *  @param {string} pkgDir
 *  @returns {Map<string, string>} */
export function subpathImports(pkgDir) {
  /** @type {Map<string, string>} */
  const found = new Map();
  const manifestPath = join(pkgDir, 'package.json');
  if (!existsSync(manifestPath)) return found;
  /** @type {Record<string, any>} */
  const imports = JSON.parse(readFileSync(manifestPath, 'utf-8')).imports ?? {};
  for (const [name, target] of Object.entries(imports)) {
    const types = typeof target?.types === 'object' ? target.types.default : target?.types;
    if (typeof types === 'string' && types.endsWith('.d.ts')) found.set(name, resolve(pkgDir, types));
  }
  return found;
}

/** Rewrites a `.d.ts` file's `#name` imports to the relative path of their declaration file.
 *  @param {string} content
 *  @param {string} dtsFile
 *  @param {Map<string, string>} imports
 *  @returns {string} */
export function resolveSubpathImports(content, dtsFile, imports) {
  if (imports.size === 0) return content;
  return content.replace(
    /((?:from\s+|import\()['"])(#[^'"]+)(['"])/g,
    /** @type {(whole: string, open: string, name: string, close: string) => string} */
    (whole, open, name, close) => {
      const target = imports.get(name);
      if (!target) return whole;
      const path = relative(dirname(dtsFile), target).replace(/\.d\.ts$/, '');
      return open + (path.startsWith('.') ? path : './' + path) + close;
    }
  );
}
