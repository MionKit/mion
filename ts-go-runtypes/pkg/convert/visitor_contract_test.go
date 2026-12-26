package convert_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, visitorcontract.Options{})
}
