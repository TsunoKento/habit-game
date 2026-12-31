package web_test

import (
	"io/fs"
	"testing"

	"habit-game/web"
)

// .gitkeep はビルドの前にも後にもあるため、どちらの状態でも通る。
func TestDist_HasBuildOutputAtTheRoot(t *testing.T) {
	if _, err := fs.Stat(web.Dist(), ".gitkeep"); err != nil {
		t.Errorf("stat .gitkeep: %v", err)
	}
}
