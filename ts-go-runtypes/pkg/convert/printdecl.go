package convert

// printdecl.go prints standalone declarations for a types package that ships another package's types instead of
// importing them. Classes, enums, unique symbols and recursive shapes become their own declarations. A first print
// collects them; once the caller has placed them, it prints again with each file's spelling of their names.

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// DeclKind names what a PrintedDecl declares.
type DeclKind int

const (
	DeclClass DeclKind = iota
	DeclEnum
	DeclAlias
	DeclUniqueSymbol
	// DeclBuiltin is a platform class, spelled by the caller where it is declared and never printed.
	DeclBuiltin
	// declKindCount bounds the kind loop in printdecl_kinds_test.go.
	declKindCount
)

// KeepsItsName: a class or enum id includes its name, so it is never renamed and a project or mion copy is reused.
func (kind DeclKind) KeepsItsName() bool {
	switch kind {
	case DeclClass, DeclEnum:
		return true
	case DeclAlias, DeclUniqueSymbol, DeclBuiltin:
		return false
	}
	panic(fmt.Sprintf("convert: DeclKind %d has no KeepsItsName case", kind))
}

// HasHome: it ships as its own statement in one file; a unique symbol repeats per file, a platform class never prints.
func (kind DeclKind) HasHome() bool {
	switch kind {
	case DeclClass, DeclEnum, DeclAlias:
		return true
	case DeclUniqueSymbol, DeclBuiltin:
		return false
	}
	panic(fmt.Sprintf("convert: DeclKind %d has no HasHome case", kind))
}

// PrintedDecl is one declaration printed text refers to; its body prints again in the file it ships in.
type PrintedDecl struct {
	Key  string
	Kind DeclKind
	Name string
	// Node is what it declares, nil for a unique symbol.
	Node *reflection.RunType
	// Refs are the keys its body names directly, in first print use.
	Refs []string
	// members is the body as first printed (nil spell), "" until then; an enum's names nothing.
	members  string
	abstract bool
	// use: an alias of a use, whose body prints as the use did.
	use bool
}

// Printed is one print of a type: its text, the keys it names directly in first use, and the one it is exactly.
type Printed struct {
	Text string
	Refs []string
	// Exact is the key of the declaration the whole text is, "" when anything is written around it.
	Exact string
	node  *reflection.RunType
}

// Alias declares the printed type as a named alias under key, its body printed again as this print was.
func (printed Printed) Alias(key, name string) *PrintedDecl {
	return &PrintedDecl{Key: key, Kind: DeclAlias, Name: name, Node: printed.node, Refs: printed.Refs, use: true}
}

// Spell names a declaration key in the file being written; nil names each declaration by its own name.
type Spell func(key string) string

// DeclPrinter prints reflected nodes, collecting the declarations their text refers to.
type DeclPrinter struct {
	resolve func(id string) *reflection.RunType
	names   *nameTable
	decls   map[string]*PrintedDecl
	order   []string
	// failed holds a refused declaration's diagnostic, returned to every later use.
	failed map[string]*Diagnostic
	// classTwins maps a class key to the key its declaration was first collected under.
	classTwins map[string]string
	usedName   map[string]int
	needs      importNeeds
	// newPrinter builds every context's output printer.
	newPrinter newPrinterFunc
}

// NewDeclPrinter prints over the graph resolve serves (runtype.Cache.NodeByID).
func NewDeclPrinter(resolve func(id string) *reflection.RunType) *DeclPrinter {
	return &DeclPrinter{
		resolve:    resolve,
		names:      &nameTable{RT: "RT", TF: "TF", TFT: "TFT", InferType: "InferType", GetRunType: "getRunType", TypeFormat: "TypeFormat", taken: map[string]bool{}},
		decls:      map[string]*PrintedDecl{},
		failed:     map[string]*Diagnostic{},
		classTwins: map[string]string{},
		usedName:   map[string]int{},
		newPrinter: newDeclTypePrinter,
	}
}

// printedDeclLabel labels declaration printing diagnostics, which name no source declaration.
var printedDeclLabel = &declaration{Name: "printed declaration"}

// Decl returns the declaration a placeholder key names.
func (printer *DeclPrinter) Decl(key string) *PrintedDecl { return printer.decls[key] }

// Decls lists every declaration collected so far, in order of first use.
func (printer *DeclPrinter) Decls() []*PrintedDecl {
	out := make([]*PrintedDecl, 0, len(printer.order))
	for _, key := range printer.order {
		out = append(out, printer.decls[key])
	}
	return out
}

// FormatImports are the import lines printed text needs for format brands.
func (printer *DeclPrinter) FormatImports() []string {
	return printer.needs.formatImportLines()
}

func (needs importNeeds) formatImportLines() []string {
	var lines []string
	if needs.useTypeFormat {
		lines = append(lines, fmt.Sprintf("import type { TypeFormat } from '%s';", moduleCore))
	}
	if needs.useTF {
		lines = append(lines, fmt.Sprintf("import type * as TF from '%s';", moduleFormats))
	}
	if needs.useTFT {
		lines = append(lines, fmt.Sprintf("import type * as TFT from '%s';", moduleTemporal))
	}
	return lines
}

// Print prints node as a type expression: with a nil spell it declares what it refers to, else it names them.
func (printer *DeclPrinter) Print(node *reflection.RunType, spell Spell) (Printed, error) {
	node = printer.deref(node)
	if node == nil {
		return Printed{}, fmt.Errorf("no reflected type")
	}
	printed, diag := printer.printUse(node, spell)
	if diag != nil {
		return Printed{}, fmt.Errorf("%s", diag.Message)
	}
	return printed, nil
}

func (printer *DeclPrinter) printUse(node *reflection.RunType, spell Spell) (Printed, *Diagnostic) {
	ctx := printer.context(node.ID, spell)
	ctx.printRoot = node.ID
	if isRecursiveShape(node) {
		// A recursive shape is its alias, so every use of it shares one declaration.
		ctx.walk.RootID = ""
	}
	text, diag := ctx.typeExpr(node)
	printer.needs.merge(ctx.needs)
	if diag != nil {
		return Printed{}, diag
	}
	printed := Printed{Text: text, Refs: ctx.named, node: node}
	if ctx.exact != "" && text == ctx.exactText {
		printed.Exact = ctx.exact
	}
	return printed, nil
}

// nameDecl records and spells key; node is the type key names, nil for a symbol.
func (ctx *printContext) nameDecl(node *reflection.RunType, key string) string {
	if !slices.Contains(ctx.named, key) {
		ctx.named = append(ctx.named, key)
	}
	text := ctx.declarations.decls[key].Name
	if ctx.spell != nil {
		text = ctx.spell(key)
	}
	if ctx.exact == "" && node != nil && node.ID == ctx.printRoot {
		ctx.exact, ctx.exactText = key, text
	}
	return text
}

// collect refuses a declaration first reached by a spelled print: names are fixed once printing spells them.
func (ctx *printContext) collect(key string) *Diagnostic {
	if ctx.spell == nil {
		return nil
	}
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
		Message: "internal error: a spelled print reached " + key + ", which the first print did not collect"}
}

func (printer *DeclPrinter) context(rootID string, spell Spell) *printContext {
	return (&printContext{names: printer.names, opts: Options{Target: TargetType}, decl: printedDeclLabel,
		declarations: printer, spell: spell}).startWalk(printer.newPrinter, printer.resolve, rootID)
}

func (printer *DeclPrinter) deref(node *reflection.RunType) *reflection.RunType {
	if node != nil && node.Kind == reflection.KindRef {
		return printer.resolve(node.ID)
	}
	return node
}

// isRecursiveShape: a back-edged shape prints once as a named alias; a class or enum closes its cycle by its name.
func isRecursiveShape(node *reflection.RunType) bool {
	return node.IsCircular && !typeprint.IsUserClass(node) && node.Kind != reflection.KindEnum
}

// claim returns base, or base suffixed, so two declarations of one kind never share a key name.
func (printer *DeclPrinter) claim(base string) string {
	if !scanner.IsValidIdentifier(base) {
		base = "Type"
	}
	count := printer.usedName[base]
	printer.usedName[base] = count + 1
	if count == 0 {
		return base
	}
	return base + "$" + strconv.Itoa(count)
}

func (printer *DeclPrinter) add(decl *PrintedDecl) {
	printer.decls[decl.Key] = decl
	printer.order = append(printer.order, decl.Key)
}

func (printer *DeclPrinter) drop(key string) {
	delete(printer.decls, key)
	printer.order = slices.DeleteFunc(printer.order, func(ordered string) bool { return ordered == key })
}

// fail drops a declaration whose body was refused, so no later use spells an empty one.
func (printer *DeclPrinter) fail(key string, diag *Diagnostic) *Diagnostic {
	printer.drop(key)
	printer.failed[key] = diag
	// A declaration collected inside the refused body may name it, and would ship naming nothing.
	for _, other := range printer.Decls() {
		if printer.decls[other.Key] != nil && slices.Contains(other.Refs, key) {
			printer.fail(other.Key, diag)
		}
	}
	return diag
}

// aliasRef spells a reference to a recursive shape, declaring its alias on first use.
func (printer *DeclPrinter) aliasRef(ctx *printContext, node *reflection.RunType) (string, *Diagnostic, bool) {
	if !isRecursiveShape(node) || (node.ID == ctx.walk.RootID && ctx.walk.Depth() == 0) {
		return "", nil, false
	}
	key := "a:" + node.ID
	if diag := printer.failed[key]; diag != nil {
		return "", diag, true
	}
	if _, done := printer.decls[key]; !done {
		if diag := ctx.collect(key); diag != nil {
			return "", diag, true
		}
		if diag := printer.serializeTypeAlias(key, node); diag != nil {
			return "", diag, true
		}
	}
	return ctx.nameDecl(node, key), nil, true
}

// serializeTypeAlias declares a recursive shape as a named alias.
func (printer *DeclPrinter) serializeTypeAlias(key string, node *reflection.RunType) *Diagnostic {
	name := node.TypeName
	if name == "" || node.Kind == reflection.KindClass {
		// A recursive Map or Set carries its platform class name, which the alias would shadow.
		name = "Recursive"
	}
	decl := &PrintedDecl{Key: key, Kind: DeclAlias, Name: printer.claim(name), Node: node}
	return printer.collectBody(decl)
}

// collectBody adds decl and prints its body once for the keys it names; a refused body drops it.
func (printer *DeclPrinter) collectBody(decl *PrintedDecl) *Diagnostic {
	printer.add(decl)
	printed, diag := printer.body(decl, nil)
	if diag != nil {
		return printer.fail(decl.Key, diag)
	}
	decl.Refs, decl.members = printed.Refs, printed.Text
	return nil
}

// body prints decl's body with spell, and the keys it names directly.
func (printer *DeclPrinter) body(decl *PrintedDecl, spell Spell) (Printed, *Diagnostic) {
	if decl.use {
		return printer.printUse(decl.Node, spell)
	}
	switch decl.Kind {
	case DeclClass, DeclAlias:
		ctx := printer.context(decl.Node.ID, spell)
		printBody := ctx.typeExpr
		if decl.Kind == DeclClass {
			printBody = ctx.classBody
		}
		text, diag := printBody(decl.Node)
		printer.needs.merge(ctx.needs)
		return Printed{Text: text, Refs: ctx.named}, diag
	case DeclEnum:
		return Printed{Text: decl.members}, nil
	case DeclUniqueSymbol, DeclBuiltin:
		return Printed{}, nil
	}
	panic(fmt.Sprintf("convert: DeclKind %d has no body case", decl.Kind))
}

// classRef spells a user class, declaring it with its members on first use: its name and members make its id.
func (printer *DeclPrinter) classRef(ctx *printContext, node *reflection.RunType) (string, *Diagnostic) {
	key := "c:" + node.ID
	if twin := printer.classTwins[key]; twin != "" {
		key = twin
	}
	if diag := printer.failed[key]; diag != nil {
		return "", diag
	}
	if _, done := printer.decls[key]; !done {
		if diag := ctx.collect(key); diag != nil {
			return "", diag
		}
		if diag := printer.expandClassDecl(key, node); diag != nil {
			return "", diag
		}
		if twin := printer.classTwin(printer.decls[key]); twin != "" {
			printer.drop(key)
			printer.classTwins[key] = twin
			key = twin
		}
	}
	return ctx.nameDecl(node, key), nil
}

// classTwin finds the same class under another id: params or metadata on a class change its id, never its declaration.
// "" while a declaration names decl, which must then stay.
func (printer *DeclPrinter) classTwin(decl *PrintedDecl) string {
	twin := ""
	for _, other := range printer.Decls() {
		if slices.Contains(other.Refs, decl.Key) {
			return ""
		}
		if other.Key != decl.Key && other.Kind == DeclClass && other.Name == decl.Name && other.abstract == decl.abstract &&
			other.members == decl.members && slices.Equal(other.Refs, decl.Refs) {
			twin = other.Key
		}
	}
	return twin
}

// expandClassDecl declares a user class with its instance members.
func (printer *DeclPrinter) expandClassDecl(key string, node *reflection.RunType) *Diagnostic {
	decl := &PrintedDecl{Key: key, Kind: DeclClass, Name: node.TypeName, Node: node, abstract: printer.isAbstract(node)}
	if decl.Name == "" {
		decl.Name = node.ClassRef.Name
	}
	return printer.collectBody(decl)
}

// isAbstract: an abstract member needs an abstract class, which the reflected class does not always say.
func (printer *DeclPrinter) isAbstract(node *reflection.RunType) bool {
	if node.IsAbstract {
		return true
	}
	return slices.ContainsFunc(node.Children, func(member *reflection.RunType) bool {
		member = printer.deref(member)
		return member != nil && member.IsAbstract && !member.IsStatic
	})
}

// builtinRef spells a platform class through the caller, which knows where it is declared.
func (printer *DeclPrinter) builtinRef(ctx *printContext, node *reflection.RunType) (string, *Diagnostic) {
	key := "b:" + node.ID
	if _, done := printer.decls[key]; !done {
		if diag := ctx.collect(key); diag != nil {
			return "", diag
		}
		printer.add(&PrintedDecl{Key: key, Kind: DeclBuiltin, Name: node.ClassRef.Builtin, Node: node})
	}
	return ctx.nameDecl(node, key), nil
}

// enumRef spells an enum, declaring it on first use: its name and members make its id.
func (printer *DeclPrinter) enumRef(ctx *printContext, node *reflection.RunType) (string, *Diagnostic) {
	if node.TypeName == "" {
		return "", unsupportedDiag(node, printedDeclLabel)
	}
	key := "e:" + node.ID
	if _, done := printer.decls[key]; !done {
		if diag := ctx.collect(key); diag != nil {
			return "", diag
		}
		if diag := printer.expandEnumDecl(key, node); diag != nil {
			return "", diag
		}
	}
	return ctx.nameDecl(node, key), nil
}

// expandEnumDecl declares an enum with its members, sorted by name.
func (printer *DeclPrinter) expandEnumDecl(key string, node *reflection.RunType) *Diagnostic {
	names := make([]string, 0, len(node.EnumVal))
	for name := range node.EnumVal {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		valueText, ok := typeprint.EnumValueText(node.EnumVal[name])
		if reflection.IsNaN(node.EnumVal[name]) {
			valueText, ok = "0 / 0", true
		}
		if !ok {
			return unsupportedDiag(node, printedDeclLabel)
		}
		memberName := name
		if !scanner.IsValidIdentifier(name) {
			memberName = quoteSingle(name)
		}
		parts = append(parts, memberName+" = "+valueText)
	}
	printer.add(&PrintedDecl{Key: key, Kind: DeclEnum, Name: node.TypeName, Node: node, members: "{ " + strings.Join(parts, ", ") + " }"})
	return nil
}

// uniqueSymbolKey spells a symbol member key: the platform's own reads `Symbol.<name>` (typeid.StableMemberName).
func (printer *DeclPrinter) uniqueSymbolKey(ctx *printContext, memberName string) (string, bool, *Diagnostic) {
	name := strings.TrimPrefix(memberName, "@@")
	if len(memberName) >= 2 && memberName[0] == 0xFE && memberName[1] == '@' {
		name = memberName[2:]
	}
	if platform, ok := strings.CutPrefix(name, "Symbol."); ok && scanner.IsValidIdentifier(platform) {
		return name, true, nil
	}
	if !scanner.IsValidIdentifier(name) {
		return "", false, nil
	}
	key := "s:" + name
	if _, done := printer.decls[key]; !done {
		if diag := ctx.collect(key); diag != nil {
			return "", true, diag
		}
		printer.add(&PrintedDecl{Key: key, Kind: DeclUniqueSymbol, Name: name})
	}
	return ctx.nameDecl(nil, key), true, nil
}

// uniqueSymbolText spells a unique symbol type as `typeof` its key; a .d.ts symbol's description is its declared name.
func (ctx *printContext) uniqueSymbolText(node *reflection.RunType) (string, *Diagnostic) {
	literal, _ := node.Literal.(map[string]any)
	name, _ := literal["symbol"].(string)
	if spelled, ok, diag := ctx.declarations.uniqueSymbolKey(ctx, name); ok {
		return "typeof " + spelled, diag
	}
	return "", unsupportedDiag(node, ctx.decl)
}

// classBody mirrors TypeScript's typeElementsToClassElements; as in the id, inherited members flatten in, statics drop.
func (ctx *printContext) classBody(node *reflection.RunType) (string, *Diagnostic) {
	var parts []string
	if typeprint.HasFlag(node, reflection.FlagPrivateFields) {
		parts = append(parts, "#private")
	}
	shape, err := ctx.printer.shape(node)
	if err != nil {
		return "", ctx.diagOf(err)
	}
	texts, err := typeprint.MemberTexts(ctx.walk, node, shape)
	if err != nil {
		return "", ctx.diagOf(err)
	}
	parts = append(parts, texts...)
	if len(parts) == 0 {
		return "{}", nil
	}
	return "{\n  " + strings.Join(parts, ";\n  ") + ";\n}", nil
}

// declarationStatement writes decl as a statement under name; inside a namespace a class or enum takes no modifier.
func (decl *PrintedDecl) declarationStatement(name, body string, inNamespace bool) string {
	modifiers := "export declare "
	if inNamespace {
		modifiers = ""
	}
	switch decl.Kind {
	case DeclClass:
		if decl.abstract {
			modifiers += "abstract "
		}
		return fmt.Sprintf("%sclass %s %s", modifiers, name, body)
	case DeclEnum:
		return fmt.Sprintf("%senum %s %s", modifiers, name, body)
	case DeclAlias:
		return fmt.Sprintf("export type %s = %s;", name, body)
	case DeclUniqueSymbol:
		return fmt.Sprintf("declare const %s: unique symbol;", name)
	case DeclBuiltin:
		return ""
	}
	panic(fmt.Sprintf("convert: DeclKind %d has no declarationStatement case", decl.Kind))
}

// PlacedDecl is a declaration laid out in one file: Spelling is how that file names it.
type PlacedDecl struct {
	Decl     *PrintedDecl
	Spelling string
	// name is the statement's own name; namespace, when set, wraps a class or enum whose name the file binds.
	name, namespace string
}

// Binding is the name another file imports to reach the declaration, and the member under it when namespaced.
func (placed PlacedDecl) Binding() (imported, member string) {
	if placed.namespace == "" {
		return placed.Spelling, ""
	}
	return placed.namespace, placed.name
}

// Statement prints a placed declaration as its file's statement, naming the others through spell.
func (printer *DeclPrinter) Statement(placed PlacedDecl, spell Spell) (string, error) {
	body, diag := printer.body(placed.Decl, spell)
	if diag != nil {
		return "", fmt.Errorf("%s", diag.Message)
	}
	if placed.namespace == "" {
		return placed.Decl.declarationStatement(placed.name, body.Text, false), nil
	}
	return fmt.Sprintf("export declare namespace %s {\n%s\n}", placed.namespace, placed.Decl.declarationStatement(placed.name, body.Text, true)), nil
}

// LayoutDecls names decls in one file around taken; a class or enum keeps its id's name, in a namespace on a clash.
func LayoutDecls(decls []*PrintedDecl, taken map[string]bool) []PlacedDecl {
	used := map[string]bool{}
	for name := range taken {
		used[name] = true
	}
	symbols := map[string]bool{}
	out := make([]PlacedDecl, 0, len(decls))
	free := func(base string) string {
		name := MakeUniqueName(base, func(candidate string) bool { return used[candidate] })
		used[name] = true
		return name
	}
	for _, decl := range decls {
		if !decl.Kind.KeepsItsName() {
			continue
		}
		if !used[decl.Name] {
			used[decl.Name] = true
			out = append(out, PlacedDecl{Decl: decl, Spelling: decl.Name, name: decl.Name})
			continue
		}
		namespace := free(decl.Name)
		out = append(out, PlacedDecl{Decl: decl, Spelling: namespace + "." + decl.Name, name: decl.Name, namespace: namespace})
	}
	for _, decl := range decls {
		switch decl.Kind {
		case DeclAlias:
			name := free(decl.Name)
			out = append(out, PlacedDecl{Decl: decl, Spelling: name, name: name})
		case DeclUniqueSymbol:
			if symbols[decl.Name] {
				continue
			}
			symbols[decl.Name] = true
			used[decl.Name] = true
			out = append(out, PlacedDecl{Decl: decl, Spelling: decl.Name, name: decl.Name})
		}
	}
	return out
}

// MakeUniqueName is base, or base suffixed `$2`, `$3`…, the first that taken does not hold.
func MakeUniqueName(base string, taken func(name string) bool) string {
	name := base
	for index := 2; taken(name); index++ {
		name = base + "$" + strconv.Itoa(index)
	}
	return name
}

// NewTypeModulePrinter prints DataOnly<T> with each module-worthy child named `T_<id>`, one module per id.
func NewTypeModulePrinter(resolve func(id string) *reflection.RunType) *DeclPrinter {
	printer := NewDeclPrinter(resolve)
	printer.newPrinter = newDataOnlyPrinter
	return printer
}

// TypeModuleText prints node's type expression and the ids of the type modules it names; it holds no format brand.
func (printer *DeclPrinter) TypeModuleText(node *reflection.RunType) (string, []string, error) {
	node = printer.deref(node)
	if node == nil {
		return "", nil, fmt.Errorf("no reflected type")
	}
	ctx := printer.context(node.ID, nil)
	text, diag := ctx.typeExpr(node)
	if diag != nil {
		return "", nil, fmt.Errorf("%s", diag.Message)
	}
	return text, ctx.walk.Modules(), nil
}
