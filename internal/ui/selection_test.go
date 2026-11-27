package ui

import (
	"reflect"
	"strings"
	"testing"

	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestClickSelectsSingleItem(t *testing.T) {
	s := newDriveTestState(t)
	s.clickItem(1, 0)
	s.clickItem(2, 0)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"b.mp4"}) {
		t.Fatalf("selected = %v", got)
	}
	if s.status.Text != "Выбрано: b.mp4" {
		t.Fatalf("status = %q", s.status.Text)
	}
}

func TestCtrlClickTogglesItems(t *testing.T) {
	s := newDriveTestState(t)
	s.clickItem(0, 0)
	s.clickItem(2, fyne.KeyModifierControl)
	s.clickItem(3, fyne.KeyModifierControl)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"Photos", "b.mp4", "c.txt"}) {
		t.Fatalf("selected = %v", got)
	}
	s.clickItem(2, fyne.KeyModifierControl)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"Photos", "c.txt"}) {
		t.Fatalf("after toggle off = %v", got)
	}
	// Cmd on macOS behaves like Ctrl.
	s.clickItem(1, fyne.KeyModifierSuper)
	if got := selectedNames(s); len(got) != 3 {
		t.Fatalf("after Cmd-click = %v", got)
	}
}

func TestShiftClickSelectsRange(t *testing.T) {
	s := newDriveTestState(t)
	s.clickItem(3, 0)
	s.clickItem(1, fyne.KeyModifierShift)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"a.jpg", "b.mp4", "c.txt"}) {
		t.Fatalf("range = %v", got)
	}
	// A second Shift-click re-anchors on the first click, not the last one.
	s.clickItem(2, fyne.KeyModifierShift)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"b.mp4", "c.txt"}) {
		t.Fatalf("adjusted range = %v", got)
	}
	// Ctrl+Shift adds a range to the existing selection.
	s.clickItem(0, fyne.KeyModifierControl)
	s.clickItem(0, fyne.KeyModifierControl|fyne.KeyModifierShift)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"Photos", "b.mp4", "c.txt"}) {
		t.Fatalf("ctrl+shift range = %v", got)
	}
}

func TestToolbarFollowsSelectionCount(t *testing.T) {
	s := newDriveTestState(t)
	check := func(stage string, open, rename, bulk bool) {
		t.Helper()
		if s.openButton.Disabled() == open || s.renameBtn.Disabled() == rename {
			t.Errorf("%s: open enabled=%v rename enabled=%v", stage, !s.openButton.Disabled(), !s.renameBtn.Disabled())
		}
		for name, b := range map[string]interface{ Disabled() bool }{
			"download": s.downloadButton, "copy": s.copyButton, "move": s.moveButton, "delete": s.deleteBtn,
		} {
			if b.Disabled() == bulk {
				t.Errorf("%s: %s enabled=%v, want %v", stage, name, !b.Disabled(), bulk)
			}
		}
	}
	check("nothing selected", false, false, false)
	s.clickItem(1, 0)
	check("one selected", true, true, true)
	s.clickItem(2, fyne.KeyModifierControl)
	check("two selected", false, false, true)
	if !strings.HasPrefix(s.status.Text, "Выбрано объектов: 2") || !strings.Contains(s.status.Text, "300 B") {
		t.Errorf("status = %q", s.status.Text)
	}
	s.clearSelection()
	check("cleared", false, false, false)
}

func TestSelectAllAndKeys(t *testing.T) {
	s := newDriveTestState(t)
	test.Tap(findIconButton(t, s, theme.CheckButtonCheckedIcon()))
	if got := selectedNames(s); len(got) != 4 {
		t.Fatalf("select all = %v", got)
	}
	s.window.Canvas().(interface {
		OnTypedKey() func(*fyne.KeyEvent)
	}).OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if got := selectedNames(s); len(got) != 0 {
		t.Fatalf("after Esc = %v", got)
	}
}

func TestSelectionClearedWhenListingChanges(t *testing.T) {
	s := newDriveTestState(t)
	s.selectAll()
	s.items = []*terabox.Item{{Name: "other", Path: "/other"}}
	s.clearSelection()
	if len(s.selectedItems()) != 0 || s.anchor != -1 {
		t.Fatal("selection should be empty for a new listing")
	}
	// A stale anchor must not panic on Shift-click.
	s.anchor = 10
	s.clickItem(0, fyne.KeyModifierShift)
	if got := selectedNames(s); !reflect.DeepEqual(got, []string{"other"}) {
		t.Fatalf("selected = %v", got)
	}
}

func TestDeleteConfirmText(t *testing.T) {
	one := []*terabox.Item{{Name: "a.jpg"}}
	if got := deleteConfirmText(one); got != "Удалить «a.jpg»?" {
		t.Fatalf("single = %q", got)
	}
	var many []*terabox.Item
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		many = append(many, &terabox.Item{Name: n})
	}
	got := deleteConfirmText(many)
	if !strings.HasPrefix(got, "Удалить объекты (7)?") || !strings.Contains(got, "• 5") ||
		strings.Contains(got, "• 6") || !strings.Contains(got, "…и ещё 2") {
		t.Fatalf("many = %q", got)
	}
	if selectionTitle(many) != "1 (+6)" {
		t.Fatalf("title = %q", selectionTitle(many))
	}
}

// findIconButton returns the drive-page button showing the given icon.
func findIconButton(t *testing.T, s *uiState, icon fyne.Resource) *widget.Button {
	t.Helper()
	var walk func(fyne.CanvasObject) *widget.Button
	walk = func(o fyne.CanvasObject) *widget.Button {
		switch v := o.(type) {
		case *widget.Button:
			if v.Icon != nil && v.Icon.Name() == icon.Name() {
				return v
			}
		case *fyne.Container:
			for _, child := range v.Objects {
				if b := walk(child); b != nil {
					return b
				}
			}
		}
		return nil
	}
	if b := walk(s.drivePage); b != nil {
		return b
	}
	t.Fatalf("button with icon %q not found", icon.Name())
	return nil
}

func TestTapOnEmptyAreaClearsSelection(t *testing.T) {
	for _, mode := range []viewMode{viewList, viewGrid} {
		s := newDriveTestState(t)
		s.setViewMode(mode)
		c := s.window.Canvas()

		// A tap on an item goes to the item, not to the empty-area layer.
		s.selectAll()
		test.TapCanvas(c, centerOf(s, 1))
		if got := selectedNames(s); !reflect.DeepEqual(got, []string{"a.jpg"}) {
			t.Fatalf("mode %d: tap on item selected %v", mode, got)
		}

		// Below the last row / tile there is only empty space.
		var view fyne.CanvasObject = s.list
		if mode == viewGrid {
			view = s.grid
		}
		area := fyne.CurrentApp().Driver().AbsolutePositionForObject(view)
		empty := fyne.NewPos(area.X+view.Size().Width/2, area.Y+view.Size().Height-10)
		test.TapCanvas(c, empty)
		if got := selectedNames(s); len(got) != 0 {
			t.Fatalf("mode %d: tap on empty area left %v selected", mode, got)
		}
	}
}

// centerOf returns the canvas position of the middle of row or tile id.
func centerOf(s *uiState, id int) fyne.Position {
	var found fyne.CanvasObject
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if found != nil || !o.Visible() {
			return
		}
		if r, ok := o.(*fileRow); ok && r.id == id {
			found = r
			return
		}
		if w, ok := o.(fyne.Widget); ok {
			for _, child := range test.WidgetRenderer(w).Objects() {
				walk(child)
			}
		}
		if cont, ok := o.(*fyne.Container); ok {
			for _, child := range cont.Objects {
				walk(child)
			}
		}
	}
	walk(s.drivePage)
	if found == nil {
		panic("item not rendered")
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(found)
	return pos.Add(fyne.NewPos(found.Size().Width/2, found.Size().Height/2))
}
