package resolver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const infiniteHeader = formatTransformMarker + `import {createValidateFn, createGetValidationErrorsFn, createParseFn, createRemoveUnknownKeysFn, createJsonEncoderFn, createJsonDecoderFn, createJsonParseFn, createJsonSchemaFn, createPrepareForJsonFn, createRestoreFromJsonFn, createStandardSchema, overrideJsonEncoder, overrideParse} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
enum Size {Small = 1, Big = 1 / 0, Less = -1 / 0}
enum Quoted {'a-b' = 1 / 0, c = 'x'}
interface Tree {kids: [Tree, string][]; top?: Tree}
interface Limits {limit: 1e999; kids: [Limits, string][]; up?: Limits}
`

// infiniteMessages lists the first argument of each message, by the line of its call.
func infiniteMessages(t *testing.T, lines []string) [][]string {
	t.Helper()
	session := setupInline(t, map[string]string{"a.ts": infiniteHeader + strings.Join(lines, "\n") + "\n"})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatal(response.Error)
	}
	messages := make([][]string, len(lines))
	for _, diag := range diagsWithCode(response.Diagnostics, diagnostics.CodeJsonInfiniteValue) {
		line := diag.Site.StartLine - strings.Count(infiniteHeader, "\n") - 1
		messages[line] = append(messages[line], diag.Args[0])
	}
	return messages
}

func infiniteCalls(index int, factory, typeText string) []string {
	return []string{
		fmt.Sprintf("export const static%d = %s<%s>();", index, factory, typeText),
		fmt.Sprintf("declare const value%d: %s; export const reflect%d = %s(value%d);", index, typeText, index, factory, index),
	}
}

func TestInfiniteValues_EveryPosition(t *testing.T) {
	cases := []struct {
		typeText string
		want     []string
	}{
		{"1e999", []string{"`1e999`"}},
		{"-1e999", []string{"`-1e999`"}},
		{"1e999 | 'x'", []string{"`1e999`"}},
		{"{limit: 1e999}", []string{"`limit`: `1e999`"}},
		{"{limit?: -1e999}", []string{"`limit`: `-1e999`"}},
		{"1e999[]", []string{"`1e999`"}},
		{"[string, 1e999]", []string{"`1e999`"}},
		{"Map<string, 1e999>", []string{"`value`: `1e999`"}},
		{"Size", []string{"`Size.Big`", "`Size.Less`"}},
		{"{size: Size}", []string{"`size`: `Size.Big`", "`size`: `Size.Less`"}},
		{"Quoted", []string{"`(typeof Quoted)[\"a-b\"]`"}},
		{"Limits", []string{"`limit`: `1e999`"}},
		{"Tree", nil},
		{"{day: Date & {__b?: 1e999}; list: string[] & {__b?: 1e999}; text: string & {__b?: 1e999}}", nil},
		// TypeScript keeps `number`.
		{"{n: number | 1e999}", nil},
		{"Exclude<Size, Size.Big | Size.Less>", nil},
		{"Size.Small", nil},
		{"{a: string; read(): 1e999}", nil},
	}
	var lines []string
	for index, testCase := range cases {
		lines = append(lines, infiniteCalls(index, "createJsonEncoderFn", testCase.typeText)...)
	}
	messages := infiniteMessages(t, lines)
	for index, testCase := range cases {
		for shape, got := range map[string][]string{"static": messages[2*index], "reflect": messages[2*index+1]} {
			if slices.Sort(got); !slices.Equal(got, testCase.want) {
				t.Errorf("%s (%s): got %q, want %q", testCase.typeText, shape, got, testCase.want)
			}
		}
	}
}

func TestInfiniteValues_OnlyJSONFunctions(t *testing.T) {
	factories := map[string]bool{
		"createJsonEncoderFn": true, "createJsonDecoderFn": true, "createJsonParseFn": true, "createJsonSchemaFn": true,
		"createPrepareForJsonFn": true, "createRestoreFromJsonFn": true, "createStandardSchema": true,
		"createValidateFn": false, "createGetValidationErrorsFn": false, "createParseFn": false,
		"createRemoveUnknownKeysFn": false, "formatTransformFn": false, "createMockDataFn": false,
	}
	var names, lines []string
	for name := range factories {
		names = append(names, name)
		lines = append(lines, infiniteCalls(len(names), name, "{limit: 1e999}")...)
	}
	messages := infiniteMessages(t, lines)
	for index, name := range names {
		for shape, got := range map[string][]string{"static": messages[2*index], "reflect": messages[2*index+1]} {
			if reported := len(got) > 0; reported != factories[name] {
				t.Errorf("%s (%s): reported %v, want %v", name, shape, reported, factories[name])
			}
		}
	}
}

// The user's own function writes the value, so there is nothing to report.
func TestInfiniteValues_NotWhereAnOverrideRuns(t *testing.T) {
	messages := infiniteMessages(t, []string{
		"overrideJsonEncoder<1e999 | 'x'>(() => '\"x\"'); overrideParse<1e999 | 'y'>(() => 'y');",
		"export const a = createJsonEncoderFn<1e999 | 'x'>(); declare const x: 1e999 | 'x';",
		"export const b = createJsonEncoderFn(x);",
		"export const c = createJsonDecoderFn<1e999 | 'x'>();",
		"export const d = createJsonParseFn<1e999 | 'y'>();",
		// Parse runs a nested override, the encoder writes the nested value itself.
		"export const e = createJsonParseFn<{at: 1e999 | 'y'}>();",
		"export const f = createJsonEncoderFn<{at: 1e999 | 'x'}>();",
	})
	for line, want := range []int{0, 0, 0, 1, 0, 0, 1} {
		if len(messages[line]) != want {
			t.Errorf("line %d: got %q, want %d messages", line, messages[line], want)
		}
	}
}
