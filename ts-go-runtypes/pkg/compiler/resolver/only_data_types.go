package resolver

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// maxListedNonDataPositions caps the paths one data-only-types-non-data message lists.
const maxListedNonDataPositions = 8

// onlyDataTypesDiagnostics reports, with OnlyDataTypes on, each type-function site whose type holds non-data below
// its root. It judges the type the user passed, so it reads the site's root, not what each family compiles.
func (sess *Session) onlyDataTypesDiagnostics(sites []protocol.Site) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil || !sess.opts.OnlyDataTypes {
		return nil
	}
	refTable := sess.cache.NodesView()
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if root == nil || !demandsTypeFunction(site) {
			continue
		}
		positions := reflection.NonDataPositions(root, refTable)
		if len(positions) == 0 {
			continue
		}
		diagSite := diagnostics.Site{FilePath: site.File}
		if sourceFile, err := sess.sourceFile(site.File); err == nil && sourceFile != nil {
			diagSite.StartLine, diagSite.StartCol = textpos.LineCol(sourceFile, site.Pos)
		}
		out = append(out, diagnostics.New(diagnostics.CodeOnlyDataTypesNonData, diagSite, siteTypeLabel(root), nonDataPositionsText(positions)))
	}
	return out
}

// demandsTypeFunction is a site compiling a run-types function; a class-serializer registration takes its data from
// the handler, not the class's members.
func demandsTypeFunction(site protocol.Site) bool {
	classSerializerTag := constants.CacheModules["classSerializerReg"].Tag
	for _, demand := range site.Demand {
		if demand.FamilyTag != classSerializerTag {
			return true
		}
	}
	return false
}

func siteTypeLabel(root *reflection.RunType) string {
	if root.TypeName != "" {
		return root.TypeName
	}
	return "This call's type"
}

func nonDataPositionsText(positions []reflection.NonDataPosition) string {
	parts := make([]string, 0, min(len(positions), maxListedNonDataPositions)+1)
	for i, position := range positions {
		if i == maxListedNonDataPositions {
			parts = append(parts, "and "+strconv.Itoa(len(positions)-i)+" more")
			break
		}
		path := strings.TrimPrefix(position.Path, " ")
		parts = append(parts, "`"+path+"` ("+nonDataValueLabel(position)+")")
	}
	return strings.Join(parts, ", ")
}

// nonDataValueLabel says what the value is, in the words the DataOnly docs use.
func nonDataValueLabel(position reflection.NonDataPosition) string {
	node := position.Node
	switch {
	case position.KeyDropped && node.Name == "__proto__":
		return "a `__proto__` key"
	case position.KeyDropped:
		return "a symbol key"
	case position.Class == reflection.NonDataNever:
		return "`never`"
	case position.Class == reflection.NonDataFunction:
		return "a function"
	case position.Class == reflection.NonDataSymbol:
		return "a symbol"
	case node.Kind == reflection.KindPromise:
		return "a `Promise`"
	case node.Kind == reflection.KindRegexp:
		return "a `RegExp`"
	case node.TypeName != "":
		return "`" + node.TypeName + "`, no JSON form"
	}
	return "no JSON form"
}
