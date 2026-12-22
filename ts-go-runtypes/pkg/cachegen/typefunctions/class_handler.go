package typefunctions

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ClassHandlerModuleBody renders a scriptc-registered class's `h/<id>` module, the rewritten registration's target.
// It also returns the type names the module writes.
// Handlers live in typed module slots, never an untyped registry, so scriptc keeps every call static.
func ClassHandlerModuleBody(node *reflection.RunType, resolve func(id string) *reflection.RunType, registration ClassRegistration) (string, []codenode.TypeName) {
	typeID := node.ID
	valueType := codenode.NameType(valueName(typeID))
	wireType := codenode.NameType(codenode.TypeName{Module: codenode.WireType, ID: typeID})
	input := wireType
	if !registration.HasSerialize {
		input = codenode.NameType(codenode.TypeName{Module: codenode.ClassData, ID: typeID})
	}
	serializeFn := codenode.FunctionType(wireType, codenode.TSItem{Name: "v", Type: valueType})
	deserializeFn := codenode.FunctionType(valueType, codenode.TSItem{Name: "data", Type: input})
	className := userClassName(node)
	if className == "" {
		className = typeID
	}
	keys, rebuildProblem := classRebuildKeys(node, resolve)
	if registration.HasSerialize {
		rebuildProblem = "its serialize writes a custom wire that only a deserialize can read back"
	}
	var body strings.Builder
	var names codenode.NameList
	// typed is name with its type, `name: T`.
	typed := func(name string, of *codenode.TSType, optional bool) string {
		annotation, spelled := codenode.PrintAs(codenode.Annotation(of, optional), codenode.TS)
		names.Add(spelled...)
		return name + annotation
	}
	declareSlot := func(name string, handler *codenode.TSType) {
		body.WriteString("let " + typed(name+typeID, codenode.UnionType(handler.Parens(), typeUndefined), false) + " = undefined;\n")
	}
	if registration.HasSerialize {
		declareSlot("ser_", serializeFn)
	}
	declareSlot("des_", deserializeFn)

	cls, clsType := "_cls", codenode.AbstractConstructorType(valueType, codenode.TSItem{Name: "args", Type: typeNever.Array(), Rest: true})
	if !registration.HasDeserialize && rebuildProblem == "" {
		cls, clsType = "cls", codenode.ConstructorType(valueType)
	}
	var handler []codenode.TSItem
	if registration.HasSerialize {
		handler = append(handler, codenode.TSItem{Name: "serialize", Type: serializeFn, Optional: registration.SerializeOptional})
	}
	handler = append(handler, codenode.TSItem{Name: "deserialize", Type: deserializeFn, Optional: !registration.HasDeserialize})
	handlerParam := typed("handler", codenode.ObjectType(handler...), !registration.HasSerialize && !registration.HasDeserialize)
	idParam := typed("_id", codenode.UnionType(codenode.NameType(codenode.FnTypeEntry), typeString), true)
	body.WriteString("export function " + ClassRegisterRef(typeID) + "(" + typed(cls, clsType, false) + ", " + handlerParam + ", " + idParam + ")" + typed("", typeVoid, false) + " {\n")
	if registration.HasSerialize {
		body.WriteString("  ser_" + typeID + " = handler.serialize;\n")
	}
	switch {
	case registration.HasDeserialize:
		body.WriteString("  des_" + typeID + " = handler.deserialize;\n")
	case rebuildProblem != "":
		body.WriteString("  des_" + typeID + " = handler?.deserialize;\n")
	default:
		body.WriteString("  const deserialize = handler?.deserialize;\n")
		body.WriteString("  des_" + typeID + " = deserialize ? deserialize : (" + typed("data", input, false) + ")" + typed("", valueType, false) + " => {\n")
		// The runtime registry's newClassInstance error, with the original error as its cause.
		failed := quoteJS("[data-class-constructor-failed] Cannot reconstruct class \"" + className + "\": the automatic `new " + className + "()` failed, " +
			"so its constructor needs arguments. Register a `deserialize` handler: " +
			"registerClassSerializer(" + className + ", {deserialize: (data) => new " + className + "(/* … */)}). The original error is the cause.")
		body.WriteString("    let " + typed("instance", valueType, false) + ";\n")
		body.WriteString("    try {\n      instance = new cls();\n    } catch (err) {\n")
		body.WriteString("      throw new Error(" + failed + ", {cause: err});\n    }\n")
		for _, key := range keys {
			safe := reflection.IsSafeName(key)
			// Like the runtime rebuild: an absent value keeps the class's own default.
			value, slot := codenode.Argument("data").Member(key, safe).Text(), codenode.Element("instance", nil).Member(key, safe).Text()
			body.WriteString("    if (" + value + " !== undefined) " + slot + " = " + value + ";\n")
		}
		body.WriteString("    return instance;\n  };\n")
	}
	body.WriteString("}\n")

	notRegistered := quoteJS("registerClassSerializer(" + className + ") has not run, so its JSON functions cannot build a " + className)
	if rebuildProblem != "" && !registration.HasDeserialize {
		notRegistered = quoteJS("registerClassSerializer(" + className + ") has no deserialize, and under target scriptc a " + className + " cannot be rebuilt without one: " + rebuildProblem)
	}
	body.WriteString("export const " + ClassHandlerRef(typeID) + " = {\n")
	if registration.HasSerialize {
		noSerialize := notRegistered
		if registration.SerializeOptional {
			noSerialize = quoteJS("registerClassSerializer(" + className + ") ran without the serialize its handler type declares; under target scriptc pass one or drop it from the type")
		}
		body.WriteString("  ser(" + typed("v", valueType, false) + ")" + typed("", wireType, false) + " {\n")
		body.WriteString("    const serialize = ser_" + typeID + ";\n")
		body.WriteString("    if (!serialize) throw new Error(" + noSerialize + ");\n")
		body.WriteString("    return serialize(v);\n  },\n")
	}
	body.WriteString("  des(" + typed("data", input, false) + ")" + typed("", valueType, false) + " {\n")
	body.WriteString("    const deserialize = des_" + typeID + ";\n")
	body.WriteString("    if (!deserialize) throw new Error(" + notRegistered + ");\n")
	body.WriteString("    return deserialize(data);\n  },\n};\n")
	return body.String(), names.All()
}

// ClassRegisterRef names the typed register function a registration call is rewritten to.
func ClassRegisterRef(typeID string) string {
	return constants.ClassRegisterRefPrefix + typeID
}

// classRebuildKeys lists the properties `new cls()` gets from restored data; problem names one typed code cannot write.
func classRebuildKeys(node *reflection.RunType, resolve func(id string) *reflection.RunType) (keys []string, problem string) {
	ctx := &EmitContext{walker: &Walker{derefFn: func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		return resolve(rt.ID)
	}}}
	keys = rebuildKeyNames(node, ctx)
	for _, child := range objectMembers(node) {
		member := ctx.ResolveRef(child)
		if member == nil || !slices.Contains(keys, member.Name) {
			continue
		}
		if member.Readonly || (member.Visibility != nil && *member.Visibility != reflection.VisibilityPublic) {
			return keys, "its property " + member.Name + " is readonly or not public, so typed code cannot set it"
		}
	}
	return keys, ""
}
