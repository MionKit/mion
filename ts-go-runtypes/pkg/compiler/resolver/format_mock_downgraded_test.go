package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// With its error turned off, the mock throws in place of drawing from an option it cannot read.
func checkDowngradedMock(t *testing.T, decls, call string) {
	t.Helper()
	resp := scanGenerator(t, decls, "// @mion-downgrade-error\n"+call)
	if found := findDiag(resp, diagnostics.CodeFMTInvalidParams); found == nil || !found.Downgraded {
		t.Fatalf("want a downgraded %s, got %+v", diagnostics.CodeFMTInvalidParams, resp.Diagnostics)
	}
	for _, source := range resp.EntryModules {
		if strings.Contains(source, "Cannot mock this type") {
			return
		}
	}
	t.Fatalf("the mock draws a value: %v", resp.EntryModules)
}

var wrongTypeDowngraded = []string{
	`type Code = TF.String<{maxLength: 'x'}>;`,
	`type Code = TF.String<{generator: 5}>;`,
	`type Code = TF.Email<{localPart: {generator: 'firstName'; minLength: 'x'}}>;`,
	`type Code = TypeFormat<string, 'dateTime', {splitChar: 5}>;`,
	`type Code = TypeFormat<string, 'ip', {version: '4'}>;`,
	`type Code = TypeFormat<unknown[], 'formattedArray', {maxItems: '2'}>;`,
}

func TestDowngradedMock_WrongTypeStatic(t *testing.T) {
	for _, decl := range wrongTypeDowngraded {
		t.Run(decl, func(t *testing.T) {
			checkDowngradedMock(t, "import type {TypeFormat} from '@mionjs/run-types';\n"+decl, "export const mock = createMockDataFn<Code>();")
		})
	}
}

func TestDowngradedMock_WrongTypeValue(t *testing.T) {
	for _, decl := range wrongTypeDowngraded {
		t.Run(decl, func(t *testing.T) {
			checkDowngradedMock(t, "import type {TypeFormat} from '@mionjs/run-types';\n"+decl+"\ndeclare const code: Code;", "export const mock = createMockDataFn(code);")
		})
	}
}
