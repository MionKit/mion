package typefunctions

import (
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
// `deserialize`, register builds one from `new cls()` plus the class's writable declared properties.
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
	var body strings.Builder
	if registration.HasSerialize {
		body.WriteString("let ser_" + typeID + ": (" + serializeFn + ") | undefined = undefined;\n")
	}
	body.WriteString("let des_" + typeID + ": (" + deserializeFn + ") | undefined = undefined;\n")

	handlerParam := "handler?: {deserialize?: " + deserializeFn + "}"
	clsParam := "cls: new () => " + valueType
	if registration.HasDeserialize {
		// deserialize builds the instance, so the class may take constructor arguments.
		clsParam = "_cls: abstract new (...args: never[]) => " + valueType
		handlerParam = "handler: {deserialize: " + deserializeFn + "}"
	}
	if registration.HasSerialize {
		handlerParam = strings.Replace(handlerParam, "{", "{serialize: "+serializeFn+"; ", 1)
	}
	body.WriteString("export function " + ClassRegisterRef(typeID) + "(" + clsParam + ", " + handlerParam + ", _id?: FnTypeEntry | string): void {\n")
	if registration.HasSerialize {
		body.WriteString("  ser_" + typeID + " = handler.serialize;\n")
	}
	if registration.HasDeserialize {
		body.WriteString("  des_" + typeID + " = handler.deserialize;\n")
	} else {
		body.WriteString("  const deserialize = handler?.deserialize;\n")
		body.WriteString("  des_" + typeID + " = deserialize ? deserialize : (data: " + input + "): " + valueType + " => {\n")
		body.WriteString("    const instance = new cls();\n")
		for _, key := range writableClassKeys(node, resolve) {
			safe := reflection.IsSafeName(key)
			body.WriteString("    " + propertyAccessor("instance", key, safe) + " = " + propertyAccessor("data", key, safe) + ";\n")
		}
		body.WriteString("    return instance;\n  };\n")
	}
	body.WriteString("}\n")

	notRegistered := quoteJS("registerClassSerializer(" + className + ") has not run, so its JSON functions cannot build a " + className)
	body.WriteString("export const " + ClassHandlerRef(typeID) + " = {\n")
	if registration.HasSerialize {
		body.WriteString("  ser(v: " + valueType + "): " + wireType + " {\n")
		body.WriteString("    const serialize = ser_" + typeID + ";\n")
		body.WriteString("    if (!serialize) throw new Error(" + notRegistered + ");\n")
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

// writableClassKeys lists the declared data properties `new cls()` gets from the restored data, setter-less accessors left out.
func writableClassKeys(node *reflection.RunType, resolve func(id string) *reflection.RunType) []string {
	ctx := &EmitContext{walker: &Walker{derefFn: func(rt *reflection.RunType) *reflection.RunType {
		if rt == nil || rt.Kind != reflection.KindRef {
			return rt
		}
		return resolve(rt.ID)
	}}}
	names, _ := collectObjectChildNames(node, ctx)
	for _, child := range objectMembers(node) {
		if member := ctx.ResolveRef(child); hasNoSetter(member) {
			names = removeString(names, member.Name)
		}
	}
	return dedupSortStrings(names)
}

func removeString(names []string, name string) []string {
	out := names[:0]
	for _, candidate := range names {
		if candidate != name {
			out = append(out, candidate)
		}
	}
	return out
}
