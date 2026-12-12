package cli

import (
	"path/filepath"
	"reflect"
	"testing"
)

// intPtr / boolPtr set a present key; nil is the absent key the merge must leave alone.
func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

// baseFlags returns build flags as the binary declares them with nothing set —
// the flag defaults that double as the binary defaults.
func baseFlags() buildFlags {
	return buildFlags{
		set:                  map[string]bool{},
		hashLength:           0,
		emitMode:             "code",
		inlineMode:           "default",
		moduleMode:           "default",
		patternSampleCount:   100,
		patternSampleRetries: 10,
		maxUnknownKeys:       10,
		jsonMaxBytes:         true,
		onlyDataTypes:        true,
	}
}

// TestMergeBuildOptions_DefaultsWhenEmpty: no flags, no plugin entry yields
// exactly the binary defaults (the RT cache is resolved separately, off the
// project's incremental setting — not part of buildOptions).
func TestMergeBuildOptions_DefaultsWhenEmpty(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{}, "/proj")
	want := buildOptions{
		hashLength: 0, emitMode: "code", inlineMode: "default", moduleMode: "default",
		genDir:             filepath.Join("/proj", ".mion"),
		patternSampleCount: 100, patternSampleRetries: 10,
		maxUnknownKeys: 10,
		jsonMaxBytes:   true,
		onlyDataTypes:  true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merge defaults = %+v, want %+v", got, want)
	}
}

// TestMergeBuildOptions_TsconfigFillsGaps: with no flags set, every tsconfig
// value flows through.
func TestMergeBuildOptions_TsconfigFillsGaps(t *testing.T) {
	plugin := tsRuntypesPlugin{
		EmitMode:             "both",
		InlineMode:           "allInternal",
		ModuleMode:           "allSingle",
		HashLength:           intPtr(9),
		SingleThreaded:       boolPtr(true),
		ParallelScan:         boolPtr(false),
		ParallelRender:       boolPtr(false),
		PatternSampleCount:   intPtr(25),
		PatternSampleRetries: intPtr(4),
		MaxUnknownKeys:       intPtr(3),
		JSONMaxBytes:         boolPtr(false),
		FixedTuples:          boolPtr(true),
		OnlyDataTypes:        boolPtr(false),
	}
	got := mergeBuildOptions(baseFlags(), plugin, "/proj")
	want := buildOptions{
		hashLength:            9,
		singleThreaded:        true,
		disableParallelScan:   true,
		disableParallelRender: true,
		genDir:                filepath.Join("/proj", ".mion"),
		emitMode:              "both",
		inlineMode:            "allInternal",
		moduleMode:            "allSingle",
		patternSampleCount:    25,
		patternSampleRetries:  4,
		maxUnknownKeys:        3,
		jsonMaxBytes:          false,
		fixedTuples:           true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merge from tsconfig = %+v, want %+v", got, want)
	}
}

// TestMergeBuildOptions_SingleThreadedOverride: an explicit --single-threaded /
// --no-single-threaded (either direction) wins over the tsconfig entry, so a host
// plugin's singleThreaded:false (→ --no-single-threaded) can force multi-threaded
// over a tsconfig singleThreaded:true, and vice versa (flag > tsconfig).
func TestMergeBuildOptions_SingleThreadedOverride(t *testing.T) {
	// tsconfig singleThreaded:true alone → on.
	if got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{SingleThreaded: boolPtr(true)}, "/proj"); !got.singleThreaded {
		t.Fatalf("tsconfig singleThreaded:true → want singleThreaded=true, got %+v", got)
	}

	// --no-single-threaded forces it back off despite the tsconfig.
	off := baseFlags()
	off.set["no-single-threaded"] = true
	off.noSingleThreaded = true
	if got := mergeBuildOptions(off, tsRuntypesPlugin{SingleThreaded: boolPtr(true)}, "/proj"); got.singleThreaded {
		t.Errorf("--no-single-threaded should override tsconfig singleThreaded:true, got singleThreaded=true")
	}

	// --single-threaded forces it on over a tsconfig singleThreaded:false.
	on := baseFlags()
	on.set["single-threaded"] = true
	on.singleThreaded = true
	if got := mergeBuildOptions(on, tsRuntypesPlugin{SingleThreaded: boolPtr(false)}, "/proj"); !got.singleThreaded {
		t.Errorf("--single-threaded should override tsconfig singleThreaded:false, got singleThreaded=false")
	}
}

// TestResolveGenDir covers the three layers: flag > tsconfig > the
// <cwd>/.mion default (there is no disable state — compile always emits).
func TestResolveGenDir(t *testing.T) {
	defaultDir := filepath.Join("/proj", ".mion")
	tests := []struct {
		name   string
		flags  buildFlags
		plugin tsRuntypesPlugin
		want   string
	}{
		{"nothing set uses the default", baseFlags(), tsRuntypesPlugin{}, defaultDir},
		{"tsconfig absolute wins over default", baseFlags(), tsRuntypesPlugin{GenDir: "/abs/rt"}, "/abs/rt"},
		{"tsconfig relative anchors under cwd", baseFlags(), tsRuntypesPlugin{GenDir: "gen/rt"}, filepath.Join("/proj", "gen/rt")},
		{"tsconfig empty falls through to default", baseFlags(), tsRuntypesPlugin{GenDir: ""}, defaultDir},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveGenDir(test.flags, test.plugin, "/proj"); got != test.want {
				t.Errorf("resolveGenDir = %q, want %q", got, test.want)
			}
		})
	}

	// An explicit --gen-dir flag wins over the tsconfig value.
	flags := baseFlags()
	flags.set["gen-dir"] = true
	flags.genDir = "/flag/rt"
	if got := resolveGenDir(flags, tsRuntypesPlugin{GenDir: "/abs/rt"}, "/proj"); got != "/flag/rt" {
		t.Errorf("flag genDir should win, got %q", got)
	}
}

// TestMergeBuildOptions_FlagOverridesTsconfig: an explicitly-set flag wins over
// the tsconfig value (tsc precedence), and an unset sibling still reads tsconfig.
func TestMergeBuildOptions_FlagOverridesTsconfig(t *testing.T) {
	flags := baseFlags()
	flags.set["emit-mode"] = true
	flags.emitMode = "functions"
	flags.set["hash-length"] = true
	flags.hashLength = 5
	flags.set["single-threaded"] = true
	flags.singleThreaded = true

	plugin := tsRuntypesPlugin{
		EmitMode:       "both",      // shadowed by the flag
		ModuleMode:     "allSingle", // no flag → wins
		HashLength:     intPtr(9),   // shadowed by the flag
		SingleThreaded: boolPtr(false),
	}
	got := mergeBuildOptions(flags, plugin, "/proj")
	if got.emitMode != "functions" {
		t.Errorf("emitMode = %q, want flag value functions", got.emitMode)
	}
	if got.hashLength != 5 {
		t.Errorf("hashLength = %d, want flag value 5", got.hashLength)
	}
	if !got.singleThreaded {
		t.Errorf("singleThreaded = false, want flag value true")
	}
	if got.moduleMode != "allSingle" {
		t.Errorf("moduleMode = %q, want tsconfig value allSingle", got.moduleMode)
	}
}

// TestMergeBuildOptions_PatternSampleKnobs: pointer keys, so an explicit
// tsconfig 0 (disable generation) is honored, and an explicitly-set flag
// still wins over the tsconfig value.
func TestMergeBuildOptions_PatternSampleKnobs(t *testing.T) {
	// Explicit tsconfig 0 disables — distinct from an absent key.
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{PatternSampleCount: intPtr(0)}, "/proj")
	if got.patternSampleCount != 0 {
		t.Errorf("patternSampleCount = %d, want tsconfig's explicit 0", got.patternSampleCount)
	}
	if got.patternSampleRetries != 10 {
		t.Errorf("patternSampleRetries = %d, want the binary default 10", got.patternSampleRetries)
	}

	// An explicitly-set flag shadows the tsconfig value.
	flags := baseFlags()
	flags.set["pattern-sample-count"] = true
	flags.patternSampleCount = 12
	flags.set["pattern-sample-retries"] = true
	flags.patternSampleRetries = 3
	plugin := tsRuntypesPlugin{PatternSampleCount: intPtr(50), PatternSampleRetries: intPtr(20)}
	got = mergeBuildOptions(flags, plugin, "/proj")
	if got.patternSampleCount != 12 || got.patternSampleRetries != 3 {
		t.Errorf("flags should win: got (%d, %d), want (12, 3)", got.patternSampleCount, got.patternSampleRetries)
	}
}

// TestMergeBuildOptions_MaxUnknownKeysFlagWins: an explicit --max-unknown-keys shadows the tsconfig value.
func TestMergeBuildOptions_MaxUnknownKeysFlagWins(t *testing.T) {
	flags := baseFlags()
	flags.set["max-unknown-keys"] = true
	flags.maxUnknownKeys = 5
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{MaxUnknownKeys: intPtr(50)}, "/proj"); got.maxUnknownKeys != 5 {
		t.Errorf("maxUnknownKeys = %d, want the flag's 5", got.maxUnknownKeys)
	}
}

// TestMergeBuildOptions_ParallelInversion: tsconfig parallelScan:true means
// parallel-on (disable=false); :false means the serial path.
func TestMergeBuildOptions_ParallelInversion(t *testing.T) {
	on := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{ParallelScan: boolPtr(true), ParallelRender: boolPtr(true)}, "/proj")
	if on.disableParallelScan || on.disableParallelRender {
		t.Errorf("parallel:true should leave disable=false, got %+v", on)
	}
	off := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{ParallelScan: boolPtr(false), ParallelRender: boolPtr(false)}, "/proj")
	if !off.disableParallelScan || !off.disableParallelRender {
		t.Errorf("parallel:false should set disable=true, got %+v", off)
	}
	// An explicit --no-parallel-scan flag wins over tsconfig parallelScan:true.
	flags := baseFlags()
	flags.set["no-parallel-scan"] = true
	flags.noParallelScan = true
	mixed := mergeBuildOptions(flags, tsRuntypesPlugin{ParallelScan: boolPtr(true)}, "/proj")
	if !mixed.disableParallelScan {
		t.Errorf("--no-parallel-scan flag should win over tsconfig parallelScan:true")
	}
}

// TestNormalizeCacheDir covers the internal MION_CACHE_DIR override normalization:
// empty stays empty (explicit disable), absolute passes through, relative
// anchors under cwd. The enable/incremental decision lives in the resolver
// (resolver.cacheLocation); this helper only resolves the override path.
func TestNormalizeCacheDir(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"empty stays empty (disable)", "", ""},
		{"whitespace-only trims to empty", "  ", ""},
		{"absolute passes through", "/abs/c", "/abs/c"},
		{"relative anchors under cwd", ".cache/rt", filepath.Join("/proj", ".cache/rt")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeCacheDir(test.value, "/proj"); got != test.want {
				t.Errorf("normalizeCacheDir(%q) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}

// TestResolveBuildPlugin reads the mion entry from an on-disk tsconfig,
// including the new pointer-typed build knobs, and tolerates a missing file.
func TestResolveBuildPlugin(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "tsconfig.json"), `{
  // build knobs
  "compilerOptions": {
    "plugins": [
      { "name": "other" },
      {
        "name": "mion",
        "emitMode": "both",
        "moduleMode": "allSingle",
        "hashLength": 9,
        "singleThreaded": true,
        "parallelScan": false,
        "genDir": "gen/rt",
      },
    ],
  },
}`)

	plugin, ok := resolveBuildPlugin(dir, "tsconfig.json")
	if !ok {
		t.Fatal("resolveBuildPlugin ok=false, want true")
	}
	if plugin.EmitMode != "both" || plugin.ModuleMode != "allSingle" {
		t.Errorf("string knobs: %+v", plugin)
	}
	if plugin.HashLength == nil || *plugin.HashLength != 9 {
		t.Errorf("hashLength pointer = %v, want 9", plugin.HashLength)
	}
	if plugin.SingleThreaded == nil || !*plugin.SingleThreaded {
		t.Errorf("singleThreaded pointer = %v, want true", plugin.SingleThreaded)
	}
	if plugin.ParallelScan == nil || *plugin.ParallelScan {
		t.Errorf("parallelScan pointer = %v, want false", plugin.ParallelScan)
	}
	if plugin.GenDir != "gen/rt" {
		t.Errorf("genDir pointer = %v, want gen/rt", plugin.GenDir)
	}

	// No tsconfig in the directory → ok=false, tolerant.
	if _, ok := resolveBuildPlugin(t.TempDir(), "tsconfig.json"); ok {
		t.Error("resolveBuildPlugin on an empty dir should return ok=false")
	}
}

// TestMergeBuildOptions_TsEmitModeFromTsconfig: the tsconfig `emitMode: "ts"` reaches the build options unflagged.
func TestMergeBuildOptions_TsEmitModeFromTsconfig(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{EmitMode: "ts"}, "/proj")
	if got.emitMode != "ts" {
		t.Errorf("emitMode = %q, want ts", got.emitMode)
	}
}

// TestUnknownPluginKeys: recognised keys are silent; a typo'd key is reported
// sorted; a project with no plugin entry or no tsconfig never warns.
func TestUnknownPluginKeys(t *testing.T) {
	withConfig := func(t *testing.T, body string) string {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "tsconfig.json"), body)
		return dir
	}

	allKnown := withConfig(t, `{ "compilerOptions": { "plugins": [
    { "name": "mion", "emitMode": "both", "hashLength": 7, "genDir": "gen" }
  ] } }`)
	if got := unknownPluginKeys(allKnown, "tsconfig.json"); len(got) != 0 {
		t.Errorf("recognised keys should not warn, got %v", got)
	}

	typos := withConfig(t, `{ "compilerOptions": { "plugins": [
    { "name": "mion", "emitMdoe": "both", "zzz": 1, "moduleMode": "allSingle" }
  ] } }`)
	got := unknownPluginKeys(typos, "tsconfig.json")
	if want := []string{"emitMdoe", "zzz"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("unknownPluginKeys = %v, want %v (sorted)", got, want)
	}

	noEntry := withConfig(t, `{ "compilerOptions": { "plugins": [ { "name": "other", "x": 1 } ] } }`)
	if got := unknownPluginKeys(noEntry, "tsconfig.json"); len(got) != 0 {
		t.Errorf("no mion entry should not warn, got %v", got)
	}

	if got := unknownPluginKeys(t.TempDir(), "tsconfig.json"); len(got) != 0 {
		t.Errorf("no tsconfig should not warn, got %v", got)
	}
}

// --- marker package gate ----------------------------------------------------

// The flag and the tsconfig entry are UNIONED rather than one shadowing the
// other: a host plugin naming its own marker package and a project naming
// another are both true at once, so dropping either would break call sites the
// other owns. This is the one merge in the file that is deliberately additive.
func TestMergeBuildOptions_MarkerPackagesUnionFlagAndTsconfig(t *testing.T) {
	flags := baseFlags()
	flags.set["marker-packages"] = true
	flags.markerPackages = "@from/flag"
	plugin := tsRuntypesPlugin{Markers: &markersPluginConfig{Packages: []string{"@from/tsconfig"}}}

	got := mergeBuildOptions(flags, plugin, "/proj").markerPackages
	want := []string{"@from/flag", "@from/tsconfig"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("markerPackages = %v, want %v", got, want)
	}
}

func TestMergeBuildOptions_MarkerPackagesSplitTrimAndDedupe(t *testing.T) {
	flags := baseFlags()
	flags.markerPackages = " @a/one , @b/two ,, @a/one "
	plugin := tsRuntypesPlugin{Markers: &markersPluginConfig{Packages: []string{"@b/two", "  ", "@c/three"}}}

	got := mergeBuildOptions(flags, plugin, "/proj").markerPackages
	want := []string{"@a/one", "@b/two", "@c/three"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("markerPackages = %v, want %v", got, want)
	}
}

func TestMergeBuildOptions_MarkerPackageCheckDefaultsOn(t *testing.T) {
	if mergeBuildOptions(baseFlags(), tsRuntypesPlugin{}, "/proj").skipMarkerPackageCheck {
		t.Error("expected the package gate to be ON with nothing configured")
	}
}

// checkPackage is a plain override (not additive): the tsconfig turns the gate
// off, and an explicit flag wins over the tsconfig either way.
func TestMergeBuildOptions_MarkerPackageCheckFromTsconfig(t *testing.T) {
	plugin := tsRuntypesPlugin{Markers: &markersPluginConfig{CheckPackage: boolPtr(false)}}
	if !mergeBuildOptions(baseFlags(), plugin, "/proj").skipMarkerPackageCheck {
		t.Error("expected checkPackage:false to disable the package gate")
	}
}

func TestMergeBuildOptions_MarkerPackageCheckFlagWinsOverTsconfig(t *testing.T) {
	flags := baseFlags()
	flags.set["no-marker-package-check"] = true
	flags.noMarkerPackageCheck = true
	// tsconfig says "keep the gate on"; the explicit flag says otherwise.
	plugin := tsRuntypesPlugin{Markers: &markersPluginConfig{CheckPackage: boolPtr(true)}}
	if !mergeBuildOptions(flags, plugin, "/proj").skipMarkerPackageCheck {
		t.Error("expected --no-marker-package-check to win over the tsconfig entry")
	}
}

// TestDowngradeErrorsKey covers the tsconfig `downgradeErrors` value in both
// shapes it accepts, and the one it does not.
func TestDowngradeErrorsKey(t *testing.T) {
	parse := func(t *testing.T, value string) (tsRuntypesPlugin, bool, error) {
		t.Helper()
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "tsconfig.json"),
			`{ "compilerOptions": { "plugins": [ { "name": "mion", "downgradeErrors": `+value+` } ] } }`)
		parsed, ok := parseTsconfig(filepath.Join(dir, "tsconfig.json"))
		if !ok {
			t.Fatal("tsconfig should parse")
		}
		return findTsRuntypesPlugin(parsed)
	}

	t.Run("list of codes", func(t *testing.T) {
		plugin, ok, err := parse(t, `["validate-symbol-root", "json-prepare-never-root"]`)
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
		if len(plugin.DowngradeErrors) != 2 || plugin.DowngradeErrors[0] != "validate-symbol-root" {
			t.Errorf("downgradeErrors = %v", plugin.DowngradeErrors)
		}
	})

	// The bare wildcard and the one-element list mean the same, so the tsconfig
	// spelling and the plugin spelling agree.
	t.Run("wildcard either way", func(t *testing.T) {
		for _, value := range []string{`"*"`, `["*"]`} {
			plugin, ok, err := parse(t, value)
			if err != nil || !ok {
				t.Fatalf("%s: ok=%v err=%v", value, ok, err)
			}
			if len(plugin.DowngradeErrors) != 1 || plugin.DowngradeErrors[0] != "*" {
				t.Errorf("%s: downgradeErrors = %v", value, plugin.DowngradeErrors)
			}
		}
	})

	// A bad value used to drop the WHOLE mion entry silently, taking genDir,
	// markers and every other key with it.
	t.Run("a bad value is loud, not silent", func(t *testing.T) {
		_, _, err := parse(t, `42`)
		if err == nil {
			t.Fatal("a mion entry that does not decode must be reported")
		}
	})
}

// TestFindTsRuntypesPlugin_KeepsOtherPluginsOut proves the loud-decode rule is
// scoped to our own entry: another language-service plugin's shape is none of
// our business, so it is skipped rather than erroring the run.
func TestFindTsRuntypesPlugin_KeepsOtherPluginsOut(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "tsconfig.json"), `{ "compilerOptions": { "plugins": [
    { "name": "other", "downgradeErrors": 42 },
    { "name": "mion", "genDir": "gen" }
  ] } }`)
	parsed, _ := parseTsconfig(filepath.Join(dir, "tsconfig.json"))
	plugin, ok, err := findTsRuntypesPlugin(parsed)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if plugin.GenDir != "gen" {
		t.Errorf("genDir = %q", plugin.GenDir)
	}
}

// TestMergeBuildOptions_JSONMaxBytesFlagWins: an explicit --json-max-bytes (either
// value) wins over the tsconfig `jsonMaxBytes`; the tsconfig fills in only when
// the flag was not passed, and an absent key keeps the binary default (on).
func TestMergeBuildOptions_JSONMaxBytesFlagWins(t *testing.T) {
	flags := baseFlags()
	flags.set["json-max-bytes"] = true
	flags.jsonMaxBytes = true
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{JSONMaxBytes: boolPtr(false)}, "/proj"); !got.jsonMaxBytes {
		t.Errorf("--json-max-bytes must win over tsconfig jsonMaxBytes:false")
	}
	flags.jsonMaxBytes = false
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{JSONMaxBytes: boolPtr(true)}, "/proj"); got.jsonMaxBytes {
		t.Errorf("--json-max-bytes=false must win over tsconfig jsonMaxBytes:true")
	}
	if got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{}, "/proj"); !got.jsonMaxBytes {
		t.Errorf("an absent tsconfig key must keep the default (on)")
	}
}

// TestMergeBuildOptions_OnlyDataTypesFlagWins: an explicit --only-data-types (either value) wins over the tsconfig
// `onlyDataTypes`; the tsconfig fills in only when the flag was not passed, and an absent key keeps it on.
func TestMergeBuildOptions_OnlyDataTypesFlagWins(t *testing.T) {
	flags := baseFlags()
	flags.set["only-data-types"] = true
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{OnlyDataTypes: boolPtr(false)}, "/proj"); !got.onlyDataTypes {
		t.Errorf("--only-data-types must win over tsconfig onlyDataTypes:false")
	}
	flags.onlyDataTypes = false
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{OnlyDataTypes: boolPtr(true)}, "/proj"); got.onlyDataTypes {
		t.Errorf("--only-data-types=false must win over tsconfig onlyDataTypes:true")
	}
	if got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{OnlyDataTypes: boolPtr(false)}, "/proj"); got.onlyDataTypes {
		t.Errorf("tsconfig onlyDataTypes:false must turn it off when the flag is not passed")
	}
	if got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{}, "/proj"); !got.onlyDataTypes {
		t.Errorf("an absent tsconfig key must keep the default (on)")
	}
}

// TestMergeBuildOptions_FixedTuplesFlagWins: an explicit --fixed-tuples (either value) wins over the tsconfig
// `fixedTuples`; the tsconfig fills in only when the flag was not passed, and an absent key keeps it off.
func TestMergeBuildOptions_FixedTuplesFlagWins(t *testing.T) {
	flags := baseFlags()
	flags.set["fixed-tuples"] = true
	flags.fixedTuples = true
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{FixedTuples: boolPtr(false)}, "/proj"); !got.fixedTuples {
		t.Errorf("--fixed-tuples must win over tsconfig fixedTuples:false")
	}
	flags.fixedTuples = false
	if got := mergeBuildOptions(flags, tsRuntypesPlugin{FixedTuples: boolPtr(true)}, "/proj"); got.fixedTuples {
		t.Errorf("--fixed-tuples=false must win over tsconfig fixedTuples:true")
	}
	if got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{}, "/proj"); got.fixedTuples {
		t.Errorf("an absent tsconfig key must keep the default (off)")
	}
}

func TestMergeBuildOptions_TargetScriptcPreset(t *testing.T) {
	got := mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc"}, "/proj")
	if got.target != "scriptc" || got.emitMode != "ts" || !got.fixedTuples {
		t.Fatalf("tsconfig target=scriptc: got target=%q emitMode=%q fixedTuples=%v", got.target, got.emitMode, got.fixedTuples)
	}
	if err := validateTargetConfig(got); err != nil {
		t.Fatalf("tsconfig target=scriptc should validate cleanly, got: %v", err)
	}

	cliFlags := baseFlags()
	cliFlags.set["target"] = true
	cliFlags.target = "scriptc"
	got = mergeBuildOptions(cliFlags, tsRuntypesPlugin{}, "/proj")
	if got.target != "scriptc" || got.emitMode != "ts" || !got.fixedTuples {
		t.Fatalf("flag --target scriptc: got target=%q emitMode=%q fixedTuples=%v", got.target, got.emitMode, got.fixedTuples)
	}
	if err := validateTargetConfig(got); err != nil {
		t.Fatalf("flag --target scriptc should validate cleanly, got: %v", err)
	}

	overrideFlags := baseFlags()
	overrideFlags.set["target"] = true
	overrideFlags.target = "js"
	got = mergeBuildOptions(overrideFlags, tsRuntypesPlugin{Target: "scriptc"}, "/proj")
	if got.target != "js" || got.emitMode != "code" || got.fixedTuples {
		t.Fatalf("--target js override: got target=%q emitMode=%q fixedTuples=%v", got.target, got.emitMode, got.fixedTuples)
	}
	if err := validateTargetConfig(got); err != nil {
		t.Fatalf("--target js override should validate cleanly, got: %v", err)
	}
}

func TestValidateTargetConfig_Conflicts(t *testing.T) {
	emitConflict := baseFlags()
	emitConflict.set["target"] = true
	emitConflict.target = "scriptc"
	emitConflict.set["emit-mode"] = true
	emitConflict.emitMode = "code"
	if err := validateTargetConfig(mergeBuildOptions(emitConflict, tsRuntypesPlugin{}, "/proj")); err == nil {
		t.Errorf("expected error for --target scriptc --emit-mode code")
	}

	if err := validateTargetConfig(mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc", EmitMode: "both"}, "/proj")); err == nil {
		t.Errorf("expected error for tsconfig target=scriptc with emitMode=both")
	}

	tupleConflict := baseFlags()
	tupleConflict.set["target"] = true
	tupleConflict.target = "scriptc"
	tupleConflict.set["fixed-tuples"] = true
	tupleConflict.fixedTuples = false
	if err := validateTargetConfig(mergeBuildOptions(tupleConflict, tsRuntypesPlugin{}, "/proj")); err == nil {
		t.Errorf("expected error for --target scriptc --fixed-tuples=false")
	}

	if err := validateTargetConfig(mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc", FixedTuples: boolPtr(false)}, "/proj")); err == nil {
		t.Errorf("expected error for tsconfig target=scriptc with fixedTuples=false")
	}

	if err := validateTargetConfig(mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "scriptc", EmitMode: "ts", FixedTuples: boolPtr(true)}, "/proj")); err != nil {
		t.Errorf("matching emitMode=ts + fixedTuples=true should succeed, got: %v", err)
	}

	if err := validateTargetConfig(mergeBuildOptions(baseFlags(), tsRuntypesPlugin{Target: "wasm"}, "/proj")); err == nil {
		t.Errorf("expected error for unknown target value")
	}
}
