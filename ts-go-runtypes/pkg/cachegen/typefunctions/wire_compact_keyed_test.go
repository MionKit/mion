package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestWireCompactKeyed: compact keys an object only when a maybe-missing or undefined slot has no free absent marker.
func TestWireCompactKeyed(t *testing.T) {
	refTable := map[string]*reflection.RunType{
		"str":          {ID: "str", Kind: reflection.KindString},
		"num":          {ID: "num", Kind: reflection.KindNumber},
		"unk":          {ID: "unk", Kind: reflection.KindUnknown},
		"any":          {ID: "any", Kind: reflection.KindAny},
		"nbb":          {ID: "nbb", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("num"), makeRef("nul"), makeRef("bool")}},
		"nul":          {ID: "nul", Kind: reflection.KindNull},
		"bool":         {ID: "bool", Kind: reflection.KindBoolean},
		"user":         {ID: "user", Kind: reflection.KindClass, TypeName: "User"},
		"nonPrimitive": {ID: "nonPrimitive", Kind: reflection.KindObject},
	}
	prop := func(name, child string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindProperty, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(child)}
	}
	rows := map[string]struct {
		props []*reflection.RunType
		keyed bool
	}{
		"optional unknown":               {[]*reflection.RunType{prop("a", "unk", true), prop("b", "num", false)}, true},
		"optional any":                   {[]*reflection.RunType{prop("a", "any", true)}, true},
		"optional number, null, boolean": {[]*reflection.RunType{prop("a", "nbb", true)}, true},
		"required unknown":               {[]*reflection.RunType{prop("a", "unk", false), prop("b", "num", false)}, true},
		"required any":                   {[]*reflection.RunType{prop("a", "any", false)}, true},
		"required number":                {[]*reflection.RunType{prop("a", "num", false)}, false},
		"required inherited name":        {[]*reflection.RunType{prop("toString", "nbb", false)}, false},
		"optional inherited name":        {[]*reflection.RunType{prop("toString", "nbb", true)}, true},
		"optional user class":            {[]*reflection.RunType{prop("a", "user", true)}, false},
		"optional object":                {[]*reflection.RunType{prop("a", "nonPrimitive", true)}, false},
		"optional string":                {[]*reflection.RunType{prop("a", "str", true), prop("b", "num", true)}, false},
	}
	for name, row := range rows {
		ctx := &EmitContext{walker: &Walker{RefTable: refTable}}
		object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: row.props}
		if got := wireCompactKeyed(object, ctx); got != row.keyed {
			t.Errorf("%s: wireCompactKeyed = %v, want %v", name, got, row.keyed)
		}
	}
}
