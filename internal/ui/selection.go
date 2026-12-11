package ui

import (
	"fmt"
	"image/color"
	"strings"

	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// The drive page keeps its own selection instead of the single-item
// selection of widget.List and widget.GridWrap, so that several files can be
// picked with Ctrl and Shift and the selection survives switching views.
// Items are keyed by remote path, which is unique within a listing.

func (s *uiState) isSelected(item *terabox.Item) bool {
	return item != nil && s.selection[item.Path]
}

// selectedItems returns the selected items in display order.
func (s *uiState) selectedItems() []*terabox.Item {
	if len(s.selection) == 0 {
		return nil
	}
	items := make([]*terabox.Item, 0, len(s.selection))
	for _, item := range s.items {
		if s.selection[item.Path] {
			items = append(items, item)
		}
	}
	return items
}

// singleSelected returns the selected item when exactly one is selected.
func (s *uiState) singleSelected() *terabox.Item {
	items := s.selectedItems()
	if len(items) != 1 {
		return nil
	}
	return items[0]
}

// clickItem applies a click on row id: a plain click selects only that
// item, Ctrl (Cmd on macOS) toggles it, Shift selects the range from the
// last clicked item, and Ctrl+Shift adds that range.
func (s *uiState) clickItem(id int, mod fyne.KeyModifier) {
	if id < 0 || id >= len(s.items) {
		return
	}
	toggle := mod&(fyne.KeyModifierControl|fyne.KeyModifierSuper) != 0
	extend := mod&fyne.KeyModifierShift != 0
	if s.selection == nil {
		s.selection = make(map[string]bool)
	}

	switch {
	case extend && s.anchor >= 0 && s.anchor < len(s.items):
		if !toggle {
			clear(s.selection)
		}
		from, to := s.anchor, id
		if from > to {
			from, to = to, from
		}
		for i := from; i <= to; i++ {
			s.selection[s.items[i].Path] = true
		}
		// The anchor stays put so the range can be adjusted with more
		// Shift-clicks, as in desktop file managers.
	case toggle:
		key := s.items[id].Path
		if s.selection[key] {
			delete(s.selection, key)
		} else {
			s.selection[key] = true
		}
		s.anchor = id
	default:
		clear(s.selection)
		s.selection[s.items[id].Path] = true
		s.anchor = id
	}
	s.selectionChanged()
}

func (s *uiState) selectOnly(id int) {
	s.clickItem(id, 0)
}

func (s *uiState) selectAll() {
	if len(s.items) == 0 {
		return
	}
	if s.selection == nil {
		s.selection = make(map[string]bool, len(s.items))
	}
	for _, item := range s.items {
		s.selection[item.Path] = true
	}
	if s.anchor < 0 {
		s.anchor = 0
	}
	s.selectionChanged()
}

// clearSelection drops the selection, e.g. after the listing was replaced.
func (s *uiState) clearSelection() {
	clear(s.selection)
	s.anchor = -1
	s.selectionChanged()
}

// selectionChanged redraws the rows and updates the toolbar and status line.
func (s *uiState) selectionChanged() {
	items := s.selectedItems()
	s.updateSelectionActions(len(items))
	s.refreshItems()
	if s.status == nil {
		return
	}
	switch len(items) {
	case 0:
		if len(s.items) > 0 {
			s.status.SetText(fmt.Sprintf(T("folder.count"), len(s.items)))
		}
	case 1:
		s.status.SetText(T("selection.one") + items[0].Name)
	default:
		var total uint64
		files := 0
		for _, item := range items {
			if item.IsDir == 0 {
				total += uint64(item.Size)
				files++
			}
		}
		text := fmt.Sprintf(T("selection.many"), len(items))
		if files > 0 {
			text += T("selection.files_size") + formatSize(total, false)
		}
		s.status.SetText(text)
	}
}

// updateSelectionActions enables the toolbar actions that fit the number
// of selected items: open and rename need exactly one.
func (s *uiState) updateSelectionActions(count int) {
	open := false
	if count == 1 {
		item := s.singleSelected()
		open = item != nil && (item.IsDir != 0 || canPreview(item))
	}
	setButtonEnabled(s.openButton, open)
	setButtonEnabled(s.renameBtn, count == 1)
	setButtonEnabled(s.downloadButton, count > 0)
	setButtonEnabled(s.copyButton, count > 0)
	setButtonEnabled(s.moveButton, count > 0)
	setButtonEnabled(s.deleteBtn, count > 0)
}

func setButtonEnabled(b *widget.Button, enabled bool) {
	if b == nil {
		return
	}
	if enabled {
		b.Enable()
	} else {
		b.Disable()
	}
}

// selectionTitle names a selection in dialogs and operation history.
func selectionTitle(items []*terabox.Item) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0].Name
	default:
		return fmt.Sprintf("%s (+%d)", items[0].Name, len(items)-1)
	}
}

func selectionPaths(items []*terabox.Item) []string {
	paths := make([]string, len(items))
	for i, item := range items {
		paths[i] = item.Path
	}
	return paths
}

// deleteConfirmText lists up to five names so a multi-item delete can be
// checked before it is confirmed.
func deleteConfirmText(items []*terabox.Item) string {
	if len(items) == 1 {
		return fmt.Sprintf(T("delete.confirm_one"), items[0].Name)
	}
	const shown = 5
	var b strings.Builder
	fmt.Fprintf(&b, T("delete.confirm_many"), len(items))
	for i, item := range items {
		if i == shown {
			fmt.Fprintf(&b, T("delete.and_more"), len(items)-shown)
			break
		}
		fmt.Fprintf(&b, "\n• %s", item.Name)
	}
	return b.String()
}

// bindSelectionKeys adds the file-manager shortcuts of the drive page:
// Ctrl+A (Cmd+A) selects everything, Esc clears the selection and Delete
// asks to delete the selected items. A focused text field keeps its own
// handling of these keys, because Fyne gives it the key first.
func (s *uiState) bindSelectionKeys() {
	if s.window == nil {
		return
	}
	c := s.window.Canvas()
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyA, Modifier: fyne.KeyModifierShortcutDefault},
		func(fyne.Shortcut) {
			if s.drivePage != nil && s.drivePage.Visible() {
				s.selectAll()
			}
		})
	c.SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if s.preview != nil && s.preview.typedKey(ev) {
			return
		}
		if s.drivePage == nil || !s.drivePage.Visible() {
			return
		}
		switch ev.Name {
		case fyne.KeyEscape:
			s.clearSelection()
		case fyne.KeyDelete:
			s.deleteSelected()
		}
	})
}

// emptyAreaTapper lies under the list and the tiles. Rows and tiles handle
// their own taps, so it only receives clicks on the empty space around
// them, which clear the selection as in desktop file managers.
type emptyAreaTapper struct {
	widget.BaseWidget
	onTap func()
}

func newEmptyAreaTapper(onTap func()) *emptyAreaTapper {
	t := &emptyAreaTapper{onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *emptyAreaTapper) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (t *emptyAreaTapper) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}
