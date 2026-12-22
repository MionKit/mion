package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The card types its factory and function alone: its body has no type.
func TestClassNameCard_Text(t *testing.T) {
	dump := protocol.Dump{RunTypes: []*reflection.RunType{
		{ID: "user", Kind: reflection.KindClass, TypeName: "User"},
		{ID: "anon", Kind: reflection.KindClass},
	}}
	for _, tc := range []struct {
		mode constants.EmitMode
		want string
	}{
		{constants.EmitFunctions, `init('fGyS_anon','class',,,,,function g_fGyS_anon(utl){function fGyS_anon(v){return null;}return fGyS_anon});
init('fGyS_user','User',,,,,function g_fGyS_user(utl){function fGyS_user(v){return 'User';}return fGyS_user});
`},
		{constants.EmitTS, `init('fGyS_anon','class','function fGyS_anon(v){return null;}return fGyS_anon',,,,function g_fGyS_anon(_utl: RTUtils): (v: T_anon) => string | null{function fGyS_anon(_v: T_anon): string | null{return null;}return fGyS_anon});
init('fGyS_user','User','function fGyS_user(v){return \'User\';}return fGyS_user',,,,function g_fGyS_user(_utl: RTUtils): (v: T_user) => string | null{function fGyS_user(_v: T_user): string | null{return 'User';}return fGyS_user});
`},
	} {
		got := joinEntries(t, FamilyByKey("classSerializerReg").Collect(dump, RenderOpts{EmitMode: tc.mode}, []ExtraRoot{{ID: "user"}, {ID: "anon"}}))
		if got != tc.want {
			t.Errorf("emit mode %s: got\n%s\nwant\n%s", tc.mode, got, tc.want)
		}
	}
}
