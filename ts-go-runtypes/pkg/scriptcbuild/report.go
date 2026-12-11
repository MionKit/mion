package scriptcbuild

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/batchcompile"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// Locator holds what a compile wrote, the tables a finding's file is looked up in.
type Locator struct {
	// EntryDir is the emitted entry's folder: the paths a grouped finding's message lists are relative to it.
	EntryDir string
	// TypesDir is <genDir>/types, where the generated modules live.
	TypesDir  string
	Emitted   map[string]batchcompile.EmittedSource
	Generated map[string][]resolver.GeneratedEntry
}

// NewLocator reads the tables off a compile result; entry is the emitted file scriptc built.
func NewLocator(entry string, result *batchcompile.Result) Locator {
	return Locator{EntryDir: filepath.Dir(entry), TypesDir: filepath.Join(result.GenDir, "types"), Emitted: result.EmittedSources, Generated: result.GeneratedModules}
}

// Report turns a scriptc run into mion diagnostics: each error finding at the code the user wrote, or one crash error.
// scriptc's warnings and notes never fail its build, so they are not reported: every scriptc code is an error.
func Report(result Result, locator Locator) []diagnostics.Diagnostic {
	if result.Envelope == nil {
		return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeScriptcBuildCrashed, diagnostics.Site{}, strconv.Itoa(result.Status), result.Output)}
	}
	var out []diagnostics.Diagnostic
	for _, finding := range result.Envelope.Diagnostics {
		if finding.Severity != "error" {
			continue
		}
		for _, located := range locator.listedFindings(finding) {
			out = append(out, locator.report(located)...)
		}
	}
	return out
}

// listedLine is one function a grouped finding's message names: `  name (path:line): reason`.
var listedLine = regexp.MustCompile(`^\s+(\S+) \((.+):(\d+)\): (.*)$`)

// moreLine closes a grouped message that names only some of its functions.
var moreLine = regexp.MustCompile(`^\s+and (\d+) more$`)

// listedFindings splits a grouped finding into one per function its message names, each at that function's location:
// scriptc reports same-code findings once, with a header line and up to five functions. Any other finding stays whole.
func (locator Locator) listedFindings(finding Finding) []Finding {
	lines := strings.Split(finding.Message, "\n")
	header := strings.TrimSuffix(lines[0], ":")
	var out []Finding
	for _, line := range lines[1:] {
		if more := moreLine.FindStringSubmatch(line); more != nil && len(out) > 0 {
			out[0].Message += " (" + more[1] + " more functions scriptc does not name)"
			continue
		}
		match := listedLine.FindStringSubmatch(line)
		if match == nil {
			return []Finding{finding}
		}
		file := match[2]
		if !filepath.IsAbs(file) {
			file = filepath.Join(locator.EntryDir, file)
		}
		lineNumber, _ := strconv.Atoi(match[3])
		listed := finding
		listed.Message = "`" + match[1] + "`: " + match[4] + ". " + header + "."
		listed.File, listed.Line = file, lineNumber
		if filepath.Clean(file) != filepath.Clean(finding.File) || lineNumber != finding.Line {
			listed.Column, listed.EndLine, listed.EndColumn = 1, 0, 0
		}
		out = append(out, listed)
	}
	if len(out) == 0 {
		return []Finding{finding}
	}
	return out
}

func (locator Locator) report(finding Finding) []diagnostics.Diagnostic {
	file := filepath.Clean(finding.File)
	if !strings.HasSuffix(finding.Message, ".") {
		finding.Message += "."
	}
	hint := ""
	if finding.Hint != "" {
		hint = " scriptc hint: " + finding.Hint + "."
	}
	if emitted, ok := locator.Emitted[file]; ok {
		return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeScriptcBuildError, emittedSite(emitted, finding), finding.Code, finding.Message, hint)}
	}
	site := findingSite(file, finding)
	if module, ok := locator.moduleName(file); ok {
		if diags := locator.reportGenerated(file, module, finding); len(diags) > 0 {
			return diags
		}
		return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeScriptcUnreachedGeneratedError, site, finding.Code, module, finding.Message, hint)}
	}
	if isMionRuntimeFile(file) {
		return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeScriptcRuntimeError, site, finding.Code, finding.Message, hint)}
	}
	return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeScriptcBuildError, site, finding.Code, finding.Message, hint)}
}

// emittedSite moves the finding through the rewrite map back to the source file.
func emittedSite(emitted batchcompile.EmittedSource, finding Finding) diagnostics.Site {
	line, column, ok := sourcerewrite.OriginalPosition(emitted.Map, finding.Line-1, finding.Column-1)
	if !ok {
		return diagnostics.Site{FilePath: emitted.Source}
	}
	return diagnostics.Site{FilePath: emitted.Source, StartLine: line + 1, StartCol: column + 1}
}

// moduleName is the generated module a file under types/ holds, as the resolver names it: no extension.
func (locator Locator) moduleName(file string) (string, bool) {
	rel, err := filepath.Rel(locator.TypesDir, file)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel)), true
}

// reportGenerated reports the finding at every call that reaches its entry; nil when no call does.
func (locator Locator) reportGenerated(file, module string, finding Finding) []diagnostics.Diagnostic {
	entry, ok := entryAt(file, finding.Line, locator.Generated[module])
	if !ok {
		return nil
	}
	var out []diagnostics.Diagnostic
	seen := map[diagnostics.Site]bool{}
	for _, reached := range entry.Reached {
		if seen[reached.Site] {
			continue
		}
		seen[reached.Site] = true
		// scriptc's own hint (add types, an allow comment) asks for edits to a file the next compile rewrites.
		hint := rootHint(finding.Code, reached.RootKey)
		out = append(out, diagnostics.New(diagnostics.CodeScriptcGeneratedCodeError, reached.Site, finding.Code, functionLabel(entry), typeLabel(entry, reached), finding.Message, hint))
	}
	return out
}

// entryAt picks the entry whose export precedes the finding's line; a module of one entry needs no reading.
// Each entry starts its own `export const __rt_` line naming its key: `rtFnHash:'<key>'`, or `key:'<key>'` for a pure function.
func entryAt(file string, line int, entries []resolver.GeneratedEntry) (resolver.GeneratedEntry, bool) {
	if len(entries) <= 1 {
		if len(entries) == 0 {
			return resolver.GeneratedEntry{}, false
		}
		return entries[0], true
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return resolver.GeneratedEntry{}, false
	}
	lines := strings.Split(string(text), "\n")
	for index := min(line, len(lines)) - 1; index >= 0; index-- {
		if !strings.HasPrefix(lines[index], "export const __rt_") {
			continue
		}
		for _, entry := range entries {
			if strings.Contains(lines[index], "rtFnHash:'"+entry.Key+"'") || strings.Contains(lines[index], "key:'"+entry.Key+"'") {
				return entry, true
			}
		}
		return resolver.GeneratedEntry{}, false
	}
	return resolver.GeneratedEntry{}, false
}

// dynamicTierCodes are the scriptc findings an `unknown` input causes: untyped values, dynamic slots, dynamic-tier functions.
var dynamicTierCodes = []string{"SC6101", "SC6104", "SC6107"}

// rootHint names mion's typed entry for the call that reached a dynamic-tier finding; empty when it has none.
func rootHint(code, rootKey string) string {
	if !slices.Contains(dynamicTierCodes, code) {
		return ""
	}
	fnHash, _, _ := strings.Cut(rootKey, "_")
	variant, ok := operations.VariantForFnHash(fnHash)
	if !ok {
		return ""
	}
	switch {
	case variant.Op.SupportsTypedInput() && !slices.Contains(variant.Options, constants.TypedInputOption):
		return " This validator takes `unknown` input: pass `{typedInput: true}` to check a value already typed as `T`."
	case strings.HasPrefix(typefunctions.FnType(variant.Op.FamilyTag, "id"), "(v: unknown)"):
		return " This function takes `unknown` input: read JSON with `createJsonParseFn<T>()` or `createJsonDecoderFn<T>()`."
	}
	return ""
}

// functionLabel names the function family that generated an entry: its createX factory, else its operation.
func functionLabel(entry resolver.GeneratedEntry) string {
	if entry.Kind == entrymodules.KindPureFn {
		return "pure function"
	}
	if op, ok := operations.ByFamilyTag(entry.FamilyTag); ok {
		if op.Factory != "" {
			return op.Factory
		}
		return op.Name
	}
	for name, settings := range constants.CacheModules {
		if settings.Tag == entry.FamilyTag {
			return name
		}
	}
	return entry.FamilyTag
}

// typeLabel names the entry's type as the call site sees it.
func typeLabel(entry resolver.GeneratedEntry, reached typefunctions.ReachingSite) string {
	switch {
	case entry.TypeID != "" && entry.TypeID == rootTypeID(reached.RootKey):
		return "this call's type"
	case entry.TypeName != "":
		return "`" + entry.TypeName + "`"
	case entry.TypeID != "":
		return "a nested type (id `" + entry.TypeID + "`)"
	}
	return "a pure function it uses (`" + entry.Key + "`)"
}

// rootTypeID is the type id in an entry key `<fnHash>_<typeId>`.
func rootTypeID(key string) string {
	_, typeID, _ := strings.Cut(key, "_")
	return typeID
}

func findingSite(file string, finding Finding) diagnostics.Site {
	return diagnostics.Site{FilePath: file, StartLine: finding.Line, StartCol: finding.Column, EndLine: finding.EndLine, EndCol: finding.EndColumn}
}

// isMionRuntimeFile reports a file of an installed `@mionjs/*` package, by the name in its nearest package.json.
func isMionRuntimeFile(file string) bool {
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if raw, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var manifest struct {
				Name string `json:"name"`
			}
			return json.Unmarshal(raw, &manifest) == nil && strings.HasPrefix(manifest.Name, "@mionjs/")
		}
		if filepath.Dir(dir) == dir {
			return false
		}
	}
}
