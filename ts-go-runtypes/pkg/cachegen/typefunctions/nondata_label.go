package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nonDataTypeLabel names a value the way the user wrote it: its declared name, else its kind.
func nonDataTypeLabel(node *reflection.RunType, resolve RefResolver) string {
	if node == nil {
		return "value"
	}
	switch reflection.NonDataOf(node, resolve) {
	case reflection.NonDataFunction:
		return "function"
	case reflection.NonDataSymbol:
		return "symbol"
	case reflection.NonDataNever:
		return "never"
	}
	switch node.Kind {
	case reflection.KindPromise:
		return "Promise"
	case reflection.KindRegexp:
		return "RegExp"
	}
	if node.TypeName != "" {
		return node.TypeName
	}
	switch node.Kind {
	case reflection.KindUnion:
		return "union"
	case reflection.KindArray:
		return "array"
	case reflection.KindTuple:
		return "tuple"
	case reflection.KindObjectLiteral:
		return "object"
	case reflection.KindClass:
		switch node.SubKind {
		case reflection.SubKindMap:
			return "Map"
		case reflection.SubKindSet:
			return "Set"
		}
		return "class"
	}
	return "value"
}

// nonDataReason says why a value is dropped: `is a function`, or `holds a symbol` for one deeper inside.
func nonDataReason(node *reflection.RunType, resolve RefResolver) string {
	switch reflection.NonDataOf(node, resolve) {
	case reflection.NonDataFunction:
		return "is a function"
	case reflection.NonDataSymbol:
		return "is a symbol"
	case reflection.NonDataNever:
		return "is `never`"
	case reflection.NonDataOpaque:
		return "has type `" + nonDataTypeLabel(node, resolve) + "`"
	}
	switch reflection.ValueNonData(node, resolve) {
	case reflection.NonDataFunction:
		return "holds a function"
	case reflection.NonDataSymbol:
		return "holds a symbol"
	case reflection.NonDataOpaque:
		return "holds a value with no JSON form"
	}
	return "holds no data"
}

// allSkippedPartsLabel lists what an all-skipped node drops, each with its reason: “ `a` is a function, `b` holds a symbol “.
func allSkippedPartsLabel(node *reflection.RunType, resolve RefResolver) string {
	node = derefWith(node, resolve)
	parts := reflection.AllSkippedParts(node, resolve)
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		switch {
		case node.Kind == reflection.KindUnion:
			labels = append(labels, unionArmLabel(part, resolve))
		case isMethodMember(part.Kind):
			labels = append(labels, "`"+part.Name+"` is a method")
		case part.Kind == reflection.KindIndexSignature:
			labels = append(labels, "`"+indexSignatureText(part, resolve)+"` "+nonDataReason(derefWith(part.Child, resolve), resolve))
		default:
			labels = append(labels, "`"+part.Name+"` "+nonDataReason(derefWith(part.Child, resolve), resolve))
		}
	}
	return strings.Join(labels, ", ")
}

// unionArmLabel names a dropped union arm, with its reason when the arm only holds non-data: “ `object` (holds no data) “.
func unionArmLabel(arm *reflection.RunType, resolve RefResolver) string {
	label := "`" + nonDataTypeLabel(arm, resolve) + "`"
	if reflection.NonDataOf(arm, resolve) == reflection.Data {
		label += " (" + nonDataReason(arm, resolve) + ")"
	}
	return label
}

// indexSignatureText names an index signature the way the user wrote it, `[key: string]`.
func indexSignatureText(signature *reflection.RunType, resolve RefResolver) string {
	if index := derefWith(signature.Index, resolve); index != nil {
		switch index.Kind {
		case reflection.KindString:
			return "[key: string]"
		case reflection.KindNumber:
			return "[key: number]"
		}
	}
	return "[key]"
}

func derefWith(node *reflection.RunType, resolve RefResolver) *reflection.RunType {
	if node != nil && node.Kind == reflection.KindRef && resolve != nil {
		return resolve(node)
	}
	return node
}
