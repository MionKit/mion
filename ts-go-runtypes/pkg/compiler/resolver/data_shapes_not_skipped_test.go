package resolver_test

import "testing"

// A written `{}`, an empty interface and an all-optional data interface are data: an object is all-skipped only
// when every member drops for a non-data value, so these build every family with no runtype diagnostic.
const dataShapesPrelude = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn,
	createRemoveUnknownKeysFn} from '@mionjs/run-types';
interface Empty {}
interface Options { name?: string; size?: number }
`

func TestDataShapesNotSkipped_NoDiagnostic_Static(t *testing.T) {
	code := dataShapesPrelude
	for _, typeText := range []string{"{}", "Empty", "Options"} {
		code += `export const v_` + safeIdent(typeText) + ` = [
	createValidateFn<` + typeText + `>(),
	createGetValidationErrorsFn<` + typeText + `>(),
	createJsonEncoderFn<` + typeText + `>(undefined, {strategy: 'mutate'}),
	createJsonEncoderFn<` + typeText + `>(undefined, {strategy: 'clone'}),
	createJsonEncoderFn<` + typeText + `>(undefined, {strategy: 'compact'}),
	createJsonDecoderFn<` + typeText + `>(),
	createRemoveUnknownKeysFn<` + typeText + `>(),
];
`
	}
	expectNoRuntypeDiagnostic(t, code)
}

func TestDataShapesNotSkipped_NoDiagnostic_Value(t *testing.T) {
	code := dataShapesPrelude + `const written = {};
const empty: Empty = {};
const options: Options = {};
`
	for _, name := range []string{"written", "empty", "options"} {
		code += `export const v_` + name + ` = [
	createValidateFn(` + name + `),
	createGetValidationErrorsFn(` + name + `),
	createJsonEncoderFn(` + name + `, {strategy: 'clone'}),
	createJsonDecoderFn(` + name + `),
	createRemoveUnknownKeysFn(` + name + `),
];
`
	}
	expectNoRuntypeDiagnostic(t, code)
}

func expectNoRuntypeDiagnostic(t *testing.T, code string) {
	t.Helper()
	response := wholeProgram(t, map[string]string{"a.ts": code})
	for _, diagnostic := range runtypeDiagsOf(response.Diagnostics) {
		t.Errorf("unexpected %s at %s: %v", diagnostic.Code, shortFile(diagnostic.Site.FilePath), diagnostic.Args)
	}
}

func safeIdent(typeText string) string {
	if typeText == "{}" {
		return "written"
	}
	return typeText
}
