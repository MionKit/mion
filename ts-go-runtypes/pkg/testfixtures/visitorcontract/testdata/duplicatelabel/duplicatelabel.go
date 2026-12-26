package duplicatelabel

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

//mion:kind-subset
//mion:kind-subset
func isText(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindString:
		return true
	}
	return false
}
