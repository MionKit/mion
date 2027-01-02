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
	// ClassCheck is `__rtcsIs_<id>`, a registered class's exact-class check, a value from the handler's module.
	ClassCheck
	// MockValues is `V_<id>`, the settings that the `values` of a mock can hold for the type.
	MockValues
	// RunTypesType is a type run-types exports, under its own name: no prefix, no `rtmod:` module.
	RunTypesType
	typeModuleCount
)

// Spelled here only; entrymodules' runtimeTypeModules lists the module exporting each.
var (
	RTValidationError            = TypeName{RunTypesType, "RTValidationError"}
	RTValidationErrorPathSegment = TypeName{RunTypesType, "RTValidationErrorPathSegment"}
	FnTypeEntry                  = TypeName{RunTypesType, "FnTypeEntry"}
	JsonSchemaDoc                = TypeName{RunTypesType, "JsonSchemaDoc"}
	MissingEntry                 = TypeName{RunTypesType, "MissingEntry"}
	MockAnswer                   = TypeName{RunTypesType, "MockAnswer"}
	MockCall                     = TypeName{RunTypesType, "MockCall"}
	MockMutable                  = TypeName{RunTypesType, "MockMutable"}
	MockRandom                   = TypeName{RunTypesType, "MockRandom"}
	Mutable                      = TypeName{RunTypesType, "Mutable"}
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
	case ClassCheck:
		return constants.ClassCheckRefPrefix
	case MockValues:
		return constants.MockValuesRefPrefix
	case RunTypesType:
		return ""
	}
	panic("unreachable")
}

// ModuleOf answers RunTypesType for "", so for any plain word: confirm it with entrymodules.RuntimeTypeName.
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

// NameList is the type names some text spells: each name once, in the order first added.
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

func (names *NameList) Spell(name TypeName) string {
	names.Add(name)
	return name.text()
}

func (names *NameList) All() []TypeName {
	return names.found
}
