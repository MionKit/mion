package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// functionModules are the modules of resp that hold generated functions, by key.
func functionModules(resp protocol.Response) map[string]string {
	modules := map[string]string{}
	for key, text := range resp.EntryModules {
		if !strings.Contains(key, "/") {
			modules[key] = text
		}
	}
	return modules
}

// TestFunctionTypeImports_AreTheNamesUsed: a function's module imports every type module name its code spells, no other.
func TestFunctionTypeImports_AreTheNamesUsed(t *testing.T) {
	registered := func(source string) protocol.Response {
		return scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + source}, constants.TargetScriptc)
	}
	// Plain needs no conversion, so its encoder is a noop entry: it spells its key and no type.
	plain := func(use string) protocol.Response {
		return scanFilesWith(t, map[string]string{"entry.ts": "import {createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';\n" +
			"interface Plain {a: string; b: number}\n" + use}, constants.TargetJS, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	}
	short, _ := typeModuleNamesScan(t, false)
	fixed, _ := typeModuleNamesScan(t, true)
	seen := map[string]int{}
	for name, resp := range map[string]protocol.Response{
		"short tuples": short,
		"fixed tuples": fixed,
		"nothing to convert, static": plain(
			"export const enc = createJsonEncoderFn<Plain>(undefined, {strategy: 'mutate'});\nexport const id = getRunTypeId<Plain>();\n"),
		"nothing to convert, value": plain("const value: Plain = {a: 'a', b: 1};\n" +
			"export const enc = createJsonEncoderFn(value, {strategy: 'mutate'});\nexport const id = getRunTypeId(value);\n"),
		"class rebuilt, static": registered(pointNoHandler +
			"export const dec = createJsonDecoderFn<Point>();\nexport const id = getRunTypeId<Point>();\n"),
		"class rebuilt, value": registered(pointNoHandler +
			"const point = new Point();\nexport const dec = createJsonDecoderFn(point);\nexport const id = getRunTypeId(point);\n"),
		"class serialized, static": registered(moneySerialize +
			"export const enc = createJsonEncoderFn<Money>();\nexport const dec = createJsonDecoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n"),
		"class serialized, value": registered(moneySerialize +
			"const money = new Money(1);\nexport const enc = createJsonEncoderFn(money);\nexport const dec = createJsonDecoderFn(money);\nexport const id = getRunTypeId(money);\n"),
	} {
		t.Run(name, func(t *testing.T) {
			for key, text := range functionModules(resp) {
				names := parseModuleNames(text)
				for used := range names.used {
					seen[moduleNamePrefix(used)]++
					if !names.imported[used] {
						t.Errorf("%s spells %s and does not import it:\n%s", key, used, text)
					}
				}
				for imported := range names.imported {
					if moduleNamePrefix(imported) != "" && !names.used[imported] {
						t.Errorf("%s imports %s and does not use it:\n%s", key, imported, text)
					}
				}
			}
		})
	}
	for _, prefix := range moduleNamePrefixes {
		if seen[prefix] == 0 {
			t.Errorf("no function spells a %s name", prefix)
		}
	}
}

// TestFunctionTypeImports_IgnoreUserText: user text that spells a live type's name is no use of that type.
func TestFunctionTypeImports_IgnoreUserText(t *testing.T) {
	scan := func(source string) (protocol.Response, string) {
		resp := scanFilesWith(t, map[string]string{"entry.ts": "import {createValidateFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';\n" +
			"export interface Live {a: string; when: Date}\nexport const encLive = createJsonEncoderFn<Live>();\n" + source}, constants.TargetJS, func(opts *resolver.Options) {
			opts.EmitMode = constants.EmitTS
		})
		for _, site := range resp.Sites {
			if site.FnId == "" && len(site.Demand) == 0 {
				return resp, site.ID
			}
		}
		t.Fatal("no getRunTypeId site")
		return resp, ""
	}
	const liveID = "export const id = getRunTypeId<Live>();\n"
	_, live := scan(liveID)
	for name, source := range map[string]string{
		"static": "export const isText = createValidateFn<{text: 'T_" + live + "'; other: 'W_" + live + "'}>();\n",
		"value":  "const sample = {text: 'T_" + live + "', other: 'W_" + live + "'} as const;\nexport const isText = createValidateFn(sample);\n",
	} {
		t.Run(name, func(t *testing.T) {
			resp, id := scan(liveID + source)
			if id != live {
				t.Fatalf("the live type's id moved from %s to %s", live, id)
			}
			spelled := 0
			for key, text := range functionModules(resp) {
				if !strings.Contains(text, "'T_"+live+"'") {
					continue
				}
				spelled++
				names := parseModuleNames(text)
				if order := names.importOrder[constants.TypeRefPrefix]; slices.Contains(order, live) || len(names.importOrder[constants.WireTypeRefPrefix]) > 0 {
					t.Errorf("%s imports a type only its user's text spells:\n%s", key, text)
				}
			}
			if spelled == 0 {
				t.Fatal("no function module spells the text")
			}
		})
	}
}
