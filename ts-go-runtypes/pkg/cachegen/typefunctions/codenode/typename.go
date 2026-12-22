package codenode

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

type TypeModule uint8

const (
	// ValueType is `T_<id>`, the type itself.
	ValueType TypeModule = iota
	// WireType is `W_<id>`, its JSON wire.
	WireType
	// CompactType is `C_<id>`, its compact JSON wire.
	CompactType
	// ClassData is `D_<id>`, a registered class's data.
	ClassData
	// ClassHandler is `__rtcs_<id>`, a registered class's typed handler: a value, so untyped code spells it too.
	ClassHandler
	// RunTypesType is a type run-types exports, under its own name: no prefix, no `rtmod:` module.
	RunTypesType
	typeModuleCount
)

// The run-types types generated text names, spelled here only; entrymodules lists the module exporting each.
var (
	RTValidationError            = TypeName{RunTypesType, "RTValidationError"}
	RTValidationErrorPathSegment = TypeName{RunTypesType, "RTValidationErrorPathSegment"}
	FnTypeEntry                  = TypeName{RunTypesType, "FnTypeEntry"}
	JsonSchemaDoc                = TypeName{RunTypesType, "JsonSchemaDoc"}
	MissingEntry                 = TypeName{RunTypesType, "MissingEntry"}
	PureFnEntry                  = TypeName{RunTypesType, "PureFnEntry"}
	PureFnId                     = TypeName{RunTypesType, "PureFnId"}
	RTUtils                      = TypeName{RunTypesType, "RTUtils"}
	RunTypeBundleEntry           = TypeName{RunTypesType, "RunTypeBundleEntry"}
	RunTypeEntry                 = TypeName{RunTypesType, "RunTypeEntry"}
	RunTypeFacadeEntry           = TypeName{RunTypesType, "RunTypeFacadeEntry"}
)

func (module TypeModule) Prefix() string {
	switch module {
	case ValueType:
		return constants.TypeRefPrefix
	case WireType:
		return constants.WireTypeRefPrefix
	case CompactType:
		return constants.CompactTypeRefPrefix
	case ClassData:
		return constants.ClassDataRefPrefix
	case ClassHandler:
		return constants.ClassHandlerRefPrefix
	case RunTypesType:
		return ""
	}
	panic("unreachable")
}

// ModuleOf answers RunTypesType for "", which any word has: only entrymodules.RuntimeTypeName tells one of its names.
func ModuleOf(prefix string) (TypeModule, bool) {
	for module := range typeModuleCount {
		if module.Prefix() == prefix {
			return module, true
		}
	}
	return 0, false
}

// TypeName is a type module's export for a runtype id, or a run-types type, its ID the whole name; no id is no name.
type TypeName struct {
	Module TypeModule
	ID     string
}

func (name TypeName) text() string {
	return name.Module.Prefix() + name.ID
}

func Named(name TypeName) *Node {
	if name.ID == "" {
		return nil
	}
	return &Node{kind: KindTypeName, text: name.text(), module: name.Module}
}

func (node *Node) typeName() TypeName {
	return TypeName{Module: node.module, ID: node.text[len(node.module.Prefix()):]}
}

// TypeNames lists each type name root's code spells, once, in print order.
func TypeNames(root *Node) []TypeName {
	var names NameList
	if root != nil {
		names.nodeVisitor(root)
	}
	return names.found
}

// NameList records type names once each, in the order first added: TypeNames for text built without a tree.
type NameList struct {
	found []TypeName
}

func (names *NameList) Add(added ...TypeName) {
	for _, name := range added {
		if !slices.Contains(names.found, name) {
			names.found = append(names.found, name)
		}
	}
}

// Spell records name and returns its text.
func (names *NameList) Spell(name TypeName) string {
	names.Add(name)
	return name.text()
}

func (names *NameList) All() []TypeName {
	return names.found
}

func (names *NameList) nodeVisitor(node *Node) {
	switch node.kind {
	case KindText, KindReference, KindPath:
		return
	case KindTypeName:
		names.Add(node.typeName())
		return
	case KindAccessor:
		names.stepVisitor(node.accessor)
		return
	case KindGlue:
		for _, piece := range node.glue.pieces {
			names.nodeVisitor(piece.child)
		}
		return
	case KindDeclaration:
		names.nodeVisitor(node.rare.declaration.value[0])
		return
	}
	panic("unreachable")
}

// stepVisitor stops at a local: it spells its name alone, never what it was taken from.
func (names *NameList) stepVisitor(accessor *Accessor) {
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return
	case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepReplaced, StepNonNull:
		names.stepVisitor(accessor.base)
		return
	case StepView:
		names.stepVisitor(accessor.base)
		if accessor.cast != nil {
			names.nodeVisitor(accessor.cast)
		}
		return
	case StepIndex:
		names.stepVisitor(accessor.base)
		names.stepVisitor(accessor.index)
		return
	}
	panic("unreachable")
}
