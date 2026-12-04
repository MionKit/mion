package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// staticWireClass is the JSON class of a member's wire, what a parse form test can tell apart.
func staticWireClass(resolved *reflection.RunType) string {
	switch resolved.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral, reflection.KindBigInt:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindNull:
		return "null"
	case reflection.KindUndefined, reflection.KindVoid:
		return "undefined"
	case reflection.KindArray, reflection.KindTuple:
		return "array"
	case reflection.KindObjectLiteral, reflection.KindIndexSignature:
		return "object"
	case reflection.KindLiteral:
		if literalFlavour(resolved) == litBigInt {
			return "string"
		}
		return "literal"
	case reflection.KindClass:
		if _, ok := reflection.TemporalInfoBySubKind(resolved.SubKind); ok {
			return "string"
		}
		switch resolved.SubKind {
		case reflection.SubKindDate, reflection.SubKindUrl:
			return "string"
		case reflection.SubKindMap, reflection.SubKindSet:
			return "array"
		case reflection.SubKindNone:
			return "object"
		}
	}
	return ""
}

// staticDataTest narrows a union member on x by JSON or built in class; an object member excludes the union's instances.
func staticDataTest(resolved *reflection.RunType, x string, instanceClasses []string) string {
	if resolved.Kind == reflection.KindClass {
		if info, ok := reflection.TemporalInfoBySubKind(resolved.SubKind); ok {
			return x + " instanceof " + info.Builtin
		}
		switch resolved.SubKind {
		case reflection.SubKindDate:
			return x + " instanceof Date"
		case reflection.SubKindUrl:
			return x + " instanceof URL"
		case reflection.SubKindMap:
			return x + " instanceof Map"
		case reflection.SubKindSet:
			return x + " instanceof Set"
		}
		return ""
	}
	switch staticWireClass(resolved) {
	case "string":
		if resolved.Kind == reflection.KindBigInt || resolved.Kind == reflection.KindLiteral {
			return "typeof " + x + " === 'bigint'"
		}
		return "typeof " + x + " === 'string'"
	case "number", "boolean":
		return "typeof " + x + " === '" + staticWireClass(resolved) + "'"
	case "null":
		return x + " === null"
	case "undefined":
		return x + " === undefined"
	case "array":
		return "Array.isArray(" + x + ")"
	case "object":
		test := unknownKeysObjectGuard(x)
		for _, class := range instanceClasses {
			test += " && !(" + x + " instanceof " + class + ")"
		}
		return test
	case "literal":
		if literal, ok := plainLiteralJS(resolved); ok {
			return x + " === " + literal
		}
	}
	return ""
}

// staticInstanceClasses lists the built in classes a union's members are instances of.
func staticInstanceClasses(members []*reflection.RunType) []string {
	var classes []string
	for _, member := range members {
		if member.Kind != reflection.KindClass {
			continue
		}
		test := staticDataTest(member, "", nil)
		if class, ok := strings.CutPrefix(test, " instanceof "); ok {
			classes = append(classes, class)
		}
	}
	return classes
}

// staticPath is a diagnostic's member path for accessor: the root accessor `v` reads `<root>`.
func staticPath(accessor string) string {
	path := strings.TrimPrefix(strings.TrimPrefix(accessor, "v"), ".")
	if path == "" {
		return "<root>"
	}
	return path
}

func staticDeclaredNames(rt *reflection.RunType, ctx *EmitContext) []string {
	var names []string
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && (prop.Kind == reflection.KindProperty || prop.Kind == reflection.KindPropertySignature) && !prop.Optional {
			names = append(names, prop.Name)
		}
	}
	return names
}

func staticDeclares(rt *reflection.RunType, name string, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && prop.Name == name {
			return true
		}
	}
	return false
}
