package resolver

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// enumsWithoutValues reports each enum member without a value that a function of root reads; the caller sets Site.
// Two enums of one shape share a node, so a problem can have a place in each of their files.
func enumsWithoutValues(root *reflection.RunType, refTable map[string]*reflection.RunType, refused map[string][]typeid.EnumMember) []*diagnostics.Diagnostic {
	if len(refused) == 0 {
		return nil
	}
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	resolveRead := readPartsOnly(resolve)
	var problems []*diagnostics.Diagnostic
	seen := map[*ast.Node]bool{}
	rootNode := resolveRead(root)
	reflection.WalkGraphResolved(rootNode, resolveRead, func(node *reflection.RunType) reflection.WalkAction {
		byName := map[string]*diagnostics.Diagnostic{}
		for _, member := range refused[node.RefusedEnum] {
			if seen[member.Declaration] {
				continue
			}
			seen[member.Declaration] = true
			name := memberPath(member)
			problem := byName[name]
			if problem == nil {
				problem = new(diagnostics.New(diagnostics.CodeEnumValueUnknown, diagnostics.Site{}, name, whyRefused(member), typeid.EnumName(member.Declaration)))
				byName[name] = problem
				problems = append(problems, problem)
			}
			file := ast.GetSourceFileOfNode(member.Declaration)
			problem.Related = append(problem.Related, diagnostics.Related{
				Site:    textpos.NodeSite(file.FileName(), file, member.Declaration),
				Message: "`" + name + "` is declared here",
			})
		}
		// Given the cached nodes, not the copies: it ends a loop by pointer.
		if isUnread(rootNode, node, resolve) {
			return reflection.WalkSkipChildren
		}
		return reflection.WalkSkipBrand
	})
	return problems
}

// readPartsOnly resolves a node without its parents and the type arguments no function reads.
func readPartsOnly(resolve func(*reflection.RunType) *reflection.RunType) func(*reflection.RunType) *reflection.RunType {
	return func(ref *reflection.RunType) *reflection.RunType {
		node := resolve(ref)
		if node == nil {
			return nil
		}
		read := node.WithoutOrigins()
		// Only `Map`, `Set` and the like hold values of their arguments.
		if read.SubKind == reflection.SubKindNone {
			read.Arguments = nil
		}
		return read
	}
}

func memberPath(member typeid.EnumMember) string {
	return enumMemberPath(typeid.EnumName(member.Declaration), member.Name)
}

// enumMemberPath writes the member as a type, which the message proposes: `Quoted["a-b"]` is no type.
func enumMemberPath(enum, name string) string {
	if scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
		return enum + "." + name
	}
	return "(typeof " + enum + ")[" + jsquote.Double(name) + "]"
}

func whyRefused(member typeid.EnumMember) string {
	if member.Value == nil {
		return "has a value only the running program knows, so mion cannot check it"
	}
	return "is `NaN`, which equals nothing, so mion cannot check it"
}
