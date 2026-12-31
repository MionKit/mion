package resolver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// A key with no `/` is a function's module.
func functionModules(resp protocol.Response) map[string]string {
	modules := map[string]string{}
	for key, text := range resp.EntryModules {
		if !strings.Contains(key, "/") {
			modules[key] = text
		}
	}
	return modules
}

// expectImportsAreTheNamesUsed: a function's module imports exactly the type names its code spells.
func expectImportsAreTheNamesUsed(t *testing.T, plainUse, pointUse, eitherUse, moneyUse, homeUse string) {
	t.Helper()
	registered := func(source string) protocol.Response {
		return scanFilesWithTarget(t, map[string]string{"entry.ts": classRegImports + source}, constants.TargetScriptc)
	}
	// Plain needs no conversion, so its encoder is a noop entry: it spells its key and no type.
	plain := func(use string) protocol.Response {
		return scanFilesWith(t, map[string]string{"entry.ts": "import {createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';\n" +
			"interface Plain {a: string; b: number}\n" + use}, constants.TargetJS, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	}
	mocked := scanFilesWith(t, map[string]string{"entry.ts": "import {getRunTypeId} from '@mionjs/run-types';\n" +
		"import {createMockDataFn} from '@mionjs/run-types/mocking';\n" +
		"interface Home {zip: string}\ninterface Resident {home: Home; age: number}\n" + homeUse}, constants.TargetJS, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	short, _ := typeModuleNamesScan(t, false)
	fixed, _ := typeModuleNamesScan(t, true)
	seen := map[string]int{}
	for name, resp := range map[string]protocol.Response{
		"short tuples":       short,
		"fixed tuples":       fixed,
		"nothing to convert": plain(plainUse),
		"mocked":             mocked,
		"class rebuilt":      registered(pointNoHandler + pointUse),
		"class in a union":   registered(pointNoHandler + "type Either = Point | Record<string, number>;\n" + eitherUse),
		"class serialized":   registered(moneySerialize + moneyUse),
	} {
		t.Run(name, func(t *testing.T) {
			for key, text := range functionModules(resp) {
				if name == "nothing to convert" && !strings.Contains(text, "isNoop:true") {
					t.Errorf("%s is no noop entry:\n%s", key, text)
				}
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

func TestFunctionTypeImports_AreTheNamesUsed_Static(t *testing.T) {
	expectImportsAreTheNamesUsed(t,
		"export const enc = createJsonEncoderFn<Plain>(undefined, {strategy: 'mutate'});\nexport const id = getRunTypeId<Plain>();\n",
		"export const dec = createJsonDecoderFn<Point>();\nexport const id = getRunTypeId<Point>();\n",
		"export const enc = createJsonEncoderFn<Either>();\nexport const id = getRunTypeId<Either>();\n",
		"export const enc = createJsonEncoderFn<Money>();\nexport const dec = createJsonDecoderFn<Money>();\nexport const id = getRunTypeId<Money>();\n",
		"export const mock = createMockDataFn<Resident>();\nexport const id = getRunTypeId<Resident>();\n")
}

func TestFunctionTypeImports_AreTheNamesUsed_Value(t *testing.T) {
	expectImportsAreTheNamesUsed(t,
		"const value: Plain = {a: 'a', b: 1};\nexport const enc = createJsonEncoderFn(value, {strategy: 'mutate'});\nexport const id = getRunTypeId(value);\n",
		"const point = new Point();\nexport const dec = createJsonDecoderFn(point);\nexport const id = getRunTypeId(point);\n",
		"const either: Either = {x: 1} as Either;\nexport const enc = createJsonEncoderFn(either);\nexport const id = getRunTypeId(either);\n",
		"const money = new Money(1);\nexport const enc = createJsonEncoderFn(money);\nexport const dec = createJsonDecoderFn(money);\nexport const id = getRunTypeId(money);\n",
		"const resident: Resident = {home: {zip: 'z'}, age: 1};\nexport const mock = createMockDataFn(resident);\nexport const id = getRunTypeId(resident);\n")
}

// expectUserTextImportsNothing: user text that spells a live type's name is no use of that type.
// idUse is that type's getRunTypeId site; textUse writes a validator of a type holding the two strings.
func expectUserTextImportsNothing(t *testing.T, idUse string, textUse func(text, other string) string) {
	t.Helper()
	scan := func(source string) (protocol.Response, string) {
		resp := scanFilesWith(t, map[string]string{"entry.ts": "import {createValidateFn, createJsonEncoderFn, getRunTypeId} from '@mionjs/run-types';\n" +
			"export interface Live {a: string; when: Date}\nexport const encLive = createJsonEncoderFn<Live>();\n" + idUse + source}, constants.TargetJS, func(opts *resolver.Options) {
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
	_, live := scan("")
	resp, id := scan(textUse(constants.TypeRefPrefix+live, constants.WireTypeRefPrefix+live))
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
}

func TestFunctionTypeImports_IgnoreUserText_Static(t *testing.T) {
	expectUserTextImportsNothing(t, "export const id = getRunTypeId<Live>();\n", func(text, other string) string {
		return "export const isText = createValidateFn<{text: '" + text + "'; other: '" + other + "'}>();\n"
	})
}

func TestFunctionTypeImports_IgnoreUserText_Value(t *testing.T) {
	expectUserTextImportsNothing(t, "const live: Live = {a: 'a', when: new Date(0)};\nexport const id = getRunTypeId(live);\n", func(text, other string) string {
		return "const sample = {text: '" + text + "', other: '" + other + "'} as const;\nexport const isText = createValidateFn(sample);\n"
	})
}
