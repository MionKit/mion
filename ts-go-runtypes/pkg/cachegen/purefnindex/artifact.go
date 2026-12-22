package purefnindex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// ArtifactFormat is the index's `format`; a higher one is a newer compiler's and is skipped with a warning, never misread.
const ArtifactFormat = 1

// ArtifactIndex is `index.json` in constants.PureFnArtifactDir, the one file a consumer's compiler reads on
// first touch of a package: a `.d.ts` import carries a NAME, never an id. Modules (ModulePath) are read on demand.
type ArtifactIndex struct {
	Format  int                `json:"format"`
	Package string             `json:"package"`
	PureFns []ArtifactIndexRow `json:"pureFns"`
	// Compiler is the binary version that keyed Overrides: a structural key is only comparable within one version.
	Compiler  string                `json:"compiler,omitempty"`
	Overrides []ArtifactOverrideRow `json:"overrides,omitempty"`
}

// ArtifactOverrideRow is one folded `overrideX<T>(fn)`: T's structural key before hashing, the family and the fn id.
// A `.d.ts` keeps no overrideX call, so a consumer seeds its fold with these rows.
type ArtifactOverrideRow struct {
	BaseKey string `json:"baseKey"`
	Family  string `json:"family"`
	ID      string `json:"id"`
}

// ArtifactIndexRow is one pure fn: its id verbatim (a consumer never recomputes it), the binding an untyped
// `.d.ts` name maps through, and its file relative to the package root, the tiebreak between two rows sharing a name.
type ArtifactIndexRow struct {
	ID          string `json:"id"`
	BindingName string `json:"bindingName,omitempty"`
	File        string `json:"file,omitempty"`
	// TypedCode is the body with its author's types kept, so a consumer's typed modules ship them; the module is JS.
	TypedCode string `json:"typedCode,omitempty"`
	// Sig is the registered fn's written type, its named types read through TypeImports' aliases.
	Sig         string               `json:"sig,omitempty"`
	TypeImports []ArtifactTypeImport `json:"typeImports,omitempty"`
	// RunTypesNames are the run-types types TypedCode and Sig spell, which the consumer's module imports. Written on every
	// row with either, empty too: a row without the list is an older compiler's, whose types a consumer cannot import.
	RunTypesNames []string `json:"runTypesNames,omitzero"`
}

// ArtifactTypeImport is `import type * as <alias> from '<spec>'`, spec a public entry of a package.
type ArtifactTypeImport struct {
	Alias string `json:"alias"`
	Spec  string `json:"spec"`
}

// artifactSignature is empty when a type is outside packageName and run-types, the only ones a consumer surely imports.
func artifactSignature(packageName string, signature *entrymodules.TypedPureFn) (string, []ArtifactTypeImport) {
	if signature == nil {
		return "", nil
	}
	var imports []ArtifactTypeImport
	shipped := map[string]bool{}
	for _, typeImport := range signature.Imports {
		if !consumerReaches(packageName, typeImport.Public) {
			return "", nil
		}
		alias := purefunctions.TypeAlias(typeImport.Public)
		if !shipped[alias] {
			shipped[alias] = true
			imports = append(imports, ArtifactTypeImport{Alias: alias, Spec: typeImport.Public})
		}
	}
	return signature.PublicSig, imports
}

func consumerReaches(packageName, public string) bool {
	for _, name := range []string{packageName, marker.DefaultModule} {
		if name != "" && (public == name || strings.HasPrefix(public, name+"/")) {
			return true
		}
	}
	return false
}

// artifactTypeNames is never nil for a row with types, see ArtifactIndexRow.RunTypesNames.
func artifactTypeNames(entry purefunctions.Entry, sig string) []string {
	if entry.TypedCode == "" && sig == "" {
		return nil
	}
	spelled := []string{}
	for _, name := range entry.TypedCodeNames {
		spelled = append(spelled, name.ID)
	}
	if sig != "" {
		for _, name := range entry.Signature.TypeNames {
			spelled = append(spelled, name.ID)
		}
	}
	slices.Sort(spelled)
	return slices.Compact(spelled)
}

// typed reads the row's typed body and signature back, empty when it does not say which run-types types they spell or
// names one this compiler does not know.
func (row ArtifactIndexRow) typed() typedRow {
	if row.RunTypesNames == nil {
		return typedRow{}
	}
	var names []codenode.TypeName
	for _, spelled := range row.RunTypesNames {
		name, known := entrymodules.RuntimeTypeName(spelled)
		if !known {
			return typedRow{}
		}
		names = append(names, name)
	}
	typed := typedRow{code: row.TypedCode, signature: row.signature(names)}
	if typed.code != "" {
		typed.codeNames = names
	}
	return typed
}

// signature is nil when the row has none; names are the row's whole list, as a module writes the body and it together.
func (row ArtifactIndexRow) signature(names []codenode.TypeName) *entrymodules.TypedPureFn {
	if row.Sig == "" {
		return nil
	}
	signature := &entrymodules.TypedPureFn{Sig: row.Sig, PublicSig: row.Sig, TypeNames: names}
	for _, typeImport := range row.TypeImports {
		signature.Imports = append(signature.Imports, entrymodules.TypeImport{Alias: typeImport.Alias, Target: importpath.PackageSpec(typeImport.Spec), Public: typeImport.Spec})
	}
	return signature
}

// ErrArtifactNewerFormat marks an index written by a newer compiler.
var ErrArtifactNewerFormat = errors.New("newer artifact format")

// RenderArtifactIndex renders the package's OWN entries and override rows (caller-filtered), sorted for stable bytes.
// It answers nil with no entries, so an app with no pure fn gets no directory.
func RenderArtifactIndex(packageName, packageRoot string, entries []purefunctions.Entry, overrides []ArtifactOverrideRow) []byte {
	if len(entries) == 0 {
		return nil
	}
	rows := make([]ArtifactIndexRow, 0, len(entries))
	for _, entry := range entries {
		sig, typeImports := artifactSignature(packageName, entry.Signature)
		rows = append(rows, ArtifactIndexRow{ID: entry.ID, BindingName: entry.BindingName, File: RelativeToRoot(packageRoot, entry.FilePath), TypedCode: entry.TypedCode, Sig: sig, TypeImports: typeImports,
			RunTypesNames: artifactTypeNames(entry, sig)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	index := ArtifactIndex{Format: ArtifactFormat, Package: packageName, PureFns: rows}
	if len(overrides) > 0 {
		index.Compiler = constants.Version
		index.Overrides = append([]ArtifactOverrideRow(nil), overrides...)
		sort.Slice(index.Overrides, func(i, j int) bool {
			left, right := index.Overrides[i], index.Overrides[j]
			return left.BaseKey < right.BaseKey || (left.BaseKey == right.BaseKey && left.Family < right.Family)
		})
	}
	return index.Render()
}

// Render encodes the index the one way every writer does, so the bytes are stable.
func (index ArtifactIndex) Render() []byte {
	var payload bytes.Buffer
	encoder := json.NewEncoder(&payload)
	// Nothing serves this as HTML, and escaping `<` or `&` in a path or name would only make it unreadable.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(index); err != nil {
		// Strings always marshal; this cannot happen.
		panic(fmt.Sprintf("render %s: %v", constants.PureFnArtifactIndexFile, err))
	}
	return payload.Bytes()
}

// ParseArtifactIndex decodes an index and checks it is one. A newer format is ErrArtifactNewerFormat, so the
// reader can say so instead of treating the package as unbuilt in silence.
func ParseArtifactIndex(content []byte) (ArtifactIndex, error) {
	var index ArtifactIndex
	if err := json.Unmarshal(content, &index); err != nil {
		return ArtifactIndex{}, fmt.Errorf("not valid JSON: %w", err)
	}
	if index.Format > ArtifactFormat {
		return ArtifactIndex{}, fmt.Errorf("%w %d (this compiler reads up to %d)", ErrArtifactNewerFormat, index.Format, ArtifactFormat)
	}
	if index.Format < 1 {
		return ArtifactIndex{}, errors.New("missing `format`")
	}
	if index.Package == "" {
		return ArtifactIndex{}, errors.New("missing `package`")
	}
	for _, row := range index.PureFns {
		if PackageOfID(row.ID) != index.Package {
			return ArtifactIndex{}, fmt.Errorf("row %q is not owned by %q", row.ID, index.Package)
		}
	}
	for _, row := range index.Overrides {
		if PackageOfID(row.ID) != index.Package {
			return ArtifactIndex{}, fmt.Errorf("override %q is not owned by %q", row.ID, index.Package)
		}
	}
	return index, nil
}

// ModulePath is a pure fn's module path inside the artifact dir: derived from the id, so the index carries no
// path per row, and the same file generate writes under `<genDir>/types/pf/` minus the `pf/` segment.
func ModulePath(id string) string {
	basename := entrymodules.ModuleName(id, entrymodules.KindPureFn)
	return strings.TrimPrefix(basename, constants.PureFnModuleDir+"/") + constants.EntryModuleSuffix
}

// IsArtifactDir reports whether a directory entry is the artifact directory.
func IsArtifactDir(name string) bool { return name == constants.PureFnArtifactDir }

// tupleKindPureFn mirrors entrymodules.KindPureFn (entryTuple.ts KIND_PURE_FN) as the text the literal is compared by.
const tupleKindPureFn = "2"

// Tuple slots after the shared head (kind, deps thunk, footer); mirrors purefunctions.CollectEntries.
const (
	slotKey     = 3
	slotParams  = 4
	slotCode    = 5
	slotDeps    = 6
	slotFactory = 7
)

// ReadModule reads a pure fn's served row off the cache module a build wrote for id, in any emit mode. Imports are
// ignored (a dep's module may sit in another package); no tuple, or another id's, is an error, so a stale or
// misplaced copy is reported rather than served.
func ReadModule(id, content string) (purefunctions.Entry, error) {
	// The parser wants an absolute name; the module's own path is not one.
	path := "/" + ModulePath(id)
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, content, core.ScriptKindJS)
	if sourceFile == nil {
		return purefunctions.Entry{}, errors.New("could not be parsed")
	}
	var found *purefunctions.Entry
	var other string
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node == nil || found != nil {
			return false
		}
		if node.Kind == ast.KindArrayLiteralExpression {
			if entry, ok := tupleEntry(node, content); ok {
				if entry.ID == id {
					found = &entry
					return false
				}
				other = entry.ID
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	if found == nil {
		if other != "" {
			return purefunctions.Entry{}, fmt.Errorf("holds the tuple of %q, not %q", other, id)
		}
		return purefunctions.Entry{}, errors.New("holds no pure-fn tuple")
	}
	return served(*found), nil
}

// tupleEntry reads a tuple by slot; in `functions` emit mode the code slot is a hole and the factory literal's
// block text is the code the build wrote.
func tupleEntry(node *ast.Node, content string) (purefunctions.Entry, bool) {
	elements := node.AsArrayLiteralExpression().Elements.Nodes
	if len(elements) <= slotDeps {
		return purefunctions.Entry{}, false
	}
	if elements[0].Kind != ast.KindNumericLiteral || elements[0].Text() != tupleKindPureFn || !isStringLiteral(elements[slotKey]) {
		return purefunctions.Entry{}, false
	}
	if _, _, isID := purefunctions.SplitID(elements[slotKey].Text()); !isID {
		return purefunctions.Entry{}, false
	}
	paramNames, ok := stringArray(elements[slotParams])
	if !ok {
		return purefunctions.Entry{}, false
	}
	deps, ok := stringArray(elements[slotDeps])
	if !ok {
		return purefunctions.Entry{}, false
	}
	code := ""
	switch {
	case isStringLiteral(elements[slotCode]):
		code = elements[slotCode].Text()
	case len(elements) > slotFactory && ast.IsFunctionLike(elements[slotFactory]) && elements[slotFactory].Body() != nil:
		body := elements[slotFactory].Body()
		text := strings.TrimSpace(content[body.Pos():body.End()])
		if !strings.HasPrefix(text, "{") || !strings.HasSuffix(text, "}") {
			return purefunctions.Entry{}, false
		}
		code = text[1 : len(text)-1]
	default:
		return purefunctions.Entry{}, false
	}
	return purefunctions.Entry{
		ID:                 elements[slotKey].Text(),
		ParamNames:         paramNames,
		Code:               code,
		PureFnDependencies: deps,
	}, true
}

func isStringLiteral(node *ast.Node) bool {
	return node != nil && (node.Kind == ast.KindStringLiteral || node.Kind == ast.KindNoSubstitutionTemplateLiteral)
}

func stringArray(node *ast.Node) ([]string, bool) {
	if node == nil || node.Kind != ast.KindArrayLiteralExpression {
		return nil, false
	}
	elements := node.AsArrayLiteralExpression().Elements.Nodes
	out := make([]string, 0, len(elements))
	for _, element := range elements {
		if !isStringLiteral(element) {
			return nil, false
		}
		out = append(out, element.Text())
	}
	return out, true
}

// RelativeToRoot spells path relative to root with forward slashes; a path outside root stays absolute.
func RelativeToRoot(root, path string) string {
	if path == "" || root == "" {
		return ""
	}
	root = tspath.NormalizePath(root)
	path = tspath.NormalizePath(path)
	if rel, ok := strings.CutPrefix(path, root+"/"); ok {
		return rel
	}
	return path
}
