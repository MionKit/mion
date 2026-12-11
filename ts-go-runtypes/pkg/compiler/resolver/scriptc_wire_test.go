package resolver_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const scriptcWireSource = `import {createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn} from '@mionjs/run-types';
export class Plain { a = 1; b = 'x'; }
export const encPlain = createJsonEncoderFn<Plain>();
export const decPlain = createJsonDecoderFn<Plain>();
export const parsePlain = createJsonParseFn<Plain>();
export const encUnion = createJsonEncoderFn<Plain | {z: number}>();
export const encVoid = createJsonEncoderFn<void>();
export const decUndefined = createJsonDecoderFn<undefined>();
export const encBytes = () => createJsonEncoderFn<Int8Array[]>();
export const encRe = () => createJsonEncoderFn<RegExp>();
`

func scriptcWireModules(t *testing.T, target constants.Target) (map[string]string, protocol.Response) {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": scriptcWireSource}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = constants.EmitTS
		resolverOpts.Target = target
		resolverOpts.FixedTuples = target.IsScriptc()
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if resp.Error != "" {
		t.Fatalf("scan: %s", resp.Error)
	}
	return resp.EntryModules, resp
}

func wireModuleNamed(modules map[string]string, typeName string) string {
	for name, module := range modules {
		if strings.HasPrefix(name, constants.WireTypeModuleDir+"/") && strings.Contains(module, "/** "+typeName+" */") {
			return module
		}
	}
	return ""
}

// TestScriptcWire_EveryJsonTypePrinted: under scriptc no JSON function falls back to an untyped wire, a value no
// encoder can write spells `null`, a non-data root is typed `never`, and a class skips the serializer registry.
func TestScriptcWire_EveryJsonTypePrinted(t *testing.T) {
	modules, _ := scriptcWireModules(t, constants.TargetScriptc)
	wireRef := regexp.MustCompile(`\bW_([A-Za-z0-9_-]+)\b`)
	for name, module := range modules {
		for _, match := range wireRef.FindAllStringSubmatch(module, -1) {
			if _, ok := modules[constants.WireTypeModuleDir+"/"+match[1]]; !ok {
				t.Errorf("module %q names %s, which has no wire type module", name, match[0])
			}
		}
		if strings.Contains(module, "familyTag:'jeCL'") && !strings.Contains(module, "(utl: RTUtils): (v: T_") {
			t.Errorf("encoder %q should take its value type, not any:\n%s", name, module)
		}
		if strings.Contains(module, "getClassSerializer") || strings.Contains(module, "cs_") {
			t.Errorf("module %q reads the class serializer registry under scriptc:\n%s", name, module)
		}
	}
	all := strings.Join(sortedModuleBodies(modules), "\n")
	if wireModuleNamed(modules, "Int8Array") == "" || !strings.Contains(all, "= null[];") {
		t.Errorf("Int8Array should spell null in its wire type, Int8Array[] null[]:\n%s", all)
	}
	if !strings.Contains(all, "= undefined;") {
		t.Errorf("void wire type should be undefined:\n%s", all)
	}
	if !strings.Contains(all, "rjsTypedFn(JSON.parse(s) as W_") {
		t.Errorf("the class decoder should parse into its wire type:\n%s", all)
	}
	if !strings.Contains(all, ") => never>(") {
		t.Errorf("the RegExp encoder should be looked up as returning never:\n%s", all)
	}
}

// TestScriptcWire_JsTargetKeepsRegistry: the js target still strips the unprintable wire and asks the registry.
func TestScriptcWire_JsTargetKeepsRegistry(t *testing.T) {
	modules, _ := scriptcWireModules(t, constants.TargetJS)
	all := strings.Join(sortedModuleBodies(modules), "\n")
	if wireModuleNamed(modules, "Int8Array") != "" || strings.Contains(all, "null[]") {
		t.Errorf("js target should emit no Int8Array wire type:\n%s", all)
	}
	if !strings.Contains(all, "getClassSerializer") {
		t.Errorf("js target should ask the class serializer registry:\n%s", all)
	}
}
