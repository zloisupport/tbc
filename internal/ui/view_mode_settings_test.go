package ui

import (
	"path/filepath"
	"testing"
)

func TestViewModeIsSaved(t *testing.T) {
	file := filepath.Join(t.TempDir(), "tbc-gui.ini")
	s := newDriveTestState(t)
	s.useSettings(loadGUISettings(file))

	s.setViewMode(viewGrid)
	if got := loadGUISettings(file).ViewMode; got != "grid" {
		t.Fatalf("saved mode = %q, want grid", got)
	}

	// A new window opens in the saved mode.
	again := newDriveTestState(t)
	again.useSettings(loadGUISettings(file))
	if again.viewMode != viewGrid || !again.grid.Visible() || again.list.Visible() || again.listHeader.Visible() {
		t.Error("saved grid mode was not restored")
	}
}
