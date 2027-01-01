package scriptcbuild

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedCode_HasNoScriptcAllow: under target scriptc no generated module silences scriptc, so the strict build
// reports every dynamic-tier function mion emits.
func TestGeneratedCode_HasNoScriptcAllow(t *testing.T) {
	source := `import {
  createValidateFn, createGetValidationErrorsFn, createRemoveUnknownKeysFn,
  createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn, createPrepareForJsonFn, createRestoreFromJsonFn,
  createParseFn, createJsonSchemaFn, createStandardSchema,
} from '@mionjs/run-types';
import type {InjectTypeFnArgs} from '@mionjs/run-types';
import {getRTFunction} from '@mionjs/run-types/runtime';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type * as TF from '@mionjs/run-types/formats';
type Item = {id: number; tags: string[]; at: Date; kind: 'a' | 'b'; extra?: Map<string, Set<number>>};
type User = {id: bigint; email: TF.Email; items: Item[]; pair: [string, number]; parent?: User};
const formatTransformFn = <T>(id?: InjectTypeFnArgs<T, 'formatTransform'>) => getRTFunction<'formatTransform'>(id);
export const all = [
  createValidateFn<User>(), createValidateFn<User>(undefined, {typedInput: true}),
  createValidateFn<User>(undefined, {checkUnknowns: true}), createGetValidationErrorsFn<User>(),
  createRemoveUnknownKeysFn<User>(), formatTransformFn<User>(), createJsonEncoderFn<User>(),
  createJsonDecoderFn<User>(), createJsonParseFn<User>(), createPrepareForJsonFn<User>(),
  createRestoreFromJsonFn<User>(), createParseFn<User>(),
  createPrepareForJsonFn<User>(undefined, {strategy: 'compact'}), createRestoreFromJsonFn<User>(undefined, {strategy: 'compact'}),
  createJsonSchemaFn<User>(), createStandardSchema<User>(), createMockDataFn<User>(),
];
`
	dir, _ := compileScriptc(t, source)
	genDir := filepath.Join(dir, "dist", ".mion")
	modules := 0
	err := filepath.WalkDir(genDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || filepath.Ext(path) != ".ts" {
			return walkErr
		}
		modules++
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "scriptc-allow") {
			t.Errorf("%s carries a scriptc-allow comment", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if modules < 20 {
		t.Fatalf("want the modules of every family above, found %d under %s", modules, genDir)
	}
}
