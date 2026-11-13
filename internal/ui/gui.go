package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"tbc/internal/runner"
	"tbc/internal/terabox"
	"tbc/internal/util"
	"tbc/build/icon"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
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
	app             fyne.App
	window          fyne.Window
	client          *terabox.Client
	downloadDir     string
	items           []*terabox.Item
	selected        *terabox.Item
	back            []string
	forward         []string
	history         []operation
	transfers       []operation
	downloadQueue   []downloadJob
	nextTransferID  int
	downloadRunning bool
	busy            bool
	preparingUpload bool
	searching       bool

	selectedTransferID   int
	uploadFilesIndex     int
	uploadFiles          []runner.PlannedUpload
	uploadFilesDest      string
	uploadFilesSelection *uploadSelection
	uploadFilesFor       int
	uploadFilesHeader    *widget.Label
	uploadFilesDestLbl   *widget.Label
	uploadFilesEmpty     *widget.Label
	uploadFilesList      *widget.List

	list            *widget.List
	pathButton      *widget.Button
	search          *widget.Entry
	status          *widget.Label
	account         *canvas.Text
	quota           *canvas.Text
	downloadsButton *widget.Button
	historyButton   *widget.Button
	openButton      *widget.Button
	copyButton      *widget.Button
	moveButton      *widget.Button
	renameBtn       *widget.Button
	deleteBtn       *widget.Button
	drivePage       fyne.CanvasObject
	operationsPage  fyne.CanvasObject
	historyPage     fyne.CanvasObject
	downloadsList   *widget.List
	historyList     *widget.List
	downloadsEmpty  *widget.Label
	historyEmpty    *widget.Label
}

type operation struct {
	id           int
	started      time.Time
	title        string
	fileName     string
	status       string
	percent      float64
	hasPercent   bool
	cancel       context.CancelFunc
	historyIndex int

	uploadPlan        []runner.PlannedUpload
	uploadDestination string
	uploadSelection   *uploadSelection
}

type uploadSelection struct {
	mu       sync.Mutex
	enabled  map[string]bool
	statuses map[string]string
}

func newUploadSelection(plan []runner.PlannedUpload) *uploadSelection {
	selection := &uploadSelection{
		enabled:  make(map[string]bool, len(plan)),
		statuses: make(map[string]string, len(plan)),
	}
	for _, item := range plan {
		selection.enabled[item.LocalPath] = true
	}
	return selection
}

func (u *uploadSelection) snapshot(filePath string) (bool, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.enabled[filePath], u.statuses[filePath]
}

func (u *uploadSelection) setEnabled(filePath string, enabled bool) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	status := u.statuses[filePath]
	if status == "Загружается" || status == "Готово" || status == "Ошибка" {
		return false
	}
	u.enabled[filePath] = enabled
	if enabled {
		u.statuses[filePath] = "Ожидает"
	} else {
		u.statuses[filePath] = "Пропущен"
	}
	return true
}

func (u *uploadSelection) claim(file terabox.UploadFile) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.enabled[file.LocalPath] {
		return false
	}
	u.statuses[file.LocalPath] = "Загружается"
	return true
}

func (u *uploadSelection) finish(filePath, status string) {
	u.mu.Lock()
	u.statuses[filePath] = status
	u.mu.Unlock()
}

type downloadJob struct {
	id          int
	ctx         context.Context
	remotePath  string
	fileName    string
	destination string
	cancel      context.CancelFunc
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
	w.SetIcon(icon.ResourceIconPng)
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
	return &uiState{app: a, window: w, client: client, selectedTransferID: -1, uploadFilesIndex: -1, uploadFilesFor: -1}
}

func (s *uiState) build() fyne.CanvasObject {
	s.account = canvas.NewText("TeraBox", white)
	s.account.TextSize = 16
	s.quota = canvas.NewText("Объём: загружается…", white)
	s.quota.TextSize = 11
	s.downloadsButton = widget.NewButtonWithIcon("Загрузки", theme.DownloadIcon(), s.showDownloads)
	s.downloadsButton.Importance = widget.HighImportance
	s.historyButton = widget.NewButtonWithIcon("История", theme.HistoryIcon(), s.showHistory)
	s.historyButton.Importance = widget.HighImportance

	header := s.buildHeader()
	toolbar := container.NewHBox(
		toolButton("Обновить", theme.ViewRefreshIcon(), s.refreshFromButton),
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
	s.drivePage = container.NewBorder(
		container.NewVBox(toolbar, widget.NewSeparator(), pathRow, searchRow, widget.NewSeparator(), listHeader),
		s.status, nil, nil, s.list,
	)
	s.operationsPage = s.buildOperationsPage()
	s.operationsPage.Hide()
	pages := container.NewStack(s.drivePage, s.operationsPage, s.historyPage)
	return container.NewBorder(header, nil, nil, nil, pages)
}

func (s *uiState) buildOperationsPage() fyne.CanvasObject {
	s.downloadsList = widget.NewList(
		func() int { return len(s.transfers) },
		func() fyne.CanvasObject {
			label := widget.NewLabel("")
			activity := widget.NewProgressBarInfinite()
			progress := widget.NewProgressBar()
			cancel := widget.NewButton("Отмена", nil)
			controls := container.NewBorder(nil, nil, nil, cancel, container.NewVBox(activity, progress))
			return container.NewVBox(label, controls, widget.NewSeparator())
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) < 0 || int(id) >= len(s.transfers) {
				return
			}
			task := s.transfers[id]
			row := obj.(*fyne.Container)
			row.Objects[0].(*widget.Label).SetText(formatOperation(task))
			controls := row.Objects[1].(*fyne.Container)
			bars := controls.Objects[0].(*fyne.Container)
			activity := bars.Objects[0].(*widget.ProgressBarInfinite)
			progress := bars.Objects[1].(*widget.ProgressBar)
			cancel := controls.Objects[1].(*widget.Button)
			cancel.OnTapped = func() { s.cancelTransfer(id) }
			running := task.status == "Выполняется" || task.status == "Отмена…"
			waiting := task.status == "Ожидает"
			if running {
				controls.Show()
				bars.Show()
				if task.cancel != nil && task.status == "Выполняется" {
					cancel.Show()
					cancel.Enable()
				} else {
					cancel.Hide()
				}
				if task.hasPercent {
					activity.Stop()
					activity.Hide()
					progress.Show()
					progress.SetValue(task.percent / 100)
					progress.TextFormatter = func() string { return fmt.Sprintf("%.0f%%", progress.Value*100) }
				} else {
					progress.Hide()
					activity.Show()
					activity.Start()
				}
			} else if waiting {
				controls.Show()
				bars.Hide()
				activity.Stop()
				activity.Hide()
				progress.Hide()
				cancel.Show()
				cancel.Enable()
			} else {
				controls.Hide()
				cancel.Hide()
				cancel.Disable()
				activity.Stop()
				activity.Hide()
				progress.Hide()
			}
		},
	)
	s.downloadsList.OnSelected = func(id widget.ListItemID) {
		if int(id) < 0 || int(id) >= len(s.transfers) {
			return
		}
		s.selectedTransferID = s.transfers[id].id
		s.uploadFilesIndex = int(id)
		s.refreshUploadFiles()
	}
	s.downloadsList.OnUnselected = func(widget.ListItemID) {
		s.selectedTransferID = -1
		s.uploadFilesIndex = -1
		s.refreshUploadFiles()
	}
	s.historyList = widget.NewList(
		func() int { return len(s.history) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) >= 0 && int(id) < len(s.history) {
				op := s.history[id]
				obj.(*widget.Label).SetText(formatOperation(op))
			}
		},
	)
	s.downloadsEmpty = widget.NewLabel("Загрузок пока нет")
	s.downloadsEmpty.Alignment = fyne.TextAlignCenter
	s.historyEmpty = widget.NewLabel("История пока пуста")
	s.historyEmpty.Alignment = fyne.TextAlignCenter

	s.uploadFilesHeader = widget.NewLabelWithStyle("Файлы загрузки", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	s.uploadFilesDestLbl = widget.NewLabel("")
	s.uploadFilesDestLbl.Truncation = fyne.TextTruncateEllipsis
	s.uploadFilesEmpty = widget.NewLabel("Выберите загрузку в списке выше — здесь появится список файлов")
	s.uploadFilesEmpty.Alignment = fyne.TextAlignCenter
	s.uploadFilesList = widget.NewList(
		func() int { return len(s.uploadFiles) },
		func() fyne.CanvasObject {
			include := widget.NewCheck("", nil)
			name := widget.NewLabel("")
			name.Truncation = fyne.TextTruncateEllipsis
			status := widget.NewLabel("")
			size := widget.NewLabel("")
			size.Alignment = fyne.TextAlignTrailing
			return container.NewBorder(nil, nil, include, container.NewHBox(status, size), name)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) < 0 || int(id) >= len(s.uploadFiles) {
				return
			}
			item := s.uploadFiles[id]
			row := obj.(*fyne.Container)
			include := row.Objects[1].(*widget.Check)
			right := row.Objects[2].(*fyne.Container)
			statusLabel := right.Objects[0].(*widget.Label)
			state := s.uploadFilesSelection
			checked, status := true, "Ожидает"
			if state != nil {
				checked, status = state.snapshot(item.LocalPath)
				if status == "" {
					status = "Ожидает"
				}
			}
			include.OnChanged = func(checked bool) {
				if state == nil || !state.setEnabled(item.LocalPath, checked) {
					s.uploadFilesList.Refresh()
					return
				}
				s.refreshUploadFiles()
			}
			include.Checked = checked
			if status == "Загружается" || status == "Готово" || status == "Ошибка" {
				include.Disable()
			} else {
				include.Enable()
			}
			row.Objects[0].(*widget.Label).SetText(uploadRelativePath(item, s.uploadFilesDest))
			statusLabel.SetText(status)
			right.Objects[1].(*widget.Label).SetText(formatSize(uint64(item.Size), false))
		},
	)
	uploadFilesPane := container.NewBorder(
		container.NewVBox(s.uploadFilesHeader, s.uploadFilesDestLbl, widget.NewSeparator()),
		nil, nil, nil,
		container.NewStack(s.uploadFilesList, container.NewCenter(s.uploadFilesEmpty)),
	)
	downloadsContent := container.NewStack(s.downloadsList, container.NewCenter(s.downloadsEmpty))
	downloadsSplit := container.NewVSplit(downloadsContent, uploadFilesPane)
	downloadsSplit.Offset = 0.55

	s.historyPage = container.NewStack(s.historyList, container.NewCenter(s.historyEmpty))
	s.historyPage.Hide()
	s.downloadsList.Hide()
	s.historyList.Hide()
	s.uploadFilesList.Hide()
	s.refreshUploadFiles()
	return downloadsSplit
}

func (s *uiState) showOperations() {
	s.showDownloads()
}

func (s *uiState) showDownloads() {
	s.drivePage.Hide()
	s.historyPage.Hide()
	s.operationsPage.Show()
	s.refreshOperationLists()
}

func (s *uiState) showHistory() {
	s.drivePage.Hide()
	s.operationsPage.Hide()
	s.historyPage.Show()
	s.refreshOperationLists()
}

func (s *uiState) showDrive() {
	s.operationsPage.Hide()
	s.historyPage.Hide()
	s.drivePage.Show()
}

func (s *uiState) refreshOperationLists() {
	if s.downloadsList != nil {
		if len(s.transfers) == 0 {
			s.downloadsList.Hide()
			s.downloadsEmpty.Show()
		} else {
			s.downloadsEmpty.Hide()
			s.downloadsList.Show()
			s.downloadsList.Refresh()
		}
	}
	if s.historyList != nil {
		if len(s.history) == 0 {
			s.historyList.Hide()
			s.historyEmpty.Show()
		} else {
			s.historyEmpty.Hide()
			s.historyList.Show()
			s.historyList.Refresh()
		}
	}
	s.refreshUploadFiles()
	active := 0
	for _, transfer := range s.transfers {
		if transfer.status == "Выполняется" {
			active++
		}
	}
	if active > 0 {
		s.downloadsButton.SetText(fmt.Sprintf("Загрузки (%d)", active))
	} else {
		s.downloadsButton.SetText("Загрузки")
	}
}

func (s *uiState) transferIndex(id int) int {
	for i := range s.transfers {
		if s.transfers[i].id == id {
			return i
		}
	}
	return -1
}

// refreshUploadFiles shows the pending files of the selected transfer under
// the transfers list. It is called on every progress tick, so it recomputes
// the list only when the selected transfer actually changes.
func (s *uiState) refreshUploadFiles() {
	if s.uploadFilesList == nil {
		return
	}

	idx := s.transferIndex(s.selectedTransferID)
	if s.selectedTransferID != -1 && idx < 0 {
		// The selected transfer has finished or was canceled.
		s.selectedTransferID = -1
		s.uploadFilesIndex = -1
		s.downloadsList.UnselectAll()
	}

	if idx >= 0 && idx != s.uploadFilesIndex {
		// Rows above the selected one were removed; re-select it by index.
		s.uploadFilesIndex = idx
		s.downloadsList.Select(widget.ListItemID(idx))
		return
	}

	var plan []runner.PlannedUpload
	destination := ""
	var selection *uploadSelection
	if idx >= 0 {
		plan = s.transfers[idx].uploadPlan
		destination = s.transfers[idx].uploadDestination
		selection = s.transfers[idx].uploadSelection
	}
	if s.selectedTransferID == s.uploadFilesFor && destination == s.uploadFilesDest {
		s.uploadFilesList.Refresh()
		s.updateUploadFilesSummary(plan, destination, selection)
		return
	}
	s.uploadFilesFor = s.selectedTransferID
	s.uploadFiles = plan
	s.uploadFilesDest = destination
	s.uploadFilesSelection = selection

	if len(plan) == 0 {
		s.uploadFilesList.Hide()
		s.uploadFilesEmpty.Show()
		s.uploadFilesHeader.SetText("Файлы загрузки")
		s.uploadFilesDestLbl.SetText("")
		return
	}

	s.uploadFilesDestLbl.SetText("Куда: " + destination)
	s.uploadFilesEmpty.Hide()
	s.uploadFilesList.Show()
	s.updateUploadFilesSummary(plan, destination, selection)
	s.uploadFilesList.Refresh()
	s.uploadFilesList.ScrollToTop()
}

func (s *uiState) updateUploadFilesSummary(plan []runner.PlannedUpload, destination string, selection *uploadSelection) {
	if len(plan) == 0 {
		s.uploadFilesHeader.SetText("Файлы загрузки")
		s.uploadFilesDestLbl.SetText("")
		return
	}
	selected := 0
	total := int64(0)
	for _, item := range plan {
		include := true
		if selection != nil {
			include, _ = selection.snapshot(item.LocalPath)
		}
		if include {
			selected++
			total += item.Size
		}
	}
	s.uploadFilesHeader.SetText(fmt.Sprintf("Отмечено к загрузке: %d из %d файлов, %s",
		selected, len(plan), formatSize(uint64(total), false)))
	s.uploadFilesDestLbl.SetText("Куда: " + destination)
}

func (s *uiState) selectTransfer(id int) {
	if s.downloadsList == nil {
		return
	}
	if idx := s.transferIndex(id); idx >= 0 {
		s.downloadsList.Select(widget.ListItemID(idx))
	}
}

func (s *uiState) removeDownloadJob(id int) {
	for i := range s.downloadQueue {
		if s.downloadQueue[i].id == id {
			s.downloadQueue = append(s.downloadQueue[:i], s.downloadQueue[i+1:]...)
			return
		}
	}
}

func (s *uiState) cancelTransfer(taskID widget.ListItemID) {
	if int(taskID) < 0 || int(taskID) >= len(s.transfers) {
		return
	}
	task := &s.transfers[taskID]
	if task.cancel == nil || (task.status != "Выполняется" && task.status != "Ожидает") {
		return
	}
	if task.status == "Ожидает" {
		task.cancel()
		s.history[task.historyIndex].status = "Отменено"
		s.removeDownloadJob(task.id)
		s.transfers = append(s.transfers[:taskID], s.transfers[taskID+1:]...)
		s.refreshOperationLists()
		return
	}
	task.status = "Отмена…"
	task.cancel()
	s.history[task.historyIndex].status = task.status
	s.refreshOperationLists()
}

func (s *uiState) updateTransferProgress(taskID int, progress terabox.DownloadProgress) {
	fyne.Do(func() {
		transferIndex := s.transferIndex(taskID)
		if transferIndex < 0 {
			return
		}
		task := &s.transfers[transferIndex]
		fileName := path.Base(progress.RemotePath)
		if task.uploadSelection != nil && progress.RemotePath != "" {
			fileName = filepath.Base(progress.RemotePath)
			fileStatus := "Загружается"
			if progress.Finished {
				fileStatus = "Ошибка"
				if progress.Succeeded {
					fileStatus = "Готово"
				}
			}
			task.uploadSelection.finish(progress.RemotePath, fileStatus)
		}
		if progress.Finished && progress.RemotePath != "" {
			status := "Завершено"
			if !progress.Succeeded {
				status = "Ошибка"
				if task.status == "Отмена…" {
					status = "Отменено"
				}
			}
			s.history = append(s.history, operation{
				started:  time.Now(),
				title:    task.title + " файла",
				fileName: fileName,
				status:   status,
			})
		}
		if task.status != "Выполняется" {
			s.refreshOperationLists()
			return
		}
		if progress.RemotePath != "" {
			task.fileName = fileName
		}
		if progress.TotalBytes > 0 {
			task.percent = float64(progress.BytesDownloaded) * 100 / float64(progress.TotalBytes)
			if progress.Finished && progress.Succeeded {
				task.percent = 100
			}
			if task.percent < 0 {
				task.percent = 0
			}
			if task.percent > 100 {
				task.percent = 100
			}
			task.hasPercent = true
		}
		s.history[task.historyIndex].fileName = task.fileName
		s.refreshOperationLists()
	})
}

func (s *uiState) buildHeader() fyne.CanvasObject {
	logoText := canvas.NewText("tbc", white)
	logoText.TextSize = 20
	logo := container.NewHBox(widget.NewIcon(theme.StorageIcon()), logoText)
	user := container.NewVBox(s.account, s.quota)
	left := container.NewHBox(logo, widget.NewIcon(theme.AccountIcon()), user)
	myDrive := widget.NewButtonWithIcon("Мой диск", theme.FolderIcon(), s.goHome)
	myDrive.Importance = widget.HighImportance
	navigation := container.NewHBox(myDrive, s.downloadsButton, s.historyButton)
	return container.NewStack(canvas.NewRectangle(blue),
		container.NewPadded(container.NewHBox(left, navigation)))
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

func (s *uiState) refreshFromButton() {
	s.recordAction("Обновление списка", "Запрошено")
	s.refresh()
}

func (s *uiState) recordAction(title, status string) {
	s.history = append(s.history, operation{started: time.Now(), title: title, status: status})
	s.refreshOperationLists()
}

func formatOperation(op operation) string {
	title := op.title
	if op.fileName != "" {
		title += ": " + op.fileName
	}
	return fmt.Sprintf("%s  %s — %s", op.started.Format("2006-01-02 15:04:05"), title, op.status)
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
	s.runTrackedAction(title, "", nil, nil, "", nil, func(int) error { return action() }, after, false)
}

func (s *uiState) runTransfer(title, fileName string, cancel context.CancelFunc, plan []runner.PlannedUpload, destination string, selection *uploadSelection, action func(int) error, after func()) {
	s.runTrackedAction(title, fileName, cancel, plan, destination, selection, action, after, true)
}

func (s *uiState) runTrackedAction(title, fileName string, cancel context.CancelFunc, plan []runner.PlannedUpload, destination string, selection *uploadSelection, action func(int) error, after func(), transfer bool) {
	if !transfer {
		if s.busy {
			if cancel != nil {
				cancel()
			}
			return
		}
		s.busy = true
	}
	s.status.SetText(title + "…")
	op := operation{
		started: time.Now(), title: title, fileName: fileName, status: "Выполняется", cancel: cancel,
		uploadPlan: plan, uploadDestination: destination, uploadSelection: selection,
	}
	s.history = append(s.history, op)
	historyIndex := len(s.history) - 1
	op.historyIndex = historyIndex
	s.history[historyIndex] = op
	transferID := -1
	var progress *dialog.ProgressInfiniteDialog
	if transfer {
		s.nextTransferID++
		op.id = s.nextTransferID
		op.historyIndex = historyIndex
		s.transfers = append(s.transfers, op)
		transferID = op.id
	} else {
		progress = dialog.NewProgressInfinite(title, "Выполняется операция…", s.window)
		progress.Show()
	}
	s.refreshOperationLists()
	if transfer && len(plan) > 0 {
		s.selectTransfer(transferID)
	}
	go func() {
		err := action(transferID)
		fyne.Do(func() {
			if progress != nil {
				progress.Hide()
			}
			s.finishAction(title, err, after, historyIndex, transferID)
		})
	}()
}

func (s *uiState) enqueueDownload(item *terabox.Item, destination string) {
	for _, job := range s.downloadQueue {
		if job.remotePath == item.Path {
			dialog.ShowInformation("Уже в списке", "Этот файл уже ожидает скачивания или скачивается.", s.window)
			return
		}
	}
	s.nextTransferID++
	id := s.nextTransferID
	ctx, cancel := context.WithCancel(context.Background())
	op := operation{
		id: id, started: time.Now(), title: "Скачивание", fileName: item.Name,
		status: "Ожидает", cancel: cancel, historyIndex: len(s.history),
	}
	s.history = append(s.history, op)
	s.transfers = append(s.transfers, op)
	s.downloadQueue = append(s.downloadQueue, downloadJob{
		id: id, ctx: ctx, remotePath: item.Path, fileName: item.Name,
		destination: destination, cancel: cancel,
	})
	s.showOperations()
	s.refreshOperationLists()
	s.startNextDownload()
}

func (s *uiState) startNextDownload() {
	if s.downloadRunning || len(s.downloadQueue) == 0 {
		return
	}
	job := s.downloadQueue[0]
	idx := s.transferIndex(job.id)
	if idx < 0 {
		s.removeDownloadJob(job.id)
		s.startNextDownload()
		return
	}
	s.downloadRunning = true
	s.transfers[idx].status = "Выполняется"
	s.history[s.transfers[idx].historyIndex].status = "Выполняется"
	s.status.SetText("Скачивание: " + job.fileName + "…")
	s.refreshOperationLists()
	go func() {
		err := runner.Download(job.ctx, s.client, []string{job.remotePath}, job.destination,
			&terabox.DownloadOptions{
				DownloadChunkSize: 50 << 20,
				MaxConcurrency:    5,
				MaxParallelFiles:  1,
				OnProgress: func(progress terabox.DownloadProgress) {
					s.updateTransferProgress(job.id, progress)
				},
			})
		fyne.Do(func() { s.finishDownload(job, err) })
	}()
}

func (s *uiState) finishDownload(job downloadJob, err error) {
	s.downloadRunning = false
	status := "Готово"
	if err != nil {
		if errors.Is(err, context.Canceled) {
			status = "Отменено"
		} else {
			status = "Ошибка: " + err.Error()
		}
	}
	if idx := s.transferIndex(job.id); idx >= 0 {
		task := s.transfers[idx]
		s.history[task.historyIndex].status = status
		s.history[task.historyIndex].fileName = task.fileName
		s.transfers = append(s.transfers[:idx], s.transfers[idx+1:]...)
	}
	job.cancel()
	s.removeDownloadJob(job.id)
	s.refreshOperationLists()
	if err != nil && !errors.Is(err, context.Canceled) {
		dialog.ShowError(err, s.window)
		s.status.SetText(status)
	} else {
		s.status.SetText("Скачивание — " + status)
	}
	s.startNextDownload()
}

func (s *uiState) finishAction(title string, err error, after func(), historyIndex, transferID int) {
	if transferID < 0 {
		s.busy = false
	}
	status := "Готово"
	if err != nil {
		if errors.Is(err, context.Canceled) {
			status = "Отменено"
		} else {
			status = "Ошибка: " + err.Error()
		}
	}
	s.history[historyIndex].status = status
	if transferID >= 0 {
		transferIndex := s.transferIndex(transferID)
		if transferIndex >= 0 {
			transfer := s.transfers[transferIndex]
			s.history[historyIndex].fileName = transfer.fileName
			if transfer.cancel != nil {
				transfer.cancel()
			}
			s.transfers = append(s.transfers[:transferIndex], s.transfers[transferIndex+1:]...)
		}
	}
	s.refreshOperationLists()
	s.startNextDownload()
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			dialog.ShowError(err, s.window)
		}
		s.status.SetText(status)
		return
	}
	s.status.SetText(title + " — готово")
	if after != nil {
		after()
	}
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
	s.showDrive()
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
	d := dialog.NewEntryDialog("Новая папка", "Имя папки", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		s.runAction("Создание папки: "+name, func() error {
			ok, err := s.client.MakeDir(name)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("не удалось создать папку")
			}
			return nil
		}, s.refresh)
	}, s.window)

	d.Resize(fyne.NewSize(400, 150))
	d.Show()
}

func (s *uiState) upload() {
	var chooser *dialog.CustomDialog
	chooseFiles := widget.NewButton("Выбрать файлы", func() {
		chooser.Hide()
		s.openUploadFilePicker()
	})
	chooseFolder := widget.NewButton("Выбрать папку", func() {
		chooser.Hide()
		s.openUploadFolderPicker()
	})
	chooser = dialog.NewCustom("Загрузка на TeraBox", "Закрыть",
		container.NewVBox(widget.NewLabel("Что загрузить?"), chooseFiles, chooseFolder), s.window)
	chooser.Resize(fyne.NewSize(360, 160))
	chooser.Show()
}

func (s *uiState) openUploadFilePicker() {
	s.openPathPicker(pickFiles)
}

func (s *uiState) openUploadFolderPicker() {
	s.openPathPicker(pickFolders)
}

func (s *uiState) openPathPicker(mode pathPickerMode) {
	startDir := s.app.Preferences().String("uploadFolder")
	if startDir == "" {
		startDir = s.downloadDir
	}
	picker := newPathPicker(s.window, startDir, mode, func(paths []string) {
		s.app.Preferences().SetString("uploadFolder", filepath.Dir(paths[0]))
		s.startUpload(paths)
	})
	picker.Show()
}

// startUpload expands the selected files and folders in the background so the
// exact list of files to upload can be shown before the transfer starts.
func (s *uiState) startUpload(localPaths []string) {
	if len(localPaths) == 0 || s.preparingUpload || s.client == nil {
		return
	}
	s.preparingUpload = true

	destination := s.client.GetCwd()
	selectionName := filepath.Base(filepath.Clean(localPaths[0]))
	if len(localPaths) > 1 {
		selectionName = fmt.Sprintf("%s (+%d)", selectionName, len(localPaths)-1)
	}

	progress := dialog.NewProgressInfinite("Загрузка", "Подготовка списка файлов…", s.window)
	progress.Show()

	go func() {
		planned, err := runner.PlanUpload(context.Background(), localPaths, destination)
		fyne.Do(func() {
			s.preparingUpload = false
			progress.Hide()
			if err != nil {
				dialog.ShowError(err, s.window)
				return
			}
			s.beginUpload(planned, destination, selectionName)
		})
	}()
}

func (s *uiState) beginUpload(planned []runner.PlannedUpload, destination, selectionName string) {
	if len(planned) == 0 {
		return
	}
	selection := newUploadSelection(planned)

	taskName := selectionName
	if len(planned) > 1 {
		taskName = fmt.Sprintf("%s, файлов: %d", selectionName, len(planned))
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.showOperations()
	s.runTransfer("Загрузка", taskName, cancel, planned, destination, selection, func(taskID int) error {
		return runner.UploadPlanned(ctx, s.client, planned,
			&terabox.UploadOptions{
				MaxConcurrency:  5,
				SequentialFiles: true,
				ShouldUpload: func(file terabox.UploadFile) bool {
					selected := selection.claim(file)
					if selected {
						fyne.Do(func() { s.refreshUploadFiles() })
					}
					return selected
				},
				OnProgress: func(progress terabox.DownloadProgress) {
					s.updateTransferProgress(taskID, progress)
				},
			})
	}, s.refresh)
}

func uploadRelativePath(item runner.PlannedUpload, destination string) string {
	remote := path.Join(item.RemoteDir, item.FileName)
	prefix := strings.TrimSuffix(destination, "/") + "/"
	if relative := strings.TrimPrefix(remote, prefix); relative != remote {
		return relative
	}
	return remote
}

func (s *uiState) download() {
	if s.selected == nil {
		return
	}
	item := s.selected
	picker := newPathPicker(s.window, s.downloadDir, pickDownloadFolder, func(paths []string) {
		if len(paths) == 0 {
			return
		}
		destination := paths[0]
		s.downloadDir = destination
		s.enqueueDownload(item, destination)
	})
	picker.Show()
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
	action := "Копировать"
	if move {
		action = "Переместить"
	}
	picker := newRemoteDirPicker(s.window, s.client, path.Dir(item.Path), title, action, func(destination string) {
		s.runAction(title+": "+item.Name, func() error {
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
	})
	picker.Show()
}

func (s *uiState) renameSelected() {
	if s.selected == nil {
		return
	}
	item := s.selected
	d := dialog.NewEntryDialog("Переименовать", "Имя файла или папки", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || name == item.Name {
			return
		}
		destination := path.Join(path.Dir(item.Path), name)
		s.runAction(fmt.Sprintf("Переименование: %s → %s", item.Name, name), func() error {
			ok, err := s.client.Move([]string{item.Path}, destination, terabox.OpNone)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("не удалось переименовать файл")
			}
			return nil
		}, s.refresh)
	}, s.window)

	d.SetText(item.Name)
	d.Resize(fyne.NewSize(400, 150))
	d.Show()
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
		s.runAction("Удаление: "+item.Name, func() error {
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
				s.recordAction("Поиск: "+query, "Ошибка: "+err.Error())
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
			s.recordAction("Поиск: "+query, fmt.Sprintf("Найдено: %d", len(found)))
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
