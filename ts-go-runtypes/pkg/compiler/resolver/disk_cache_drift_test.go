package resolver_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const driftImports = `import {createValidateFn, createGetValidationErrorsFn, createJsonEncoderFn, createJsonDecoderFn,
  createJsonParseFn, createRemoveUnknownKeysFn, getRunTypeId} from '@mionjs/run-types';
`

// driftUses reaches C inline (array item, union arm, tuple slot, optional) and as a dep (Map value) in every family shape.
const driftUses = `type C = {k45: string};
export interface P {c: C[]; d: C | number; e: [C, number]; f: Map<string, C>; g?: C}
export const isP = createValidateFn<P>();
export const errP = createGetValidationErrorsFn<P>();
export const encP = createJsonEncoderFn<P>();
export const decP = createJsonDecoderFn<P>();
export const compactP = createJsonEncoderFn<P>(undefined, {strategy: 'compact'});
export const compactDecP = createJsonDecoderFn<P>(undefined, {strategy: 'compact'});
export const stripP = createRemoveUnknownKeysFn<P>();
export const encC = createJsonEncoderFn<C>();
`

// driftScan builds src cold when cacheDir is empty.
func driftScan(t *testing.T, src, cacheDir string, mode constants.EmitMode, hashLength int, extra ...func(*resolver.Options)) (map[string]string, []diagnostics.Diagnostic) {
	t.Helper()
	session := setupInlineWith(t, map[string]string{"a.ts": src}, func(programOpts *program.Options, resolverOpts *resolver.Options) {
		programOpts.SingleThreaded = true
		resolverOpts.SingleThreaded = true
		resolverOpts.EmitMode = mode
		resolverOpts.CacheDir = cacheDir
		resolverOpts.HashLength = hashLength
		for _, set := range extra {
			set(resolverOpts)
		}
	})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeEntryModules: true})
	if response.Error != "" {
		t.Fatalf("scan: %s", response.Error)
	}
	return response.EntryModules, response.Diagnostics
}

// expectWarmEqualsCold builds first into a fresh cache, then second warm and cold: the two must match byte for byte.
func expectWarmEqualsCold(t *testing.T, first, second string, mode constants.EmitMode, hashLength int, extra ...func(*resolver.Options)) {
	t.Helper()
	cacheDir := t.TempDir()
	driftScan(t, first, cacheDir, mode, hashLength, extra...)
	if cachedEntryCount(t, cacheDir) == 0 {
		t.Fatalf("the first build persisted no entry, so the second could not read a stale one")
	}
	warm, _ := driftScan(t, second, cacheDir, mode, hashLength, extra...)
	cold, _ := driftScan(t, second, "", mode, hashLength, extra...)
	keys := map[string]bool{}
	for key := range cold {
		keys[key] = true
	}
	for key := range warm {
		keys[key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if warm[key] != cold[key] {
			t.Errorf("%s: module %s differs between a warm and a cold build\ncold:\n%s\nwarm:\n%s", mode, key, cold[key], warm[key])
		}
	}
}

// The type C is first seen anonymous, so it has no TypeName and inlines; once that site goes, C is named and gets its own entry.
func expectFirstSightNameDrift(t *testing.T, anonymousSite string) {
	t.Helper()
	for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
		expectWarmEqualsCold(t, driftImports+anonymousSite+driftUses, driftImports+driftUses, mode, 0)
	}
}

func TestDiskCacheDrift_FirstSightTypeName_Static(t *testing.T) {
	expectFirstSightNameDrift(t, "export const anonymous = getRunTypeId<{k45: string}>();\n")
}

func TestDiskCacheDrift_FirstSightTypeName_Value(t *testing.T) {
	expectFirstSightNameDrift(t, "const sample = {k45: 'a'};\nexport const anonymous = getRunTypeId(sample);\n")
}

// collisionKey finds two `{k<i>: string}` shapes sharing one 2-char id, so the test survives a version bump moving the salt.
func collisionKey(t *testing.T, site func(i int) string) (owner, victim string) {
	t.Helper()
	var src strings.Builder
	src.WriteString(driftImports)
	for i := 0; i < 300; i++ {
		src.WriteString(site(i))
	}
	_, diags := driftScan(t, src.String(), "", constants.EmitTS, 2)
	key := regexp.MustCompile(`^30\{32:"(k\d+)":5\}$`)
	for _, diag := range diags {
		if diag.Code != diagnostics.CodeTypeIdCollision || len(diag.Args) < 4 {
			continue
		}
		ownerMatch, victimMatch := key.FindStringSubmatch(diag.Args[1]), key.FindStringSubmatch(diag.Args[3])
		if ownerMatch != nil && victimMatch != nil {
			return ownerMatch[1], victimMatch[1]
		}
	}
	t.Fatalf("no two `{k<i>: string}` shapes collided at hash length 2: %v", diags)
	return "", ""
}

// A build failing on a hash collision persists no placeholder id, and the next build matches a cold one.
func expectCollisionLeavesNoTrace(t *testing.T, site func(i int) string) {
	t.Helper()
	owner, victim := collisionKey(t, site)
	ownerIndex, _ := strconv.Atoi(strings.TrimPrefix(owner, "k"))
	victimIndex, _ := strconv.Atoi(strings.TrimPrefix(victim, "k"))
	uses := strings.ReplaceAll(driftUses, "k45", victim)
	colliding := driftImports + site(ownerIndex) + site(victimIndex) + uses
	clean := driftImports + uses

	cacheDir := t.TempDir()
	_, diags := driftScan(t, colliding, cacheDir, constants.EmitTS, 2)
	if !slices.ContainsFunc(diags, func(diag diagnostics.Diagnostic) bool { return diag.Code == diagnostics.CodeTypeIdCollision }) {
		t.Fatalf("the first build did not collide: %v", diags)
	}
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		ids := slices.Concat(entry.ChildRefs, entry.ElidedRefs)
		for _, ref := range entry.NodeRefs {
			ids = append(ids, ref.ChildRef)
		}
		for _, ref := range entry.CrossFamilyRefs {
			ids = append(ids, diskcache.ChildRef{StructuralID: ref.StructuralID, Hash: ref.Hash})
		}
		for _, ref := range ids {
			if strings.HasPrefix(ref.Hash, "x_c") {
				t.Errorf("%s persists the collision placeholder id %s", path, ref.Hash)
			}
		}
	})
	expectWarmEqualsCold(t, colliding, clean, constants.EmitTS, 2)
}

func TestDiskCacheDrift_CollisionPlaceholder_Static(t *testing.T) {
	expectCollisionLeavesNoTrace(t, func(i int) string {
		return "export const s" + strconv.Itoa(i) + " = getRunTypeId<{k" + strconv.Itoa(i) + ": string}>();\n"
	})
}

func TestDiskCacheDrift_CollisionPlaceholder_Value(t *testing.T) {
	expectCollisionLeavesNoTrace(t, func(i int) string {
		index := strconv.Itoa(i)
		return "const v" + index + " = {k" + index + ": 'a'};\nexport const s" + index + " = getRunTypeId(v" + index + ");\n"
	})
}

// expectTupleWarmEqualsCold covers a root tuple, whose fixedTuples types are spelled slot by slot.
func expectTupleWarmEqualsCold(t *testing.T, uses string) {
	t.Helper()
	src := driftImports + "type Slots = [when: Date, name: string, note?: string, ...rest: bigint[]];\n" + uses
	for _, fixedTuples := range []bool{false, true} {
		expectWarmEqualsCold(t, src, src, constants.EmitTS, 0, func(opts *resolver.Options) { opts.FixedTuples = fixedTuples })
	}
}

func TestDiskCacheDrift_TupleStrategies_Static(t *testing.T) {
	expectTupleWarmEqualsCold(t, `export const id = getRunTypeId<Slots>();
export const enc = createJsonEncoderFn<Slots>(undefined, {strategy: 'clone'});
export const dec = createJsonDecoderFn<Slots>(undefined, {strategy: 'clone'});
export const encMutate = createJsonEncoderFn<Slots>(undefined, {strategy: 'mutate'});
export const decMutate = createJsonDecoderFn<Slots>(undefined, {strategy: 'mutate'});
export const encCompact = createJsonEncoderFn<Slots>(undefined, {strategy: 'compact'});
export const decCompact = createJsonDecoderFn<Slots>(undefined, {strategy: 'compact'});
export const parse = createJsonParseFn<Slots>();
`)
}

func TestDiskCacheDrift_TupleStrategies_Value(t *testing.T) {
	expectTupleWarmEqualsCold(t, `const slots: Slots = [new Date(0), 'a'];
export const id = getRunTypeId(slots);
export const enc = createJsonEncoderFn(slots, {strategy: 'clone'});
export const dec = createJsonDecoderFn(slots, {strategy: 'clone'});
export const encMutate = createJsonEncoderFn(slots, {strategy: 'mutate'});
export const decMutate = createJsonDecoderFn(slots, {strategy: 'mutate'});
export const encCompact = createJsonEncoderFn(slots, {strategy: 'compact'});
export const decCompact = createJsonDecoderFn(slots, {strategy: 'compact'});
export const parse = createJsonParseFn(slots);
`)
}

// cachedEntries lists the `<type id>/<fn tag>` files a scan of src leaves.
func cachedEntries(t *testing.T, src string, mode constants.EmitMode) []string {
	t.Helper()
	cacheDir := t.TempDir()
	driftScan(t, src, cacheDir, mode, 0)
	var entries []string
	walkCacheEntries(t, cacheDir, func(path string, _ diskcache.RTEntry) {
		entries = append(entries, filepath.Base(filepath.Dir(path))+"/"+filepath.Base(path))
	})
	slices.Sort(entries)
	return entries
}

// A type name that is no NodeRef keeps its entry out of the cache in silence, and only a typed build names types.
func TestDiskCacheDrift_TypedBuildCachesWhatAnUntypedOneDoes(t *testing.T) {
	for _, src := range []string{typedEmitSource, driftImports + driftUses} {
		typed, untyped := cachedEntries(t, src, constants.EmitTS), cachedEntries(t, src, constants.EmitCode)
		if len(typed) == 0 || !slices.Equal(typed, untyped) {
			t.Errorf("a typed build caches %v, an untyped one %v", typed, untyped)
		}
	}
}

// Every name a cached text spells is recorded and a NodeRef, or a hit could replay a name whose type moved.
func TestDiskCacheDrift_EveryNamedTypeIsRecordedAndANodeRef(t *testing.T) {
	cacheDir := t.TempDir()
	driftScan(t, typedEmitSource, cacheDir, constants.EmitTS, 0)
	driftScan(t, driftImports+driftUses, cacheDir, constants.EmitTS, 0)
	checked := 0
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		var nodeHashes, recorded []string
		for _, ref := range entry.NodeRefs {
			nodeHashes = append(nodeHashes, ref.Hash)
		}
		for _, ref := range entry.TypeNames {
			recorded = append(recorded, ref.Prefix+ref.ID)
			if _, runTypes := entrymodules.RuntimeTypeName(ref.ID); !(runTypes && ref.Prefix == "") && !slices.Contains(nodeHashes, ref.ID) {
				t.Errorf("%s names type %s, which is not among its NodeRefs %v", path, ref.ID, entry.NodeRefs)
			}
		}
		slices.Sort(recorded)
		spelled := slices.Sorted(maps.Keys(parseModuleNames("export const factory = " + entry.Args[len(entry.Args)-1]).used))
		checked += len(spelled)
		if !slices.Equal(recorded, spelled) {
			t.Errorf("%s records the names %v, its text spells %v", path, recorded, spelled)
		}
	})
	if checked == 0 {
		t.Fatalf("no cached entry named a type: the check proved nothing")
	}
}

func walkCacheEntries(t *testing.T, root string, visit func(path string, entry diskcache.RTEntry)) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, dirEntry fs.DirEntry, err error) error {
		if err != nil || dirEntry.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var entry diskcache.RTEntry
		if err := json.Unmarshal(raw, &entry); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		visit(path, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
}

// A pattern key slot is a synthetic node outside the type table: the object's walk must still persist its entries.
func TestDiskCacheDrift_PatternPropertiesStillCached(t *testing.T) {
	src := `import {createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';
export type Pat = TF.FormattedObject<Record<string, number>, {patternProperties: {'^x-': TF.number()}}>;
export const isPat = createValidateFn<Pat>();
export const encPat = createJsonEncoderFn<Pat>();
`
	cacheDir := t.TempDir()
	driftScan(t, src, cacheDir, constants.EmitTS, 0)
	tagsByType := map[string][]string{}
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		if len(entry.NodeRefs) > 0 && entry.NodeRefs[0].TypeName == "Pat" {
			tagsByType[filepath.Base(filepath.Dir(path))] = append(tagsByType[filepath.Base(filepath.Dir(path))], filepath.Base(path))
		}
	})
	if len(tagsByType) != 1 {
		t.Fatalf("expected the entries of one root type named Pat, got %v", tagsByType)
	}
	for id, tags := range tagsByType {
		if !slices.Contains(tags, "pjs.json") {
			t.Errorf("type %s persisted only %v: the prepareForJsonClone walk reads the pattern key slot and wrote nothing", id, tags)
		}
	}
	expectWarmEqualsCold(t, src, src, constants.EmitTS, 0)
}

// swappedUnions are member pairs TypeScript itself keeps in source order.
var swappedUnions = []struct{ name, first, second, of string }{
	{"root", "{a: Date}[]", "{b: bigint}[]", "U"},
	{"property", "{a: Date}[]", "{b: bigint}[]", "{p: U}"},
	{"array", "{a: Date}[]", "{b: bigint}[]", "U[]"},
	{"map", "{a: Date}[]", "{b: bigint}[]", "Map<string, U>"},
	{"of plain objects", "{a: Date}", "{b: bigint}", "U"},
	{"of discriminated objects", "{kind: 'p'; v: Date}", "{kind: 'q'; v: bigint}", "U"},
	{"of sets", "Set<{a: Date}>", "Set<{b: bigint}>", "U"},
	{"of maps", "Map<string, {a: Date}>", "Map<string, {b: bigint}>", "U"},
	{"of index signatures", "{[k: string]: {a: Date}}", "{[k: string]: {b: bigint}}", "U"},
}

func eachSwappedUnion(t *testing.T, uses string, check func(t *testing.T, src, swapped string)) {
	t.Helper()
	for _, union := range swappedUnions {
		t.Run(union.name, func(t *testing.T) {
			source := func(first, second string) string {
				return driftImports + "type U = " + first + " | " + second + ";\ntype T = " + union.of + ";\n" + uses
			}
			check(t, source(union.first, union.second), source(union.second, union.first))
		})
	}
}

const unionUsesStatic = `export const id = getRunTypeId<T>();
export const is = createValidateFn<T>();
export const enc = createJsonEncoderFn<T>();
export const dec = createJsonDecoderFn<T>();
export const encCompact = createJsonEncoderFn<T>(undefined, {strategy: 'compact'});
export const decCompact = createJsonDecoderFn<T>(undefined, {strategy: 'compact'});
`

const unionUsesValue = `declare const value: T;
export const id = getRunTypeId(value);
export const is = createValidateFn(value);
export const enc = createJsonEncoderFn(value);
export const dec = createJsonDecoderFn(value);
export const encCompact = createJsonEncoderFn(value, {strategy: 'compact'});
export const decCompact = createJsonDecoderFn(value, {strategy: 'compact'});
`

// expectSwapChangesNothing: both spellings share one id, so they share every byte, cached or not.
func expectSwapChangesNothing(t *testing.T, src, swapped string) {
	t.Helper()
	for _, mode := range []constants.EmitMode{constants.EmitTS, constants.EmitCode} {
		before, _ := driftScan(t, src, "", mode, 0)
		after, _ := driftScan(t, swapped, "", mode, 0)
		if !maps.Equal(before, after) {
			t.Errorf("%s: the swap changes the generated code\nbefore %v\nafter %v", mode, before, after)
		}
		expectWarmEqualsCold(t, src, swapped, mode, 0)
	}
}

func TestDiskCacheDrift_UnionOrder_Static(t *testing.T) {
	eachSwappedUnion(t, unionUsesStatic, expectSwapChangesNothing)
}

func TestDiskCacheDrift_UnionOrder_Value(t *testing.T) {
	eachSwappedUnion(t, unionUsesValue, expectSwapChangesNothing)
}

// expectUnchangedUnionHits marks every cached entry: a miss on the rebuild would rewrite the file without the mark.
func expectUnchangedUnionHits(t *testing.T, src, _ string) {
	t.Helper()
	const mark = "'MARKED'"
	cacheDir := t.TempDir()
	driftScan(t, src, cacheDir, constants.EmitCode, 0)
	marked := 0
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		entry.Args[1] = mark
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		marked++
	})
	if marked == 0 {
		t.Fatalf("the first build persisted no entry")
	}
	driftScan(t, src, cacheDir, constants.EmitCode, 0)
	walkCacheEntries(t, cacheDir, func(path string, entry diskcache.RTEntry) {
		if entry.Args[1] != mark {
			t.Errorf("%s of an unchanged union was not read from the cache", path)
		}
	})
}

func TestDiskCacheDrift_UnchangedUnionIsRead_Static(t *testing.T) {
	eachSwappedUnion(t, unionUsesStatic, expectUnchangedUnionHits)
}

func TestDiskCacheDrift_UnchangedUnionIsRead_Value(t *testing.T) {
	eachSwappedUnion(t, unionUsesValue, expectUnchangedUnionHits)
}
