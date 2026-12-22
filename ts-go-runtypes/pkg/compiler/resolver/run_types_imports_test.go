package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

const everyFactory = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn, createBinaryEncoderFn, createBinaryDecoderFn, createParseFn, createJsonParseFn, createJsonSchemaFn, getRunTypeId} from '@mionjs/run-types';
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

// expectEveryModuleImportsItsNames: each module of a typed scan, whatever its kind, imports the run-types types it spells.
func expectEveryModuleImportsItsNames(t *testing.T, use string) {
	t.Helper()
	modes := map[string]func(*resolver.Options){
		"a module per entry": nil,
		"bundled":            func(opts *resolver.Options) { opts.ModuleMode = constants.ModuleModeAllSingle },
	}
	for name, options := range modes {
		t.Run(name, func(t *testing.T) {
			seen := map[string]bool{}
			for _, target := range []constants.Target{constants.TargetJS, constants.TargetScriptc} {
				resp := scanFilesWith(t, map[string]string{"entry.ts": everyFactory + use}, target, func(opts *resolver.Options) {
					opts.EmitMode = constants.EmitTS
					if options != nil {
						options(opts)
					}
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
				// No build ships an entry per type or misses a module: entrymodules' own tests render those two.
				if !seen[runTypes.ID] && !slices.Contains([]string{"RunTypeEntry", "MissingEntry"}, runTypes.ID) {
					t.Errorf("no module spells %s", runTypes.ID)
				}
			}
		})
	}
}

func TestRunTypesImports_EveryModule_Static(t *testing.T) {
	expectEveryModuleImportsItsNames(t, `export const all = [createValidateFn<Node>(), createGetValidationErrorsFn<Node>(), createJsonEncoderFn<Node>(), createJsonDecoderFn<Node>(),
  createBinaryEncoderFn<Node>(), createBinaryDecoderFn<Node>(), createParseFn<Node>(), createJsonParseFn<Node>(), createJsonSchemaFn<Node>(), getRunTypeId<Node>()];
`)
}

func TestRunTypesImports_EveryModule_Value(t *testing.T) {
	expectEveryModuleImportsItsNames(t, `export function all(node: Node) {
  return [createValidateFn(node), createGetValidationErrorsFn(node), createJsonEncoderFn(node), createJsonDecoderFn(node),
    createBinaryEncoderFn(node), createBinaryDecoderFn(node), createParseFn(node), createJsonParseFn(node), createJsonSchemaFn(node), getRunTypeId(node)];
}
`)
}

// expectNamesAsTextImportNothing: a member, a literal or a type of the user spelling a run-types type imports nothing.
func expectNamesAsTextImportNothing(t *testing.T, use string) {
	t.Helper()
	resp := scanFilesWith(t, map[string]string{"entry.ts": `import {createValidateFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';
interface JsonSchemaDoc { MissingEntry: 'RTValidationError'; PureFnId: Date }
` + use}, constants.TargetJS, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	spelled := 0
	for key, text := range resp.EntryModules {
		names := parseModuleNames(text)
		for _, name := range []string{"JsonSchemaDoc", "MissingEntry", "RTValidationError", "PureFnId"} {
			if strings.Contains(text, name) {
				spelled++
			}
			if names.imported[name] {
				t.Errorf("%s imports %s, which only text spells:\n%s", key, name, text)
			}
		}
	}
	if spelled < 4 {
		t.Errorf("only %d of the names were written", spelled)
	}
}

func TestRunTypesImports_NamesAsText_Static(t *testing.T) {
	expectNamesAsTextImportNothing(t, "export const all = [createValidateFn<JsonSchemaDoc>(), createJsonEncoderFn<JsonSchemaDoc>(), getRunTypeId<JsonSchemaDoc>()];\n")
}

func TestRunTypesImports_NamesAsText_Value(t *testing.T) {
	expectNamesAsTextImportNothing(t, "export const all = (doc: JsonSchemaDoc) => [createValidateFn(doc), createJsonEncoderFn(doc), getRunTypeId(doc)];\n")
}
