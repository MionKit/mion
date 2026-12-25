package testfixtures

import (
	"fmt"
	"strings"
)

// LinkedInterfaces declares <prefix>1..<prefix><count>, one text each, all holding each other. link formats one link
// from the number of the linked one, fields gives each one's own fields.
func LinkedInterfaces(prefix string, count int, link string, fields func(self int) string) []string {
	declarations := make([]string, count)
	for self := 1; self <= count; self++ {
		var links strings.Builder
		for other := 1; other <= count; other++ {
			if other != self {
				fmt.Fprintf(&links, " "+link+";", other)
			}
		}
		declarations[self-1] = fmt.Sprintf("interface %s%d {%s;%s}\n", prefix, self, fields(self), links.String())
	}
	return declarations
}
