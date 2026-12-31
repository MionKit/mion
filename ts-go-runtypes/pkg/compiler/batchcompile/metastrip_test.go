package batchcompile

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// stripUserTS marks one branded type both ways, holds a brand-only declaration and an override whose pure function
// takes branded parameters: the override rewrite swallows the function whole, strips inside it included.
const stripUserTS = `import {getRunTypeId, overrideValidate} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
export interface User {email: TF.Email; tags: TF.FormattedArray<TF.Lowercase[], {maxItems: 3}>}
export const email: TF.Email = 'a@b.co';
export const fromType = getRunTypeId<TF.Email>();
export const fromValue = getRunTypeId(email);
export const userId = getRunTypeId<User>();
export type Tagged = {tag: TF.Lowercase};
overrideValidate<Tagged>((v: unknown, tag?: TF.Lowercase): v is Tagged => tag !== undefined || v !== null);
`

// stripPlainTS has brands and no marker: the transform still writes it sanitized.
const stripPlainTS = `import * as TF from '@mionjs/run-types/formats';
export type Weight = number & {unit?: ['kg']};
export const label = (name: TF.Email): TF.Lowercase => name.toLowerCase() as TF.Lowercase;
`

// stripProject writes the project into a fresh dir and compiles it in ts emit mode with the given strip setting.
func stripProject(t *testing.T, strip bool, target constants.Target) string {
	t.Helper()
	marker, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package unavailable: %v", err)
	}
	tmp := t.TempDir()
	for rel, content := range marker {
		writeFile(t, filepath.Join(tmp, filepath.FromSlash(rel)), content)
	}
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "user.ts"), stripUserTS)
	writeFile(t, filepath.Join(tmp, "src", "plain.ts"), stripPlainTS)
	result, err := Run(Options{
		Cwd:           tmp,
		TsconfigPath:  "tsconfig.json",
		GenDir:        filepath.Join(tmp, ".mion"),
		StripMetadata: strip,
		ResolverOpts: resolver.Options{Cwd: tmp, EmitMode: constants.EmitTS, ModuleMode: constants.ModuleModeDefault,
			InlineMode: constants.InlineModeDefault, CacheDir: filepath.Join(tmp, ".cache"),
			Target: target, FixedTuples: target == constants.TargetScriptc, JSEngine: jsengine.NewSidecar("")},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, diag := range result.Diagnostics {
		if diag.Code != "override-validate-affects-json" {
			t.Errorf("diagnostic: %+v", diag)
		}
	}
	return tmp
}

func readOut(t *testing.T, dir, rel string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// generatedModules reads every generated module under genDir, keyed by its path below it.
func generatedModules(t *testing.T, dir string) map[string]string {
	t.Helper()
	modules := map[string]string{}
	root := filepath.Join(dir, ".mion")
	filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			modules[filepath.ToSlash(rel)] = readOut(t, root, rel)
		}
		return nil
	})
	return modules
}

var brandText = regexp.MustCompile(`TF\.|unit\?`)

func TestCompile_StripWritesPlainTypes(t *testing.T) {
	plain := stripProject(t, false, constants.TargetJS)
	stripped := stripProject(t, true, constants.TargetJS)

	if got := readOut(t, plain, "dist/plain.ts"); got != stripPlainTS {
		t.Errorf("without the strip a brand-only file copies verbatim, got\n%s", got)
	}
	if got := readOut(t, plain, "dist/user.ts"); !strings.Contains(got, "email: TF.Email;") {
		t.Errorf("without the strip the brands stay:\n%s", got)
	}

	wantPlain := `import * as TF from '@mionjs/run-types/formats';
export type Weight = number;
export const label = (name: string): string => name.toLowerCase() as string;
`
	if got := readOut(t, stripped, "dist/plain.ts"); got != wantPlain {
		t.Errorf("brand-only file:\ngot\n%s\nwant\n%s", got, wantPlain)
	}
	user := readOut(t, stripped, "dist/user.ts")
	for _, want := range []string{
		"export interface User {email: string; tags: string[]}",
		"export const email: string = 'a@b.co';",
		"export type Tagged = {tag: string};",
		"overrideValidate<Tagged>((() => {}) as any",
	} {
		if !strings.Contains(user, want) {
			t.Errorf("stripped user.ts lacks %q:\n%s", want, user)
		}
	}
	// The import line stays: TF no longer names a type, and scriptc drops an unused namespace import.
	if body := strings.SplitN(user, "\n", 3)[2]; brandText.MatchString(body) {
		t.Errorf("stripped user.ts keeps a brand:\n%s", user)
	}

	plainModules, strippedModules := generatedModules(t, plain), generatedModules(t, stripped)
	if len(plainModules) == 0 || !sameKeys(plainModules, strippedModules) {
		t.Fatalf("the strip changed the generated module set:\n%v\n%v", keys(plainModules), keys(strippedModules))
	}
	for path, content := range plainModules {
		if strippedModules[path] != content {
			t.Errorf("the strip changed generated module %s", path)
		}
	}
}

// The two marker call shapes mint one id for a branded type, with or without the strip.
func TestCompile_StripKeepsBothMarkerShapesOnOneId(t *testing.T) {
	idPattern := regexp.MustCompile(`export const (fromType|fromValue) = getRunTypeId\S*\(\w+, (\w+)\);`)
	for _, strip := range []bool{false, true} {
		user := readOut(t, stripProject(t, strip, constants.TargetJS), "dist/user.ts")
		ids := map[string]string{}
		for _, match := range idPattern.FindAllStringSubmatch(user, -1) {
			ids[match[1]] = match[2]
		}
		if ids["fromType"] == "" || ids["fromType"] != ids["fromValue"] {
			t.Errorf("strip=%v: getRunTypeId<TF.Email>() id %q, getRunTypeId(email) id %q", strip, ids["fromType"], ids["fromValue"])
		}
	}
}

// The scriptc target strips with no option set.
func TestCompile_ScriptcTargetStrips(t *testing.T) {
	dir := stripProject(t, false, constants.TargetScriptc)
	if got := readOut(t, dir, "dist/plain.ts"); strings.Contains(got, "TF.Email") || !strings.Contains(got, "export type Weight = number;") {
		t.Errorf("the scriptc target kept a brand:\n%s", got)
	}
}

func keys(modules map[string]string) []string {
	out := make([]string, 0, len(modules))
	for key := range modules {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func sameKeys(left, right map[string]string) bool {
	return strings.Join(keys(left), "\n") == strings.Join(keys(right), "\n")
}

// A strip that collapses lines keeps the source map exact: a scriptc error after it reports the original line.
func TestCompile_StripKeepsTheSourceMap(t *testing.T) {
	marker, err := testfixtures.RealMarkerPackage()
	if err != nil {
		t.Fatalf("real marker package unavailable: %v", err)
	}
	tmp := t.TempDir()
	for rel, content := range marker {
		writeFile(t, filepath.Join(tmp, filepath.FromSlash(rel)), content)
	}
	writeFile(t, filepath.Join(tmp, "tsconfig.json"), tsconfigJSON)
	writeFile(t, filepath.Join(tmp, "src", "weight.ts"), "export type Weight = number &\n  {\n    unit?: ['kg'];\n  };\nexport const weight: Weight = 1;\n")
	result, err := Run(Options{Cwd: tmp, TsconfigPath: "tsconfig.json", GenDir: filepath.Join(tmp, ".mion"), StripMetadata: true,
		ResolverOpts: resolver.Options{Cwd: tmp, EmitMode: constants.EmitTS, ModuleMode: constants.ModuleModeDefault,
			InlineMode: constants.InlineModeDefault, CacheDir: filepath.Join(tmp, ".cache")}})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	out := filepath.Join(tmp, "dist", "weight.ts")
	if got := readOut(t, tmp, "dist/weight.ts"); got != "export type Weight = number;\nexport const weight: Weight = 1;\n" {
		t.Fatalf("weight.ts = %q", got)
	}
	emitted := result.EmittedSources[out]
	line, column, ok := sourcerewrite.OriginalPosition(emitted.Map, 1, 13)
	if !ok || line != 4 || column != 13 {
		t.Errorf("line 2 col 14 of the output maps to (%d, %d, %v), want line 5 col 14 of the source", line, column, ok)
	}
}
