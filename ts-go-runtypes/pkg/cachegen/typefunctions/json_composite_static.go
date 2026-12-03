package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// collectStaticCompositeEntry is a JSON encoder or decoder in emitMode static: a plain function calling the clone
// primitive directly, the decoder through the one typed parse (`JSON.parse(s) as WP_<id>`, exception E1). Another
// strategy with live work, an armed circular guard, and a type with no wire stop the build and write a throw.
func collectStaticCompositeEntry(runType *reflection.RunType, tag, entryKey string, composite constants.JsonComposite, deps []string,
	isLive func(primOp string) bool, wrapRoot, guarded bool, opts RenderOpts) *entrymodules.Entry {
	types := rootStaticTypes(runType.ID, false)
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
		return refuse(diagnostics.CodeMarkerStaticCircularGuard)
	}
	live := len(deps) > 0 || wrapRoot
	if composite.Strategy != "clone" && live {
		code := diagnostics.CodeJsonRestoreStaticStrategy
		if isEncoder {
			code = diagnostics.CodeJsonPrepareStaticStrategy
		}
		return refuse(code, composite.Strategy)
	}
	if opts.TypeModuleWorthy != nil {
		form := WireParse
		if isEncoder {
			form = WireExact
		}
		if _, _, why, ok := NewWirePrinter(opts.RefTable, opts.Facts, opts.TypeModuleWorthy).Static(opts.MionClass).Text(runType, form); !ok {
			if why.Reason == NoWireOverride {
				return refuse(why.Reason.Code(), "override of "+runType.TypeName)
			}
			return refuse(why.Reason.Code())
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
		}
		body = "return " + value
	}
	entry.ArgsText = "export " + renderStaticFunction(binding, sig, types, []string{"v"}, body)
	return entry
}
