package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typeText is a type as typed output spells it, "" for none.
func typeText(of *codenode.TSType) string {
	return strings.TrimPrefix(printsOf(codenode.Annotation(of, false)).ts, ": ")
}

func fnTypeText(tag string, refs typeRefs, typedInput bool) string {
	sig, ok := signatureForVariant(tag, typedInput)
	if !ok {
		return ""
	}
	return typeText(sig.fnType(refs))
}

func lookupTypeText(key string) string {
	sig, ok := lookupSignature(key)
	if !ok {
		return ""
	}
	return typeText(sig.fnType(refsOf(KeyTypeID(key))))
}

// signatureText is every type text a family writes for its root, less a factory or lookup text that repeats another.
func signatureText(tag, key string, typedInput bool) string {
	refs := refsOf("abc1234")
	parts := []string{fnTypeText(tag, refs, typedInput)}
	sig, _ := signatureForVariant(tag, typedInput)
	var args []string
	for _, argType := range sig.innerArgs {
		args = append(args, printsOf(codenode.Annotation(refs.typeOf(argType), sig.optionalArgs)).ts)
	}
	types := closureTypes(true, tag, refs, typedInput)
	if factoryType := ": " + typeText(types.Utl) + ": " + typeText(types.Result); factoryType != ": RTUtils: "+parts[0] {
		parts = append(parts, "factory"+factoryType)
	}
	parts = append(parts, "takes "+strings.Join(args, ", "), "returns "+typeText(refs.typeOf(sig.innerResult())))
	if types.ReturnCast != nil {
		cast := printsOf(codenode.Cast(textNode("inner"), types.ReturnCast, codenode.ThroughUnknown)).ts
		parts = append(parts, "cast"+strings.TrimPrefix(cast, "inner"))
	}
	lookupSig, _ := lookupSignature(key)
	lookup, neverWire := lookupTypeText(key), typeText(lookupSig.neverWire().fnType(refs))
	if lookup != parts[0] {
		parts = append(parts, "lookup "+lookup)
	}
	if neverWire != lookup {
		parts = append(parts, "never wire "+neverWire)
	}
	return strings.Join(parts, " | ")
}

// A type name written as a plain word gets no import.
func TestSignatureRows_SpellNamesAsNames(t *testing.T) {
	seen := map[codenode.TypeName]bool{}
	for tag := range familySignatures {
		for _, typedInput := range []bool{false, true} {
			sig, _ := signatureForVariant(tag, typedInput)
			types := closureTypes(true, tag, refsOf("ab"), typedInput)
			rows := []*codenode.TSType{types.Utl, types.Result, types.ReturnCast}
			for _, argType := range sig.innerArgs {
				rows = append(rows, refsOf("ab").typeOf(argType))
			}
			for _, row := range rows {
				if row == nil {
					continue
				}
				annotation := codenode.Annotation(row, false)
				nodes, _ := walkTree(annotation)
				checkTypeNames(nodes, func(_ *codenode.Node, problem string) { t.Errorf("%s: %s", tag, problem) })
				_, named := codenode.PrintAs(annotation, codenode.TS)
				for _, name := range named {
					seen[name] = true
				}
			}
		}
	}
	for _, name := range []codenode.TypeName{codenode.RTUtils, codenode.RTValidationError, codenode.RTValidationErrorPathSegment, codenode.JsonSchemaDoc} {
		if !seen[name] {
			t.Errorf("no row names %s", name.ID)
		}
	}
}

var rowTexts = map[rowType]string{
	rowAny: "any", rowAnyList: "any[]", rowUnknown: "unknown", rowNever: "never", rowUndefined: "undefined", rowString: "string",
	rowBoolean: "boolean", rowStringOrUndefined: "string | undefined", rowStringOrNull: "string | null", rowSchemaDoc: "JsonSchemaDoc",
	rowErrorPath: "RTValidationErrorPathSegment[]", rowErrorList: "RTValidationError[]",
	rowValue: "T_ab", rowIsValue: "v is T_ab", rowWire: "W_ab", rowCompact: "C_ab",
	rowInput: "T_ab", rowEncodedWire: "W_ab", rowEncodedCompact: "C_ab",
}

func TestTypeOf_KnowsEveryRow(t *testing.T) {
	placeholders := typeRefs{id: "ab", input: typeNull, wire: typeNumber, compact: typeBoolean}
	encoder := map[rowType]*codenode.TSType{rowInput: typeNull, rowEncodedWire: typeNumber, rowEncodedCompact: typeBoolean}
	for slot := noSlot + 1; slot < slotCount; slot++ {
		if rowTexts[rowType{slot: slot}] == "" {
			t.Errorf("slot %d has no row", slot)
		}
	}
	for row, text := range rowTexts {
		if got := typeText(refsOf("ab").typeOf(row)); got != text {
			t.Errorf("the row %q is %q", text, got)
		}
		got := typeText(placeholders.typeOf(row))
		if want, ok := encoder[row]; ok && got != typeText(want) || !ok && got != text {
			t.Errorf("the row %q under a batch placeholder is %q", text, got)
		}
	}
	if refsOf("ab").typeOf(noRow) != nil {
		t.Error("no row is a type")
	}
}

func TestSignatureText_EveryFamily(t *testing.T) {
	texts := map[string]string{}
	for _, variant := range operations.AllFnVariants() {
		key := variant.FnHash + "_abc1234"
		tag, _, typedInput := keyFamily(key)
		if tag == "" {
			continue
		}
		name := tag
		if typedInput {
			name += "|I"
		}
		texts[name] = signatureText(tag, key, typedInput)
	}
	names := make([]string, 0, len(texts))
	for name := range texts {
		names = append(names, name)
	}
	slices.Sort(names)
	var got strings.Builder
	for _, name := range names {
		got.WriteString(name + " | " + texts[name] + "\n")
	}
	if got.String() != signatureTexts {
		t.Errorf("signature texts moved, got:\n%s", got.String())
	}
}

// A fixedTuples root tuple with a batch placeholder changes the encoders' types alone.
func TestSignatureText_PlaceholderTuple(t *testing.T) {
	pos0, pos1, pos2 := 0, 1, 2
	refTable := map[string]*reflection.RunType{"str": {ID: "str", Kind: reflection.KindString}, "nul": {ID: "nul", Kind: reflection.KindNull}}
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("nul")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("str"), Optional: true},
		{Kind: reflection.KindTupleMember, Position: &pos2, Child: makeRef("str"), Flags: []string{"rest"}},
	}}
	nullable := &reflection.RunType{ID: "nbl", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("nul"), Optional: true},
		{Kind: reflection.KindTupleMember, Position: &pos2, Child: makeRef("nul"), Flags: []string{"rest"}},
	}}
	refTable["tup"], refTable["nbl"] = tuple, nullable
	refsFor := func(rt *reflection.RunType) typeRefs {
		return placeholderRefs(rt, &EmitContext{walker: &Walker{FixedTuples: true, RefTable: refTable}})
	}
	refs := refsFor(tuple)
	const input = "[T_tup[0], (null | T_tup[1])?, ...(null | T_tup[2])[]]"
	for tag, want := range map[string]string{
		"pjs":  "(v: " + input + ") => [W_tup[0], null | W_tup[1], (null | W_tup[2][number])[]]",
		"cj":   "(v: " + input + ") => [C_tup[0], null | C_tup[1], (null | C_tup[2][number])[]]",
		"pj":   "(v: " + input + ") => unknown",
		"jeCL": "(v: " + input + ") => string | undefined",
		"jeMU": "(v: " + input + ") => string | undefined",
		"ruk":  "(v: T_tup) => T_tup",
		"rjs":  "(v: unknown) => T_tup",
	} {
		if got := fnTypeText(tag, refs, false); got != want {
			t.Errorf("%s = %q, want %q", tag, got, want)
		}
	}
	if got := fnTypeText("pjs", refsFor(nullable), false); got != "(v: [null | T_nbl[0], (T_nbl[1])?, ...(T_nbl[2])[]]) => [null | W_nbl[0], W_nbl[1], W_nbl[2]]" {
		t.Errorf("slots that take null already = %q", got)
	}
}

const signatureTexts = `cj | (v: T_abc1234) => C_abc1234 | takes : T_abc1234 | returns C_abc1234
cjr | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
cjr|I | (v: C_abc1234) => T_abc1234 | takes : C_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
csr | (v: T_abc1234) => string | null | takes : T_abc1234 | returns string | null
fmt | (v: T_abc1234) => T_abc1234 | takes : T_abc1234 | returns T_abc1234
jdCL | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jdCO | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jdMU | (s: string) => T_abc1234 | takes : string | returns any | cast as unknown as (s: string) => T_abc1234 | lookup (v: any, ...rest: any[]) => T_abc1234
jeCL | (v: T_abc1234) => string | undefined | takes : T_abc1234 | returns string | undefined
jeCO | (v: T_abc1234) => string | undefined | takes : T_abc1234 | returns string | undefined
jeMU | (v: T_abc1234) => string | undefined | takes : any | returns any | cast as unknown as (v: T_abc1234) => string | undefined | lookup (v: any, ...rest: any[]) => string | undefined
jpCL | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jpCLS | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jpCLU | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jpCO | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jpCOU | (s: string) => T_abc1234 | takes : string | returns T_abc1234
jpMU | (s: string) => T_abc1234 | takes : string | returns any | cast as unknown as (s: string) => T_abc1234 | lookup (v: any, ...rest: any[]) => T_abc1234
jpMUS | (s: string) => T_abc1234 | takes : string | returns any | cast as unknown as (s: string) => T_abc1234 | lookup (v: any, ...rest: any[]) => T_abc1234
jpMUU | (s: string) => T_abc1234 | takes : string | returns any | cast as unknown as (s: string) => T_abc1234 | lookup (v: any, ...rest: any[]) => T_abc1234
jsc | () => JsonSchemaDoc | takes ?: undefined | returns any | cast as unknown as () => JsonSchemaDoc
pj | (v: T_abc1234) => unknown | takes : any | returns unknown | lookup (v: any, ...rest: any[]) => unknown
pjs | (v: T_abc1234) => W_abc1234 | takes : T_abc1234 | returns W_abc1234
prc | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prck | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prck|I | (v: C_abc1234) => T_abc1234 | takes : C_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
prc|I | (v: C_abc1234) => T_abc1234 | takes : C_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
prm | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prmk | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prmt | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prs | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prst | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
prst|I | (v: W_abc1234) => T_abc1234 | takes : W_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
prs|I | (v: W_abc1234) => T_abc1234 | takes : W_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
pruk | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
pruk|I | (v: W_abc1234) => T_abc1234 | takes : W_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
rj | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
rjs | (v: unknown) => T_abc1234 | takes : any | returns any | cast as unknown as (v: unknown) => T_abc1234
rjs|I | (v: W_abc1234) => T_abc1234 | takes : W_abc1234 | returns T_abc1234 | never wire (v: unknown) => T_abc1234
ruk | (v: T_abc1234) => T_abc1234 | takes : T_abc1234 | returns T_abc1234
rukr | (v: T_abc1234) => T_abc1234 | takes : T_abc1234 | returns T_abc1234
ruks | (v: T_abc1234) => T_abc1234 | takes : T_abc1234 | returns T_abc1234
val | (v: unknown) => v is T_abc1234 | takes : any | returns v is T_abc1234
val|I | (v: T_abc1234) => boolean | takes : T_abc1234 | returns boolean
verr | (v: unknown, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : any, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: unknown, ...rest: any[]) => RTValidationError[]
verr|I | (v: T_abc1234, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : T_abc1234, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: T_abc1234, ...rest: any[]) => RTValidationError[]
vest | (v: unknown, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : any, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: unknown, ...rest: any[]) => RTValidationError[]
vest|I | (v: T_abc1234, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : T_abc1234, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: T_abc1234, ...rest: any[]) => RTValidationError[]
veuk | (v: unknown, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : any, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: unknown, ...rest: any[]) => RTValidationError[]
veuk|I | (v: T_abc1234, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[] | takes : T_abc1234, : RTValidationErrorPathSegment[], : RTValidationError[] | returns RTValidationError[] | lookup (v: T_abc1234, ...rest: any[]) => RTValidationError[]
vst | (v: unknown) => v is T_abc1234 | takes : any | returns v is T_abc1234
vst|I | (v: T_abc1234) => boolean | takes : T_abc1234 | returns boolean
vuk | (v: unknown) => v is T_abc1234 | takes : any | returns v is T_abc1234
vuk|I | (v: T_abc1234) => boolean | takes : T_abc1234 | returns boolean
`
