package main

import (
	"testing"

	"herdr-layout/internal/layout"
)

func TestSelectedMode(t *testing.T) {
	states := map[string]layout.Mode{"existing": layout.Spiral}
	if got := selectedMode(states, "new"); got != layout.Grid {
		t.Errorf("new tab: got %q, want %q", got, layout.Grid)
	}
	if got := selectedMode(states, "existing"); got != layout.Spiral {
		t.Errorf("existing tab: got %q, want %q", got, layout.Spiral)
	}
}
