package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// keyFormatOf is a signature's key type when it has a format mion knows, or a user's override of it, else nil.
func keyFormatOf(sig *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if sig == nil || sig.Index == nil {
		return nil
	}
	index := ctx.ResolveRef(sig.Index)
	if index == nil || index.FormatAnnotation == nil {
		return nil
	}
	if _, known := formats.LookupForRunType(index); !known && len(index.Overrides) == 0 {
		return nil
	}
	return index
}

// checkedKeyFormat is keyFormatOf for a format that asks something of a key (`Record<TF.Email, number>`), else nil.
func checkedKeyFormat(sig *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	index := keyFormatOf(sig, ctx)
	if index == nil {
		return nil
	}
	asks, asked := ctx.walker.keyFormats[index]
	if !asked {
		// Building the checks is how to know; the walker drops the lines no code reaches.
		asks = keyFormatCheck(index, ctx, codenode.Key("k", nil)) != nil
		if ctx.walker.keyFormats == nil {
			ctx.walker.keyFormats = map[*reflection.RunType]bool{}
		}
		ctx.walker.keyFormats[index] = asks
	}
	if !asks {
		return nil
	}
	return index
}

// keyFormatCheck is what a key type's format, or a user's override of it, asks of key beyond the key kind; nil for nothing.
// A key is never rewritten, so one its transform would change is refused.
func keyFormatCheck(index *reflection.RunType, ctx *EmitContext, key *codenode.Accessor) *codenode.Node {
	if index.Kind == reflection.KindNumber {
		key = key.AsNumber()
	}
	var checks []*codenode.Node
	if overrideHashForTag(index, "val") != "" {
		checks = append(checks, codenode.Group(keyFunction("validate", index, ctx), "?.fn(", key, ")??true"))
	} else if check := parseFormatCheck(index, ctx, key); check != nil {
		checks = append(checks, codenode.Group(check))
	}
	if overrideHashForTag(index, "fmt") != "" {
		checks = append(checks, codenode.Code(keyFunction("formatTransform", index, ctx), ".fn(", key.As(ctx.walker.ts().only(typeAny), 0), ")===", key))
	} else if transformed := formatTransformExpr(index, key, ctx); transformed != nil {
		checks = append(checks, codenode.Code(transformed, "===", key))
	}
	return codenode.Join(checks, "&&")
}

// keyFunction is the function of another operation, or of this walk's own, for a key type.
func keyFunction(operation string, index *reflection.RunType, ctx *EmitContext) *codenode.Node {
	id := ctx.CrossFamilyVariantHash(operation) + "_" + index.ID
	if ctx.walker.childID(index) == id {
		ctx.walker.UpdateDependencies(id, false)
	}
	return ctx.registerRTLookup(id)
}

// withoutIdleKeyFormats takes the formats off the keys when every signature does the same work, so no answer matters.
// For the JSON codecs: validation refuses the wrong key.
func withoutIdleKeyFormats(sigs []*reflection.RunType, ctx *EmitContext, isIdle func(rt *reflection.RunType, ctx *EmitContext) bool) []*reflection.RunType {
	formatted, sameValue, allIdle := false, true, isIdle != nil
	for _, sig := range sigs {
		if sig == nil || sig.Child == nil {
			continue
		}
		formatted = formatted || keyFormatOf(sig, ctx) != nil
		sameValue = sameValue && indexSigValueID(sig, ctx) == indexSigValueID(sigs[0], ctx)
		allIdle = allIdle && isIdle(sig.Child, ctx)
	}
	if !formatted || !sameValue && !allIdle {
		return sigs
	}
	plain := make([]*reflection.RunType, len(sigs))
	for i, sig := range sigs {
		plain[i] = sig
		if index := keyFormatOf(sig, ctx); index != nil {
			bareIndex, bareSig := *index, *sig
			bareIndex.FormatAnnotation, bareIndex.Overrides = nil, nil
			bareSig.Index = &bareIndex
			plain[i] = &bareSig
		}
	}
	return plain
}

// isNumberKeyed reports a signature read by number, its key's format or not.
func isNumberKeyed(sig *reflection.RunType, ctx *EmitContext) bool {
	if sig == nil || sig.Index == nil {
		return false
	}
	index := ctx.ResolveRef(sig.Index)
	return index != nil && index.Kind == reflection.KindNumber
}

// isNumberText: key is the text a number is written as, so `05` and `abc` are not.
func isNumberText(key *codenode.Accessor) *codenode.Node {
	return codenode.Group("Number.isFinite(+", key, ")&&String(+", key, ")===", key)
}
