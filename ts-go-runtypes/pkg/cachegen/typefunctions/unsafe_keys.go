package typefunctions

import (
	"sort"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// UnsafeKeyMessage prefixes the error for an UnsafePropertyNames wire key; JS UNSAFE_PROPERTY_NAME_MESSAGE must match.
const UnsafeKeyMessage = "[mion] Unsafe property name: "

// unsafeKeyCheck renders the JS condition true for a wire key no decoder, validator or rebuilding encoder
// accepts. Grouped by length, and the length is compared first, so a key of another length costs one integer
// compare and no string compare.
func unsafeKeyCheck(key *codenode.Accessor) *codenode.Node {
	byLen := map[int][]string{}
	var lens []int
	for _, name := range reflection.UnsafePropertyNames {
		if _, seen := byLen[len(name)]; !seen {
			lens = append(lens, len(name))
		}
		byLen[len(name)] = append(byLen[len(name)], name)
	}
	sort.Ints(lens)
	groups := codenode.List{Separator: " || "}
	for _, length := range lens {
		names := codenode.List{Separator: " || "}
		for _, name := range byLen[length] {
			names.Add(key, " === "+quoteJS(name))
		}
		group := names.Done()
		if len(byLen[length]) > 1 {
			group = codenode.Wrap("(", group, ")")
		}
		groups.Add("(", key, ".length === "+strconv.Itoa(length)+" && ", group, ")")
	}
	return groups.Done()
}

// unsafeKeyThrow: the decoder rule — refuse the key at decode time, naming it.
func unsafeKeyThrow(key *codenode.Accessor) *codenode.Node {
	return codenode.Code("if (", unsafeKeyCheck(key), ") throw new Error("+quoteJS(UnsafeKeyMessage)+" + ", key, ");")
}

// unsafeKeySkip leaves an unsafe wire key out of a freshly rebuilt object.
// The in-place encoders (mutate, stringify) have no guard on purpose: they write no key, and the decoder refuses it.
func unsafeKeySkip(key *codenode.Accessor) *codenode.Node {
	return codenode.Wrap("if (", unsafeKeyCheck(key), ") continue;")
}
