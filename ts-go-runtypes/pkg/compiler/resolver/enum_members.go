package resolver

import (
	"strconv"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// enumProblem is one member a function of the call cannot check, with every place that declares it.
type enumProblem struct {
	args   []string
	places []diagnostics.Related
}

// enumsWithoutValues reports each enum member without a value that a function of root reads, once per member.
// Two enums of one shape share a node, so a problem can have a place in each of their files.
func enumsWithoutValues(root *reflection.RunType, refTable map[string]*reflection.RunType, refused map[string][]typeid.EnumMember) []*enumProblem {
	if len(refused) == 0 {
		return nil
	}
	resolve := func(ref *reflection.RunType) *reflection.RunType {
		node := reflection.ResolveRef(ref, refTable)
		if node == nil || node.TypeArguments == nil {
			return node
		}
		// What an alias was given: `Record<Size, string>` holds no `Size` value.
		read := *node
		read.TypeArguments = nil
		return &read
	}
	var problems []*enumProblem
	seen := map[*ast.Node]bool{}
	rootNode := resolve(root)
	reflection.WalkGraphResolved(rootNode, resolve, func(node *reflection.RunType) reflection.WalkAction {
		byName := map[string]*enumProblem{}
		for _, member := range refused[node.RefusedEnum] {
			if seen[member.Declaration] {
				continue
			}
			seen[member.Declaration] = true
			name := memberPath(member)
			problem := byName[name]
			if problem == nil {
				problem = &enumProblem{args: []string{name, whyRefused(member), typeid.EnumName(member.Declaration)}}
				byName[name] = problem
				problems = append(problems, problem)
			}
			file := ast.GetSourceFileOfNode(member.Declaration)
			problem.places = append(problem.places, diagnostics.Related{
				Site:    textpos.NodeSite(file.FileName(), file, member.Declaration),
				Message: "`" + name + "` is declared here",
			})
		}
		// No function reads what a brand or a dropped member holds.
		if node != rootNode && !isAwaitedReturn(rootNode, node, resolve) && isDropped(node, resolve) || len(node.TypeMeta) > 0 {
			return reflection.WalkSkipChildren
		}
		return reflection.WalkContinue
	})
	return problems
}

func memberPath(member typeid.EnumMember) string {
	enum := typeid.EnumName(member.Declaration)
	if reflection.IsSafeName(member.Name) {
		return enum + "." + member.Name
	}
	return enum + "[" + strconv.Quote(member.Name) + "]"
}

func whyRefused(member typeid.EnumMember) string {
	if member.Value == nil {
		return "has a value only the running program knows, so mion cannot check it"
	}
	return "is `NaN`, which equals nothing, so mion cannot check it"
}
