package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

func lowerString(id string) *reflection.RunType {
	return formattedString(id, "stringFormat", map[string]any{"transform": map[string]any{"lowercase": true}})
}

func indexSigOf(id string, key, value *reflection.RunType, flags ...string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindIndexSignature, Index: key, Child: value, Flags: flags}
}

// A record writes each value back under its key; declared keys are left to their own member.
func TestFormatTransform_RecordValues(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	lower := lowerString("lw")
	trim := formattedString("tr", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}})
	readonlySig := indexSigOf("ix3", str, lower)
	readonlySig.Readonly = true
	expectTypedBodies(t, []typedBodyRow{
		{"record", objectOf("r1", indexSigOf("ix1", str, lower)), "formatTransform",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){if(typeof v[k0]! ==='string'){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){if(typeof v[k0]==='string'){v[k0]=v[k0].toLowerCase()}}}return v}"},
		// A declared field of another type: the keyed write goes loose (mixed-index-signature-write).
		{"declared keys skipped", objectOf("r2", prop("", "a", false, trim), indexSigOf("ix2", str, lower)), "formatTransform",
			"(v:any):any{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=(v.a as string).trim() as T_tr}for(const k0 in v){if(siblingNamed_ix2.has(k0))continue;if(typeof v[k0]! ==='string'){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.trim()}for(const k0 in v){if(siblingNamed_ix2.has(k0))continue;if(typeof v[k0]==='string'){v[k0]=v[k0].toLowerCase()}}}return v}"},
		{"readonly record", objectOf("r3", readonlySig), "formatTransform",
			"(v:any):any{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){", "{for(const k0 in v){"},
		sameBody("pattern key then catch-all", objectOf("r4", indexSigOf("ix4", str, lower, patternKeyFlag+"^x"), indexSigOf("ix5", str, trim)),
			"formatTransform", "for(const k0 in v){if(re0.test(k0)){"),
		sameBody("number key", objectOf("r5", indexSigOf("ix6", num, lower)), "formatTransform",
			"for(const k0 in v){if(Number.isFinite(+k0)&&String(+k0)===k0){"),
		sameBody("signature with no parent", indexSigOf("ix7", str, lower), "formatTransform", "{for(const k0 in v){"),
	})
	if body := typedBody(objectOf("r6", indexSigOf("ix8", str, str)), "formatTransform", false).js; body != "function formatTransform(v){return v}" {
		t.Errorf("a record of plain strings must be the identity, got:\n%s", body)
	}
}

// profiledFormatBody is the typed format body as the given profile builds it.
func profiledFormatBody(rt *reflection.RunType, profile target.Profile) printedText {
	walker := NewWalker(rt, "formatTransform", FamilyByKey("formatTransform").Emitter)
	walker.Typed, walker.FamilyTag, walker.FixedTuples = true, FamilyByKey("formatTransform").Settings.Tag, true
	walker.Profile = profile
	return compileText(walker).all()
}

// computed-write-class-dispatch: scriptc rebuilds an object-literal record as a new literal; js and ts write in place.
func TestFormatTransform_ScriptcRebuildsRecords(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	lower := lowerString("lw")
	record := objectOf("r1", indexSigOf("ix1", str, lower))
	inArray := &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: record}
	userClass := &reflection.RunType{ID: "uc", Kind: reflection.KindClass, TypeName: "Bag", Children: []*reflection.RunType{indexSigOf("ix2", str, lower)}}
	recordOrNull := unionOf("ru", record, &reflection.RunType{ID: "nl", Kind: reflection.KindNull})
	recordUnionInArray := &reflection.RunType{ID: "a2", Kind: reflection.KindArray, Child: recordOrNull}
	plain := map[string]target.Profile{"js": {}, "ts": typedProfile(false)}
	for _, tc := range []struct {
		name    string
		rt      *reflection.RunType
		inPlace string
		scriptc string
	}{
		{"record", record,
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){if(typeof v[k0]! ==='string'){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){const r0:T_r1={};for(const k0 in v){r0[k0]=(v[k0] as T_lw);if(typeof r0[k0]! ==='string'){r0[k0]! =(r0[k0]! as string).toLowerCase() as T_lw}}v=r0}return v}"},
		{"record in an array", inArray,
			"for(const k0 in v[i0]!){if(typeof v[i0]![k0]! ==='string'){v[i0]![k0]! =(v[i0]![k0]! as string).toLowerCase() as T_lw}}",
			"const r0:T_r1={};for(const k0 in v[i0]!){r0[k0]=(v[i0]![k0] as T_lw);if(typeof r0[k0]! ==='string'){r0[k0]! =(r0[k0]! as string).toLowerCase() as T_lw}}v[i0]=r0"},
		// The new record goes through the union's local, written back once.
		{"record or null in an array", recordUnionInArray,
			"",
			"let u0=v[i0] as T_ru;if(typeof u0==='object'&&u0!==null&&!Array.isArray(u0)){if(typeof (u0 as T_r1)==='object'&&(u0 as T_r1)!==null&&!Array.isArray((u0 as T_r1))){const r0:T_r1={};for(const k0 in (u0 as T_r1)){r0[k0]=((u0 as T_r1)[k0] as T_lw);if(typeof r0[k0]! ==='string'){r0[k0]! =(r0[k0]! as string).toLowerCase() as T_lw}}u0=r0}}v[i0]=u0"},
		// A null value is copied through a cast: scriptc throws on a `!` past a null.
		{"record of a nullable value", objectOf("r2", indexSigOf("ix3", str, unionOf("ln", lower, &reflection.RunType{ID: "nl", Kind: reflection.KindNull}))),
			"for(const k0 in v){let u0=v[k0] as T_ln;",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){const r0:T_r2={};for(const k0 in v){r0[k0]=(v[k0] as T_ln);let u0=r0[k0] as T_ln;if(typeof u0==='string'){if(typeof u0==='string'){u0=(u0 as string).toLowerCase() as T_lw}}r0[k0]=u0}v=r0}return v}"},
		// A pattern key: keys the signature does not own are copied as any, never through its value's cast.
		{"pattern-key record", objectOf("r4", indexSigOf("ix4", str, lower, patternKeyFlag+"^x")),
			"for(const k0 in v){if(re0.test(k0)){",
			"{const r0:any={};for(const k0 in v){r0[k0]=v[k0];if(re0.test(k0)){"},
		// A user class keeps its prototype, so it is written in place and runs on the dynamic tier.
		{"user class", userClass,
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){if(typeof v[k0]! ==='string'){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){for(const k0 in v){if(typeof v[k0]! ==='string'){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}}}return v}"},
	} {
		for name, profile := range plain {
			got := profiledFormatBody(tc.rt, profile).ts
			if strings.Contains(got, "const r0") || (tc.inPlace != "" && !strings.Contains(got, tc.inPlace)) {
				t.Errorf("%s (%s): want in place %q, got:\n%s", tc.name, name, tc.inPlace, got)
			}
		}
		if got := profiledFormatBody(tc.rt, scriptcProfile()).ts; !strings.Contains(got, tc.scriptc) {
			t.Errorf("%s (scriptc): no %q in:\n%s", tc.name, tc.scriptc, got)
		}
		if got := profiledFormatBody(tc.rt, scriptcProfile().WithFixed("computed-write-class-dispatch")).ts; strings.Contains(got, "const r0") {
			t.Errorf("%s (scriptc, bug fixed): still rebuilt:\n%s", tc.name, got)
		}
	}
}

// A Map or Set is refilled in place from a snapshot, keys and items included.
func TestFormatTransform_MapAndSetRefillInPlace(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	lower := lowerString("lw")
	item := objectOf("o1", prop("", "a", false, lower))
	readonlyMap := collectionOf("rm", reflection.SubKindMap, str, lower)
	readonlyMap.Readonly = true
	readonlySet := collectionOf("rs", reflection.SubKindSet, lower)
	readonlySet.Readonly = true
	expectTypedBodies(t, []typedBodyRow{
		{"Map values", collectionOf("m1", reflection.SubKindMap, str, lower), "formatTransform",
			"{if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=(e0[1] as string).toLowerCase() as T_lw}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}",
			"{if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}"},
		{"Map keys", collectionOf("m2", reflection.SubKindMap, lower, num), "formatTransform",
			"for(const e0 of s0){if(typeof e0[0]==='string'){e0[0]=(e0[0] as string).toLowerCase() as T_lw}}v.clear()",
			"for(const e0 of s0){if(typeof e0[0]==='string'){e0[0]=e0[0].toLowerCase()}}v.clear()"},
		{"Set items", collectionOf("e1", reflection.SubKindSet, lower), "formatTransform",
			"{if(v instanceof Set){const s0=Array.from(v);let i0=0;for(let e0 of s0){if(typeof e0==='string'){e0=(e0 as string).toLowerCase() as T_lw}s0[i0++]=e0}v.clear();for(const e0 of s0){v.add(e0)}}return v}",
			"{if(v instanceof Set){const s0=Array.from(v);let i0=0;for(let e0 of s0){if(typeof e0==='string'){e0=e0.toLowerCase()}s0[i0++]=e0}v.clear();for(const e0 of s0){v.add(e0)}}return v}"},
		{"Set of objects", collectionOf("e2", reflection.SubKindSet, item), "formatTransform",
			"for(let e0 of s0){if(typeof e0==='object'&&e0!==null&&!Array.isArray(e0)){if(typeof e0.a==='string'){e0.a=(e0.a as string).toLowerCase() as T_lw}}s0[i0++]=e0}",
			"for(let e0 of s0){if(typeof e0==='object'&&e0!==null&&!Array.isArray(e0)){if(typeof e0.a==='string'){e0.a=e0.a.toLowerCase()}}s0[i0++]=e0}"},
		{"ReadonlyMap values", readonlyMap, "formatTransform",
			"(v:any):any{if(v instanceof Map){const s0=Array.from(v as Map<T_s1,T_lw>);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=(e0[1] as string).toLowerCase() as T_lw}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}",
			"{if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}"},
		{"ReadonlySet items", readonlySet, "formatTransform",
			"const s0=Array.from(v as Set<T_lw>);let i0=0;",
			"{if(v instanceof Set){const s0=Array.from(v);let i0=0;for(let e0 of s0){if(typeof e0==='string'){e0=e0.toLowerCase()}s0[i0++]=e0}v.clear();for(const e0 of s0){v.add(e0)}}return v}"},
		{"Map of plain values", collectionOf("m3", reflection.SubKindMap, str, num), "formatTransform", "(v:T_m3):T_m3{return v}",
			"function formatTransform(v){return v}"},
	})
}

// A union member is picked before validation: by a member with no transform first, else by shape, tag or check.
func TestFormatTransform_UnionPick(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	null := &reflection.RunType{ID: "nl", Kind: reflection.KindNull}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	lower := lowerString("lw")
	upper := formattedString("up", "stringFormat", map[string]any{"transform": map[string]any{"uppercase": true}})
	email := formattedString("em", "email", map[string]any{"transform": map[string]any{"trim": true, "lowercase": true}})
	admin := &reflection.RunType{ID: "ad", Kind: reflection.KindLiteral, Literal: "ADMIN"}
	tagA := &reflection.RunType{ID: "la", Kind: reflection.KindLiteral, Literal: "a"}
	tagB := &reflection.RunType{ID: "lb", Kind: reflection.KindLiteral, Literal: "b"}
	date := &reflection.RunType{ID: "dt", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	withLower := objectOf("pa", prop("", "a", false, lower))
	withUpper := objectOf("pb", prop("", "b", false, upper))
	withBoth := objectOf("pc", prop("", "b", false, str), prop("", "a", false, lower))
	plainB := objectOf("po", prop("", "b", false, str))
	withEmail := objectOf("pe", prop("", "email", false, email))
	user := &reflection.RunType{ID: "us", Kind: reflection.KindClass, TypeName: "User",
		Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "name", IsSafeName: true, Child: lower}}}
	named := objectOf("nm", prop("", "a", false, lower))
	named.TypeName = "Named"
	strings := &reflection.RunType{ID: "ss", Kind: reflection.KindArray, Child: str}
	lowerMap := collectionOf("mp", reflection.SubKindMap, str, lower)
	expectTypedBodies(t, []typedBodyRow{
		{"Lower | null", unionOf("u1", lower, null), "formatTransform",
			"{if(typeof v==='string'){if(typeof v==='string'){v=(v as string).toLowerCase() as T_lw}}return v}",
			"{if(typeof v==='string'){if(typeof v==='string'){v=v.toLowerCase()}}return v}"},
		{"Lower | number", unionOf("u2", lower, num), "formatTransform",
			"{if(typeof v==='string'){if(typeof v==='string'){v=(v as string).toLowerCase() as T_lw}}return v}",
			"{if(typeof v==='string'){if(typeof v==='string'){v=v.toLowerCase()}}return v}"},
		// The literal fits first, so 'ADMIN' stays.
		{"Lower | 'ADMIN'", unionOf("u3", lower, admin), "formatTransform",
			"{if(!(v==='ADMIN')){if(typeof v==='string'){if(typeof v==='string'){v=(v as string).toLowerCase() as T_lw}}}return v}",
			"{if(!(v==='ADMIN')){if(typeof v==='string'){if(typeof v==='string'){v=v.toLowerCase()}}}return v}"},
		// Each string member transforms a copy and keeps it only when the copy passes its check.
		{"two transforming strings", unionOf("u4", lower, upper), "formatTransform",
			"{if(typeof v==='string'){let t0:string=v as string;if(typeof t0==='string'){t0=(t0 as string).toLowerCase() as T_lw}if(Eq2V_lw?.fn(t0)??true){v=t0 as T_lw}else{t0=v as string;if(typeof t0==='string'){t0=(t0 as string).toUpperCase() as T_up}if(Eq2V_up?.fn(t0)??true){v=t0 as T_up}}}return v}",
			"{if(typeof v==='string'){let t0=v;if(typeof t0==='string'){t0=t0.toLowerCase()}if(Eq2V_lw?.fn(t0)??true){v=t0}else{t0=v;if(typeof t0==='string'){t0=t0.toUpperCase()}if(Eq2V_up?.fn(t0)??true){v=t0}}}return v}"},
		{"discriminated objects", unionOf("u5", objectOf("oa", prop("", "kind", false, tagA), prop("", "x", false, lower)),
			objectOf("ob", prop("", "kind", false, tagB), prop("", "y", false, upper))), "formatTransform",
			"{if((typeof v==='object'&&v!==null&&!Array.isArray(v))&&v.kind==='a'){if(typeof (v as T_oa)==='object'&&(v as T_oa)!==null&&!Array.isArray((v as T_oa))){if(typeof (v as T_oa).x==='string'){(v as T_oa).x=((v as T_oa).x as string).toLowerCase() as T_lw}}}else if((typeof v==='object'&&v!==null&&!Array.isArray(v))&&v.kind==='b'){if(typeof (v as T_ob)==='object'&&(v as T_ob)!==null&&!Array.isArray((v as T_ob))){if(typeof (v as T_ob).y==='string'){(v as T_ob).y=((v as T_ob).y as string).toUpperCase() as T_up}}}return v}",
			"{if((typeof v==='object'&&v!==null&&!Array.isArray(v))&&v.kind==='a'){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.x==='string'){v.x=v.x.toLowerCase()}}}else if((typeof v==='object'&&v!==null&&!Array.isArray(v))&&v.kind==='b'){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.y==='string'){v.y=v.y.toUpperCase()}}}return v}"},
		{"User | null", unionOf("u6", user, null), "formatTransform",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){v=us.fn((v as T_us))}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){v=us.fn(v)}return v}"},
		// No validator on a lone transforming member: it would refuse the untrimmed email.
		{"object with an email | null", unionOf("u7", withEmail, null), "formatTransform",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof (v as T_pe)==='object'&&(v as T_pe)!==null&&!Array.isArray((v as T_pe))){if(typeof (v as T_pe).email==='string'){(v as T_pe).email=((v as T_pe).email as string).trim().toLowerCase() as T_em}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.email==='string'){v.email=v.email.trim().toLowerCase()}}}return v}"},
		// Limits: no shared tag, so each object member is picked by its check on the untransformed value.
		{"a plain object beside one with more keys", unionOf("u30", plainB, withBoth), "formatTransform",
			"if(!((Eq2V_po?.fn(v)??true)&&!('a' in v))){", "if(!((Eq2V_po?.fn(v)??true)&&!('a' in v))){"},
		{"two objects with no tag", unionOf("u8", withLower, withUpper), "formatTransform",
			"{if((Eq2V_pa?.fn(v)??true)&&!('b' in v)){if(typeof (v as T_pa)==='object'&&(v as T_pa)!==null&&!Array.isArray((v as T_pa))){if(typeof (v as T_pa).a==='string'){(v as T_pa).a=((v as T_pa).a as string).toLowerCase() as T_lw}}}else if((Eq2V_pb?.fn(v)??true)&&!('a' in v)){if(typeof (v as T_pb)==='object'&&(v as T_pb)!==null&&!Array.isArray((v as T_pb))){if(typeof (v as T_pb).b==='string'){(v as T_pb).b=((v as T_pb).b as string).toUpperCase() as T_up}}}return v}",
			"{if((Eq2V_pa?.fn(v)??true)&&!('b' in v)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}}}else if((Eq2V_pb?.fn(v)??true)&&!('a' in v)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.b==='string'){v.b=v.b.toUpperCase()}}}return v}"},
		{"function member skipped", unionOf("u9", lower, fn), "formatTransform",
			"{if(typeof v==='string'){if(typeof v==='string'){v=(v as string).toLowerCase() as T_lw}}return v}",
			"{if(typeof v==='string'){if(typeof v==='string'){v=v.toLowerCase()}}return v}"},
		{"named member", unionOf("u10", named, null), "formatTransform",
			"{v=nm.fn((v as T_nm))}return v}", "{v=nm.fn(v)}return v}"},
		// A Date has no transform and shares no shape with the string: no arm at all.
		{"Lower | Date", unionOf("u11", lower, date), "formatTransform",
			"{if(typeof v==='string'){if(typeof v==='string'){v=(v as string).toLowerCase() as T_lw}}return v}",
			"{if(typeof v==='string'){if(typeof v==='string'){v=v.toLowerCase()}}return v}"},
		// A valid Date is kept; an invalid one is no plain object either, so it is left as is.
		{"Date | object", unionOf("u12", date, withLower), "formatTransform",
			"{if(!(v instanceof Date&&!isNaN(v.getTime()))){if(typeof v==='object'&&v!==null&&!Array.isArray(v)&&!(v instanceof Date)){if(typeof (v as T_pa)==='object'&&(v as T_pa)!==null&&!Array.isArray((v as T_pa))){if(typeof (v as T_pa).a==='string'){(v as T_pa).a=((v as T_pa).a as string).toLowerCase() as T_lw}}}}return v}",
			"{if(!(v instanceof Date&&!isNaN(v.getTime()))){if(typeof v==='object'&&v!==null&&!Array.isArray(v)&&!(v instanceof Date)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}}}}return v}"},
		// An array is an object to typeof: the object arm refuses it, so ['X'] never reads `.a`.
		{"object | string[]", unionOf("u13", withLower, strings), "formatTransform",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof (v as T_pa)==='object'&&(v as T_pa)!==null&&!Array.isArray((v as T_pa))){if(typeof (v as T_pa).a==='string'){(v as T_pa).a=((v as T_pa).a as string).toLowerCase() as T_lw}}}return v}",
			"{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}}}return v}"},
		{"Map | object", unionOf("u14", lowerMap, withLower), "formatTransform",
			"{if(v instanceof Map){if((v as T_mp) instanceof Map){const s0=Array.from((v as T_mp));for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=(e0[1] as string).toLowerCase() as T_lw}}(v as T_mp).clear();for(const e0 of s0){(v as T_mp).set(e0[0],e0[1])}}}else if(",
			"{if(v instanceof Map){if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}}else if(typeof v==='object'&&v!==null&&!Array.isArray(v)&&!(v instanceof Map)){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}}}return v}"},
		{"union in a record in a Map", collectionOf("mr", reflection.SubKindMap, str, objectOf("rc", indexSigOf("ix", str, unionOf("ur", lower, null)))),
			"formatTransform",
			"for(const k0 in e0[1]){let u0=e0[1][k0] as T_ur;if(typeof u0==='string'){if(typeof u0==='string'){u0=(u0 as string).toLowerCase() as T_lw}}e0[1][k0]=u0}}}v.clear()",
			"for(const k0 in e0[1]){let u0=e0[1][k0];if(typeof u0==='string'){if(typeof u0==='string'){u0=u0.toLowerCase()}}e0[1][k0]=u0}}}v.clear()"},
		{"union of plain values", unionOf("u15", str, null), "formatTransform", "(v:T_u15):T_u15{return v}", "function formatTransform(v){return v}"},
	})
}

// An object member with no tag leaves the tag unread: TS reads no property the union does not share.
func TestFormatTransform_UnionTagNeedsEveryObjectMember(t *testing.T) {
	lower := lowerString("lw")
	upper := formattedString("up", "stringFormat", map[string]any{"transform": map[string]any{"uppercase": true}})
	tagA := &reflection.RunType{ID: "ta", Kind: reflection.KindLiteral, Literal: "a"}
	tagB := &reflection.RunType{ID: "tb", Kind: reflection.KindLiteral, Literal: "b"}
	plain := objectOf("op", prop("", "id", false, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}))
	union := unionOf("u30", objectOf("oa", prop("", "kind", false, tagA), prop("", "x", false, lower)),
		objectOf("ob", prop("", "kind", false, tagB), prop("", "y", false, upper)), plain)
	got := typedBody(union, "formatTransform", true).ts
	if strings.Contains(got, ".kind") || !strings.Contains(got, "(v as T_oa).x=") {
		t.Errorf("want a validator pick, no tag read, got:\n%s", got)
	}
}

// A mixed index signature whose value has no transform writes no key, so the body stays typed.
func TestFormatTransform_MixedRecordWithNoKeyedWriteStaysTyped(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	upper := formattedString("up", "stringFormat", map[string]any{"transform": map[string]any{"uppercase": true}})
	mixed := objectOf("mx", prop("", "id", false, upper), indexSigOf("ix9", str, str))
	if got := typedBody(mixed, "formatTransform", true).ts; !strings.Contains(got, "(v:T_mx):T_mx{if(") {
		t.Errorf("want a typed body, got:\n%s", got)
	}
}
