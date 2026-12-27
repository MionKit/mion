package numeric

import (
	"math/big"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// bigintFormatEmitter implements the format named "bigintFormat", FormatBigInt<P> in `@mionjs/run-types/formats`.
// Surface: min / max / lt / gt, multipleOf, emitted with bigint literals (`100n`).
type bigintFormatEmitter struct{}

// bigintFormatName is the canonical FormatAnnotation.name the JS-side FormatBigInt alias brands under.
const bigintFormatName = "bigintFormat"

func init() {
	formats.Register(bigintFormatEmitter{})
}

func (bigintFormatEmitter) Name() string {
	return bigintFormatName
}

func (bigintFormatEmitter) Kind() reflection.ReflectionKind {
	return reflection.KindBigInt
}

func (bigintFormatEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("gt", "lt", "max", "min", "multipleOf")
}

// EmitValidateCheck returns nil with no active param, leaving the host its base `typeof v === 'bigint'`.
func (bigintFormatEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	reportMalformedBigIntParams(annotation.Params, ctx)
	checks := codenode.List{Separator: "&&"}
	for _, bound := range numericBounds {
		if literal, ok := bigIntLiteral(annotation.Params, bound.key); ok {
			checks.Add(v, bound.passes+literal)
		}
	}
	if literal, ok := bigIntLiteral(annotation.Params, "multipleOf"); ok {
		checks.Add(codenode.Group(v, "%"+literal+"===0n"))
	}
	return checks.Done()
}

// numericBounds is in emit order.
var numericBounds = []struct{ key, passes, fails string }{
	{"max", "<=", ">"},
	{"min", ">=", "<"},
	{"lt", "<", ">="},
	{"gt", ">", "<="},
}

// EmitValidationErrorsCheck keeps EmitValidateCheck's order; the error `val` carries the bigint literal.
func (bigintFormatEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	reportMalformedBigIntParams(params, ctx)
	statements := codenode.Statements{}
	for _, bound := range numericBounds {
		if literal, ok := bigIntLiteral(params, bound.key); ok {
			statements.Add("if(", v, bound.fails+literal+")", formats.FormatErrCall(ctx, path, errorsArr, "bigint", bigintFormatName, bound.key, literal))
		}
	}
	if literal, ok := bigIntLiteral(params, "multipleOf"); ok {
		statements.Add("if(", v, "%"+literal+"!==0n)", formats.FormatErrCall(ctx, path, errorsArr, "bigint", bigintFormatName, "multipleOf", literal))
	}
	return statements.Done()
}

// ValidateParams enforces that {min,gt} and {max,lt} are mutually exclusive, that a value fits, and multipleOf>0.
func (bigintFormatEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string

	if bigTruthy(params, "min")+bigTruthy(params, "gt") > 1 {
		errs = append(errs, "BigIntFormat: cannot specify more than one of `min` or `gt`")
	}
	if bigTruthy(params, "max")+bigTruthy(params, "lt") > 1 {
		errs = append(errs, "BigIntFormat: cannot specify more than one of `max` or `lt`")
	}

	step := big.NewRat(1, 1)
	if multipleOf, ok := readBigIntParam(params, "multipleOf"); ok {
		if multipleOf.Sign() > 0 {
			step.SetInt(multipleOf)
		} else {
			errs = append(errs, "BigIntFormat: `multipleOf` must be greater than 0")
		}
	}
	return append(errs, limitMessages("BigIntFormat", func(key string) (*big.Rat, bool) {
		value, ok := readBigIntParam(params, key)
		if !ok {
			return nil, false
		}
		return new(big.Rat).SetInt(value), true
	}, func(key string) string {
		literal, _ := bigIntLiteral(params, key)
		return literal
	}, step)...)
}

// bigTruthy returns 1 when the bigint param is present AND non-zero: see numberTruthy.
func bigTruthy(params map[string]any, key string) int {
	if value, ok := readBigIntParam(params, key); ok && value.Sign() != 0 {
		return 1
	}
	return 0
}

// reportMalformedBigIntParams: bigIntRawString drops a non-decimal-integer param from the emitted checks, so the
// build reports it instead of silently weakening the validator.
func reportMalformedBigIntParams(params map[string]any, ctx formats.EmitContext) {
	for _, key := range malformedBigIntParams(params) {
		ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, "bigint format param `"+key+"` is not a decimal integer")
	}
}
