package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// scriptcProfile is the scriptc target's profile, as a `--target scriptc` session builds it.
func scriptcProfile() target.Profile {
	return target.MustNew(constants.TargetScriptc, constants.EmitTS, true)
}

// typedProfile is the scriptc profile when scriptc is set, else the js target with typed output.
func typedProfile(scriptc bool) target.Profile {
	if scriptc {
		return scriptcProfile()
	}
	return target.MustNew(constants.TargetJS, constants.EmitTS, false)
}
