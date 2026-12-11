package ui

import (
	"path"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	// recentFoldersMenuLimit is how many previous folders the ▾ menu lists.
	recentFoldersMenuLimit = 10
)

// rootFolderTitle() names the root folder in the path bar.
func rootFolderTitle() string { return T("nav.my_drive") }

// The navigation bar of the drive page, in one row:
//
//	[←][→][▾][⟳] [⌂ Мой диск ▸ Documents ▸ ][Поиск файлов        🔍] [≡][▦]
//
// The path and the search field are the same width.

// buildNavBar creates the navigation row above the file list.
func (s *uiState) buildNavBar() fyne.CanvasObject {
	s.backButton = navButton(theme.NavigateBackIcon(), s.goBack)
	s.forwardButton = navButton(theme.NavigateNextIcon(), s.goForward)
	s.recentButton = navButton(theme.MenuDropDownIcon(), nil)
	s.recentButton.OnTapped = s.showRecentFolders
	refresh := navButton(theme.ViewRefreshIcon(), s.refreshFromButton)

	s.breadcrumb = container.NewHBox()
	border := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	border.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	border.StrokeWidth = 1
	border.CornerRadius = theme.InputRadiusSize()
	breadcrumbBox := container.NewStack(border, container.NewHScroll(s.breadcrumb))
	s.setBreadcrumb("/")

	s.search = widget.NewEntry()
	s.search.SetPlaceHolder(T("search.placeholder"))
	s.search.OnSubmitted = func(text string) { s.searchFiles(text) }
	s.search.OnChanged = func(text string) {
		if strings.TrimSpace(text) == "" && s.searching {
			s.clearSearch()
		}
	}
	searchIcon := navButton(theme.SearchIcon(), func() { s.searchFiles(s.search.Text) })
	s.search.ActionItem = searchIcon

	s.listViewButton = navButton(theme.ListIcon(), func() { s.setViewMode(viewList) })
	s.gridViewButton = navButton(theme.GridIcon(), func() { s.setViewMode(viewGrid) })

	s.updateHistoryButtons()
	// The path and the search share the free width equally and get the
	// same height.
	return container.NewBorder(nil, nil,
		container.NewHBox(s.backButton, s.forwardButton, s.recentButton, refresh),
		container.NewHBox(s.listViewButton, s.gridViewButton),
		container.NewGridWithColumns(2, breadcrumbBox, s.search),
	)
}

func navButton(icon fyne.Resource, action func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, action)
	b.Importance = widget.LowImportance
	return b
}

// breadcrumbParts splits a TeraBox path into the folders leading to it,
// each with its full path, starting from the root.
func breadcrumbParts(dir string) (names, paths []string) {
	names = []string{rootFolderTitle()}
	paths = []string{"/"}
	current := "/"
	for _, part := range strings.Split(strings.Trim(path.Clean("/"+dir), "/"), "/") {
		if part == "" {
			continue
		}
		current = path.Join(current, part)
		names = append(names, part)
		paths = append(paths, current)
	}
	return names, paths
}

// setBreadcrumb shows dir as clickable folders: ⌂ Мой диск ▸ a ▸ b ▸
func (s *uiState) setBreadcrumb(dir string) {
	if s.breadcrumb == nil {
		return
	}
	names, paths := breadcrumbParts(dir)
	s.breadcrumb.RemoveAll()
	for i := range names {
		target := paths[i]
		var b *widget.Button
		if i == 0 {
			b = widget.NewButtonWithIcon(names[i], theme.HomeIcon(), s.goHome)
		} else {
			b = widget.NewButton(names[i], func() { s.navigate(target) })
		}
		b.Importance = widget.LowImportance
		s.breadcrumb.Add(b)
		s.breadcrumb.Add(widget.NewIcon(theme.MenuExpandIcon()))
	}
	s.breadcrumb.Refresh()
}

// setBreadcrumbText shows a plain title, such as search results, in place
// of the folders.
func (s *uiState) setBreadcrumbText(text string) {
	if s.breadcrumb == nil {
		return
	}
	s.breadcrumb.RemoveAll()
	home := widget.NewButtonWithIcon(rootFolderTitle(), theme.HomeIcon(), s.goHome)
	home.Importance = widget.LowImportance
	s.breadcrumb.Add(home)
	s.breadcrumb.Add(widget.NewIcon(theme.MenuExpandIcon()))
	s.breadcrumb.Add(widget.NewLabel(text))
	s.breadcrumb.Refresh()
}

// updateHistoryButtons enables ←, → and ▾ only when there is somewhere to go.
func (s *uiState) updateHistoryButtons() {
	enable := func(b *widget.Button, on bool) {
		if b == nil {
			return
		}
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	enable(s.backButton, len(s.back) > 0)
	enable(s.forwardButton, len(s.forward) > 0)
	enable(s.recentButton, len(s.back) > 0)
}

// showRecentFolders opens the ▾ menu with the previous folders, newest first.
func (s *uiState) showRecentFolders() {
	if len(s.back) == 0 || s.recentButton == nil {
		return
	}
	var items []*fyne.MenuItem
	for i := len(s.back) - 1; i >= 0 && len(items) < recentFoldersMenuLimit; i-- {
		idx := i
		names, _ := breadcrumbParts(s.back[idx])
		items = append(items, fyne.NewMenuItem(names[len(names)-1]+"  —  "+s.back[idx], func() { s.goBackTo(idx) }))
	}
	canvasObj := fyne.CurrentApp().Driver().CanvasForObject(s.recentButton)
	if canvasObj == nil {
		return
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(s.recentButton)
	pos = pos.Add(fyne.NewPos(0, s.recentButton.Size().Height))
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), canvasObj, pos)
}

// goBackTo returns to s.back[idx], as if ← was pressed several times.
func (s *uiState) goBackTo(idx int) {
	if idx < 0 || idx >= len(s.back) {
		return
	}
	target := s.back[idx]
	s.openFolder(target, func(old string) {
		s.forward = append(s.forward, old)
		for j := len(s.back) - 1; j > idx; j-- {
			s.forward = append(s.forward, s.back[j])
		}
		s.back = s.back[:idx]
	})
}
