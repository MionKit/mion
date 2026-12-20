// Package batchcompile is the tsc-style compile CLI, no bundler and no IPC: it applies the mion call-site
// rewrite, runs tsgo's Emit for real JavaScript, and composes the two source maps so breakpoints land on the
// ORIGINAL TypeScript. Emit has no custom-transformer hook, hence two passes: pass 1 scans the tsconfig
// program, transforms it (map A: rewritten → original) and generates the
// cache modules; pass 2 builds a second program with those sources OVERLAID at the same paths (so the real
// tsconfig options still apply), emits it and composes map B (js → rewritten) with map A. The imports the
// rewrite adds are spelled for the emitted file, whose path pass 1 predicts by tsgo's own rule.
package batchcompile

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/sourcerewrite"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// emitCapture collects the files tsgo emits. Emit runs its per-file work in a PARALLEL group, so the map
// MUST be guarded: an unsynchronized write is a fatal "concurrent map writes" crash of the whole compile.
type emitCapture struct {
	mu    sync.Mutex
	files map[string]string
}

func newEmitCapture() *emitCapture {
	return &emitCapture{files: make(map[string]string)}
}

func (capture *emitCapture) add(fileName, text string) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.files[fileName] = text
}

// Options configures a compile run; GenDir is where the cache modules land (the emitted .js import them by
// a relative path) and ResolverOpts carries the compiler knobs exactly as the plugin / CLI merge them.
type Options struct {
	Cwd          string
	TsconfigPath string
	GenDir       string
	ResolverOpts resolver.Options
	// NoEmit stops after the pass-1 scan and returns its diagnostics; nothing is written. Mirrors tsc --noEmit.
	NoEmit bool
	// DeclarationsOnly returns the .d.ts in Result.Declarations and writes no output file.
	// The gen dir is still written, so a caller wanting no trace passes a temp GenDir.
	DeclarationsOnly bool
	// DeclarationDir is where DeclarationsOnly lays the .d.ts out: absolute, required, never written.
	DeclarationDir string
	// StripMetadata strips the written sources without the scriptc target (MION_STRIP_METADATA, the suites' Node lane).
	StripMetadata bool
}

// Result reports what a compile run produced.
type Result struct {
	EmittedFiles []string // absolute paths of the .js files written (the .ts sources in emitMode ts)
	Caches       []string // generated cache-module basenames
	Diagnostics  []diagnostics.Diagnostic
	// TypeDiagnostics are TypeScript's own diagnostics, already rendered as tsc prints them.
	TypeDiagnostics []string
	// TypeEntries are the same diagnostics for the grouped log, in the same order.
	TypeEntries    []diagnostics.GroupedEntry
	TypeErrorCount int
	CheckedFiles   int // non-declaration source files the scan read
	// Declarations (DeclarationsOnly) holds each emitted .d.ts by absolute path under DeclarationDir.
	Declarations map[string]string
	// PureFnArtifact is the package's `mion-pure-fns/` content, path inside the directory to text.
	PureFnArtifact map[string]string
	GenDir         string
	// EmittedSources (emitMode ts) maps each written .ts to the source it came from, for moving a position back.
	EmittedSources map[string]EmittedSource
	// GeneratedModules is the resolver's module → entries table (target scriptc only, resolver.Session.GeneratedModules).
	GeneratedModules map[string][]resolver.GeneratedEntry
}

// EmittedSource is the project file an emitted .ts came from; a nil Map (rewritten → original) means no rewrite.
type EmittedSource struct {
	Source string
	Map    *protocol.SourceMap
}

// Run executes the compile. See the package doc for the two-pass model.
func Run(opts Options) (*Result, error) {
	cwd, err := filepath.Abs(opts.Cwd)
	if err != nil {
		return nil, fmt.Errorf("compile: abs(cwd): %w", err)
	}
	genDir := opts.GenDir
	if genDir == "" {
		genDir = filepath.Join(cwd, ".mion")
	}
	genDir, err = filepath.Abs(genDir)
	if err != nil {
		return nil, fmt.Errorf("compile: abs(genDir): %w", err)
	}

	// ── Pass 1: original program, scan, rewrite, generate caches ──────────────
	// The output root is session config, so set it BEFORE resolver.New: OpGenerate's resolveOutDir must land on
	// the dir the emit step uses.
	resolverOpts := opts.ResolverOpts
	resolverOpts.GenDir = genDir
	profile, err := target.New(resolverOpts.Target, resolverOpts.EmitMode, resolverOpts.FixedTuples)
	if err != nil {
		return nil, err
	}
	resolverOpts.RecordGeneratedModules = profile.BuildsNative()
	resolverOpts.StripMetadata = resolverOpts.EmitMode.EmitsTypes() && (profile.BuildsNative() || opts.StripMetadata)

	var overrides *core.CompilerOptions
	if opts.DeclarationsOnly {
		if opts.DeclarationDir == "" {
			return nil, fmt.Errorf("compile: DeclarationsOnly needs a DeclarationDir")
		}
		overrides = &core.CompilerOptions{
			Declaration: core.TSTrue, EmitDeclarationOnly: core.TSTrue, DeclarationMap: core.TSFalse,
			NoEmit: core.TSFalse, DeclarationDir: opts.DeclarationDir,
		}
	}
	p1, err := program.New(program.Options{Cwd: cwd, TsconfigPath: opts.TsconfigPath, Overrides: overrides})
	if err != nil {
		return nil, fmt.Errorf("compile: program: %w", err)
	}
	// A generated module naming a user class imports the emitted copy; a missing outDir is refused below, after the scan.
	jsOut := newJsOutputs(p1.TS, cwd)
	if resolverOpts.EmitMode.EmitsTypes() {
		if outDir, srcDir, dirsErr := typeScriptTreeDirs(p1, cwd); dirsErr == nil {
			resolverOpts.SourceTreeOut, resolverOpts.SourceTreeSrc = outDir, srcDir
			resolverOpts.WrittenAt = func(abs string) string { return typeScriptTreePath(outDir, srcDir, abs) }
		}
	} else {
		resolverOpts.WrittenAt = jsOut.at
	}
	r1, err := resolver.New(p1, resolverOpts)
	if err != nil {
		return nil, fmt.Errorf("compile: resolver: %w", err)
	}
	defer r1.Close()

	result := &Result{}

	// The unique files of a whole-program dump are exactly those that need the overlay.
	dump := r1.Dispatch(protocol.Request{Op: protocol.OpDump})
	if dump.Error != "" {
		return nil, fmt.Errorf("compile: dump: %s", dump.Error)
	}
	result.Diagnostics = append(result.Diagnostics, dump.Diagnostics...)
	for _, sourceFile := range p1.TS.SourceFiles() {
		if sourceFile != nil && !sourceFile.IsDeclarationFile {
			result.CheckedFiles++
		}
	}

	// The ORIGINAL program, never the overlaid one: its rewritten imports point at rtmod: modules TypeScript cannot resolve.
	result.TypeDiagnostics, result.TypeEntries, result.TypeErrorCount = typeDiagnostics(p1.TS, cwd)

	// The OpDump above already ran the full scan and its diagnostics in memory, so nothing more is needed.
	if opts.NoEmit {
		return result, nil
	}
	// Same as tsc, and the cache modules are skipped too.
	if result.TypeErrorCount > 0 && p1.TS.Options().NoEmitOnError.IsTrue() {
		return result, nil
	}

	var tsOutDir, tsSrcDir string
	if resolverOpts.EmitMode.EmitsTypes() {
		if tsOutDir, tsSrcDir, err = typeScriptTreeDirs(p1, cwd); err != nil {
			return nil, err
		}
	}

	// Generate BEFORE the transform: generate's SiteFiles is the COMPLETE rewrite set where the dump lists
	// marker sites alone, so a file whose only rewrite is a batch id would otherwise be emitted untouched.
	gen := r1.Dispatch(protocol.Request{Op: protocol.OpGenerate})
	if gen.Error != "" {
		return nil, fmt.Errorf("compile: generate: %s", gen.Error)
	}
	result.Caches = gen.Generated
	result.Diagnostics = append(result.Diagnostics, gen.Diagnostics...)
	if gen.OutDir != "" {
		genDir = gen.OutDir
	}
	result.GenDir, result.PureFnArtifact = genDir, gen.PureFnArtifact
	result.GeneratedModules = r1.GeneratedModules()
	// The value splices and the private-to-protected pass apply as in a full emit.
	if opts.DeclarationsOnly {
		capture := newEmitCapture()
		writeDeclaration := func(fileName, text string, _ *compiler.WriteFileData) error {
			if strings.HasSuffix(fileName, ".d.ts") {
				capture.add(filepath.Clean(fileName), text)
			}
			return nil
		}
		if _, err := emitDeclarationFiles(cwd, opts.TsconfigPath, p1, overrides, r1.DeclarationReplacements(), writeDeclaration); err != nil {
			return nil, err
		}
		result.Declarations = capture.files
		return result, nil
	}

	transformFiles := uniqueFiles(dump.Sites, dump.Replacements)
	transformFiles = unionFiles(transformFiles, gen.SiteFiles)
	if resolverOpts.StripMetadata {
		listed := make(map[string]bool, len(transformFiles))
		for _, file := range transformFiles {
			listed[absOf(cwd, file)] = true
		}
		for _, file := range projectSourceFiles(p1, genDir) {
			if !listed[absOf(cwd, file)] {
				transformFiles = append(transformFiles, file)
			}
		}
	}

	rewrittenByAbs := make(map[string]string, len(transformFiles))
	mapAByAbs := make(map[string]*protocol.SourceMap, len(transformFiles))
	if len(transformFiles) > 0 {
		tr := r1.Dispatch(protocol.Request{Op: protocol.OpTransform, Files: transformFiles})
		if tr.Error != "" {
			return nil, fmt.Errorf("compile: transform: %s", tr.Error)
		}
		for file, res := range tr.Transformed {
			abs := absOf(cwd, file)
			if res.Code != "" {
				rewrittenByAbs[abs] = res.Code
			}
			if res.Map != nil {
				mapAByAbs[abs] = res.Map
			}
		}
	}

	if resolverOpts.EmitMode.EmitsTypes() {
		return writeTypeScriptTree(result, p1, cwd, genDir, tsOutDir, tsSrcDir, rewrittenByAbs, mapAByAbs, gen.PureFnArtifact)
	}

	// ── Pass 2: overlaid program, emit, compose ──────────────────
	// A spelled import resolves from the source's dir, often onto a real gen module that allowJs would pull in.
	// Hiding the gen dir files pass 1 did not load keeps pass 2's files those of pass 1.
	hidden := &program.Hidden{Dir: genDir}
	for _, sourceFile := range p1.TS.SourceFiles() {
		hidden.Visible = append(hidden.Visible, sourceFile.FileName())
	}
	p2, err := program.New(program.Options{Cwd: cwd, TsconfigPath: opts.TsconfigPath, Overlay: rewrittenByAbs, Hidden: hidden})
	if err != nil {
		return nil, fmt.Errorf("compile: overlay program: %w", err)
	}

	// tsgo calls WriteFile INSTEAD of writing to disk, so the bytes are transformed before we write them.
	capture := newEmitCapture()
	writeFile := func(fileName, text string, _ *compiler.WriteFileData) error {
		capture.add(fileName, text)
		return nil
	}
	emitDeclarations := p2.TS.Options().GetEmitDeclarations()
	emitOnly := compiler.EmitAll
	if emitDeclarations {
		emitOnly = compiler.EmitOnlyJs
	}
	emitResult := p2.TS.Emit(context.Background(), compiler.EmitOptions{EmitOnly: emitOnly, WriteFile: writeFile})
	if err := emitSkipped("emit", emitResult, cwd); err != nil {
		return nil, err
	}
	if !p2.TS.Options().EmitDeclarationOnly.IsTrue() {
		if err := checkPredictedOutputs(jsOut, emittedSources(p2.TS, rewrittenByAbs), capture.files); err != nil {
			return nil, err
		}
	}
	declarationMapByAbs := map[string]*protocol.SourceMap{}
	if emitDeclarations {
		if declarationMapByAbs, err = emitDeclarationFiles(cwd, opts.TsconfigPath, p1, nil, r1.DeclarationReplacements(), writeFile); err != nil {
			return nil, err
		}
	}

	// A new map, so nothing is mutated while ranging.
	final := make(map[string]string, len(capture.files))
	for outPath, text := range capture.files {
		switch {
		case strings.HasSuffix(outPath, ".js.map"):
			final[outPath] = composeEmittedMap(text, outPath, mapAByAbs)
		case strings.HasSuffix(outPath, ".d.ts.map"):
			final[outPath] = composeEmittedMap(text, outPath, declarationMapByAbs)
		default:
			final[outPath] = text
		}
	}

	// Inside outDir only. A program can reach files outside its rootDir, and tsgo puts their emit beside their
	// own sources, littering another project with .js files. tsc refuses such a program (TS6059) and so does
	// this lane: an error per output and nothing written for it, never a warning, since the importer that IS
	// written would point at a file that never lands.
	outDir := ""
	if configured := p2.TS.Options().OutDir; configured != "" {
		outDir = tspath.ResolvePath(cwd, configured)
	}
	outsideOutDir := make([]string, 0)
	for outPath := range final {
		if outDir != "" && !isWithinDir(outDir, outPath) {
			outsideOutDir = append(outsideOutDir, outPath)
		}
	}
	sort.Strings(outsideOutDir)
	for _, outPath := range outsideOutDir {
		delete(final, outPath)
		result.Diagnostics = append(result.Diagnostics, diagnostics.New(diagnostics.CodeEmitOutsideRootDir, diagnostics.Site{FilePath: outPath}, outPath, outDir))
	}
	for outPath, text := range final {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return nil, fmt.Errorf("compile: mkdir %s: %w", outPath, err)
		}
		if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
			return nil, fmt.Errorf("compile: write %s: %w", outPath, err)
		}
		if strings.HasSuffix(outPath, ".js") {
			result.EmittedFiles = append(result.EmittedFiles, outPath)
		}
	}
	sort.Strings(result.EmittedFiles)
	// Next to the emit, where `files: ["dist"]` publishes it.
	if outDir != "" {
		if err := resolver.SyncArtifactDir(filepath.Join(outDir, constants.PureFnArtifactDir), gen.PureFnArtifact); err != nil {
			return nil, fmt.Errorf("compile: %w", err)
		}
	}
	return result, nil
}

// typeDiagnostics renders each diagnostic tsc reports the way tsc prints it without --pretty.
func typeDiagnostics(tsProgram *compiler.Program, cwd string) ([]string, []diagnostics.GroupedEntry, int) {
	ctx := context.Background()
	found := compiler.GetDiagnosticsOfAnyProgram(ctx, tsProgram, nil, false, tsProgram.GetBindDiagnostics, tsProgram.GetSemanticDiagnostics)
	return renderDiagnostics(found, cwd)
}

// emitSkipped names why tsgo skipped an emit, or nil when it did not.
func emitSkipped(stage string, result *compiler.EmitResult, cwd string) error {
	return emitSkippedAt(stage, result, cwd, nil)
}

// emitSkippedAt is emitSkipped with locate moving each position from an overlay back to the source as written.
func emitSkippedAt(stage string, result *compiler.EmitResult, cwd string, locate diagnosticLocator) error {
	if result == nil || !result.EmitSkipped {
		return nil
	}
	lines, _, _ := renderDiagnosticsAt(result.Diagnostics, cwd, locate)
	if len(lines) == 0 {
		return fmt.Errorf("compile: tsgo %s was skipped", stage)
	}
	return fmt.Errorf("compile: tsgo %s was skipped:\n%s", stage, strings.Join(lines, "\n"))
}

// renderDiagnostics formats diagnostics as tsc prints them without --pretty.
func renderDiagnostics(found []*ast.Diagnostic, cwd string) ([]string, []diagnostics.GroupedEntry, int) {
	return renderDiagnosticsAt(found, cwd, nil)
}

// diagnosticLocator moves a position in an overlaid file to the file and position the user wrote.
type diagnosticLocator func(file *ast.SourceFile, pos int) (*ast.SourceFile, int)

func renderDiagnosticsAt(found []*ast.Diagnostic, cwd string, locate diagnosticLocator) ([]string, []diagnostics.GroupedEntry, int) {
	found = compiler.SortAndDeduplicateDiagnostics(found)
	lines := make([]string, 0, len(found))
	entries := make([]diagnostics.GroupedEntry, 0, len(found))
	errorCount := 0
	for _, diagnostic := range found {
		category := diagnostic.Category().Name()
		entry := diagnostics.GroupedEntry{Severity: diagnostics.SeverityInfo, Name: fmt.Sprintf("TS%d", diagnostic.Code())}
		switch category {
		case "error":
			errorCount++
			entry.Severity = diagnostics.SeverityError
		case "warning":
			entry.Severity = diagnostics.SeverityWarning
		}
		var builder strings.Builder
		if file := diagnostic.File(); file != nil {
			pos := diagnostic.Pos()
			if locate != nil {
				file, pos = locate(file, pos)
			}
			line, character := scanner.GetECMALineAndUTF16CharacterOfPosition(file, pos)
			fileName := file.FileName()
			if rel, err := filepath.Rel(cwd, fileName); err == nil && !strings.HasPrefix(rel, "..") {
				fileName = filepath.ToSlash(rel)
			}
			fmt.Fprintf(&builder, "%s(%d,%d): ", fileName, line+1, int(character)+1)
			entry.Site = diagnostics.Site{FilePath: fileName, StartLine: line + 1, StartCol: int(character) + 1}
		}
		fmt.Fprintf(&builder, "%s TS%d: ", category, diagnostic.Code())
		messageStart := builder.Len()
		builder.WriteString(diagnostic.String())
		writeMessageChain(&builder, diagnostic.MessageChain(), 1)
		entry.Template = builder.String()[messageStart:]
		lines = append(lines, builder.String())
		entries = append(entries, entry)
	}
	return lines, entries, errorCount
}

// writeMessageChain appends the nested detail lines, indented as tsc indents them.
func writeMessageChain(builder *strings.Builder, chain []*ast.Diagnostic, level int) {
	for _, link := range chain {
		builder.WriteString("\n" + strings.Repeat("  ", level) + link.String())
		writeMessageChain(builder, link.MessageChain(), level+1)
	}
}

// isWithinDir reports whether target sits under dir, or is dir itself, on cleaned absolute paths.
func isWithinDir(dir, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// composeEmittedMap composes map B (js → rewritten) with map A (rewritten → original) so the final map
// points at the user's source. An un-rewritten or uncorrelatable map is returned unchanged, being js →
// original already.
func composeEmittedMap(text, mapPath string, mapAByAbs map[string]*protocol.SourceMap) string {
	var mapB protocol.SourceMap
	if err := json.Unmarshal([]byte(text), &mapB); err != nil || len(mapB.Sources) == 0 {
		return text
	}
	sourceAbs := resolveMapSource(mapB.Sources[0], mapPath)
	mapA := mapAByAbs[sourceAbs]
	if mapA == nil {
		return text // un-rewritten file: js → original already
	}
	composed := sourcerewrite.ComposeMaps(mapA, &mapB)
	// Map A carried the ABSOLUTE source path; tsc's convention is relative to the .map file, so it moves with
	// the output dir.
	if len(composed.Sources) == 1 && filepath.IsAbs(composed.Sources[0]) {
		if rel, relErr := filepath.Rel(filepath.Dir(mapPath), composed.Sources[0]); relErr == nil {
			composed.Sources[0] = filepath.ToSlash(rel)
		}
	}
	encoded, err := json.Marshal(composed)
	if err != nil {
		return text
	}
	return string(encoded)
}

// resolveMapSource makes a `sources[0]` entry absolute and cleaned, the key the rewrite table uses.
func resolveMapSource(source, mapPath string) string {
	if filepath.IsAbs(source) {
		return filepath.Clean(source)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(mapPath), filepath.FromSlash(source)))
}

// uniqueFiles collects the distinct source files sites and replacements touch: the ones needing the overlay.
func uniqueFiles(sites []protocol.Site, replacements []protocol.Replacement) []string {
	seen := make(map[string]bool)
	var files []string
	add := func(file string) {
		if file == "" || seen[file] {
			return
		}
		seen[file] = true
		files = append(files, file)
	}
	for _, site := range sites {
		add(site.File)
	}
	for _, rep := range replacements {
		add(rep.File)
	}
	sort.Strings(files)
	return files
}

// unionFiles merges two sorted-unique file lists into one, sorted.
func unionFiles(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, file := range append(append([]string(nil), a...), b...) {
		if file == "" || seen[file] {
			continue
		}
		seen[file] = true
		out = append(out, file)
	}
	sort.Strings(out)
	return out
}

// absOf resolves a possibly-relative file path against cwd.
func absOf(cwd, file string) string {
	if filepath.IsAbs(file) {
		return filepath.Clean(file)
	}
	return filepath.Clean(filepath.Join(cwd, file))
}

// jsOutputs predicts where tsgo emits a source, by its own rule (outputpaths.GetSourceFilePathInNewDir, not
// shimmed): outDir plus the path below the common source dir, the full path outside it, and beside the source with
// no outDir. With a tsconfig the common source dir is rootDir or the config's dir, whatever files load.
// The extension is left as is: only the directory spells an import.
type jsOutputs struct {
	cwd, outDir, commonDir string
	compare                tspath.ComparePathsOptions
}

func newJsOutputs(tsProgram *compiler.Program, cwd string) *jsOutputs {
	outputs := &jsOutputs{cwd: cwd, commonDir: tsProgram.CommonSourceDirectory(),
		compare: tspath.ComparePathsOptions{UseCaseSensitiveFileNames: tsProgram.UseCaseSensitiveFileNames(), CurrentDirectory: cwd}}
	if outDir := tsProgram.Options().OutDir; outDir != "" {
		outputs.outDir = tspath.ResolvePath(cwd, outDir)
	}
	return outputs
}

func (outputs *jsOutputs) at(abs string) string {
	source := tspath.GetNormalizedAbsolutePath(abs, outputs.cwd)
	if outputs.outDir == "" {
		return source
	}
	common := tspath.EnsureTrailingDirectorySeparator(outputs.commonDir)
	if tspath.ContainsPath(common, source, outputs.compare) {
		source = source[len(common):]
	}
	return tspath.CombinePaths(outputs.outDir, source)
}

// emittedSources lists, sorted, the rewritten sources tsgo emits JavaScript for: not a declaration, not an installed
// package's file (a sibling workspace package reached through node_modules), not JS under noEmitForJsFiles.
func emittedSources(tsProgram *compiler.Program, rewrittenByAbs map[string]string) []string {
	noEmitForJs := tsProgram.Options().NoEmitForJsFiles.IsTrue()
	sources := make([]string, 0, len(rewrittenByAbs))
	for abs := range rewrittenByAbs {
		sourceFile := tsProgram.GetSourceFile(abs)
		if sourceFile == nil || sourceFile.IsDeclarationFile || tsProgram.IsSourceFileFromExternalLibrary(sourceFile) ||
			(noEmitForJs && ast.IsSourceFileJS(sourceFile)) {
			continue
		}
		sources = append(sources, abs)
	}
	sort.Strings(sources)
	return sources
}

// checkPredictedOutputs fails when an emitted source's predicted output is not among the emitted files: its
// added imports were spelled for a path tsgo did not write.
func checkPredictedOutputs(outputs *jsOutputs, sources []string, emitted map[string]string) error {
	emittedStems := make(map[string]bool, len(emitted))
	for outPath := range emitted {
		if tspath.HasJSFileExtension(outPath) {
			emittedStems[tspath.RemoveFileExtension(tspath.NormalizePath(outPath))] = true
		}
	}
	for _, abs := range sources {
		predicted := outputs.at(abs)
		if !emittedStems[tspath.RemoveFileExtension(predicted)] {
			return fmt.Errorf("compile: internal error: %s was expected to emit to %s, which tsgo did not write, "+
				"so the imports added to it would point the wrong way", abs, predicted)
		}
	}
	return nil
}
