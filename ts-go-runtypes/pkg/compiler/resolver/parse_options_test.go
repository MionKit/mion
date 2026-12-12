package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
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
export const parseMutate = createParseFn<Custom>(undefined, {strategy: 'mutate'});
export const parseMutateStrict = createParseFn<Custom>(undefined, {strategy: 'mutate', checkUnknowns: true});
export const parseMutateUnion = createParseFn<Custom>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
export const parseCompact = createParseFn<Custom>(undefined, {strategy: 'compact'});
export const parseCompactUnion = createParseFn<Custom>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
`)
	for _, opName := range []string{
		"parseClone", "parseCloneStrict", "parseCloneUnionKeys",
		"parseMutate", "parseMutateStrict", "parseMutateUnionKeys",
		"parseCompact", "parseCompactUnionKeys",
	} {
		name, ok := findEntryWith(modules, familyPrefix(t, opName))
		if !ok {
			t.Fatalf("missing overridden entry for %s\nmodules: %v", opName, keys(modules))
		}
		if body := modules[name]; len(body) == 0 {
			t.Fatalf("empty entry body for %s", name)
		}
	}
}

func TestParseOptions_MutateAndCompactStrategyRouting(t *testing.T) {
	modules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Box { n: number }
export const mutatePlain = createParseFn<Box>(undefined, {strategy: 'mutate'});
export const mutateStrict = createParseFn<Box>(undefined, {strategy: 'mutate', checkUnknowns: true});
export const mutateUnion = createParseFn<Box>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
export const mutateBoth = createParseFn<Box>(undefined, {strategy: 'mutate', checkUnknowns: true, checkUnionUnknowns: true});
export const compactPlain = createParseFn<Box>(undefined, {strategy: 'compact'});
export const compactUnion = createParseFn<Box>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
export const compactStrict = createParseFn<Box>(undefined, {strategy: 'compact', checkUnknowns: true});
`)
	for _, opName := range []string{"parseMutate", "parseMutateStrict", "parseMutateUnionKeys", "parseCompact", "parseCompactUnionKeys"} {
		if _, ok := findEntryWith(modules, familyPrefix(t, opName)); !ok {
			t.Fatalf("missing %s entry\nmodules: %v", opName, keys(modules))
		}
	}

	staticMutate := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Box { n: number }
export const fn = createParseFn<Box>(undefined, {strategy: 'mutate'});
`)
	reflMutate := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Box { n: number }
const box: Box = {n: 1};
export const fn = createParseFn(box, {strategy: 'mutate'});
`)
	for k := range staticMutate {
		if _, ok := reflMutate[k]; !ok {
			t.Fatalf("mutate static module %q missing from reflection build\nreflection: %v", k, keys(reflMutate))
		}
	}

	staticCompact := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Box { n: number }
export const fn = createParseFn<Box>(undefined, {strategy: 'compact'});
`)
	reflCompact := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Box { n: number }
const box: Box = {n: 1};
export const fn = createParseFn(box, {strategy: 'compact'});
`)
	for k := range staticCompact {
		if _, ok := reflCompact[k]; !ok {
			t.Fatalf("compact static module %q missing from reflection build\nreflection: %v", k, keys(reflCompact))
		}
	}

	orthoModules := scanEntryModules(t, `import {createParseFn} from '@mionjs/run-types';
interface Node { v: number; next?: Node }
export const mutTypeof = createParseFn<Node>(undefined, {strategy: 'mutate', numberMode: 'typeof'});
export const mutCirc = createParseFn<Node>(undefined, {strategy: 'mutate', rejectCircularRefs: true});
export const cmpNotNaN = createParseFn<Node>(undefined, {strategy: 'compact', numberMode: 'notNaN'});
export const cmpCirc = createParseFn<Node>(undefined, {strategy: 'compact', rejectCircularRefs: true});
`)
	mutOp, _ := operations.ByName("parseMutate")
	cmpOp, _ := operations.ByName("parseCompact")
	for label, hash := range map[string]string{
		"mutate+typeof":    operations.FnHashFor(mutOp, []string{"numberTypeof"}, "", false),
		"mutate+circular":  operations.FnHashFor(mutOp, nil, "", true),
		"compact+notNaN":   operations.FnHashFor(cmpOp, []string{"numberNotNaN"}, "", false),
		"compact+circular": operations.FnHashFor(cmpOp, nil, "", true),
	} {
		if _, ok := findEntryWith(orthoModules, hash+"_"); !ok {
			t.Fatalf("missing emitted entry for %s (prefix %q)\nmodules: %v", label, hash+"_", keys(orthoModules))
		}
	}
}

func TestJsonParseOptions_RoutingAndFormEquivalence(t *testing.T) {
	staticModules := scanEntryModules(t, `import {createJsonParseFn} from '@mionjs/run-types';
interface Box { n: number }
export const fn = createJsonParseFn<Box>();
`)
	reflModules := scanEntryModules(t, `import {createJsonParseFn} from '@mionjs/run-types';
interface Box { n: number }
const box: Box = {n: 1};
export const fn = createJsonParseFn(box);
`)
	if _, ok := findEntryWith(staticModules, familyPrefix(t, "jsonParseClone")); !ok {
		t.Fatalf("missing jsonParseClone entry\nmodules: %v", keys(staticModules))
	}
	// The jsonParse composite reads the typed-input parseClone.
	typedParse := operations.VariantHash("parseClone", []string{constants.TypedInputOption}) + "_"
	if _, ok := findEntryWith(staticModules, typedParse); !ok {
		t.Fatalf("missing underlying typed-input parseClone entry\nmodules: %v", keys(staticModules))
	}
	for k := range staticModules {
		if _, ok := reflModules[k]; !ok {
			t.Fatalf("jsonParse static module %q missing from reflection build\nreflection: %v", k, keys(reflModules))
		}
	}

	allModules := scanEntryModules(t, `import {createJsonParseFn} from '@mionjs/run-types';
interface Box { n: number }
export const c1 = createJsonParseFn<Box>();
export const c2 = createJsonParseFn<Box>(undefined, {checkUnknowns: true});
export const c3 = createJsonParseFn<Box>(undefined, {checkUnionUnknowns: true});
export const m1 = createJsonParseFn<Box>(undefined, {strategy: 'mutate'});
export const m2 = createJsonParseFn<Box>(undefined, {strategy: 'mutate', checkUnknowns: true});
export const m3 = createJsonParseFn<Box>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
export const k1 = createJsonParseFn<Box>(undefined, {strategy: 'compact'});
export const k2 = createJsonParseFn<Box>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
export const t1 = createJsonParseFn<Box>(undefined, {numberMode: 'typeof'});
`)
	for _, opName := range []string{
		"jsonParseClone", "jsonParseCloneStrict", "jsonParseCloneUnionKeys",
		"jsonParseMutate", "jsonParseMutateStrict", "jsonParseMutateUnionKeys",
		"jsonParseCompact", "jsonParseCompactUnionKeys",
	} {
		if _, ok := findEntryWith(allModules, familyPrefix(t, opName)); !ok {
			t.Fatalf("missing %s entry\nmodules: %v", opName, keys(allModules))
		}
	}
	jpOp, _ := operations.ByName("jsonParseClone")
	typeofHash := operations.FnHashFor(jpOp, []string{"numberTypeof"}, "", false)
	typeofEntryKey, ok := findEntryWith(allModules, typeofHash+"_")
	if !ok {
		t.Fatalf("missing numberMode=typeof jsonParseClone entry (prefix %q)\nmodules: %v", typeofHash+"_", keys(allModules))
	}
	wantParseVariant := operations.VariantHash("parseClone", []string{"numberTypeof", constants.TypedInputOption}) + "_"
	if !strings.Contains(allModules[typeofEntryKey], wantParseVariant) {
		t.Fatalf("numberMode=typeof jsonParseClone entry %q does not reference variant parseClone %q:\n%s",
			typeofEntryKey, wantParseVariant, allModules[typeofEntryKey])
	}
}
