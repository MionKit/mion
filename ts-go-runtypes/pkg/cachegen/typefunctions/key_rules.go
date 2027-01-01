package typefunctions

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// KeyRuleConflict is two key rules of one object that mion reads by one key check, whose values differ.
type KeyRuleConflict struct {
	First, Second *reflection.WrittenRule
	// ReadAs says what both keys accept, for the message.
	ReadAs string
}

// ConflictingKeyRules sorts by written key, so the order of the rules does not matter.
// A signature with no WrittenRule is its object's only one.
func ConflictingKeyRules(object *reflection.RunType, resolve RefResolver) *KeyRuleConflict {
	type keyRule struct {
		written *reflection.WrittenRule
		index   *reflection.RunType
		check   string
		valueID string
	}
	var rules []keyRule
	for _, ref := range object.Children {
		member := resolve(ref)
		if member == nil || member.WrittenRule == nil || reflection.MockDrops(member, resolve) {
			continue
		}
		if index, value := resolve(member.Index), resolve(member.Child); index != nil && value != nil {
			rules = append(rules, keyRule{member.WrittenRule, index, keyCheckName(index), value.ID})
		}
	}
	slices.SortFunc(rules, func(a, b keyRule) int {
		return cmp.Or(cmp.Compare(a.written.Key, b.written.Key), cmp.Compare(a.written.Value, b.written.Value))
	})
	for i, rule := range rules {
		for _, other := range rules[i+1:] {
			if rule.check == other.check && rule.valueID != other.valueID {
				return &KeyRuleConflict{rule.written, other.written, keyReadAs(rule.index)}
			}
		}
	}
	return nil
}

// keyCheckName is equal for two keys that mion checks in the same way: a brand or a case type asks nothing.
func keyCheckName(index *reflection.RunType) string {
	name := fmt.Sprint(index.Kind)
	if index.Kind == reflection.KindTemplateLiteral {
		name, _ = buildTemplateLiteralRegex(index)
	}
	if !asksKeyFormat(index) {
		return name
	}
	return name + fmt.Sprintf("%q%#v%#v", index.FormatAnnotation.Name, checkedParams(index.FormatAnnotation.Params), index.Overrides)
}

// checkedParams leaves out the params only a mock reads, at any depth.
func checkedParams(params map[string]any) map[string]any {
	checked := map[string]any{}
	for name, value := range params {
		if nested, isMap := value.(map[string]any); isMap {
			value = checkedParams(nested)
		}
		if name != "generator" && name != "mockSamples" {
			checked[name] = value
		}
	}
	return checked
}

func keyReadAs(index *reflection.RunType) string {
	switch {
	case asksKeyFormat(index):
		return "the same format"
	case index.Kind == reflection.KindTemplateLiteral:
		return "the same template"
	case index.Kind == reflection.KindNumber:
		return "any number"
	}
	return "any text"
}

// asksKeyFormat answers as checkedKeyFormat does, without a walk.
func asksKeyFormat(index *reflection.RunType) bool {
	if index.FormatAnnotation == nil {
		return false
	}
	if overrideHashForTag(index, "val") != "" || overrideHashForTag(index, "fmt") != "" {
		return true
	}
	emitter, known := formats.LookupForRunType(index)
	scratch, key := formats.NewScratchEmitContext(), codenode.Argument("k")
	return known && (emitter.EmitValidateCheck(index.FormatAnnotation, key, scratch) != nil || formatTransformExpr(index, key, scratch) != nil)
}
