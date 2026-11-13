package ui

import (
	"path"
	"strings"

	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type remotePickerRow struct {
	widget.BaseWidget
	icon   *widget.Icon
	label  *widget.Label
	open   *widget.Button
	onTap  func()
	onOpen func()
}

func newRemotePickerRow() *remotePickerRow {
	r := &remotePickerRow{
		icon:  widget.NewIcon(theme.FolderIcon()),
		label: widget.NewLabel(""),
	}
	r.open = widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		if r.onOpen != nil {
			r.onOpen()
		}
	})
	r.open.Importance = widget.LowImportance
	r.ExtendBaseWidget(r)
	return r
}

func (r *remotePickerRow) CreateRenderer() fyne.WidgetRenderer {
	content := container.NewBorder(nil, nil, r.icon, r.open, r.label)
	return widget.NewSimpleRenderer(container.NewPadded(content))
}

func (r *remotePickerRow) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

func (r *remotePickerRow) set(name string, selected bool) {
	r.label.SetText(name)
	if selected {
		r.icon.SetResource(theme.ConfirmIcon())
		r.label.TextStyle = fyne.TextStyle{Bold: true}
	} else {
		r.icon.SetResource(theme.FolderIcon())
		r.label.TextStyle = fyne.TextStyle{}
	}
	r.label.Refresh()
	r.icon.Refresh()
}

// remoteDirPicker browses folders on TeraBox so move and copy can pick their
// destination visually instead of typing a remote path.
type remoteDirPicker struct {
	window fyne.Window
	client *terabox.Client
	dialog *dialog.CustomDialog
	title  string
	action string
	onPick func(string)

	startDir string
	current  string
	entries  []*terabox.Item
	chosen   string

	pathEntry    *widget.Entry
	list         *widget.List
	summary      *widget.Label
	empty        *widget.Label
	actionButton *widget.Button
}

func newRemoteDirPicker(
	w fyne.Window,
	client *terabox.Client,
	startDir, title, action string,
	onPick func(string),
) *remoteDirPicker {
	p := &remoteDirPicker{
		window:   w,
		client:   client,
		title:    title,
		action:   action,
		onPick:   onPick,
		startDir: startDir,
	}

	p.pathEntry = widget.NewEntry()
	p.pathEntry.SetPlaceHolder("Путь на TeraBox")
	p.pathEntry.OnSubmitted = func(text string) { p.navigate(text) }

	upButton := widget.NewButtonWithIcon("", theme.MoveUpIcon(), p.goUp)
	selectCurrent := widget.NewButtonWithIcon("Выбрать текущую", theme.FolderIcon(), func() {
		if p.current != "" {
			p.choose(p.current)
		}
	})

	p.summary = widget.NewLabel("Папка назначения не выбрана")
	p.summary.Truncation = fyne.TextTruncateEllipsis
	p.actionButton = widget.NewButtonWithIcon(action, theme.ConfirmIcon(), p.confirm)
	p.actionButton.Importance = widget.HighImportance
	p.actionButton.Disable()

	p.empty = widget.NewLabel("В этой папке нет подпапок")
	p.empty.Alignment = fyne.TextAlignCenter

	p.list = widget.NewList(
		func() int { return len(p.entries) },
		func() fyne.CanvasObject { return newRemotePickerRow() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			p.updateRow(id, obj.(*remotePickerRow))
		},
	)

	nav := container.NewBorder(nil, nil, upButton, selectCurrent, p.pathEntry)
	hint := widget.NewLabelWithStyle("Клик по папке — выбрать, стрелка справа — открыть",
		fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
	top := container.NewVBox(nav, hint)
	bottom := container.NewBorder(nil, nil, p.summary, p.actionButton)
	content := container.NewBorder(top, bottom, nil, nil,
		container.NewStack(p.list, container.NewCenter(p.empty)))

	p.dialog = dialog.NewCustom(title, "Отмена", content, w)
	p.dialog.Resize(fyne.NewSize(900, 650))
	return p
}

func (p *remoteDirPicker) Show() {
	p.dialog.Show()
	if p.current == "" {
		p.navigate(p.startDir)
	}
}

func (p *remoteDirPicker) navigate(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	if !strings.HasPrefix(dir, "/") {
		dir = "/" + dir
	}
	dir = path.Clean(dir)

	p.current = dir
	p.pathEntry.SetText(dir)
	p.summary.SetText("Загрузка списка папок…")
	p.entries = nil
	p.list.Refresh()
	p.empty.Hide()

	go func() {
		items, err := p.client.List(terabox.ListOptions{RemoteDir: dir, OrderBy: terabox.OrderByName})
		fyne.Do(func() {
			if dir != p.current {
				return
			}
			if err != nil {
				dialog.ShowError(err, p.window)
				p.summary.SetText("Не удалось загрузить список папок")
				p.refreshEmpty()
				return
			}
			folders := make([]*terabox.Item, 0, len(items))
			for _, item := range items {
				if item.IsDir != 0 {
					folders = append(folders, item)
				}
			}
			p.entries = folders
			p.list.Refresh()
			p.updateSummary()
			p.refreshEmpty()
		})
	}()
}

func (p *remoteDirPicker) updateRow(id widget.ListItemID, row *remotePickerRow) {
	if int(id) < 0 || int(id) >= len(p.entries) {
		return
	}
	item := p.entries[id]
	row.set(item.Name, p.chosen == item.Path)
	row.onTap = func() { p.choose(item.Path) }
	row.onOpen = func() { p.navigate(item.Path) }
}

func (p *remoteDirPicker) goUp() {
	if p.current == "" {
		return
	}
	parent := path.Dir(p.current)
	if parent == p.current {
		return
	}
	p.navigate(parent)
}

func (p *remoteDirPicker) choose(destination string) {
	p.chosen = destination
	p.list.Refresh()
	p.updateSummary()
}

func (p *remoteDirPicker) updateSummary() {
	if p.chosen == "" {
		p.summary.SetText("Папка назначения не выбрана")
		p.actionButton.SetText(p.action)
		p.actionButton.Disable()
		return
	}
	p.summary.SetText("Куда: " + p.chosen)
	p.actionButton.SetText(p.action)
	p.actionButton.Enable()
}

func (p *remoteDirPicker) refreshEmpty() {
	if len(p.entries) == 0 {
		p.empty.Show()
	} else {
		p.empty.Hide()
	}
}

func (p *remoteDirPicker) confirm() {
	if p.chosen == "" {
		dialog.ShowInformation(p.title, "Выберите папку назначения.", p.window)
		return
	}
	destination := p.chosen
	p.dialog.Hide()
	p.onPick(destination)
}
