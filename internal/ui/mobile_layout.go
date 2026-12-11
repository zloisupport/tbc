package ui

// The phone layout of the main window. The desktop layout (build) puts a
// wide toolbar, the path and the search on top and a table below; on a
// narrow touch screen the program instead shows
//   - a compact header with the account,
//   - a row of icon-only actions with the rest in a "⋮" menu,
//   - the path with ← and ↻, and the search on demand,
//   - two-line rows (name; size · date) that are easy to tap,
//   - a bottom bar to switch between the drive, transfers and history.
//
// Touch selection: a tap opens a folder or selects a file; a long press
// selects any item; while something is selected, taps add or remove items.

import (
	"tbc/assets"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// mobileRowThumb is the preview size in the phone list.
const mobileRowThumb = 44

func iconButton(icon fyne.Resource, action func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, action)
	b.Importance = widget.LowImportance
	return b
}

// tapItemMobile is a tap on a row or tile on a touch screen.
func (s *uiState) tapItemMobile(id int) {
	if id < 0 || id >= len(s.items) {
		return
	}
	if len(s.selectedItems()) > 0 {
		s.clickItem(id, fyne.KeyModifierControl) // selection mode: toggle
		return
	}
	if s.items[id].IsDir != 0 || canPreview(s.items[id]) {
		s.selectOnly(id)
		s.openSelected()
		return
	}
	s.clickItem(id, fyne.KeyModifierControl)
}

// longPressItemMobile selects (or deselects) any item, folders included.
func (s *uiState) longPressItemMobile(id int) {
	if id >= 0 && id < len(s.items) {
		s.clickItem(id, fyne.KeyModifierControl)
	}
}

func (s *uiState) newMobileFileRow(content fyne.CanvasObject) *fileRow {
	r := newFileRow(content, func(id widget.ListItemID, _ fyne.KeyModifier) { s.tapItemMobile(id) }, nil)
	r.onSecondary = s.longPressItemMobile
	return r
}

func (s *uiState) buildMobileList() *widget.List {
	list := widget.NewList(
		func() int { return len(s.items) },
		func() fyne.CanvasObject {
			thumb := newThumbnailView(mobileRowThumb, theme.IconInlineSize()*1.5)
			name := widget.NewLabel("")
			name.Truncation = fyne.TextTruncateEllipsis
			details := canvas.NewText("", grey)
			details.TextSize = theme.CaptionTextSize()
			text := container.NewVBox(name, container.NewPadded(details))
			content := container.NewBorder(nil, nil, thumb, nil, text)
			return s.newMobileFileRow(content)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) >= len(s.items) {
				return
			}
			item := s.items[id]
			row := obj.(*fileRow)
			row.id = id
			content := row.content.(*fyne.Container)
			text := content.Objects[0].(*fyne.Container)
			s.updateThumbnailView(content.Objects[1], item)
			text.Objects[0].(*widget.Label).SetText(item.Name)
			details := text.Objects[1].(*fyne.Container).Objects[0].(*canvas.Text)
			info := formatTime(item.Modified)
			if item.IsDir == 0 {
				info = formatSize(uint64(item.Size), false) + "  ·  " + info
			}
			details.Text = info
			details.Refresh()
			row.setSelected(s.isSelected(item))
			row.Refresh()
		},
	)
	list.OnSelected = func(id widget.ListItemID) {
		list.Unselect(id)
		s.tapItemMobile(id)
	}
	return list
}

func (s *uiState) buildMobileGrid() *widget.GridWrap {
	grid := widget.NewGridWrap(
		func() int { return len(s.items) },
		func() fyne.CanvasObject {
			thumb := newThumbnailView(tileThumbnailSize*0.8, tileIconSize)
			name := widget.NewLabel("")
			name.Alignment = fyne.TextAlignCenter
			name.Truncation = fyne.TextTruncateEllipsis
			tile := container.NewBorder(nil, name, nil, nil, container.NewCenter(thumb))
			content := container.NewGridWrap(fyne.NewSize(tileWidth*0.8, tileHeight*0.85), tile)
			return s.newMobileFileRow(content)
		},
		func(id widget.GridWrapItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(s.items) {
				return
			}
			item := s.items[id]
			cell := obj.(*fileRow)
			cell.id = id
			tile := cell.content.(*fyne.Container).Objects[0].(*fyne.Container)
			s.updateThumbnailView(tile.Objects[0].(*fyne.Container).Objects[0], item)
			tile.Objects[1].(*widget.Label).SetText(item.Name)
			cell.setSelected(s.isSelected(item))
			cell.Refresh()
		},
	)
	grid.OnSelected = func(id widget.GridWrapItemID) {
		grid.Unselect(id)
		s.tapItemMobile(id)
	}
	return grid
}

func (s *uiState) buildMobileHeader() fyne.CanvasObject {
	avatar := canvas.NewImageFromResource(assets.Head)
	avatar.FillMode = canvas.ImageFillContain
	avatar.SetMinSize(fyne.NewSquareSize(32))
	user := container.NewVBox(s.account, s.quota)
	return container.NewStack(canvas.NewRectangle(blue),
		container.NewPadded(container.NewHBox(container.NewCenter(avatar), user)))
}

// buildMobile is the phone counterpart of build.
func (s *uiState) buildMobile() fyne.CanvasObject {
	s.account = canvas.NewText("TeraBox", white)
	s.account.TextSize = 15
	s.quota = canvas.NewText(T("account.quota_loading"), white)
	s.quota.TextSize = 11

	// Actions: the frequent ones as icons, the rest in the "⋮" menu.
	upload := iconButton(theme.UploadIcon(), s.upload)
	s.downloadButton = iconButton(theme.DownloadIcon(), s.download)
	s.copyButton = iconButton(theme.ContentCopyIcon(), s.copySelected)
	s.moveButton = iconButton(theme.MoveUpIcon(), s.moveSelected)
	s.renameBtn = iconButton(theme.DocumentCreateIcon(), s.renameSelected)
	s.deleteBtn = iconButton(theme.DeleteIcon(), s.deleteSelected)
	var more *widget.Button
	more = iconButton(theme.MoreVerticalIcon(), func() {
		items := []*fyne.MenuItem{
			fyne.NewMenuItem(T("action.new_folder"), s.makeDirectory),
			fyne.NewMenuItem(T("action.select_all"), s.selectAll),
			fyne.NewMenuItem(T("action.clear_selection"), s.clearSelection),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(T("view.list_menu"), func() { s.setViewMode(viewList) }),
			fyne.NewMenuItem(T("view.grid_menu"), func() { s.setViewMode(viewGrid) }),
			fyne.NewMenuItemSeparator(),
		}
		menu := fyne.NewMenu("", append(items, s.menuItems()...)...)
		widget.ShowPopUpMenuAtRelativePosition(menu, s.window.Canvas(),
			fyne.NewPos(0, more.Size().Height), more)
	})
	actions := container.NewHBox(upload, s.downloadButton, s.copyButton, s.moveButton,
		s.renameBtn, s.deleteBtn, layout.NewSpacer(), more)
	s.updateSelectionActions(0)

	// buildNavBar creates the navigation widgets (and their state); only
	// some of them are placed here.
	s.buildNavBar()
	border := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	border.CornerRadius = theme.InputRadiusSize()
	path := container.NewStack(border, container.NewHScroll(s.breadcrumb))
	searchRow := container.NewBorder(nil, nil, nil,
		iconButton(theme.CancelIcon(), func() {}), s.search)
	searchRow.Hide()
	closeSearch := searchRow.Objects[1].(*widget.Button)
	closeSearch.OnTapped = func() {
		s.search.SetText("")
		s.clearSearch()
		searchRow.Hide()
	}
	searchToggle := iconButton(theme.SearchIcon(), func() {
		searchRow.Show()
		s.window.Canvas().Focus(s.search)
	})
	nav := container.NewBorder(nil, nil,
		container.NewHBox(s.backButton, iconButton(theme.ViewRefreshIcon(), s.refreshFromButton)),
		searchToggle, path)

	s.list = s.buildMobileList()
	s.grid = s.buildMobileGrid()
	s.status = widget.NewLabel(T("folder.loading_list"))
	s.status.Truncation = fyne.TextTruncateEllipsis
	s.status.SizeName = theme.SizeNameCaptionText

	s.drivePage = container.NewBorder(
		container.NewVBox(actions, nav, searchRow, widget.NewSeparator()),
		s.status, nil, nil,
		container.NewStack(newEmptyAreaTapper(s.clearSelection), s.list, s.grid, s.buildFolderStatePane()),
	)
	s.updateFolderViews()
	s.updateViewButtons()
	s.operationsPage = s.buildOperationsPage()
	s.operationsPage.Hide()
	pages := container.NewStack(s.drivePage, s.operationsPage, s.historyPage)

	// Bottom navigation, as usual in phone apps.
	drive := widget.NewButtonWithIcon(T("nav.drive"), theme.FolderIcon(), s.showDrive)
	s.downloadsButton = widget.NewButtonWithIcon(T("nav.transfers"), theme.DownloadIcon(), s.showDownloads)
	s.historyButton = widget.NewButtonWithIcon(T("nav.history"), theme.HistoryIcon(), s.showHistory)
	for _, b := range []*widget.Button{drive, s.downloadsButton, s.historyButton} {
		b.Importance = widget.LowImportance
	}
	bottom := container.NewVBox(widget.NewSeparator(),
		container.NewGridWithColumns(3, drive, s.downloadsButton, s.historyButton))

	s.bindSelectionKeys()
	return container.NewBorder(s.buildMobileHeader(), bottom, nil, nil, pages)
}

// fitDialog limits a dialog size to the window, for small screens.
func fitDialog(w fyne.Window, want fyne.Size) fyne.Size {
	if w == nil || w.Canvas() == nil {
		return want
	}
	have := w.Canvas().Size()
	if have.Width <= 0 || have.Height <= 0 {
		return want
	}
	return fyne.NewSize(min(want.Width, have.Width*0.95), min(want.Height, have.Height*0.9))
}
