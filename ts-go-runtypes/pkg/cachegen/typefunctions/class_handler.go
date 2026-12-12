package typefunctions

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ClassHandlerModuleBody renders the `h/<id>` module of a class registered under scriptc. The registration call is
// rewritten to its register function, which keeps the handler in typed module slots; the codecs call `__rtcs_<id>`.
// No runtime registry is involved: a value never crosses an untyped store, so scriptc keeps everything static.
//
//	export function __rtcsReg_<id>(cls, handler?, _id?): void  // the rewritten registerClassSerializer call
//	export const __rtcs_<id> = {ser(v: T): W, des(data): T}     // what the codecs call
//
// `des` takes the restored data `D_<id>`, or the raw wire `W_<id>` when the handler declares `serialize`. Without a
// `deserialize`, register builds one from `new cls()` plus the class's writable declared properties, unless the
// class cannot be rebuilt that way: then `des` throws, naming why.
func ClassHandlerModuleBody(node *reflection.RunType, resolve func(id string) *reflection.RunType, registration ClassRegistration) string {
	typeID := node.ID
	valueType, wireType := TypeRef(typeID), WireTypeRef(typeID)
	input := ClassDataRef(typeID)
	if registration.HasSerialize {
		input = wireType
	}
	serializeFn := "(v: " + valueType + ") => " + wireType
	deserializeFn := "(data: " + input + ") => " + valueType
	className := userClassName(node)
	if className == "" {
		className = typeID
	}
	keys, rebuildProblem := classRebuildKeys(node, resolve)
	if registration.HasSerialize {
		rebuildProblem = "its serialize writes a custom wire that only a deserialize can read back"
	}
	var body strings.Builder
	if registration.HasSerialize {
		body.WriteString("let ser_" + typeID + ": (" + serializeFn + ") | undefined = undefined;\n")
	}
	body.WriteString("let des_" + typeID + ": (" + deserializeFn + ") | undefined = undefined;\n")

	clsParam := "_cls: abstract new (...args: never[]) => " + valueType
	if !registration.HasDeserialize && rebuildProblem == "" {
		clsParam = "cls: new () => " + valueType
	}
	var handlerFields []string
	if registration.HasSerialize {
		serializeField := "serialize: "
		if registration.SerializeOptional {
			serializeField = "serialize?: "
		}
		handlerFields = append(handlerFields, serializeField+serializeFn)
	}
	if registration.HasDeserialize {
		handlerFields = append(handlerFields, "deserialize: "+deserializeFn)
	} else {
		handlerFields = append(handlerFields, "deserialize?: "+deserializeFn)
	}
	handlerParam := "handler: {" + strings.Join(handlerFields, "; ") + "}"
	if !registration.HasSerialize && !registration.HasDeserialize {
		handlerParam = "handler?: {" + strings.Join(handlerFields, "; ") + "}"
	}
	body.WriteString("export function " + ClassRegisterRef(typeID) + "(" + clsParam + ", " + handlerParam + ", _id?: FnTypeEntry | string): void {\n")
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
		body.WriteString("  des_" + typeID + " = deserialize ? deserialize : (data: " + input + "): " + valueType + " => {\n")
		body.WriteString("    const instance = new cls();\n")
		for _, key := range keys {
			safe := reflection.IsSafeName(key)
			// Like the runtime rebuild: an absent value keeps the class's own default.
			body.WriteString("    if (" + propertyAccessor("data", key, safe) + " !== undefined) " + propertyAccessor("instance", key, safe) + " = " + propertyAccessor("data", key, safe) + ";\n")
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
		body.WriteString("  ser(v: " + valueType + "): " + wireType + " {\n")
		body.WriteString("    const serialize = ser_" + typeID + ";\n")
		body.WriteString("    if (!serialize) throw new Error(" + noSerialize + ");\n")
		body.WriteString("    return serialize(v);\n  },\n")
	}
	body.WriteString("  des(data: " + input + "): " + valueType + " {\n")
	body.WriteString("    const deserialize = des_" + typeID + ";\n")
	body.WriteString("    if (!deserialize) throw new Error(" + notRegistered + ");\n")
	body.WriteString("    return deserialize(data);\n  },\n};\n")
	return body.String()
}

// ClassRegisterRef names the typed register function a registration call is rewritten to.
func ClassRegisterRef(typeID string) string {
	return constants.ClassRegisterRefPrefix + typeID
}

// classRebuildKeys lists the declared data properties `new cls()` gets from the restored data, setter-less accessors
// left out. problem is set when typed code cannot write one of them (readonly or not public).
func classRebuildKeys(node *reflection.RunType, resolve func(id string) *reflection.RunType) (keys []string, problem string) {
	ctx := &EmitContext{walker: &Walker{derefFn: func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		return resolve(rt.ID)
	}}}
	names, _ := collectObjectChildNames(node, ctx)
	keys = writableKeyNames(node, ctx, dedupSortStrings(names))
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
