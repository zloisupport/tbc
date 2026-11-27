package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// viewMode selects how the current folder is shown on the drive page.
type viewMode int

const (
	viewList viewMode = iota
	viewGrid
)

// String is the name of the mode in the settings file.
func (m viewMode) String() string {
	if m == viewGrid {
		return "grid"
	}
	return "list"
}

// parseViewMode reads a mode saved by String; anything else is the list.
func parseViewMode(name string) viewMode {
	if name == "grid" {
		return viewGrid
	}
	return viewList
}

const (
	// tileThumbnailSize is the edge of the preview square in a grid tile.
	tileThumbnailSize = 96
	// tileIconSize is the fallback icon size in a tile without a preview.
	tileIconSize = 48
	tileWidth    = 128
	tileHeight   = tileThumbnailSize + 44
)

// buildGrid creates the tile view of s.items. It shares the selection
// handlers with the list, so actions work the same in both views.
func (s *uiState) buildGrid() *widget.GridWrap {
	grid := widget.NewGridWrap(
		func() int { return len(s.items) },
		func() fyne.CanvasObject {
			thumb := newThumbnailView(tileThumbnailSize, tileIconSize)
			name := widget.NewLabel("")
			name.Alignment = fyne.TextAlignCenter
			name.Truncation = fyne.TextTruncateEllipsis
			tile := container.NewBorder(nil, name, nil, nil, container.NewCenter(thumb))
			content := container.NewGridWrap(fyne.NewSize(tileWidth, tileHeight), tile)
			return newFileRow(content, s.clickItem, s.openItem)
		},
		func(id widget.GridWrapItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(s.items) {
				return
			}
			item := s.items[id]
			cell := obj.(*fileRow)
			cell.id = id
			tile := cell.content.(*fyne.Container).Objects[0].(*fyne.Container)
			thumb := tile.Objects[0].(*fyne.Container).Objects[0]
			s.updateThumbnailView(thumb, item)
			tile.Objects[1].(*widget.Label).SetText(item.Name)
			cell.setSelected(s.isSelected(item))
			cell.Refresh()
		},
	)
	// Keyboard selection in the grid (arrows + space) selects a single item.
	grid.OnSelected = func(id widget.GridWrapItemID) {
		grid.Unselect(id)
		s.selectOnly(id)
	}
	return grid
}

// setViewMode switches between the list and the tiles, keeping the
// selected item selected and in view.
func (s *uiState) setViewMode(mode viewMode) {
	if s.list == nil || s.grid == nil {
		s.viewMode = mode
		return
	}
	if mode == s.viewMode {
		s.updateViewButtons()
		return
	}
	s.viewMode = mode
	if s.settings != nil {
		s.settings.ViewMode = mode.String()
		s.saveSettings()
	}
	s.updateFolderViews()
	s.refreshItems()
	// The selection is kept by s.selection; bring the last clicked item
	// into view in the new layout.
	if s.anchor >= 0 && s.anchor < len(s.items) && len(s.selection) > 0 {
		if mode == viewGrid {
			s.grid.ScrollTo(s.anchor)
		} else {
			s.list.ScrollTo(s.anchor)
		}
	}
	s.updateViewButtons()
}

func (s *uiState) updateViewButtons() {
	if s.listViewButton == nil || s.gridViewButton == nil {
		return
	}
	s.listViewButton.Importance = widget.LowImportance
	s.gridViewButton.Importance = widget.LowImportance
	if s.viewMode == viewGrid {
		s.gridViewButton.Importance = widget.HighImportance
	} else {
		s.listViewButton.Importance = widget.HighImportance
	}
	s.listViewButton.Refresh()
	s.gridViewButton.Refresh()
}

// refreshItems redraws the visible view after s.items changed. The hidden
// view is redrawn when it is shown again.
func (s *uiState) refreshItems() {
	if s.viewMode == viewGrid && s.grid != nil {
		s.grid.Refresh()
		return
	}
	if s.list != nil {
		s.list.Refresh()
	}
}
