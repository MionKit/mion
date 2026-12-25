package testfixtures

import (
	"fmt"
	"strings"
)

// LinkedInterfaces declares <prefix>1..<prefix><count>, one text each, every one holding all the others. fields gives the
// own fields of one of them.
func LinkedInterfaces(prefix string, count int, fields func(self int) string) []string {
	declarations := make([]string, count)
	for self := 1; self <= count; self++ {
		var links strings.Builder
		for other := 1; other <= count; other++ {
			if other != self {
				fmt.Fprintf(&links, " r%d?: %s%d;", other, prefix, other)
			}
		}
		declarations[self-1] = fmt.Sprintf("interface %s%d {%s;%s}\n", prefix, self, fields(self), links.String())
	}
	return declarations
}
