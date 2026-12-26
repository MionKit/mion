package checked

import (
	"testing"

	"example.com/guardmodule/pkg/testfixtures/visitorcontract"
)

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, nil)
}
