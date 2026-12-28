package numeric

import (
	"math"
	"math/big"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// EmitMock settles the range as the walker does (packages/run-types/src/mocking/mockNumberFormat.ts).
func (numberFormatEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	params := annotation.Params
	limit := func(key string, open float64) float64 {
		if value, ok := formats.ReadNumberParam(params, key); ok {
			return value
		}
		return open
	}
	limits := numberLimits{limit("min", math.Inf(-1)), limit("gt", math.Inf(-1)), limit("max", math.Inf(1)), limit("lt", math.Inf(1))}
	low, high, inset := limit("min", -99999), limit("max", 99999), 1.0
	if float, _ := formats.ReadBoolParam(params, "float"); float {
		inset = 0.01
	}
	low, high = math.Max(low, limits.above+inset), math.Min(high, limits.below-inset)
	integer, _ := formats.ReadBoolParam(params, "integer")
	if integer {
		low, high = math.Ceil(low), math.Floor(high)
	}
	step, hasStep := formats.ReadNumberParam(params, "multipleOf")
	if low > high && !hasStep {
		low, high = limits.uncross(low, high, integer)
	}
	draw := purefnids.MockFloat
	if integer {
		draw = purefnids.MockInt
	}
	value := formats.MockDraw(ctx, call, draw, numberNode(low), numberNode(high))
	if !hasStep {
		return value, true
	}
	args := codenode.List{Separator: ","}
	for _, arg := range []*codenode.Node{value, numberNode(step), numberNode(limits.from), numberNode(limits.above), numberNode(limits.to), numberNode(limits.below)} {
		args.Add(arg)
	}
	if tolerance, ok := formats.ReadNumberParam(params, "multipleOfTolerance"); ok {
		args.Add(numberNode(tolerance))
	}
	return codenode.Atom(ctx.UsePureFn(purefnids.MockMultiple), "(", args.Done(), ")"), true
}

// numberLimits are the declared limits, an open one infinite.
type numberLimits struct{ from, above, to, below float64 }

// uncross replaces a crossed range that leaves the limits (the walker's `uncrossRange`): `{gt: 5; lt: 6}` draws from 6 down to 5.
func (limits numberLimits) uncross(low, high float64, integer bool) (float64, float64) {
	least, most, last := math.Max(limits.from, limits.above), math.Min(limits.to, limits.below), high
	if integer {
		least = math.Max(math.Ceil(limits.from), math.Floor(limits.above)+1)
		most = math.Min(math.Floor(limits.to), math.Ceil(limits.below)-1)
		// Crossed, the integer draw stops at high + 1.
		last++
	}
	if last >= least && low <= most {
		return low, high
	}
	if math.IsInf(most, 1) {
		most = math.Min(least*2, math.MaxFloat64)
	} else if math.IsInf(least, -1) {
		least = math.Max(most*2, -math.MaxFloat64)
	}
	if least > most {
		return low, high
	}
	if integer {
		return least, most
	}
	inset := (most - least) / 100
	return least + inset, most - inset
}

func numberNode(value float64) *codenode.Node {
	if math.IsInf(value, 0) {
		sign := ""
		if value < 0 {
			sign = "-"
		}
		return codenode.Text(sign + "Infinity")
	}
	return codenode.Text(formats.FormatNumber(value))
}

// oneSidedWidth is as wide as the default range, for a one-sided bound past its other end.
const oneSidedWidth = 199998

// EmitMock settles the range as the walker does (packages/run-types/src/mocking/mockBigIntFormat.ts).
func (bigintFormatEmitter) EmitMock(annotation *reflection.FormatAnnotation, call *codenode.Accessor, ctx formats.EmitContext) (*codenode.Node, bool) {
	params := annotation.Params
	if len(malformedBigIntParams(params)) > 0 {
		return nil, false
	}
	low, hasLow := stricterBound(params, "min", "gt", 1)
	high, hasHigh := stricterBound(params, "max", "lt", -1)
	if !hasLow {
		low = big.NewInt(-99999)
	}
	if !hasHigh {
		high = big.NewInt(99999)
	}
	if low.Cmp(high) > 0 {
		if !hasHigh {
			high = new(big.Int).Add(low, big.NewInt(oneSidedWidth))
		} else if !hasLow {
			low = new(big.Int).Sub(high, big.NewInt(oneSidedWidth))
		}
	}
	value := formats.MockDraw(ctx, call, purefnids.MockBigintRange, bigintNode(low, true), bigintNode(high, true))
	step, hasStep := readBigIntParam(params, "multipleOf")
	if !hasStep {
		return value, true
	}
	return codenode.Atom(ctx.UsePureFn(purefnids.MockBigintMultiple), "(", value, ",", bigintNode(step, true), ",",
		bigintNode(low, hasLow), ",", bigintNode(high, hasHigh), ")"), true
}

// stricterBound is the innermost value two bounds of one side allow; inward is the way to it from the exclusive one.
func stricterBound(params map[string]any, inclusiveKey, exclusiveKey string, inward int64) (*big.Int, bool) {
	inclusive, hasInclusive := readBigIntParam(params, inclusiveKey)
	exclusive, hasExclusive := readBigIntParam(params, exclusiveKey)
	if !hasExclusive || hasInclusive && exclusive.Cmp(inclusive)*int(inward) < 0 {
		return inclusive, hasInclusive
	}
	return new(big.Int).Add(exclusive, big.NewInt(inward)), true
}

func bigintNode(value *big.Int, isSet bool) *codenode.Node {
	if !isSet {
		return codenode.Text("undefined")
	}
	return codenode.Text(value.String() + "n")
}
