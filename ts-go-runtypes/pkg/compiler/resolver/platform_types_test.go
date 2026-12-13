package resolver_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// The typed output (T_, W_ and the function bodies) takes the same platform-class decision as the emitted JS.

const platformTypedImports = `import {createValidateFn, createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
import {EventEmitter} from 'events';
import {Dto} from 'dto-lib';
`

// platformTypedSite calls the validate, encode and decode factories on siteType, in the static or value shape.
func platformTypedSite(siteType string, valueShape bool) string {
	if valueShape {
		return platformTypedImports + "declare const value: " + siteType + ";\n" +
			"export const val = createValidateFn(value);\nexport const enc = createJsonEncoderFn(value);\n" +
			"export const dec = createJsonDecoderFn(value);\n"
	}
	return platformTypedImports + "export const val = createValidateFn<" + siteType + ">();\n" +
		"export const enc = createJsonEncoderFn<" + siteType + ">();\nexport const dec = createJsonDecoderFn<" + siteType + ">();\n"
}

// platformTypedScan scans source with typed emit and returns the response.
func platformTypedScan(t *testing.T, types []string, source string) protocol.Response {
	t.Helper()
	sources := corpusSources()
	sources["entry.ts"] = source
	session := setupUnderDomLibWithTypes(t, sources, types, func(opts *resolver.Options) { opts.EmitMode = constants.EmitTS })
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"entry.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatalf("scanFiles: %s", response.Error)
	}
	return response
}

var typeDeclLine = regexp.MustCompile(`export type ([TW])_([A-Za-z0-9_-]+) = (.*);`)

// holderTypes returns each T_ / W_ declaration whose text names marker, a member only the holder object has.
// A W_ spelled as its T_ (`W_x = T_x`) counts as that T_'s text.
func holderTypes(t *testing.T, response protocol.Response, marker string) map[string][]string {
	t.Helper()
	typeText := map[string]string{}
	var wires [][]string
	for _, body := range sortedModuleBodies(response.EntryModules) {
		for _, match := range typeDeclLine.FindAllStringSubmatch(body, -1) {
			if match[1] == "T" {
				typeText[match[2]] = match[3]
			} else {
				wires = append(wires, match)
			}
		}
	}
	found := map[string][]string{}
	for _, text := range typeText {
		if strings.Contains(text, marker) {
			found["T"] = append(found["T"], text)
		}
	}
	for _, wire := range wires {
		text := wire[3]
		if aliased, ok := typeText[strings.TrimPrefix(text, "T_")]; ok && strings.HasPrefix(text, "T_") {
			text = aliased
		}
		if strings.Contains(text, marker) {
			found["W"] = append(found["W"], text)
		}
	}
	if len(found["T"]) == 0 || len(found["W"]) == 0 {
		t.Fatalf("no T_ and W_ declaration names %q:\n%s", marker, strings.Join(sortedModuleBodies(response.EntryModules), "\n"))
	}
	return found
}

// assertFieldAbsent: `field` is in no T_ / W_ declaration of the holder and in no function body.
func assertFieldAbsent(t *testing.T, label string, response protocol.Response) {
	t.Helper()
	for kind, decls := range holderTypes(t, response, "id: number") {
		for _, decl := range decls {
			if decl != "{id: number}" {
				t.Errorf("%s: %s_ = %s, want {id: number}", label, kind, decl)
			}
		}
	}
	for _, body := range sortedModuleBodies(response.EntryModules) {
		if strings.Contains(body, ".field") || strings.Contains(body, "field:") || strings.Contains(body, "'field'") {
			t.Errorf("%s: a module still reads or types `field`:\n%s", label, body)
		}
	}
}

// shapeLabel names the call shape in a failure.
func shapeLabel(valueShape bool) string {
	if valueShape {
		return "value"
	}
	return "static"
}

// With @types/node in `types`, EventEmitter is a platform class: in a property it is absent from T_, W_ and every
// body; at the root it gets the non-data error.
func checkPlatformClassDroppedRootRefused(t *testing.T, valueShape bool) {
	label := shapeLabel(valueShape)
	assertFieldAbsent(t, label, platformTypedScan(t, runtimeTypes, platformTypedSite("{id: number; field: EventEmitter}", valueShape)))
	root := platformTypedScan(t, runtimeTypes, platformTypedSite("EventEmitter", valueShape))
	if !hasCode(root, diagnostics.CodeVLNonSerializableRoot) || hasCode(root, diagnostics.CodeVLAllSkippedRoot) {
		t.Errorf("%s: a platform class at the root wants %s, got %v", label, diagnostics.CodeVLNonSerializableRoot, codeSet(root.Diagnostics))
	}
}

func TestPlatformClassTyped_PropertyDroppedRootRefused_Static(t *testing.T) {
	checkPlatformClassDroppedRootRefused(t, false)
}

func TestPlatformClassTyped_PropertyDroppedRootRefused_Value(t *testing.T) {
	checkPlatformClassDroppedRootRefused(t, true)
}

// A class imported from an ordinary package keeps its data fields in T_ and W_, like a user class.
func checkPackageClassKeepsData(t *testing.T, valueShape bool) {
	label := shapeLabel(valueShape)
	response := platformTypedScan(t, runtimeTypes, platformTypedSite("{n: number; field: Dto}", valueShape))
	for kind, decls := range holderTypes(t, response, "n: number") {
		for _, decl := range decls {
			if !strings.Contains(decl, "field: ") {
				t.Errorf("%s: %s_ = %s, want it to keep field", label, kind, decl)
			}
		}
	}
	if dto := holderTypes(t, response, "id: string"); dto["T"][0] != "{id: string}" || dto["W"][0] != "{id: string}" {
		t.Errorf("%s: Dto types = %v, want {id: string}", label, dto)
	}
}

func TestPlatformClassTyped_PackageClassKeepsData_Static(t *testing.T) {
	checkPackageClassKeepsData(t, false)
}

func TestPlatformClassTyped_PackageClassKeepsData_Value(t *testing.T) {
	checkPackageClassKeepsData(t, true)
}

// With `types: []` EventEmitter is read member by member; it has only methods, so it is all-skipped: absent in a
// property, in the types as in the JS, and the all-skipped error at the root.
func checkNotInTypesIsAllSkipped(t *testing.T, valueShape bool) {
	label := shapeLabel(valueShape)
	property := platformTypedScan(t, []string{}, platformTypedSite("{id: number; field: EventEmitter}", valueShape))
	assertFieldAbsent(t, label, property)
	if hasCode(property, diagnostics.CodeVLAllSkippedRoot) || hasCode(property, diagnostics.CodeVLNonSerializableRoot) {
		t.Errorf("%s: the property is dropped, not refused: %v", label, codeSet(property.Diagnostics))
	}
	root := platformTypedScan(t, []string{}, platformTypedSite("EventEmitter", valueShape))
	if !hasCode(root, diagnostics.CodeVLAllSkippedRoot) || hasCode(root, diagnostics.CodeVLNonSerializableRoot) {
		t.Errorf("%s: wants %s at the root, got %v", label, diagnostics.CodeVLAllSkippedRoot, codeSet(root.Diagnostics))
	}
}

func TestPlatformClassTyped_NotInTypesIsAllSkipped_Static(t *testing.T) {
	checkNotInTypesIsAllSkipped(t, false)
}

func TestPlatformClassTyped_NotInTypesIsAllSkipped_Value(t *testing.T) {
	checkNotInTypesIsAllSkipped(t, true)
}
