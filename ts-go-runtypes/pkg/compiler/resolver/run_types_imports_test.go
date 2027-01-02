package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const everyFactory = `import {createMockDataFn} from '@mionjs/run-types/mocking';
import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, createBinaryEncoderFn, createBinaryDecoderFn, createParseFn, createJsonParseFn, createJsonSchemaFn, getRunTypeId} from '@mionjs/run-types';
import type {Email} from '@mionjs/run-types/formats';
import {registerPureFn, registerPureFnFactory, registerClassSerializer, type RTUtils} from '@mionjs/run-types/runtime';
export const slugify = registerPureFn((s: string): string => s.toLowerCase());
export const title = registerPureFnFactory(function (utl: RTUtils) {
  const slug = utl.getPureFn(slugify);
  return (s: string): string => slug(s) + '!';
});
export class Point { x = 0; y = 0; }
registerClassSerializer<Point>(Point, {deserialize: (data) => Object.assign(new Point(), data)});
export interface Node { name: string; when: Date; mail: Email; tags: Set<string>; at: Point; next?: Node }
`

func expectEveryModuleImportsItsNames(t *testing.T, use string) {
	t.Helper()
	for _, moduleMode := range []string{constants.ModuleModeDefault, constants.ModuleModeAllSingle} {
		t.Run(moduleMode, func(t *testing.T) {
			seen := map[string]bool{}
			for _, target := range []constants.Target{constants.TargetJS, constants.TargetScriptc} {
				resp := scanFilesWith(t, map[string]string{"entry.ts": everyFactory + use}, target, func(opts *resolver.Options) {
					opts.EmitMode, opts.ModuleMode = constants.EmitTS, moduleMode
				})
				for key, text := range resp.EntryModules {
					names := parseModuleNames(text)
					for _, runTypes := range entrymodules.RuntimeTypeNames() {
						if names.used[runTypes.ID] != names.imported[runTypes.ID] {
							t.Errorf("%s: %s used %v, imported %v:\n%s", key, runTypes.ID, names.used[runTypes.ID], names.imported[runTypes.ID], text)
						}
						seen[runTypes.ID] = seen[runTypes.ID] || names.used[runTypes.ID]
					}
				}
			}
			for _, runTypes := range entrymodules.RuntimeTypeNames() {
				// No build ships an entry per type or misses a module, and a schema builder returns `any`
				// (recursive-json-union-literal): entrymodules' own tests render those three.
				if !seen[runTypes.ID] && !slices.Contains([]string{"RunTypeEntry", "MissingEntry", "JsonSchemaDoc"}, runTypes.ID) {
					t.Errorf("no module spells %s", runTypes.ID)
				}
			}
		})
	}
}

func TestRunTypesImports_EveryModule_Static(t *testing.T) {
	expectEveryModuleImportsItsNames(t, `export const all = [createValidateFn<Node>(), createGetValidationErrorsFn<Node>(), createJsonEncoderFn<Node>(), createJsonDecoderFn<Node>(),
  createBinaryEncoderFn<Node>(), createBinaryDecoderFn<Node>(), createParseFn<Node>(), createJsonParseFn<Node>(), createJsonSchemaFn<Node>(), getRunTypeId<Node>(), createMockDataFn<Readonly<Record<string, number>>>(), createParseFn<Readonly<Record<string, number>>>()];
`)
}

func TestRunTypesImports_EveryModule_Value(t *testing.T) {
	expectEveryModuleImportsItsNames(t, `export function all(node: Node, record: Readonly<Record<string, number>>) {
  return [createValidateFn(node), createGetValidationErrorsFn(node), createJsonEncoderFn(node), createJsonDecoderFn(node),
    createBinaryEncoderFn(node), createBinaryDecoderFn(node), createParseFn(node), createJsonParseFn(node), createJsonSchemaFn(node), getRunTypeId(node), createMockDataFn(record), createParseFn(record)];
}
`)
}

func expectNamesAsTextImportNothing(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWith(t, map[string]string{"entry.ts": `import {createValidateFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';
interface JsonSchemaDoc { MissingEntry: 'RTValidationError'; PureFnId: Date }
` + use}, constants.TargetJS, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	spelled := map[string]bool{}
	for key, text := range resp.EntryModules {
		names := parseModuleNames(text)
		for _, name := range []string{"JsonSchemaDoc", "MissingEntry", "RTValidationError", "PureFnId"} {
			if strings.Contains(text, name) {
				spelled[name] = true
			}
			if names.imported[name] {
				t.Errorf("%s imports %s, which only text spells:\n%s", key, name, text)
			}
		}
	}
	if len(spelled) != 4 {
		t.Errorf("only %v were written", spelled)
	}
}

func TestRunTypesImports_NamesAsText_Static(t *testing.T) {
	expectNamesAsTextImportNothing(t, "export const all = [createValidateFn<JsonSchemaDoc>(), createJsonEncoderFn<JsonSchemaDoc>(), getRunTypeId<JsonSchemaDoc>()];\n")
}

func TestRunTypesImports_NamesAsText_Value(t *testing.T) {
	expectNamesAsTextImportNothing(t, "export const all = (doc: JsonSchemaDoc) => [createValidateFn(doc), createJsonEncoderFn(doc), getRunTypeId(doc)];\n")
}
