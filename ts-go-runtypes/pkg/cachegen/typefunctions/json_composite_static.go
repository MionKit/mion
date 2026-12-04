package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// collectStaticCompositeEntry is a static JSON encoder or decoder; the decoder's `JSON.parse(s) as WP_<id>` is exception E1.
func collectStaticCompositeEntry(runType *reflection.RunType, tag, entryKey string, composite constants.JsonComposite, deps []string,
	isLive func(primOp string) bool, wrapRoot, guarded bool, opts RenderOpts) *entrymodules.Entry {
	types := rootStaticTypes(runType.ID, opts.ParamsRoots[runType.ID])
	binding := StaticBinding(entryKey)
	isEncoder := composite.OpName == "jsonEncoder"
	sig := staticDecoder
	if isEncoder {
		sig = staticEncoder
	}
	entry := &entrymodules.Entry{Key: entryKey, Kind: entrymodules.KindTypeFn, FamilyTag: tag, Static: true, SoftDeps: deps}
	refuse := func(code string, args ...string) *entrymodules.Entry {
		for _, site := range opts.RootedSites[ProvenanceKey(runType.ID, tag)] {
			if opts.DiagSink != nil {
				*opts.DiagSink = append(*opts.DiagSink, diagnostics.New(code, site, args...))
			}
		}
		never := sig
		never.result = "never"
		entry.SoftDeps = nil
		entry.ArgsText = "export " + renderStaticFunction(binding, never, types, []string{"_v"}, "throw new Error("+jsquote.Single("["+code+"] "+entryKey+" has no static form")+")")
		return entry
	}
	if guarded {
		return refuse(diagnostics.CodeStaticMarkerCircularGuard)
	}
	live := len(deps) > 0 || wrapRoot
	if composite.Strategy != "clone" && live {
		code := diagnostics.CodeStaticJsonRestoreStrategy
		if isEncoder {
			code = diagnostics.CodeStaticJsonPrepareStrategy
		}
		return refuse(code, composite.Strategy)
	}
	if opts.TypeModuleWorthy != nil {
		form := WireParse
		if isEncoder {
			form = WireExact
		}
		if _, _, why, ok := NewWirePrinter(opts.RefTable, opts.Facts, opts.TypeModuleWorthy).Static(opts.MionClass, opts.ParamsRoots).Text(runType, form); !ok {
			if why.Reason == NoWireOverride {
				return refuse(why.Reason.Code(), "override of "+runType.TypeName)
			}
			if why.Reason == NoWireNotData {
				return refuse(why.Reason.Code())
			}
			// The other reasons' text names the path the rule fired at.
			return refuse(why.Reason.Code(), staticDataPath(why.Path))
		}
	}
	var body string
	if isEncoder {
		value := "v"
		if isLive("prepareForJsonClone") && composite.Strategy == "clone" {
			value = StaticBinding(operations.PlainHash("prepareForJsonClone")+"_"+runType.ID) + "(v)"
		}
		if wrapRoot {
			value = "[" + value + "]"
		}
		body = "return JSON.stringify(" + value + ")"
	} else {
		value := "JSON.parse(v) as " + types.parse
		if isLive("restoreFromJsonClone") && composite.Strategy == "clone" {
			value = StaticBinding(operations.PlainHash("restoreFromJsonClone")+"_"+runType.ID) + "(" + value + ")"
		} else if reachesNode(runType, func(node *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(node, opts.RefTable) }, isBranded) {
			// No restore casts a brand here: the parse form's plain value is cast to it.
			value = "JSON.parse(v) as never"
		}
		body = "return " + value
	}
	entry.ArgsText = "export " + renderStaticFunction(binding, sig, types, []string{"v"}, body)
	return entry
}
