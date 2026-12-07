package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
)

func TestParseOptions_PlainStaticAndReflectionFormEquivalence(t *testing.T) {
	staticModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
export const parseAny = createParseFn<any>();
export const parseUnk = createParseFn<unknown>();
`)
	reflectionModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
const anyVal: any = 1;
const unkVal: unknown = 1;
export const parseAny = createParseFn(anyVal);
export const parseUnk = createParseFn(unkVal);
`)
	prefix := familyPrefix(t, "parseClone")
	if countEntriesWithPrefix(staticModules, prefix) < 2 {
		t.Fatalf("expected parseClone entries for static any/unknown\nmodules: %v", keys(staticModules))
	}
	if countEntriesWithPrefix(reflectionModules, prefix) < 2 {
		t.Fatalf("expected parseClone entries for reflection any/unknown\nmodules: %v", keys(reflectionModules))
	}
	for k := range staticModules {
		if _, ok := reflectionModules[k]; !ok {
			t.Fatalf("static module %q missing from reflection build\nreflection: %v", k, keys(reflectionModules))
		}
	}
}

func TestParseOptions_CheckUnknownsAndUnionUnknownsRouting(t *testing.T) {
	strictModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
export const parseStrict = createParseFn<unknown>(undefined, {checkUnknowns: true});
`)
	if _, ok := findEntryWith(strictModules, familyPrefix(t, "parseCloneStrict")); !ok {
		t.Fatalf("no parseCloneStrict entry emitted\nmodules: %v", keys(strictModules))
	}

	unionModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
export const parseUnion = createParseFn<unknown>(undefined, {checkUnionUnknowns: true});
`)
	if _, ok := findEntryWith(unionModules, familyPrefix(t, "parseCloneUnionKeys")); !ok {
		t.Fatalf("no parseCloneUnionKeys entry emitted\nmodules: %v", keys(unionModules))
	}

	bothModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
export const parseBoth = createParseFn<unknown>(undefined, {checkUnknowns: true, checkUnionUnknowns: true});
`)
	if _, ok := findEntryWith(bothModules, familyPrefix(t, "parseCloneStrict")); !ok {
		t.Fatalf("expected checkUnknowns to win and emit parseCloneStrict\nmodules: %v", keys(bothModules))
	}
	if _, ok := findEntryWith(bothModules, familyPrefix(t, "parseCloneUnionKeys")); ok {
		t.Fatalf("both parseCloneStrict and parseCloneUnionKeys emitted for one call\nmodules: %v", keys(bothModules))
	}
}

func TestParseOptions_NumberModeAndCircularGuardDistinctFnHashes(t *testing.T) {
	modules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
export const parseDefault = createParseFn<unknown>(undefined, {strategy: 'clone'});
export const parseTypeof = createParseFn<unknown>(undefined, {numberMode: 'typeof'});
export const parseNotNaN = createParseFn<unknown>(undefined, {numberMode: 'notNaN'});
export const parseCircular = createParseFn<unknown>(undefined, {rejectCircularRefs: true});
`)
	op, ok := operations.ByName("parseClone")
	if !ok {
		t.Fatal("parseClone operation missing from registry")
	}
	expectedHashes := map[string]string{
		"default":  operations.FnHashFor(op, nil, "", false),
		"typeof":   operations.FnHashFor(op, []string{"numberTypeof"}, "", false),
		"notNaN":   operations.FnHashFor(op, []string{"numberNotNaN"}, "", false),
		"circular": operations.FnHashFor(op, nil, "", true),
	}
	seen := make(map[string]string, len(expectedHashes))
	for label, hash := range expectedHashes {
		if other, dup := seen[hash]; dup {
			t.Fatalf("expected distinct fnHashes for %s and %s, both got %q", other, label, hash)
		}
		seen[hash] = label
		if _, found := findEntryWith(modules, hash+"_"); !found {
			t.Fatalf("missing emitted entry for %s (prefix %q)\nmodules: %v", label, hash+"_", keys(modules))
		}
	}
}

func TestParseOptions_OverrideParseAppliesToAllVariants(t *testing.T) {
	modules := scanEntryModules(t, `import {createParseFn, overrideParse} from '@mionjs/run-types';
interface Custom { raw: string }
overrideParse<Custom>((v) => ({raw: String(v)}));
export const parsePlain = createParseFn<Custom>();
export const parseStrict = createParseFn<Custom>(undefined, {checkUnknowns: true});
export const parseUnion = createParseFn<Custom>(undefined, {checkUnionUnknowns: true});
`)
	for _, opName := range []string{"parseClone", "parseCloneStrict", "parseCloneUnionKeys"} {
		name, ok := findEntryWith(modules, familyPrefix(t, opName))
		if !ok {
			t.Fatalf("missing overridden entry for %s\nmodules: %v", opName, keys(modules))
		}
		if body := modules[name]; len(body) == 0 {
			t.Fatalf("empty entry body for %s", name)
		}
	}
}
