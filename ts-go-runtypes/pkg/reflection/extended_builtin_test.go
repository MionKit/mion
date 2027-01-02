package reflection

import "testing"

func TestBuiltinName_EveryKindHasARow(t *testing.T) {
	class := &ClassRef{Builtin: "Date"}
	rows := map[ReflectionKind]string{
		KindArray: "Array", KindTuple: "Array", KindPromise: "Promise", KindClass: "Date", KindObjectLiteral: "Date", KindRegexp: "Date",
	}
	for kind := KindNever; kind < NumKinds; kind++ {
		if got := BuiltinName(&RunType{Kind: kind, ClassRef: class}); got != rows[kind] {
			t.Errorf("kind %d: %q, want %q", kind, got, rows[kind])
		}
	}
	if got := BuiltinName(&RunType{Kind: KindArray, Readonly: true}); got != "ReadonlyArray" {
		t.Errorf("readonly list: %q", got)
	}
	if got := BuiltinName(&RunType{Kind: KindClass, SubKind: SubKindNonSerializable, ClassRef: class}); got != "" {
		t.Errorf("not data: %q", got)
	}
}

// A copy of a self-referencing class can name its own id as its base.
func TestExtendedBuiltin_EndsOnABaseWithTheSameID(t *testing.T) {
	class := &RunType{Kind: KindClass, ID: "a", ExtendsArguments: []*RunType{{Kind: KindClass, ID: "a"}}}
	if got := ExtendedBuiltin(class, func(*RunType) *RunType { return class }); got != "" {
		t.Errorf("want none, got %q", got)
	}
}
