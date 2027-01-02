package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const overrideCallsHeader = `import {createValidateFn, createGetValidationErrorsFn, createParseFn, createJsonParseFn, createJsonEncoderFn, overrideValidate, overrideGetValidationErrors, overrideParse, overrideJsonEncoder} from '@mionjs/run-types';
type Checked = {name: string};
overrideValidate<Checked>((v): v is Checked => v !== null);
overrideGetValidationErrors<Checked>((_v, _path, errors) => errors ?? []);
type Parsed = {text: string};
overrideParse<Parsed>((v) => v as Parsed);
type Linked = {next?: Linked};
overrideValidate<Linked>((v): v is Linked => v !== null);
overrideParse<Linked>((v) => v as Linked);
overrideJsonEncoder<Linked>(() => '');
overrideValidate<unknown>((v): v is unknown => v !== null);
declare const checked: Checked; declare const checkedParent: {inner: Checked}; declare const parsedParent: {inner: Parsed};
declare const linked: Linked; declare const unknownParent: {inner: unknown};
`

// Each call alone, in both call shapes, must build the user's function in.
func TestOverride_RunsInEveryCall(t *testing.T) {
	const typedInput, armed = "{typedInput: true}", "{rejectCircularRefs: true}"
	rows := []struct {
		factory, typeText, value, options string
		isArmed                           bool
	}{
		{"createValidateFn", "Checked", "checked", typedInput, false},
		{"createValidateFn", "{inner: Checked}", "checkedParent", typedInput, false},
		{"createGetValidationErrorsFn", "Checked", "checked", typedInput, false},
		{"createGetValidationErrorsFn", "{inner: Checked}", "checkedParent", typedInput, false},
		{"createJsonParseFn", "{inner: Parsed}", "parsedParent", "{}", false},
		{"createJsonParseFn", "{inner: Parsed}", "parsedParent", "{strategy: 'compact'}", false},
		{"createParseFn", "Checked", "checked", "{}", false},
		{"createParseFn", "{inner: Checked}", "checkedParent", "{strategy: 'mutate'}", false},
		{"createJsonParseFn", "{inner: Checked}", "checkedParent", "{}", false},
		{"createValidateFn", "Linked", "linked", armed, true},
		{"createParseFn", "Linked", "linked", armed, true},
		{"createJsonEncoderFn", "Linked", "linked", armed, true},
		{"createValidateFn", "{inner: unknown}", "unknownParent", "{}", false},
		{"createParseFn", "{inner: unknown}", "unknownParent", "{}", false},
	}
	for _, row := range rows {
		for shape, call := range map[string]string{
			"static":  row.factory + "<" + row.typeText + ">(undefined, " + row.options + ")",
			"reflect": row.factory + "(" + row.value + ", " + row.options + ")",
		} {
			session := setupInline(t, map[string]string{"call.ts": overrideCallsHeader + "export const made = " + call + ";\n"})
			response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
			if response.Error != "" {
				t.Fatalf("%s: %s", call, response.Error)
			}
			sources := allEntrySources(response)
			if !overrideRedirectRE.MatchString(sources) {
				t.Errorf("%s %s: no entry calls the override:\n%s", shape, call, sources)
			}
			if isArmed := strings.Contains(sources, purefnids.FindCycle); isArmed != row.isArmed {
				t.Errorf("%s %s: checks for a cycle: %v, want %v", shape, call, isArmed, row.isArmed)
			}
		}
	}
}

// An override of `string` reaches the keys of every text-keyed record.
func TestOverride_OfStringRunsOnRecordKeys(t *testing.T) {
	const header = `import {createValidateFn, overrideValidate} from '@mionjs/run-types';
overrideValidate<string>((v): v is string => v !== 'no');
declare const counts: Record<string, number>;
`
	for shape, call := range map[string]string{
		"static":  "createValidateFn<Record<string, number>>()",
		"reflect": "createValidateFn(counts)",
	} {
		session := setupInline(t, map[string]string{"call.ts": header + "export const made = " + call + ";\n"})
		response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
		if response.Error != "" {
			t.Fatalf("%s: %s", call, response.Error)
		}
		if sources := allEntrySources(response); !overrideRedirectRE.MatchString(sources) {
			t.Errorf("%s %s: no entry calls the override:\n%s", shape, call, sources)
		}
	}
}
