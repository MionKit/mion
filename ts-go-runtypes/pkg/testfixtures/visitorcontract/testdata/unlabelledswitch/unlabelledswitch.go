package unlabelledswitch

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

func classify(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindString:
		return true
	}
	return false
}
