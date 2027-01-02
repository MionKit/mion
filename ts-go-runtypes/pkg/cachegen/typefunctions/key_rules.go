package typefunctions

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// KeyRuleConflict is two key rules of one object whose values differ, with no way to tell which one a key asks for.
type KeyRuleConflict struct {
	First, Second *reflection.WrittenRule
	// Why ends the message's `Keys a and b …`.
	Why string
}

// ConflictingKeyRules sorts by written key, so the order of the rules does not matter.
// A signature with no WrittenRule is its object's only one.
func ConflictingKeyRules(object *reflection.RunType, resolve RefResolver) *KeyRuleConflict {
	type keyRule struct {
		member  *reflection.RunType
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
			rules = append(rules, keyRule{member, member.WrittenRule, index, keyCheckName(index), value.ID})
		}
	}
	slices.SortFunc(rules, func(a, b keyRule) int {
		return cmp.Or(cmp.Compare(a.written.Key, b.written.Key), cmp.Compare(a.written.Value, b.written.Value))
	})
	members := make([]*reflection.RunType, 0, len(rules))
	for i, rule := range rules {
		members = append(members, rule.member)
		for _, other := range rules[i+1:] {
			switch {
			case rule.valueID == other.valueID:
			case rule.check == other.check:
				return &KeyRuleConflict{rule.written, other.written, "are both read as " + keyReadAs(rule.index)}
			case !rule.written.Fits[other.written.At] && !other.written.Fits[rule.written.At] && schemadoc.KeysOverlap(rule.index, other.index):
				return &KeyRuleConflict{rule.written, other.written, "can both fit one key"}
			}
		}
	}
	if _, circle := schemadoc.OrderKeyRules(members, resolve); circle != nil {
		return &KeyRuleConflict{circle[0].WrittenRule, circle[1].WrittenRule, "can both fit one key"}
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
	if index.FormatAnnotation == nil {
		return name + fmt.Sprintf("%#v", index.Overrides)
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
	case asksKeyFormat(index) && index.FormatAnnotation == nil:
		return "the same override"
	case asksKeyFormat(index):
		return "the same format"
	case index.Kind == reflection.KindTemplateLiteral:
		return "the same template"
	case index.Kind == reflection.KindNumber:
		return "any number"
	}
	return "any text"
}

// asksKeyFormat: the format or an override checks the key or would rewrite it.
func asksKeyFormat(index *reflection.RunType) bool {
	if overrideHashForTag(index, "val") != "" || overrideHashForTag(index, "fmt") != "" {
		return true
	}
	if index.FormatAnnotation == nil {
		return false
	}
	emitter, known := formats.LookupForRunType(index)
	scratch, key := formats.NewScratchEmitContext(), codenode.Argument("k")
	return known && (emitter.EmitValidateCheck(index.FormatAnnotation, key, scratch) != nil || formatTransformExpr(index, key, scratch) != nil)
}
