package cli

import (
	"strings"
	"testing"
)

func TestListWithoutIndex(t *testing.T) {
	setupHome(t)
	_, _, err := run(t, "list")
	if err == nil || !strings.Contains(err.Error(), "rbo scan") {
		t.Errorf("got %v", err)
	}
}
