package resolver

import (
	"strconv"
	"strings"
	"sync"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// maxListedNonDataPositions caps the paths one data-only-types-non-data message lists.
const maxListedNonDataPositions = 8

// onlyDataTypesDiagnostics judges the type the user passed, so it reads the site's root, not what each family compiles.
// A call returning no DataOnly (depth 0) has no budget, so data-only-types-non-data reports its non-data at every depth.
func (sess *Session) onlyDataTypesDiagnostics(sites []protocol.Site) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil {
		return nil
	}
	refTable := sess.cache.NodesView()
	noValue := sync.OnceValue(func() map[string]bool { return reflection.NoValueIDs(refTable) })
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if root == nil || !demandsTypeFunction(site) {
			continue
		}
		positions, pastDepth, impossible := reflection.NonDataPositions(root, refTable, site.DataOnlyDepth, noValue)
		if site.DataOnlyDepth < 1 {
			positions, pastDepth = append(positions, pastDepth...), nil
		}
		if len(positions) == 0 && len(pastDepth) == 0 && len(impossible) == 0 {
			continue
		}
		typeLabel := "This call's type"
		if root.TypeName != "" {
			typeLabel = "`" + root.TypeName + "`"
		}
		at := sess.offsetSite(site.File, site.Pos)
		if sess.opts.OnlyDataTypes && len(positions) > 0 {
			out = append(out, diagnostics.New(diagnostics.CodeOnlyDataTypesNonData, at, typeLabel, nonDataPositionsText(positions)))
		}
		if len(impossible) > 0 {
			code, verdict := diagnostics.CodeTypeHasNoValue, "A part of "+noValueLabel(root)+" can have no value"
			if sess.opts.OnlyDataTypes {
				code = diagnostics.CodeOnlyDataTypesNoValue
			}
			if noValue()[root.ID] {
				verdict = "No value can have " + noValueLabel(root)
			}
			out = append(out, diagnostics.New(code, at, verdict, neverPositionsText(impossible)))
		}
		if len(pastDepth) > 0 {
			out = append(out, diagnostics.New(diagnostics.CodeDataOnlyDepthExceeded, at, typeLabel, strconv.Itoa(site.DataOnlyDepth), nonDataPositionsText(pastDepth)))
		}
	}
	return out
}

// demandsTypeFunction ignores class-serializer demands: a registration takes its data from the handler, not the class.
func demandsTypeFunction(site protocol.Site) bool {
	classSerializerTag := constants.CacheModules[classSerializerRegFnKey].Tag
	for _, demand := range site.Demand {
		if demand.FamilyTag != classSerializerTag {
			return true
		}
	}
	return false
}

func noValueLabel(root *reflection.RunType) string {
	if root.TypeName == "" {
		return "this call's type"
	}
	return "type `" + root.TypeName + "`"
}

func nonDataPositionsText(positions []reflection.NonDataPosition) string {
	return positionsText(positions, func(path string, position reflection.NonDataPosition) string {
		return "`" + path + "` (" + nonDataValueLabel(position) + morePathsText(position.MorePaths) + ")"
	})
}

func neverPositionsText(positions []reflection.NonDataPosition) string {
	return positionsText(positions, func(path string, position reflection.NonDataPosition) string {
		return "`" + path + "` is `never`" + morePathsText(position.MorePaths)
	})
}

func positionsText(positions []reflection.NonDataPosition, text func(path string, position reflection.NonDataPosition) string) string {
	parts := make([]string, 0, min(len(positions), maxListedNonDataPositions)+1)
	for i, position := range positions {
		if i == maxListedNonDataPositions {
			parts = append(parts, "and "+strconv.Itoa(len(positions)-i)+" more")
			break
		}
		parts = append(parts, text(strings.TrimPrefix(position.Path, " "), position))
	}
	return strings.Join(parts, ", ")
}

func morePathsText(morePaths int) string {
	switch morePaths {
	case 0:
		return ""
	case 1:
		return ", and 1 more path"
	}
	return ", and " + strconv.Itoa(morePaths) + " more paths"
}

// nonDataValueLabel says what the value is, in the words the DataOnly docs use.
func nonDataValueLabel(position reflection.NonDataPosition) string {
	node := position.Node
	switch {
	case position.KeyDropped && reflection.IsUnsafePropertyName(node.Name):
		return "a `__proto__` key"
	case position.KeyDropped:
		return "a symbol key"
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
