package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/core"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type classHandlerRow struct {
	name         string
	registration ClassRegistration
	properties   []string
	want         string
}

var classHandlerRefs = refTableOf(
	&reflection.RunType{ID: "x", Kind: reflection.KindProperty, Name: "x", IsSafeName: true},
	&reflection.RunType{ID: "quoted", Kind: reflection.KindProperty, Name: "a-b"},
	&reflection.RunType{ID: "inherited", Kind: reflection.KindProperty, Name: "toString", IsSafeName: true, Optional: true},
	&reflection.RunType{ID: "readonly", Kind: reflection.KindProperty, Name: "id", IsSafeName: true, Readonly: true},
)

func classHandlerModule(row classHandlerRow) (string, []codenode.TypeName) {
	node := &reflection.RunType{ID: "point", Kind: reflection.KindClass, TypeName: "Point"}
	for _, property := range row.properties {
		node.Children = append(node.Children, makeRef(property))
	}
	return ClassHandlerModuleBody(node, func(id string) *reflection.RunType { return classHandlerRefs[id] }, row.registration)
}

func TestClassHandlerModule_Text(t *testing.T) {
	for _, row := range classHandlerRows {
		got, names := classHandlerModule(row)
		if got != row.want {
			t.Errorf("%s: got\n%s\nwant\n%s", row.name, got, row.want)
		}
		module := parsePrint(got, core.ScriptKindTS)
		if len(module.Diagnostics()) > 0 {
			t.Errorf("%s: does not parse", row.name)
		}
		checkBindings(module, func(problem string) {
			// The methods of the exported object say its type.
			if problem != "the variable __rtcs_point has no type" {
				t.Errorf("%s: %s", row.name, problem)
			}
		})
		wantNames := []codenode.TypeName{{Module: codenode.ClassData, ID: "point"}, {Module: codenode.ValueType, ID: "point"}}
		if row.registration.HasSerialize {
			wantNames = []codenode.TypeName{{Module: codenode.ValueType, ID: "point"}, {Module: codenode.WireType, ID: "point"}}
		}
		if !slices.Equal(names, wantNames) {
			t.Errorf("%s: lists %v, want %v", row.name, names, wantNames)
		}
	}
}

func TestClassHandlerModule_InheritedNameReadsOwnKey(t *testing.T) {
	got, _ := classHandlerModule(classHandlerRow{properties: []string{"inherited"}})
	want := "if (Object.prototype.propertyIsEnumerable.call(data,'toString')&&data.toString!==undefined) instance.toString = data.toString;"
	if !strings.Contains(got, want) {
		t.Errorf("want %q in:\n%s", want, got)
	}
}

var classHandlerRows = []classHandlerRow{
	{name: "serialize and deserialize", registration: ClassRegistration{HasSerialize: true, HasDeserialize: true}, properties: []string{"x"}, want: `let ser_point:((v:T_point)=>W_point)|undefined=undefined;
let des_point:((data:W_point)=>T_point)|undefined=undefined;
let cls_point:(abstract new(...args:never[])=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:abstract new(...args:never[])=>T_point,handler:{serialize:(v:T_point)=>W_point;deserialize:(data:W_point)=>T_point},_id?:unknown):void{
  ser_point = handler.serialize;
  des_point = handler.deserialize;
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  ser(v:T_point):W_point{
    const serialize=ser_point;
    if (!serialize) throw new Error('registerClassSerializer(Point) has not run, so its JSON functions cannot build a Point');
    return serialize(v);
  },
  des(data:W_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has not run, so its JSON functions cannot build a Point');
    return deserialize(data);
  },
};
`},
	{name: "optional serialize", registration: ClassRegistration{HasSerialize: true, SerializeOptional: true}, properties: []string{"x"}, want: `let ser_point:((v:T_point)=>W_point)|undefined=undefined;
let des_point:((data:W_point)=>T_point)|undefined=undefined;
let cls_point:(abstract new(...args:never[])=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:abstract new(...args:never[])=>T_point,handler:{serialize?:(v:T_point)=>W_point;deserialize?:(data:W_point)=>T_point},_id?:unknown):void{
  ser_point = handler.serialize;
  des_point = handler.deserialize;
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  ser(v:T_point):W_point{
    const serialize=ser_point;
    if (!serialize) throw new Error('registerClassSerializer(Point) ran without the serialize its handler type declares; under target scriptc pass one or drop it from the type');
    return serialize(v);
  },
  des(data:W_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has no deserialize, and under target scriptc a Point cannot be rebuilt without one: its serialize writes a custom wire that only a deserialize can read back');
    return deserialize(data);
  },
};
`},
	{name: "serialize alone", registration: ClassRegistration{HasSerialize: true}, properties: []string{"x"}, want: `let ser_point:((v:T_point)=>W_point)|undefined=undefined;
let des_point:((data:W_point)=>T_point)|undefined=undefined;
let cls_point:(abstract new(...args:never[])=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:abstract new(...args:never[])=>T_point,handler:{serialize:(v:T_point)=>W_point;deserialize?:(data:W_point)=>T_point},_id?:unknown):void{
  ser_point = handler.serialize;
  des_point = handler.deserialize;
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  ser(v:T_point):W_point{
    const serialize=ser_point;
    if (!serialize) throw new Error('registerClassSerializer(Point) has no deserialize, and under target scriptc a Point cannot be rebuilt without one: its serialize writes a custom wire that only a deserialize can read back');
    return serialize(v);
  },
  des(data:W_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has no deserialize, and under target scriptc a Point cannot be rebuilt without one: its serialize writes a custom wire that only a deserialize can read back');
    return deserialize(data);
  },
};
`},
	{name: "deserialize only", registration: ClassRegistration{HasDeserialize: true}, properties: []string{"x"}, want: `let des_point:((data:D_point)=>T_point)|undefined=undefined;
let cls_point:(abstract new(...args:never[])=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:abstract new(...args:never[])=>T_point,handler:{deserialize:(data:D_point)=>T_point},_id?:unknown):void{
  des_point = handler.deserialize;
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  des(data:D_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has not run, so its JSON functions cannot build a Point');
    return deserialize(data);
  },
};
`},
	{name: "no handler", properties: []string{"x", "quoted"}, want: `let des_point:((data:D_point)=>T_point)|undefined=undefined;
let cls_point:(new()=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:new()=>T_point,handler?:{deserialize?:(data:D_point)=>T_point},_id?:unknown):void{
  const deserialize=handler?.deserialize;
  des_point = deserialize ? deserialize : (data:D_point):T_point=>{
    let instance:T_point;
    try {
      instance = new cls();
    } catch (err) {
      throw new Error('[data-class-constructor-failed] Cannot reconstruct class "Point": the automatic ` + "`" + `new Point()` + "`" + ` failed, so its constructor needs arguments. Register a ` + "`" + `deserialize` + "`" + ` handler: registerClassSerializer(Point, {deserialize: (data) => new Point(/* … */)}). The original error is the cause.', {cause: err});
    }
    if (data['a-b']!==undefined) instance['a-b'] = data['a-b'];
    if (data.x!==undefined) instance.x = data.x;
    return instance;
  };
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  des(data:D_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has not run, so its JSON functions cannot build a Point');
    return deserialize(data);
  },
};
`},
	{name: "no handler, not rebuildable", properties: []string{"x", "readonly"}, want: `let des_point:((data:D_point)=>T_point)|undefined=undefined;
let cls_point:(abstract new(...args:never[])=>T_point)|undefined=undefined;
export function __rtcsReg_point(cls:abstract new(...args:never[])=>T_point,handler?:{deserialize?:(data:D_point)=>T_point},_id?:unknown):void{
  des_point = handler?.deserialize;
  cls_point = cls;
}
export function __rtcsIs_point(v:unknown):boolean{return cls_point!==undefined&&typeof v==='object'&&v!==null&&v.constructor===cls_point}
export const __rtcs_point = {
  des(data:D_point):T_point{
    const deserialize=des_point;
    if (!deserialize) throw new Error('registerClassSerializer(Point) has no deserialize, and under target scriptc a Point cannot be rebuilt without one: its property id is readonly or not public, so typed code cannot set it');
    return deserialize(data);
  },
};
`},
}
