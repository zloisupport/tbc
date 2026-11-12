package ui

import (
	"context"
	"fmt"
	"image/color"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"tbc/internal/runner"
	"tbc/internal/terabox"
	"tbc/internal/util"
)

var (
	blue      = color.NRGBA{R: 0x1E, G: 0x88, B: 0xE5, A: 0xFF}
	blueLight = color.NRGBA{R: 0x42, G: 0xA5, B: 0xF5, A: 0xFF}
	blueDark  = color.NRGBA{R: 0x15, G: 0x65, B: 0xC0, A: 0xFF}
	green     = color.NRGBA{R: 0x4C, G: 0xAF, B: 0x50, A: 0xFF}
	grey      = color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xFF}
	white     = color.White
)

type uiState struct {
	app       fyne.App
	window    fyne.Window
	client    *terabox.Client
	items     []*terabox.Item
	selected  *terabox.Item
	back      []string
	forward   []string
	activity  []string
	busy      bool
	searching bool

	list       *widget.List
	pathButton *widget.Button
	search     *widget.Entry
	status     *widget.Label
	account    *canvas.Text
	quota      *canvas.Text
	taskButton *widget.Button
	openButton *widget.Button
	copyButton *widget.Button
	moveButton *widget.Button
	renameBtn  *widget.Button
	deleteBtn  *widget.Button
}

type fileRow struct {
	widget.BaseWidget
	content     fyne.CanvasObject
	id          widget.ListItemID
	lastID      widget.ListItemID
	lastTap     time.Time
	onTap       func(widget.ListItemID)
	onDoubleTap func(widget.ListItemID)
}

func newFileRow(content fyne.CanvasObject, onTap, onDoubleTap func(widget.ListItemID)) *fileRow {
	r := &fileRow{content: content, onTap: onTap, onDoubleTap: onDoubleTap}
	r.ExtendBaseWidget(r)
	return r
}

func (r *fileRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.content)
}

func (r *fileRow) Tapped(*fyne.PointEvent) {
	now := time.Now()
	if r.id == r.lastID && now.Sub(r.lastTap) <= 500*time.Millisecond {
		r.lastTap = time.Time{}
		if r.onDoubleTap != nil {
			r.onDoubleTap(r.id)
		}
		return
	}
	r.lastID = r.id
	r.lastTap = now
	if r.onTap != nil {
		r.onTap(r.id)
	}
}

// Run starts the desktop file manager and creates the TeraBox client from the
// same cookie and base-URL environment settings used by the CLI.
func Run() {
	a := app.New()
	w := a.NewWindow("TeraBox — tbc")
	w.Resize(fyne.NewSize(1100, 720))
	w.SetContent(container.NewCenter(container.NewVBox(
		widget.NewActivity(),
		widget.NewLabel("Подключение к TeraBox…"),
	)))
	w.Show()

	go func() {
		cookie, err := util.GetCookie("")
		if err != nil {
			fyne.Do(func() { dialog.ShowError(err, w) })
			return
		}
		client, err := terabox.NewClientWithBaseURL(cookie, "", nil)
		if err != nil {
			fyne.Do(func() { dialog.ShowError(err, w) })
			return
		}
		fyne.Do(func() {
			s := newUIState(a, w, client)
			w.SetContent(s.build())
			s.refresh()
			s.loadAccount()
		})
	}()
	w.ShowAndRun()
}

func newUIState(a fyne.App, w fyne.Window, client *terabox.Client) *uiState {
	return &uiState{app: a, window: w, client: client}
}

func (s *uiState) build() fyne.CanvasObject {
	s.account = canvas.NewText("TeraBox", white)
	s.account.TextSize = 16
	s.quota = canvas.NewText("Объём: загружается…", white)
	s.quota.TextSize = 11
	s.taskButton = widget.NewButtonWithIcon("Операции", theme.HistoryIcon(), s.showActivity)
	s.taskButton.Importance = widget.LowImportance

	header := s.buildHeader()
	toolbar := container.NewHBox(
		toolButton("Обновить", theme.ViewRefreshIcon(), s.refresh),
		toolButton("Загрузить", theme.UploadIcon(), s.upload),
		toolButton("Скачать", theme.DownloadIcon(), s.download),
	)
	s.openButton = toolButton("Открыть", theme.FolderOpenIcon(), s.openSelected)
	toolbar.Add(s.openButton)
	s.copyButton = toolButton("Копировать", theme.ContentCopyIcon(), s.copySelected)
	s.moveButton = toolButton("Переместить", theme.MoveUpIcon(), s.moveSelected)
	s.renameBtn = toolButton("Переименовать", theme.DocumentCreateIcon(), s.renameSelected)
	s.deleteBtn = toolButton("Удалить", theme.DeleteIcon(), s.deleteSelected)
	toolbar.Add(s.copyButton)
	toolbar.Add(s.moveButton)
	toolbar.Add(s.renameBtn)
	toolbar.Add(s.deleteBtn)
	toolbar.Add(toolButton("Новая папка", theme.FolderNewIcon(), s.makeDirectory))
	s.disableSelectionActions()

	s.search = widget.NewEntry()
	s.search.SetPlaceHolder("Поиск в текущей папке")
	s.search.OnSubmitted = func(text string) { s.searchFiles(text) }
	searchButton := widget.NewButtonWithIcon("Найти", theme.SearchIcon(), func() { s.searchFiles(s.search.Text) })
	clearSearch := widget.NewButton("Сбросить поиск", s.clearSearch)

	s.pathButton = widget.NewButtonWithIcon("/", theme.HomeIcon(), s.goHome)
	s.pathButton.Alignment = widget.ButtonAlignLeading
	backButton := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), s.goBack)
	forwardButton := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), s.goForward)
	pathRow := container.NewBorder(nil, nil,
		container.NewHBox(backButton, forwardButton), nil,
		s.pathButton,
	)
	searchRow := container.NewBorder(nil, nil, nil,
		container.NewHBox(searchButton, clearSearch), s.search)

	listHeader := container.NewBorder(nil, nil,
		canvas.NewText("Имя", grey),
		container.NewGridWithColumns(2, fixedText("Размер"), fixedText("Изменён")), nil)
	s.list = widget.NewList(
		func() int { return len(s.items) },
		func() fyne.CanvasObject {
			icon := widget.NewIcon(theme.FileIcon())
			name := widget.NewLabel("")
			name.Truncation = fyne.TextTruncateEllipsis
			size := widget.NewLabel("")
			modified := widget.NewLabel("")
			content := container.NewBorder(nil, nil, icon,
				container.NewGridWithColumns(2, size, modified), name)
			return newFileRow(content, func(id widget.ListItemID) {
				s.list.Select(id)
			}, func(id widget.ListItemID) {
				if int(id) >= 0 && int(id) < len(s.items) && s.items[id].IsDir != 0 {
					s.list.Select(id)
					s.openSelected()
				}
			})
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) >= len(s.items) {
				return
			}
			item := s.items[id]
			fileItem := obj.(*fileRow)
			fileItem.id = id
			row := fileItem.content.(*fyne.Container)
			row.Objects[1].(*widget.Icon).SetResource(iconFor(item))
			row.Objects[0].(*widget.Label).SetText(item.Name)
			right := row.Objects[2].(*fyne.Container)
			right.Objects[0].(*widget.Label).SetText(formatSize(uint64(item.Size), item.IsDir != 0))
			right.Objects[1].(*widget.Label).SetText(formatTime(item.Modified))
			fileItem.Refresh()
		},
	)
	s.list.OnSelected = func(id widget.ListItemID) {
		if int(id) >= 0 && int(id) < len(s.items) {
			s.selected = s.items[id]
			s.enableSelectionActions()
			s.status.SetText(fmt.Sprintf("Выбрано: %s", s.selected.Name))
		}
	}
	s.list.OnUnselected = func(id widget.ListItemID) {
		if s.selected != nil && int(id) < len(s.items) && s.items[id] == s.selected {
			s.selected = nil
			s.disableSelectionActions()
		}
	}

	s.status = widget.NewLabel("Загрузка списка…")
	content := container.NewBorder(
		container.NewVBox(toolbar, widget.NewSeparator(), pathRow, searchRow, widget.NewSeparator(), listHeader),
		s.status, nil, nil, s.list,
	)
	return container.NewBorder(header, nil, nil, nil, content)
}

func (s *uiState) buildHeader() fyne.CanvasObject {
	logoText := canvas.NewText("tbc", white)
	logoText.TextSize = 20
	logo := container.NewHBox(widget.NewIcon(theme.StorageIcon()), logoText)
	user := container.NewVBox(s.account, s.quota)
	left := container.NewHBox(logo, widget.NewIcon(theme.AccountIcon()), user)
	myDrive := widget.NewButtonWithIcon("Мой диск", theme.FolderIcon(), s.goHome)
	myDrive.Importance = widget.HighImportance
	center := container.NewHBox(myDrive)
	return container.NewStack(canvas.NewRectangle(blue), container.NewBorder(nil, nil,
		container.NewPadded(container.NewHBox(left, center)),
		container.NewPadded(s.taskButton), nil))
}

func toolButton(label string, icon fyne.Resource, action func()) *widget.Button {
	b := widget.NewButtonWithIcon(label, icon, action)
	b.Importance = widget.LowImportance
	return b
}

func fixedText(text string) fyne.CanvasObject {
	label := canvas.NewText(text, grey)
	return label
}

func iconFor(item *terabox.Item) fyne.Resource {
	if item.IsDir != 0 {
		return theme.FolderIcon()
	}
	return theme.FileIcon()
}

func (s *uiState) refresh() {
	if s.client == nil || s.busy {
		return
	}
	s.busy = true
	s.status.SetText("Загрузка списка…")
	currentPath := s.client.GetCwd()
	go func() {
		items, err := s.client.List(terabox.ListOptions{RemoteDir: currentPath, OrderBy: terabox.OrderByName})
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				dialog.ShowError(err, s.window)
				s.status.SetText("Не удалось загрузить список")
				return
			}
			s.items = items
			s.selected = nil
			s.list.UnselectAll()
			s.disableSelectionActions()
			s.list.Refresh()
			s.pathButton.SetText(currentPath)
			s.status.SetText(fmt.Sprintf("%d объектов", len(items)))
		})
	}()
}

func (s *uiState) loadAccount() {
	go func() {
		name, nameErr := s.client.GetDisplayName()
		quota, quotaErr := s.client.GetQuota()
		fyne.Do(func() {
			if nameErr == nil && name != "" {
				s.account.Text = name
				s.account.Refresh()
			}
			if quotaErr == nil && quota != nil {
				s.quota.Text = fmt.Sprintf("%s / %s", formatSize(quota.Used, false), formatSize(quota.Total, false))
				s.quota.Refresh()
			}
		})
	}()
}

func (s *uiState) enableSelectionActions() {
	s.openButton.Enable()
	s.copyButton.Enable()
	s.moveButton.Enable()
	s.renameBtn.Enable()
	s.deleteBtn.Enable()
}

func (s *uiState) disableSelectionActions() {
	if s.openButton != nil {
		s.openButton.Disable()
	}
	if s.copyButton != nil {
		s.copyButton.Disable()
	}
	if s.moveButton != nil {
		s.moveButton.Disable()
	}
	if s.renameBtn != nil {
		s.renameBtn.Disable()
	}
	if s.deleteBtn != nil {
		s.deleteBtn.Disable()
	}
}

func (s *uiState) runAction(title string, action func() error, after func()) {
	if s.busy {
		return
	}
	s.busy = true
	s.status.SetText(title + "…")
	progress := dialog.NewProgressInfinite(title, "Выполняется операция…", s.window)
	progress.Show()
	go func() {
		err := action()
		fyne.Do(func() {
			progress.Hide()
			s.busy = false
			if err != nil {
				dialog.ShowError(err, s.window)
				s.status.SetText("Ошибка: " + err.Error())
				return
			}
			s.addActivity(title)
			s.status.SetText(title + " — готово")
			if after != nil {
				after()
			}
		})
	}()
}

func (s *uiState) addActivity(text string) {
	s.activity = append([]string{time.Now().Format("15:04:05") + "  " + text}, s.activity...)
	s.taskButton.SetText(fmt.Sprintf("Операции (%d)", len(s.activity)))
}

func (s *uiState) showActivity() {
	rows := container.NewVBox()
	if len(s.activity) == 0 {
		rows.Add(widget.NewLabel("Операций пока нет"))
	} else {
		for _, line := range s.activity {
			rows.Add(widget.NewLabel(line))
		}
	}
	d := dialog.NewCustom("История операций", "Закрыть", container.NewVScroll(rows), s.window)
	d.Resize(fyne.NewSize(520, 380))
	d.Show()
}

func (s *uiState) navigate(destination string) {
	old := s.client.GetCwd()
	s.runAction("Открытие папки", func() error { return s.client.ChDir(destination) }, func() {
		if old != s.client.GetCwd() {
			s.back = append(s.back, old)
			s.forward = nil
		}
		s.searching = false
		s.search.SetText("")
		s.refresh()
	})
}

func (s *uiState) openSelected() {
	if s.selected == nil {
		return
	}
	if s.selected.IsDir == 0 {
		s.download()
		return
	}
	s.navigate(s.selected.Path)
}

func (s *uiState) goHome() {
	if s.client.GetCwd() == "/" {
		s.searching = false
		s.search.SetText("")
		s.refresh()
		return
	}
	s.navigate("/")
}

func (s *uiState) goBack() {
	if len(s.back) == 0 {
		return
	}
	old := s.client.GetCwd()
	target := s.back[len(s.back)-1]
	s.runAction("Назад", func() error { return s.client.ChDir(target) }, func() {
		s.back = s.back[:len(s.back)-1]
		s.forward = append(s.forward, old)
		s.refresh()
	})
}

func (s *uiState) goForward() {
	if len(s.forward) == 0 {
		return
	}
	old := s.client.GetCwd()
	target := s.forward[len(s.forward)-1]
	s.runAction("Вперёд", func() error { return s.client.ChDir(target) }, func() {
		s.forward = s.forward[:len(s.forward)-1]
		s.back = append(s.back, old)
		s.refresh()
	})
}

func (s *uiState) makeDirectory() {
	dialog.NewEntryDialog("Новая папка", "Имя папки", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		s.runAction("Создание папки", func() error {
			ok, err := s.client.MakeDir(name)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("не удалось создать папку")
			}
			return nil
		}, s.refresh)
	}, s.window).Show()
}

func (s *uiState) upload() {
	dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		if reader == nil {
			return
		}
		localFile := localPath(reader.URI())
		_ = reader.Close()
		destination := s.client.GetCwd()
		s.runAction("Загрузка файла", func() error {
			return runner.Upload(context.Background(), s.client, []string{localFile}, destination,
				&terabox.UploadOptions{MaxConcurrency: 5})
		}, s.refresh)
	}, s.window).Show()
}

func (s *uiState) download() {
	if s.selected == nil {
		return
	}
	item := s.selected
	dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		if folder == nil {
			return
		}
		destination := localPath(folder)
		s.runAction("Скачивание", func() error {
			return runner.Download(context.Background(), s.client, []string{item.Path}, destination,
				&terabox.DownloadOptions{DownloadChunkSize: 50 << 20, MaxConcurrency: 5})
		}, nil)
	}, s.window).Show()
}

func (s *uiState) copySelected() {
	s.transferSelected("Копирование", false)
}

func (s *uiState) moveSelected() {
	s.transferSelected("Перемещение", true)
}

func (s *uiState) transferSelected(title string, move bool) {
	if s.selected == nil {
		return
	}
	item := s.selected
	dialog.NewEntryDialog(title, "Папка назначения", func(destination string) {
		destination = strings.TrimSpace(destination)
		if destination == "" {
			return
		}
		s.runAction(title, func() error {
			var ok bool
			var err error
			if move {
				ok, err = s.client.Move([]string{item.Path}, destination, terabox.OpNone)
			} else {
				ok, err = s.client.Copy([]string{item.Path}, destination, terabox.OpNone)
			}
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("операция не выполнена")
			}
			return nil
		}, s.refresh)
	}, s.window).Show()
}

func (s *uiState) renameSelected() {
	if s.selected == nil {
		return
	}
	item := s.selected
	dialog.NewEntryDialog("Переименовать", "Новое имя", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || name == item.Name {
			return
		}
		destination := path.Join(path.Dir(item.Path), name)
		s.runAction("Переименование", func() error {
			ok, err := s.client.Move([]string{item.Path}, destination, terabox.OpNone)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("не удалось переименовать файл")
			}
			return nil
		}, s.refresh)
	}, s.window).Show()
}

func (s *uiState) deleteSelected() {
	if s.selected == nil {
		return
	}
	item := s.selected
	dialog.NewConfirm("Удалить", fmt.Sprintf("Удалить «%s»?", item.Name), func(ok bool) {
		if !ok {
			return
		}
		s.runAction("Удаление", func() error {
			removed, err := s.client.Remove([]string{item.Path})
			if err != nil {
				return err
			}
			if !removed {
				return fmt.Errorf("не удалось удалить объект")
			}
			return nil
		}, s.refresh)
	}, s.window).Show()
}

func (s *uiState) searchFiles(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		s.clearSearch()
		return
	}
	if s.busy {
		return
	}
	s.searching = true
	s.busy = true
	s.status.SetText("Поиск…")
	baseDir := s.client.GetCwd()
	go func() {
		found, err := s.client.Search(terabox.SearchOptions{Keyword: query, BaseDir: baseDir, OrderBy: terabox.OrderByName})
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				dialog.ShowError(err, s.window)
				s.status.SetText("Ошибка поиска")
				return
			}
			s.items = make([]*terabox.Item, 0, len(found))
			for i := range found {
				item := found[i]
				s.items = append(s.items, &item)
			}
			s.selected = nil
			s.list.UnselectAll()
			s.disableSelectionActions()
			s.list.Refresh()
			s.pathButton.SetText("Результаты: " + query)
			s.status.SetText(fmt.Sprintf("Найдено: %d", len(found)))
		})
	}()
}

func (s *uiState) clearSearch() {
	s.search.SetText("")
	if s.searching {
		s.searching = false
		s.refresh()
	}
}

func localPath(uri fyne.URI) string {
	p := uri.Path()
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

func formatSize(size uint64, isDir bool) string {
	if isDir {
		return "—"
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, suffix := range units {
		value /= unit
		if value < unit || suffix == "TB" {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return ""
}

func formatTime(unix uint) string {
	if unix == 0 {
		return "—"
	}
	return time.Unix(int64(unix), 0).Format("2006-01-02 15:04")
}
