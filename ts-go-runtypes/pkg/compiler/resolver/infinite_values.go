package resolver

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// infiniteValues reports each infinite number, once, a JSON function or JSON schema of root writes, as JSON has only `null` for it.
func (sess *Session) infiniteValues(root *reflection.RunType, demands []protocol.SiteDemand, refTable map[string]*reflection.RunType) []diskcache.CachedDiagnostic {
	recorder := newFormatProblemRecorder(sess, refTable)
	resolve := func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }
	resolveRead := readPartsOnly(resolve)
	rootNode := resolveRead(root)
	for _, demand := range demands {
		if !typefunctions.WritesJSON(demand.FamilyTag, demand.ComposedBy) {
			continue
		}
		reflection.WalkGraphResolved(rootNode, resolveRead, func(node *reflection.RunType) reflection.WalkAction {
			// Given the cached nodes, not the copies: it ends a loop by pointer.
			if isUnread(rootNode, node, resolve) || typefunctions.RunsOverride(node, demand.FamilyTag, demand.Options, demand.ComposedBy, node.ID == root.ID) {
				return reflection.WalkSkipChildren
			}
			member := recorder.members[node.ID]
			for _, value := range infiniteValuesOf(node) {
				recorder.EmitDiagnostic(diagnostics.CodeJsonInfiniteValue, member+value.name, value.value, value.fix)
			}
			recorder.nameParts(node, member)
			return reflection.WalkSkipBrand
		})
	}
	return recorder.findings
}

type infiniteValue struct{ name, value, fix string }

func infiniteValuesOf(node *reflection.RunType) []infiniteValue {
	if node.Kind == reflection.KindLiteral {
		if value := infinityText(node.Literal); value != "" {
			literal := strings.Replace(value, "Infinity", "1e999", 1)
			return []infiniteValue{{"`" + literal + "`", value, "Use a plain `number` or a text such as `'Infinity'`, or leave the enum member out."}}
		}
		return nil
	}
	if node.Kind != reflection.KindEnum {
		return nil
	}
	var found []infiniteValue
	for _, name := range slices.SortedFunc(maps.Keys(node.EnumVal), cmp.Compare[string]) {
		if value := infinityText(node.EnumVal[name]); value != "" {
			member := enumMemberPath(node.TypeName, name)
			found = append(found, infiniteValue{"`" + member + "`", value,
				"Give it a plain number or text. Not your enum? Leave the member out: `Exclude<" + node.TypeName + ", " + member + ">`."})
		}
	}
	return found
}

// infinityText is "" for any other value.
func infinityText(value any) string {
	number, isNumber := value.(float64)
	switch {
	case isNumber && math.IsInf(number, 1):
		return "Infinity"
	case isNumber && math.IsInf(number, -1):
		return "-Infinity"
	}
	return ""
}
