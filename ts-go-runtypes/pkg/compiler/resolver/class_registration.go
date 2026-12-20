package resolver

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/importpath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// classSerializerRegFnKey is the fn key of registerClassSerializer's trailing marker.
const classSerializerRegFnKey = "classSerializerReg"

// genericClassProblem is the ImportProblem of a generic class: one registration covers several wire types.
const genericClassProblem = "it is generic, so one registration covers several types"

// pendingClassReg is a registration read on a pool checker; commitPending gives serializeType and classType their ids.
type pendingClassReg struct {
	reg           protocol.ClassRegistration
	serializeType *checker.Type
	classType     *checker.Type
}

// readClassRegistration reads a `registerClassSerializer(cls, handler?)` call: scriptc's typed class arm, every
// target's wire type.
func (state scanState) readClassRegistration(file string, call *ast.Node, parameters []*ast.Symbol) (*pendingClassReg, []diagnostics.Diagnostic) {
	arguments := call.Arguments()
	if len(arguments) == 0 {
		return nil, nil
	}
	sourceFile := ast.GetSourceFileOfNode(call)
	callee := call.AsCallExpression().Expression
	// The rewrite replaces the callee and any written type arguments: the typed register fn is not generic.
	calleeEnd := callee.End()
	if typeArguments := call.TypeArgumentList(); typeArguments != nil {
		if closing := strings.IndexByte(sourceFile.Text()[typeArguments.End():], '>'); closing >= 0 {
			calleeEnd = typeArguments.End() + closing + 1
		}
	}
	clsArg := arguments[0]
	pending := &pendingClassReg{reg: protocol.ClassRegistration{
		CalleeStart: scanner.GetTokenPosOfNode(callee, sourceFile, false),
		CalleeEnd:   calleeEnd,
		ClassText:   strings.TrimSpace(sourceFile.Text()[scanner.GetTokenPosOfNode(clsArg, sourceFile, false):clsArg.End()]),
	}}
	pending.reg.ImportFrom, pending.reg.ImportName, pending.reg.ImportProblem = state.classImport(clsArg)
	if len(arguments) > 1 {
		state.readHandler(arguments[1], pending)
		if pending.reg.HasSerialize && len(parameters) > 1 {
			pending.serializeType = state.statedWireType(parameters[1])
		}
	}
	if pending.reg.ImportProblem == "" {
		return pending, nil
	}
	return pending, []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeMarkerScriptcClassNotImportable,
		textpos.NodeSite(file, sourceFile, clsArg), pending.reg.ClassText, pending.reg.ImportProblem)}
}

// classInstanceType is the instance type of the class a registration passes, nil without a single construct signature.
func (state scanState) classInstanceType(call *ast.Node) *checker.Type {
	arguments := call.Arguments()
	if len(arguments) == 0 {
		return nil
	}
	classType := state.scanChecker.GetTypeAtLocation(arguments[0])
	if classType == nil {
		return nil
	}
	signatures := state.scanChecker.GetSignaturesOfType(classType, checker.SignatureKindConstruct)
	if len(signatures) != 1 {
		return nil
	}
	return checker.Checker_getReturnTypeOfSignature(state.scanChecker, signatures[0])
}

// readHandler counts an optional `deserialize` as absent (the default rebuild covers it), keeps an optional `serialize`.
func (state scanState) readHandler(handlerArg *ast.Node, pending *pendingClassReg) {
	handlerType := state.scanChecker.GetTypeAtLocation(handlerArg)
	if handlerType == nil {
		return
	}
	for _, property := range state.scanChecker.GetPropertiesOfType(checker.Checker_GetNonNullableType(state.scanChecker, handlerType)) {
		optional := property.Flags&ast.SymbolFlagsOptional != 0
		switch property.Name {
		case "deserialize":
			pending.reg.HasDeserialize = !optional
		case "serialize":
			pending.reg.HasSerialize = true
			pending.reg.SerializeOptional = optional
		}
	}
}

// statedWireType reads `W` off the handler parameter's `serialize` return, never off the lambda.
// Nil for an `any`, `unknown`, unreadable or left out (`never`) `W`, so its wire prints `any`.
func (state scanState) statedWireType(handlerParam *ast.Symbol) *checker.Type {
	if handlerParam == nil {
		return nil
	}
	handlerType := checker.Checker_GetNonNullableType(state.scanChecker, state.scanChecker.GetTypeOfSymbol(handlerParam))
	property := state.scanChecker.GetPropertyOfType(handlerType, "serialize")
	if property == nil {
		return nil
	}
	propertyType := checker.Checker_GetNonNullableType(state.scanChecker, state.scanChecker.GetTypeOfSymbol(property))
	signatures := state.scanChecker.GetSignaturesOfType(propertyType, checker.SignatureKindCall)
	if len(signatures) != 1 {
		return nil
	}
	returnType := checker.Checker_getReturnTypeOfSignature(state.scanChecker, signatures[0])
	if returnType != nil && returnType.Flags()&checker.TypeFlagsSubstitution != 0 {
		// `NoInfer<W>` reaches the checker as a substitution type: unwrap it to `W`.
		returnType = returnType.AsSubstitutionType().BaseType()
	}
	if returnType == nil || checker.Type_flags(returnType)&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsNever) != 0 {
		return nil
	}
	return returnType
}

// classImport is where generated code imports the class: a package specifier as written, else the module's path.
func (state scanState) classImport(clsArg *ast.Node) (from, name, problem string) {
	nameNode := clsArg
	if ast.IsPropertyAccessExpression(clsArg) {
		nameNode = clsArg.AsPropertyAccessExpression().Name()
	} else if !ast.IsIdentifier(clsArg) {
		return "", "", "pass the class by its name"
	}
	symbol := state.scanChecker.GetSymbolAtLocation(nameNode)
	if symbol == nil {
		return "", "", "the class does not resolve"
	}
	target := symbol
	if target.Flags&ast.SymbolFlagsAlias != 0 {
		target = state.scanChecker.GetAliasedSymbol(target)
	}
	// A `const X = class …` binds a value only: an `import type` of X cannot name its instance type.
	if target.ValueDeclaration == nil || !ast.IsClassDeclaration(target.ValueDeclaration) {
		return "", "", "it is not declared with a class statement"
	}
	if target.ValueDeclaration.AsClassDeclaration().TypeParameters != nil {
		return "", "", genericClassProblem
	}
	if ast.IsPropertyAccessExpression(clsArg) {
		if module := state.namespaceImportModule(clsArg.AsPropertyAccessExpression().Expression); module != "" {
			return module, nameNode.Text(), ""
		}
		return "", "", "pass the class by its name"
	}
	if symbol.Flags&ast.SymbolFlagsAlias != 0 {
		return state.importedClass(nameNode, symbol)
	}
	return state.localClass(target)
}

// importedClass keeps a package specifier and turns a relative one into the absolute path of the module it names.
func (state scanState) importedClass(nameNode *ast.Node, symbol *ast.Symbol) (from, name, problem string) {
	declaration := checker.Checker_getDeclarationOfAliasSymbol(state.scanChecker, symbol)
	if declaration == nil {
		return "", "", "the class does not resolve"
	}
	name = nameNode.Text()
	switch {
	case ast.IsImportClause(declaration):
		name = "default"
	case ast.IsImportSpecifier(declaration):
		if propertyName := declaration.AsImportSpecifier().PropertyName; propertyName != nil {
			name = propertyName.Text()
		}
	default:
		return "", "", "import the class with a named or default import"
	}
	var specifier *ast.Node
	for node := declaration; node != nil; node = node.Parent {
		if ast.IsImportDeclaration(node) {
			specifier = node.AsImportDeclaration().ModuleSpecifier
			break
		}
	}
	if specifier == nil {
		return "", "", "the class does not resolve"
	}
	if text := specifier.Text(); !isRelativeSpecifier(text) {
		return text, name, ""
	}
	moduleFile := state.moduleFileOf(specifier)
	if moduleFile == "" {
		return "", "", "the class does not resolve"
	}
	return moduleFile, name, ""
}

// localClass resolves a class declared in the registering file: it must sit at the module's top level and be exported.
func (state scanState) localClass(target *ast.Symbol) (from, name, problem string) {
	declaration := target.ValueDeclaration
	if declaration == nil {
		return "", "", "the class does not resolve"
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	if declaration.Parent == nil || !ast.IsSourceFile(declaration.Parent) {
		return "", "", "it is declared inside a function or block"
	}
	moduleSymbol := state.scanChecker.GetSymbolAtLocation(sourceFile.AsNode())
	if moduleSymbol == nil {
		return "", "", "it is not exported from its module"
	}
	for _, exported := range state.scanChecker.GetExportsOfModule(moduleSymbol) {
		resolved := exported
		if resolved.Flags&ast.SymbolFlagsAlias != 0 {
			resolved = state.scanChecker.GetAliasedSymbol(resolved)
		}
		if resolved == target {
			return sourceFile.FileName(), exported.Name, ""
		}
	}
	return "", "", "it is not exported from its module"
}

// namespaceImportModule is the module of an `import * as ns` binding: its package specifier, else its absolute file.
func (state scanState) namespaceImportModule(expression *ast.Node) string {
	if !ast.IsIdentifier(expression) {
		return ""
	}
	symbol := state.scanChecker.GetSymbolAtLocation(expression)
	if symbol == nil || symbol.Flags&ast.SymbolFlagsAlias == 0 {
		return ""
	}
	declaration := checker.Checker_getDeclarationOfAliasSymbol(state.scanChecker, symbol)
	if declaration == nil || !ast.IsNamespaceImport(declaration) {
		return ""
	}
	for node := declaration; node != nil; node = node.Parent {
		if ast.IsImportDeclaration(node) {
			specifier := node.AsImportDeclaration().ModuleSpecifier
			if text := specifier.Text(); !isRelativeSpecifier(text) {
				return text
			}
			return state.moduleFileOf(specifier)
		}
	}
	return ""
}

// moduleFileOf is the absolute file a module specifier resolves to, "" when it does not resolve to a source file.
func (state scanState) moduleFileOf(specifier *ast.Node) string {
	moduleSymbol := state.scanChecker.GetSymbolAtLocation(specifier)
	if moduleSymbol == nil || moduleSymbol.ValueDeclaration == nil || !ast.IsSourceFile(moduleSymbol.ValueDeclaration) {
		return ""
	}
	return moduleSymbol.ValueDeclaration.AsSourceFile().FileName()
}

func isRelativeSpecifier(specifier string) bool {
	return strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/")
}

// classRegistrations indexes importable registrations by class type id; a class's first registration shapes its handler.
func (sess *Session) classRegistrations() map[string]typefunctions.ClassRegistration {
	if !sess.profile.StaticClassHandlers() {
		return nil
	}
	var table map[string]typefunctions.ClassRegistration
	// The t/ and h/ modules that import the class both sit one directory under types/.
	moduleDir := filepath.Join(sess.resolveOutDir(), typesSubdir, constants.TypeModuleDir)
	for typeID, site := range sess.firstClassRegs() {
		if table == nil {
			table = map[string]typefunctions.ClassRegistration{}
		}
		registration := site.ClassReg
		table[typeID] = typefunctions.ClassRegistration{
			HasSerialize:      registration.HasSerialize,
			SerializeOptional: registration.SerializeOptional,
			HasDeserialize:    registration.HasDeserialize,
			SerializeID:       registration.SerializeID,
			TypeImport:        sess.classTypeImport(typeID, registration, moduleDir),
		}
	}
	return table
}

// firstClassRegs maps each registered class id to its first importable registration site, by file then position.
func (sess *Session) firstClassRegs() map[string]protocol.Site {
	var first map[string]protocol.Site
	for _, site := range sess.sites {
		registration := site.ClassReg
		if registration == nil || registration.ImportProblem != "" {
			continue
		}
		if seen, ok := first[site.ID]; ok && !regSiteBefore(site, seen) {
			continue
		}
		if first == nil {
			first = map[string]protocol.Site{}
		}
		first[site.ID] = site
	}
	return first
}

// classWires maps each class a `serialize` handler writes to its stated wire type, on every target: "" prints `any`.
// The class's first registration decides, as it shapes scriptc's typed handler.
func (sess *Session) classWires() map[string]string {
	first := map[string]protocol.Site{}
	for _, site := range sess.sites {
		registration := site.ClassReg
		if registration == nil {
			continue
		}
		if seen, ok := first[registration.ClassID]; ok && !regSiteBefore(site, seen) {
			continue
		}
		first[registration.ClassID] = site
	}
	var wires map[string]string
	for classID, site := range first {
		if !site.ClassReg.HasSerialize {
			continue
		}
		if wires == nil {
			wires = map[string]string{}
		}
		wires[classID] = site.ClassReg.SerializeID
	}
	return wires
}

func regSiteBefore(a, b protocol.Site) bool {
	if a.File != b.File {
		return a.File < b.File
	}
	return a.ClassReg.CalleeStart < b.ClassReg.CalleeStart
}

// sameHandlerShape reports two registrations that compile to the same typed handler.
func sameHandlerShape(a, b *protocol.ClassRegistration) bool {
	return a.HasSerialize == b.HasSerialize && a.SerializeOptional == b.SerializeOptional &&
		a.HasDeserialize == b.HasDeserialize && a.SerializeID == b.SerializeID
}

// classTypeImport imports a class type-only into moduleDir: a package specifier, else the module's emitted copy if any.
func (sess *Session) classTypeImport(typeID string, registration *protocol.ClassRegistration, moduleDir string) string {
	from := registration.ImportFrom
	if filepath.IsAbs(from) {
		target := from
		if sess.opts.SourceTreeOut != "" {
			if rel, err := filepath.Rel(sess.opts.SourceTreeSrc, from); err == nil && !strings.HasPrefix(rel, "..") {
				target = filepath.Join(sess.opts.SourceTreeOut, rel)
			}
		}
		if rel, err := filepath.Rel(moduleDir, target); err == nil {
			from = importpath.EnsureDotPrefix(filepath.ToSlash(rel))
		}
	}
	local := typefunctions.ClassRef(typeID)
	if registration.ImportName == "default" {
		return "import type " + local + " from " + jsquote.Single(from) + ";"
	}
	return "import type {" + registration.ImportName + " as " + local + "} from " + jsquote.Single(from) + ";"
}

// classRegReplacements rewrite each registration callee to the typed register fn so the handler stays in typed slots.
// A registration whose handler shape differs from the class's first is left on the runtime registry and reported.
func (sess *Session) classRegReplacements(sites []protocol.Site) ([]protocol.Replacement, []diagnostics.Diagnostic) {
	if !sess.profile.StaticClassHandlers() {
		return nil, nil
	}
	var replacements []protocol.Replacement
	var diags []diagnostics.Diagnostic
	first := sess.firstClassRegs()
	for _, site := range sites {
		registration := site.ClassReg
		if registration == nil || registration.ImportProblem != "" {
			continue
		}
		if shaping, ok := first[site.ID]; ok && !sameHandlerShape(registration, shaping.ClassReg) {
			diags = append(diags, diagnostics.New(diagnostics.CodeMarkerScriptcClassRegistrationsDiffer,
				sess.offsetSite(site.File, registration.CalleeStart), registration.ClassText,
				sess.siteLabel(shaping.File, shaping.ClassReg.CalleeStart)))
			continue
		}
		replacements = append(replacements, protocol.Replacement{
			File:       site.File,
			Start:      registration.CalleeStart,
			End:        registration.CalleeEnd,
			Text:       typefunctions.ClassRegisterRef(site.ID),
			ImportFrom: importpath.Module(entrymodules.ClassHandlerDeclKey(site.ID)),
		})
	}
	return replacements, diags
}

// offsetSite is the diagnostic site at a byte offset of file.
func (sess *Session) offsetSite(file string, offset int) diagnostics.Site {
	site := diagnostics.Site{FilePath: file}
	if sourceFile, err := sess.sourceFile(file); err == nil && sourceFile != nil {
		site.StartLine, site.StartCol = textpos.LineCol(sourceFile, offset)
	}
	return site
}

// siteLabel is `file:line` for a byte offset of file, the file relative to the working directory when it can be.
func (sess *Session) siteLabel(file string, offset int) string {
	site := sess.offsetSite(file, offset)
	label := file
	if rel, err := filepath.Rel(sess.opts.Cwd, file); err == nil && !strings.HasPrefix(rel, "..") {
		label = filepath.ToSlash(rel)
	}
	return label + ":" + strconv.Itoa(site.StartLine)
}
