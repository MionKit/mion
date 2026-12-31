package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ClassHandlerModuleBody renders a scriptc-registered class's `h/<id>` module, the rewritten registration's target.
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
	hasDefault := !registration.HasDeserialize && rebuildProblem == ""
	handlerIsOptional := !registration.HasSerialize && !registration.HasDeserialize

	cls, handler, id := codenode.Argument("cls"), codenode.Argument("handler"), codenode.Argument("id")
	slot := func(name string, of *codenode.TSType) *codenode.Declaration {
		return codenode.Let(name+typeID, codenode.Text("undefined")).Typed(codenode.UnionType(of.Parens(), typeUndefined))
	}
	access := "."
	if handlerIsOptional {
		access = "?."
	}
	var ser *codenode.Declaration
	des := slot("des_", deserializeFn)
	var handlerType []codenode.TSItem
	var module, register codenode.Builder
	register.Text("\n")
	if registration.HasSerialize {
		ser = slot("ser_", serializeFn)
		module.Add(ser.Node(), ";\n")
		register.Add("  ", ser.Reference(), " = ", handler, access+"serialize;\n")
		handlerType = append(handlerType, codenode.TSItem{Name: "serialize", Type: serializeFn, Optional: registration.SerializeOptional})
	}
	module.Add(des.Node(), ";\n")
	handlerType = append(handlerType, codenode.TSItem{Name: "deserialize", Type: deserializeFn, Optional: !registration.HasDeserialize})

	clsType := codenode.AbstractConstructorType(valueType, codenode.TSItem{Name: "args", Type: typeNever.Array(), Rest: true})
	if hasDefault {
		clsType = codenode.ConstructorType(valueType)
		deserialize := codenode.Const("deserialize", codenode.Code(handler, access+"deserialize"))
		register.Add("  ", deserialize.Node(), ";\n")
		register.Add("  ", des.Reference(), " = ", deserialize.Reference(), " ? ", deserialize.Reference(), " : ",
			classRebuild(cls, keys, className, input, valueType), ";\n")
	} else {
		register.Add("  ", des.Reference(), " = ", handler, access+"deserialize;\n")
	}
	registered := slot("cls_", clsType)
	module.Add(registered.Node(), ";\n")
	register.Add("  ", registered.Reference(), " = ", cls, ";\n")
	module.Add("export ", codenode.Function(codenode.FunctionCode{
		Name: codenode.FunctionName(ClassRegisterRef(typeID)),
		Params: []codenode.Param{
			{Local: cls, Type: clsType},
			{Local: handler, Type: codenode.ObjectType(handlerType...), Optional: handlerIsOptional},
			{Local: id, Type: typeUnknown, Optional: true},
		},
		Result: typeVoid,
		Body:   register.Done(),
	}), "\n")

	module.Add("export ", classCheck(typeID, registered), "\n")

	notRegistered := "registerClassSerializer(" + className + ") has not run, so its JSON functions cannot build a " + className
	if rebuildProblem != "" && !registration.HasDeserialize {
		notRegistered = "registerClassSerializer(" + className + ") has no deserialize, and under target scriptc a " + className + " cannot be rebuilt without one: " + rebuildProblem
	}
	noSerialize := notRegistered
	if registration.SerializeOptional {
		noSerialize = "registerClassSerializer(" + className + ") ran without the serialize its handler type declares; under target scriptc pass one or drop it from the type"
	}
	module.Text("export const " + ClassHandlerRef(typeID) + " = {\n")
	if registration.HasSerialize {
		module.Add("  ", classHandlerMethod("ser", "serialize", ser, codenode.Param{Local: codenode.Argument("v"), Type: valueType}, wireType, noSerialize), ",\n")
	}
	module.Add("  ", classHandlerMethod("des", "deserialize", des, codenode.Param{Local: codenode.Argument("data"), Type: input}, valueType, notRegistered), ",\n};\n")
	return codenode.PrintAs(module.Done(), codenode.TS)
}

// classCheck is the exact-class test Node's encoders make, apart from the handler: a method costs strict findings unused.
// Its result is no type guard: scriptc aborts on a subclass instance narrowed to the class.
func classCheck(typeID string, registered *codenode.Declaration) *codenode.Node {
	value, cls := codenode.Argument("v"), registered.Reference()
	return codenode.Function(codenode.FunctionCode{
		Name:   codenode.FunctionName(constants.ClassCheckRefPrefix + typeID),
		Params: []codenode.Param{{Local: value, Type: typeUnknown}},
		Result: codenode.WordType("boolean"),
		Body:   codenode.Code("return ", cls, "!==undefined&&typeof ", value, "==='object'&&", value, "!==null&&", value, ".constructor===", cls, ";"),
	})
}

func classHandlerMethod(name, local string, slot *codenode.Declaration, param codenode.Param, result *codenode.TSType, missing string) *codenode.Node {
	handler := codenode.Const(local, slot.Reference())
	return codenode.Function(codenode.FunctionCode{
		Form:   codenode.MethodForm,
		Name:   codenode.FunctionName(name),
		Params: []codenode.Param{param},
		Result: result,
		Body: codenode.Code("\n    ", handler.Node(), ";\n    if (!", handler.Reference(), ") throw new Error("+quoteJS(missing)+");\n    return ",
			handler.Reference(), "(", param.Local, ");\n  "),
	})
}

// classRebuild is the deserialize of a class registered without one.
func classRebuild(cls *codenode.Accessor, keys []string, className string, input, valueType *codenode.TSType) *codenode.Node {
	data, instance := codenode.Argument("data"), codenode.Element("instance", nil)
	// Mirrors the runtime registry's newClassInstance error.
	failed := "[data-class-constructor-failed] Cannot reconstruct class \"" + className + "\": the automatic `new " + className + "()` failed, " +
		"so its constructor needs arguments. Register a `deserialize` handler: " +
		"registerClassSerializer(" + className + ", {deserialize: (data) => new " + className + "(/* … */)}). The original error is the cause."
	var body codenode.Builder
	body.Add("\n    let ", instance, codenode.Annotation(valueType, false), ";\n")
	body.Add("    try {\n      ", instance, " = new ", cls, "();\n    } catch (err) {\n")
	body.Text("      throw new Error(" + quoteJS(failed) + ", {cause: err});\n    }\n")
	for _, key := range keys {
		safe := reflection.IsSafeName(key)
		// Like the runtime rebuild: an absent value keeps the class's own default.
		value := data.Member(key, safe)
		body.Add("    if (", ownValueTest(key, data, value), ") ", instance.Member(key, safe), " = ", value, ";\n")
	}
	body.Add("    return ", instance, ";\n  ")
	return codenode.Function(codenode.FunctionCode{
		Form:   codenode.ArrowForm,
		Params: []codenode.Param{{Local: data, Type: input}},
		Result: valueType,
		Body:   body.Done(),
	})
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
		if isUnwritable(member) {
			return keys, "its property " + member.Name + " is readonly or not public, so typed code cannot set it"
		}
	}
	return keys, ""
}

// isUnwritable: typed code cannot set the property.
func isUnwritable(member *reflection.RunType) bool {
	return member.Readonly || isHiddenMember(member)
}

func isHiddenMember(member *reflection.RunType) bool {
	return member.Visibility != nil && *member.Visibility != reflection.VisibilityPublic
}
