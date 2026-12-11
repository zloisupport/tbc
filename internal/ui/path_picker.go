package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type pathPickerMode int

const (
	pickFiles pathPickerMode = iota
	pickFolders
	pickDownloadFolder
)

func (m pathPickerMode) folderOnly() bool {
	return m == pickFolders || m == pickDownloadFolder
}

func (m pathPickerMode) singleFolder() bool {
	return m == pickDownloadFolder
}

func (m pathPickerMode) title() string {
	switch m {
	case pickFolders:
		return T("picker.title_upload_folders")
	case pickDownloadFolder:
		return T("picker.title_download_folder")
	default:
		return T("picker.title_upload_files")
	}
}

type pathEntry struct {
	uri  fyne.URI
	path string
	name string
	dir  bool
}

type pathPickerRow struct {
	widget.BaseWidget
	icon       *widget.Icon
	label      *widget.Label
	openButton *widget.Button
	onTap      func()
	onOpen     func()
}

func newPathPickerRow() *pathPickerRow {
	r := &pathPickerRow{
		icon:  widget.NewIcon(theme.DocumentIcon()),
		label: widget.NewLabel(""),
	}
	r.openButton = widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		if r.onOpen != nil {
			r.onOpen()
		}
	})
	r.openButton.Importance = widget.LowImportance
	r.ExtendBaseWidget(r)
	return r
}

func (r *pathPickerRow) CreateRenderer() fyne.WidgetRenderer {
	content := container.NewBorder(nil, nil, r.icon, r.openButton, r.label)
	return widget.NewSimpleRenderer(container.NewPadded(content))
}

func (r *pathPickerRow) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

func (r *pathPickerRow) set(entry pathEntry, selected bool) {
	r.label.SetText(entry.name)
	if selected {
		r.icon.SetResource(theme.ConfirmIcon())
		r.label.TextStyle = fyne.TextStyle{Bold: true}
	} else {
		r.label.TextStyle = fyne.TextStyle{}
		if entry.dir {
			r.icon.SetResource(theme.FolderIcon())
		} else {
			r.icon.SetResource(theme.DocumentIcon())
		}
	}
	if entry.dir {
		r.openButton.Show()
	} else {
		r.openButton.Hide()
	}
	r.label.Refresh()
	r.icon.Refresh()
}

// pathPicker is a small local file browser used for uploading files or folders
// and for choosing a download destination. Fyne's built-in file dialogs can
// only return a single item.
type pathPicker struct {
	window fyne.Window
	dialog *dialog.CustomDialog
	mode   pathPickerMode
	// onPick receives the chosen paths and the folder open in the picker.
	onPick func(paths []string, currentDir string)

	current fyne.ListableURI
	entries []pathEntry
	chosen  map[string]bool
	order   []string

	pathEntry    *widget.Entry
	list         *widget.List
	summary      *widget.Label
	actionButton *widget.Button
}

func newPathPicker(w fyne.Window, startDir string, mode pathPickerMode, onPick func(paths []string, currentDir string)) *pathPicker {
	p := &pathPicker{
		window: w,
		mode:   mode,
		onPick: onPick,
		chosen: make(map[string]bool),
	}

	p.pathEntry = widget.NewEntry()
	p.pathEntry.SetPlaceHolder(T("picker.path"))
	p.pathEntry.OnSubmitted = func(text string) { p.navigateTo(text, true) }

	upButton := widget.NewButtonWithIcon("", theme.MoveUpIcon(), p.goUp)

	p.summary = widget.NewLabel(p.summaryText())
	actionIcon := theme.UploadIcon()
	actionText := T("action.upload")
	if mode == pickDownloadFolder {
		actionIcon = theme.DownloadIcon()
		actionText = T("action.download")
	}
	p.actionButton = widget.NewButtonWithIcon(actionText, actionIcon, p.confirm)
	p.actionButton.Importance = widget.HighImportance
	p.actionButton.Disable()

	p.list = widget.NewList(
		func() int { return len(p.entries) },
		func() fyne.CanvasObject { return newPathPickerRow() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			p.updateRow(id, obj.(*pathPickerRow))
		},
	)

	var navRight fyne.CanvasObject
	if mode.folderOnly() {
		navRight = widget.NewButtonWithIcon(T("picker.choose_current"), theme.FolderIcon(), p.selectCurrent)
	}
	nav := container.NewBorder(nil, nil, upButton, navRight, p.pathEntry)
	top := container.NewVBox(nav)
	if mode.folderOnly() {
		hint := widget.NewLabelWithStyle(T("picker.hint"),
			fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
		top.Add(hint)
	}

	bottom := container.NewBorder(nil, nil, p.summary, p.actionButton)
	content := container.NewBorder(top, bottom, nil, nil, p.list)

	p.dialog = dialog.NewCustom(mode.title(), T("common.cancel"), content, w)
	p.dialog.Resize(fyne.NewSize(900, 650))

	if !p.navigateTo(startDir, false) {
		p.navigateTo(pathFallbackDir(), false)
	}

	return p
}

func (p *pathPicker) Show() {
	p.dialog.Show()
}

func pathFallbackDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

func (p *pathPicker) navigateTo(target string, notify bool) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		if notify {
			dialog.ShowError(err, p.window)
		}
		return false
	}
	info, err := os.Stat(abs)
	if err != nil {
		if notify {
			dialog.ShowError(err, p.window)
		}
		return false
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}

	dir, err := storage.ListerForURI(storage.NewFileURI(abs))
	if err != nil {
		if notify {
			dialog.ShowError(err, p.window)
		}
		return false
	}
	p.load(dir)
	return true
}

func (p *pathPicker) load(dir fyne.ListableURI) {
	uris, err := dir.List()
	if err != nil {
		dialog.ShowError(err, p.window)
		return
	}

	entries := make([]pathEntry, 0, len(uris))
	for _, uri := range uris {
		entry := pathEntry{uri: uri, path: localPath(uri), name: uri.Name()}
		if info, err := os.Stat(entry.path); err == nil {
			entry.dir = info.IsDir()
		}
		if p.mode.folderOnly() && !entry.dir {
			continue
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].dir != entries[j].dir {
			return entries[i].dir
		}
		return strings.ToLower(entries[i].name) < strings.ToLower(entries[j].name)
	})

	p.current = dir
	p.entries = entries
	p.pathEntry.SetText(localPath(dir))
	p.list.Refresh()
	p.list.ScrollToTop()
}

func (p *pathPicker) updateRow(id widget.ListItemID, row *pathPickerRow) {
	if id < 0 || id >= len(p.entries) {
		return
	}
	entry := p.entries[id]
	row.set(entry, p.chosen[entry.path])

	row.onOpen = nil
	if entry.dir {
		row.onOpen = func() { p.openDir(entry) }
	}

	if p.mode.folderOnly() {
		// Single click selects a folder, the arrow button on the right opens it.
		row.onTap = func() { p.toggle(entry.path) }
	} else if entry.dir {
		row.onTap = func() { p.openDir(entry) }
	} else {
		row.onTap = func() { p.toggle(entry.path) }
	}
}

func (p *pathPicker) openDir(entry pathEntry) {
	dir, err := storage.ListerForURI(entry.uri)
	if err != nil {
		dialog.ShowError(err, p.window)
		return
	}
	p.load(dir)
}

func (p *pathPicker) goUp() {
	parent, err := storage.Parent(p.current)
	if err != nil {
		return
	}
	dir, err := storage.ListerForURI(parent)
	if err != nil {
		return
	}
	p.load(dir)
}

func (p *pathPicker) selectCurrent() {
	if p.current != nil {
		p.toggle(localPath(p.current))
	}
}

func (p *pathPicker) toggle(path string) {
	if p.mode.singleFolder() {
		if p.chosen[path] {
			delete(p.chosen, path)
			p.order = nil
		} else {
			p.chosen = map[string]bool{path: true}
			p.order = []string{path}
		}
		p.list.Refresh()
		p.updateSummary()
		return
	}

	if p.chosen[path] {
		delete(p.chosen, path)
		for i, selected := range p.order {
			if selected == path {
				p.order = append(p.order[:i], p.order[i+1:]...)
				break
			}
		}
	} else {
		p.chosen[path] = true
		p.order = append(p.order, path)
	}
	p.list.Refresh()
	p.updateSummary()
}

func (p *pathPicker) summaryText() string {
	switch p.mode {
	case pickDownloadFolder:
		if len(p.order) == 0 {
			return T("picker.no_folder")
		}
		return T("picker.folder_prefix") + filepath.Base(p.order[0])
	case pickFolders:
		switch len(p.order) {
		case 0:
			return T("picker.no_folders")
		case 1:
			return T("picker.one_folder")
		default:
			return fmt.Sprintf(T("picker.n_folders"), len(p.order))
		}
	default:
		switch len(p.order) {
		case 0:
			return T("picker.no_files")
		case 1:
			return T("picker.one_file")
		default:
			return fmt.Sprintf(T("picker.n_files"), len(p.order))
		}
	}
}

func (p *pathPicker) updateSummary() {
	count := len(p.order)
	p.summary.SetText(p.summaryText())
	action := T("action.upload")
	if p.mode == pickDownloadFolder {
		action = T("action.download")
	}
	if count == 0 {
		p.actionButton.SetText(action)
		p.actionButton.Disable()
		return
	}
	if p.mode.singleFolder() {
		p.actionButton.SetText(action)
	} else {
		p.actionButton.SetText(fmt.Sprintf("%s (%d)", action, count))
	}
	p.actionButton.Enable()
}

func (p *pathPicker) confirm() {
	if len(p.order) == 0 {
		title := T("transfer.upload")
		message := T("picker.need_file")
		switch p.mode {
		case pickFolders:
			message = T("picker.need_folder")
		case pickDownloadFolder:
			title = T("transfer.download")
			message = T("picker.need_download_folder")
		}
		dialog.ShowInformation(title, message, p.window)
		return
	}
	paths := append([]string(nil), p.order...)
	currentDir := ""
	if p.current != nil {
		currentDir = localPath(p.current)
	}
	p.dialog.Hide()
	p.onPick(paths, currentDir)
}
