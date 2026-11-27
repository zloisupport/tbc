package ui

import (
	"testing"

	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// newDriveTestState builds the drive page in a test window with a small
// listing: a folder, an image, a video and a text file.
func newDriveTestState(t *testing.T) *uiState {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := test.NewWindow(nil)
	t.Cleanup(w.Close)

	s := newUIState(a, w, nil)
	w.SetContent(s.build())
	w.Resize(fyne.NewSize(900, 600))
	s.items = []*terabox.Item{
		{Name: "Photos", IsDir: 1, FileId: 1, Path: "/Photos"},
		{Name: "a.jpg", FileId: 2, Path: "/a.jpg", Size: 100},
		{Name: "b.mp4", FileId: 3, Path: "/b.mp4", Size: 200},
		{Name: "c.txt", FileId: 4, Path: "/c.txt", Size: 300},
	}
	s.refreshItems()
	return s
}

func selectedNames(s *uiState) []string {
	var names []string
	for _, item := range s.selectedItems() {
		names = append(names, item.Name)
	}
	return names
}

func TestViewModeSwitchKeepsSelection(t *testing.T) {
	s := newDriveTestState(t)

	if s.viewMode != viewList || !s.list.Visible() || s.grid.Visible() {
		t.Fatal("list view should be shown by default")
	}
	if s.listViewButton.Importance != widget.HighImportance || s.gridViewButton.Importance != widget.LowImportance {
		t.Fatal("list button should be highlighted by default")
	}

	s.clickItem(1, 0)
	s.clickItem(3, fyne.KeyModifierControl)

	test.Tap(s.gridViewButton)
	if s.viewMode != viewGrid || s.list.Visible() || !s.grid.Visible() || s.listHeader.Visible() {
		t.Fatal("grid view should replace the list and its header")
	}
	if got := selectedNames(s); len(got) != 2 || got[0] != "a.jpg" || got[1] != "c.txt" {
		t.Fatalf("selection after switching to tiles = %v", got)
	}
	if s.gridViewButton.Importance != widget.HighImportance {
		t.Fatal("grid button should be highlighted")
	}

	s.clickItem(2, 0)
	test.Tap(s.listViewButton)
	if s.viewMode != viewList || !s.list.Visible() || s.grid.Visible() {
		t.Fatal("list view should be restored")
	}
	if got := selectedNames(s); len(got) != 1 || got[0] != "b.mp4" {
		t.Fatalf("selection after switching back = %v", got)
	}
}
