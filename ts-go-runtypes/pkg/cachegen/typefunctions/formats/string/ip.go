package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ipEmitter implements the format named "ip": FormatIP / FormatIPv4 / FormatIPv6 / *WithPort.
// It dispatches to isIPV4 / isIPV6 on the `version` param, passing the whole params object so the pure fn can
// honour allowLocalHost / allowPort.
type ipEmitter struct{}

func init() {
	formats.Register(ipEmitter{})
}

func (ipEmitter) Name() string                    { return "ip" }
func (ipEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (ipEmitter) ErrorKeys() []string { return formats.ErrorKeyList("version") }

// ipVersion reads the `version` param, defaulting to "any" as DEFAULT_IP_PARAMS does.
func ipVersion(params map[string]any) string {
	raw, ok := params["version"]
	if !ok {
		return "any"
	}
	switch typed := raw.(type) {
	case string:
		return typed
	case float64:
		if typed == 4 {
			return "4"
		}
		if typed == 6 {
			return "6"
		}
	}
	return "any"
}

// ipCall renders one parser call; the pure fns return the failure MODE, so "valid" is the empty string.
func ipCall(ctx formats.EmitContext, fnID string, v *codenode.Accessor, literal string) *codenode.Node {
	return codenode.Code(formats.PureFnAlias(ctx, fnID), "(", v, ","+literal+")")
}

// ipCheckExpr builds the boolean validate expression: one call for v4/v6, both ORed for 'any'.
func ipCheckExpr(params map[string]any, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	literal := jsParamsLiteral(params)
	switch ipVersion(params) {
	case "4":
		return codenode.Wrap("", ipCall(ctx, purefnids.IsIPV4, v, literal), "===''")
	case "6":
		return codenode.Wrap("", ipCall(ctx, purefnids.IsIPV6, v, literal), "===''")
	default:
		return codenode.Code("(", ipCall(ctx, purefnids.IsIPV4, v, literal), "==='' || ", ipCall(ctx, purefnids.IsIPV6, v, literal), "==='')")
	}
}

func (ipEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return ipCheckExpr(annotation.Params, v, ctx)
}

// EmitValidationErrorsCheck: with `allowPort` an address has TWO ways to fail and the error names which in its
// `errorType`, 'address' or 'port'. Without it there is one way to fail, so the field stays off.
// Under `version: 'any'` a 'port' from either parser wins: the address half parsed under at least one version,
// so the port is the one thing wrong.
func (ipEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	version := ipVersion(params)
	versionLiteral := "'" + version + "'"
	if version == "4" || version == "6" {
		versionLiteral = version
	}
	if allowPort, _ := params["allowPort"].(bool); !allowPort {
		return codenode.Code("if (!(", ipCheckExpr(params, v, ctx), ")) ",
			formats.FormatErrCall(path, errorsArr, "string", "ip", "version", versionLiteral))
	}
	literal := jsParamsLiteral(params)
	mode := ctx.NextLocalVar("ipMode")
	errCall := formats.FormatErrCallWith(path, errorsArr, "string", "ip", "version", versionLiteral,
		formats.FormatErrorTypeProp(mode))
	switch version {
	case "4":
		return codenode.Code("{const "+mode+"=", ipCall(ctx, purefnids.IsIPV4, v, literal), ";if ("+mode+"!=='') ", errCall, ";}")
	case "6":
		return codenode.Code("{const "+mode+"=", ipCall(ctx, purefnids.IsIPV6, v, literal), ";if ("+mode+"!=='') ", errCall, ";}")
	default:
		mode4 := ctx.NextLocalVar("ipMode4")
		mode6 := ctx.NextLocalVar("ipMode6")
		return codenode.Code("{const "+mode4+"=", ipCall(ctx, purefnids.IsIPV4, v, literal),
			";const "+mode6+"="+mode4+"==='' ? '' : ", ipCall(ctx, purefnids.IsIPV6, v, literal),
			";const "+mode+"="+mode4+"==='' || "+mode6+"==='' ? '' : "+mode4+"==='port' || "+mode6+
				"==='port' ? 'port' : 'address';if ("+mode+"!=='') ", errCall, ";}")
	}
}

// EmitFormatTransform applies the declared `transform`; `{lowercase: true}` canonicalises IPv6 hex digits.
func (ipEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, _ formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return formats.EmitStringTransform(annotation.Params, v)
}

// ValidateParams checks `version` is 4, 6 or 'any' when present, plus the shape of the `transform` block.
func (ipEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	messages := formats.ValidateTransformParams(annotation.Params, "FormatIP")
	raw, present := annotation.Params["version"]
	if !present {
		return messages
	}
	switch value := raw.(type) {
	case string:
		if value == "any" || value == "4" || value == "6" {
			return messages
		}
	case float64:
		if value == 4 || value == 6 {
			return messages
		}
	}
	return append(messages, "FormatIP: `version` must be 4, 6, or 'any'")
}
