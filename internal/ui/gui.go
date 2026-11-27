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

	"tbc/assets"
	"tbc/internal/runner"
	"tbc/internal/terabox"
	"tbc/internal/util"
	"tbc/build/icon"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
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
	thumbs          *thumbnailCache
	settings        *guiSettings
	downloadDir     string
	items           []*terabox.Item
	selection       map[string]bool
	anchor          int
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
	folderState     folderState
	retry           func()
	statePane       *fyne.Container
	stateImage      *canvas.Image
	stateTitle      *widget.Label
	stateDetail     *widget.Label
	stateRetry      *widget.Button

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
	grid            *widget.GridWrap
	listHeader      fyne.CanvasObject
	viewMode        viewMode
	listViewButton  *widget.Button
	gridViewButton  *widget.Button
	backButton      *widget.Button
	forwardButton   *widget.Button
	recentButton    *widget.Button
	breadcrumb      *fyne.Container
	search          *widget.Entry
	status          *widget.Label
	account         *canvas.Text
	quota           *canvas.Text
	downloadsButton *widget.Button
	historyButton   *widget.Button
	openButton      *widget.Button
	downloadButton  *widget.Button
	copyButton      *widget.Button
	moveButton      *widget.Button
	renameBtn       *widget.Button
	deleteBtn       *widget.Button
	drivePage       fyne.CanvasObject
	operationsPage  fyne.CanvasObject
	historyPage     fyne.CanvasObject
	downloadsList   *widget.List
	uploadsList     *widget.List
	uploadsEmpty    *widget.Label
	transferTabs    *container.AppTabs
	downloadsTab    *container.TabItem
	uploadsTab      *container.TabItem
	historyList     *widget.List
	downloadsEmpty  *widget.Label
	historyEmpty    *widget.Label
}

// transferKind tells which tab of the transfers page shows an operation.
type transferKind int

const (
	// transferDownload copies files from TeraBox to this computer.
	transferDownload transferKind = iota
	// transferUpload copies files from this computer to TeraBox.
	transferUpload
)

type operation struct {
	id           int
	kind         transferKind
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

// fileRow is one entry of the list or one tile of the grid. It draws its
// own selection background, because the drive page supports selecting
// several items while widget.List and widget.GridWrap select only one.
type fileRow struct {
	widget.BaseWidget
	content     fyne.CanvasObject
	background  *canvas.Rectangle
	id          widget.ListItemID
	lastID      widget.ListItemID
	lastTap     time.Time
	modifier    fyne.KeyModifier
	onTap       func(widget.ListItemID, fyne.KeyModifier)
	onDoubleTap func(widget.ListItemID)
}

var _ desktop.Mouseable = (*fileRow)(nil)

func newFileRow(content fyne.CanvasObject, onTap func(widget.ListItemID, fyne.KeyModifier), onDoubleTap func(widget.ListItemID)) *fileRow {
	r := &fileRow{content: content, onTap: onTap, onDoubleTap: onDoubleTap}
	r.background = canvas.NewRectangle(color.Transparent)
	r.background.CornerRadius = theme.SelectionRadiusSize()
	r.ExtendBaseWidget(r)
	return r
}

func (r *fileRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.background, r.content))
}

func (r *fileRow) setSelected(selected bool) {
	var fill color.Color = color.Transparent
	if selected {
		fill = theme.Color(theme.ColorNameSelection)
	}
	if r.background.FillColor != fill {
		r.background.FillColor = fill
		r.background.Refresh()
	}
}

// MouseDown records the keyboard modifiers of the click; Tapped follows it.
func (r *fileRow) MouseDown(ev *desktop.MouseEvent) {
	r.modifier = ev.Modifier
}

func (r *fileRow) MouseUp(*desktop.MouseEvent) {}

func (r *fileRow) Tapped(*fyne.PointEvent) {
	mod := r.modifier
	r.modifier = 0
	now := time.Now()
	if mod == 0 && r.id == r.lastID && now.Sub(r.lastTap) <= 500*time.Millisecond {
		r.lastTap = time.Time{}
		if r.onDoubleTap != nil {
			r.onDoubleTap(r.id)
		}
		return
	}
	r.lastID = r.id
	r.lastTap = now
	if r.onTap != nil {
		r.onTap(r.id, mod)
	}
}

// Run starts the desktop file manager and creates the TeraBox client from the
// same cookie and base-URL environment settings used by the CLI.
func Run() {
	a := app.New()

	a.SetIcon(icon.ResourceIconPng)

	w := a.NewWindow("TeraBox — tbc")
	w.Resize(fyne.NewSize(1100, 720))
	w.SetIcon(icon.ResourceIconPng)
	w.SetMaster()
	w.SetContent(container.NewCenter(widget.NewLabel("Не удалось подключиться к TeraBox")))

	splash := newSplashScreen(a)
	splash.Show()

	go func() {
		var client *terabox.Client
		cookie, err := util.GetCookie("")
		if err == nil {
			client, err = terabox.NewClientWithBaseURL(cookie, "", nil)
		}
		// Keep the splash up for a moment even if the connection is quick.
		var wait time.Duration
		fyne.DoAndWait(func() { wait = splash.remaining() })
		time.Sleep(wait)
		fyne.Do(func() {
			// Show the main window before closing the splash, so the app
			// never has no open windows.
			w.Show()
			splash.Close()
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			s := newUIState(a, w, client)
			s.useSettings(loadGUISettings(defaultSettingsPath()))
			w.SetContent(s.build())
			w.SetOnDropped(s.onDropped)
			s.refresh()
			s.loadAccount()
		})
	}()
	a.Run()
}

func newUIState(a fyne.App, w fyne.Window, client *terabox.Client) *uiState {
	s := &uiState{app: a, window: w, client: client, settings: &guiSettings{}, selectedTransferID: -1, uploadFilesIndex: -1, uploadFilesFor: -1, anchor: -1}
	if client != nil {
		s.thumbs = newThumbnailCache(client.FetchThumbnail, func(fileID uint64) {
			fyne.Do(func() { s.refreshThumbnail(fileID) })
		})
	}
	return s
}

// refreshThumbnail redraws the rows of the current listing that show the
// file whose preview has just been loaded.
func (s *uiState) refreshThumbnail(fileID uint64) {
	for i, item := range s.items {
		if item.FileId != fileID {
			continue
		}
		if s.viewMode == viewGrid && s.grid != nil {
			s.grid.RefreshItem(i)
		} else if s.list != nil {
			s.list.RefreshItem(i)
		}
	}
}

// newThumbnailView builds a fixed square slot of the given size: a theme
// icon of iconSize in the middle, covered by the preview once it is loaded.
func newThumbnailView(size, iconSize float32) fyne.CanvasObject {
	icon := widget.NewIcon(theme.FileIcon())
	preview := canvas.NewImageFromImage(nil)
	preview.FillMode = canvas.ImageFillContain
	preview.ScaleMode = canvas.ImageScaleSmooth
	preview.Hide()
	iconSlot := container.NewGridWrap(fyne.NewSize(iconSize, iconSize), icon)
	return container.NewGridWrap(fyne.NewSize(size, size),
		container.NewStack(container.NewCenter(iconSlot), preview))
}

func (s *uiState) updateThumbnailView(view fyne.CanvasObject, item *terabox.Item) {
	stack := view.(*fyne.Container).Objects[0].(*fyne.Container)
	iconSlot := stack.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container)
	icon := iconSlot.Objects[0].(*widget.Icon)
	preview := stack.Objects[1].(*canvas.Image)
	if img := s.thumbs.get(item); img != nil {
		preview.Image = img
		preview.Show()
		preview.Refresh()
		icon.Hide()
		return
	}
	preview.Image = nil
	preview.Hide()
	icon.SetResource(iconFor(item))
	icon.Show()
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
		toolButton("Загрузить", theme.UploadIcon(), s.upload),
	)
	s.downloadButton = toolButton("Скачать", theme.DownloadIcon(), s.download)
	toolbar.Add(s.downloadButton)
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
	toolbar.Add(toolButton("Выделить всё", theme.CheckButtonCheckedIcon(), s.selectAll))
	s.updateSelectionActions(0)

	navBar := s.buildNavBar()

	s.listHeader = container.NewBorder(nil, nil,
		canvas.NewText("Имя", grey),
		container.NewGridWithColumns(2, fixedText("Размер"), fixedText("Изменён")), nil)
	s.list = widget.NewList(
		func() int { return len(s.items) },
		func() fyne.CanvasObject {
			icon := newThumbnailView(thumbnailSize, theme.IconInlineSize())
			name := widget.NewLabel("")
			name.Truncation = fyne.TextTruncateEllipsis
			size := widget.NewLabel("")
			modified := widget.NewLabel("")
			content := container.NewBorder(nil, nil, icon,
				container.NewGridWithColumns(2, size, modified), name)
			return newFileRow(content, s.clickItem, s.openItem)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if int(id) >= len(s.items) {
				return
			}
			item := s.items[id]
			fileItem := obj.(*fileRow)
			fileItem.id = id
			row := fileItem.content.(*fyne.Container)
			s.updateThumbnailView(row.Objects[1], item)
			row.Objects[0].(*widget.Label).SetText(item.Name)
			right := row.Objects[2].(*fyne.Container)
			right.Objects[0].(*widget.Label).SetText(formatSize(uint64(item.Size), item.IsDir != 0))
			right.Objects[1].(*widget.Label).SetText(formatTime(item.Modified))
			fileItem.setSelected(s.isSelected(item))
			fileItem.Refresh()
		},
	)
	// Keyboard selection in the list (arrows + space) selects a single item.
	s.list.OnSelected = func(id widget.ListItemID) {
		s.list.Unselect(id)
		s.selectOnly(id)
	}
	s.grid = s.buildGrid()

	s.status = widget.NewLabel("Загрузка списка…")
	s.drivePage = container.NewBorder(
		container.NewVBox(toolbar, navBar, widget.NewSeparator(), s.listHeader),
		s.status, nil, nil, container.NewStack(newEmptyAreaTapper(s.clearSelection), s.list, s.grid, s.buildFolderStatePane()),
	)
	// The saved view mode may already be set; show the matching view.
	s.updateFolderViews()
	s.updateViewButtons()
	s.operationsPage = s.buildOperationsPage()
	s.operationsPage.Hide()
	pages := container.NewStack(s.drivePage, s.operationsPage, s.historyPage)
	s.bindSelectionKeys()
	return container.NewBorder(header, nil, nil, nil, pages)
}

func (s *uiState) transferIndex(id int) int {
	for i := range s.transfers {
		if s.transfers[i].id == id {
			return i
		}
	}
	return -1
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

func (s *uiState) removeDownloadJob(id int) {
	for i := range s.downloadQueue {
		if s.downloadQueue[i].id == id {
			s.downloadQueue = append(s.downloadQueue[:i], s.downloadQueue[i+1:]...)
			return
		}
	}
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
	avatar := canvas.NewImageFromResource(assets.Head)
	avatar.FillMode = canvas.ImageFillContain
	avatar.SetMinSize(fyne.NewSquareSize(40))
	user := container.NewVBox(s.account, s.quota)
	left := container.NewHBox(container.NewCenter(avatar), user)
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

func (s *uiState) refresh() {
	if s.client == nil || s.busy {
		return
	}
	s.busy = true
	s.retry = nil
	s.setFolderState(folderLoading, "Загрузка…", "")
	s.status.SetText("Загрузка списка…")
	currentPath := s.client.GetCwd()
	go func() {
		items, err := s.client.List(terabox.ListOptions{RemoteDir: currentPath, OrderBy: terabox.OrderByName})
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				s.showLoadError("Не удалось загрузить список", err, s.refresh)
				return
			}
			s.showFolder(currentPath, items)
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
		// runTransfer is used only for uploads; downloads are queued by
		// enqueueDownload.
		op.kind = transferUpload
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
		id: id, kind: transferDownload, started: time.Now(), title: "Скачивание", fileName: item.Name,
		status: "Ожидает", cancel: cancel, historyIndex: len(s.history),
	}
	s.history = append(s.history, op)
	s.transfers = append(s.transfers, op)
	s.downloadQueue = append(s.downloadQueue, downloadJob{
		id: id, ctx: ctx, remotePath: item.Path, fileName: item.Name,
		destination: destination, cancel: cancel,
	})
	s.showTransfers(transferDownload)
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
	s.rememberTransfer(transferDownload, job.fileName, status, job.destination)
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
			if transfer.kind == transferUpload {
				s.rememberTransfer(transferUpload, s.history[historyIndex].fileName, status, transfer.uploadDestination)
			}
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
	s.openFolder(destination, func(old string) {
		if old != s.client.GetCwd() {
			s.back = append(s.back, old)
			s.forward = nil
		}
		s.searching = false
		s.search.SetText("")
	})
}

func (s *uiState) openSelected() {
	item := s.singleSelected()
	if item == nil {
		return
	}
	if item.IsDir == 0 {
		s.download()
		return
	}
	s.navigate(item.Path)
}

// openItem handles a double click: folders are opened, files only selected.
func (s *uiState) openItem(id int) {
	if id < 0 || id >= len(s.items) {
		return
	}
	s.selectOnly(id)
	if s.items[id].IsDir != 0 {
		s.openSelected()
	}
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
	target := s.back[len(s.back)-1]
	s.openFolder(target, func(old string) {
		s.back = s.back[:len(s.back)-1]
		s.forward = append(s.forward, old)
	})
}

func (s *uiState) goForward() {
	if len(s.forward) == 0 {
		return
	}
	target := s.forward[len(s.forward)-1]
	s.openFolder(target, func(old string) {
		s.forward = s.forward[:len(s.forward)-1]
		s.back = append(s.back, old)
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
	startDir := s.settings.LastUploadDir
	if startDir == "" {
		startDir = s.downloadDir
	}
	picker := newPathPicker(s.window, startDir, mode, func(paths []string, currentDir string) {
		if currentDir == "" {
			currentDir = filepath.Dir(paths[0])
		}
		s.settings.LastUploadDir = currentDir
		s.saveSettings()
		s.startUpload(paths)
	})
	picker.Show()
}

// startUpload expands the selected files and folders in the background so the
// exact list of files to upload can be shown before the transfer starts.
func (s *uiState) startUpload(localPaths []string) {
	if s.client == nil {
		return
	}
	s.startUploadTo(localPaths, s.client.GetCwd())
}

// startUploadTo uploads localPaths into the TeraBox folder destination.
func (s *uiState) startUploadTo(localPaths []string, destination string) {
	if len(localPaths) == 0 || s.preparingUpload || s.client == nil {
		return
	}
	s.preparingUpload = true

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
	s.showTransfers(transferUpload)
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
	items := s.selectedItems()
	if len(items) == 0 {
		return
	}
	picker := newPathPicker(s.window, s.downloadDir, pickDownloadFolder, func(paths []string, _ string) {
		if len(paths) == 0 {
			return
		}
		destination := paths[0]
		s.downloadDir = destination
		s.settings.DownloadDir = destination
		s.saveSettings()
		for _, item := range items {
			s.enqueueDownload(item, destination)
		}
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
	items := s.selectedItems()
	if len(items) == 0 {
		return
	}
	paths := selectionPaths(items)
	action := "Копировать"
	if move {
		action = "Переместить"
	}
	picker := newRemoteDirPicker(s.window, s.client, path.Dir(items[0].Path), title, action, func(destination string) {
		s.runAction(title+": "+selectionTitle(items), func() error {
			var ok bool
			var err error
			if move {
				ok, err = s.client.Move(paths, destination, terabox.OpNone)
			} else {
				ok, err = s.client.Copy(paths, destination, terabox.OpNone)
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
	item := s.singleSelected()
	if item == nil {
		return
	}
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
	items := s.selectedItems()
	if len(items) == 0 {
		return
	}
	paths := selectionPaths(items)
	dialog.NewConfirm("Удалить", deleteConfirmText(items), func(ok bool) {
		if !ok {
			return
		}
		s.runAction("Удаление: "+selectionTitle(items), func() error {
			removed, err := s.client.Remove(paths)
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
	s.retry = nil
	s.setFolderState(folderLoading, "Поиск…", "")
	s.status.SetText("Поиск…")
	baseDir := s.client.GetCwd()
	go func() {
		found, err := s.client.Search(terabox.SearchOptions{Keyword: query, BaseDir: baseDir, OrderBy: terabox.OrderByName})
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				s.recordAction("Поиск: "+query, "Ошибка: "+err.Error())
				s.showLoadError("Ошибка поиска", err, func() { s.searchFiles(query) })
				return
			}
			s.items = make([]*terabox.Item, 0, len(found))
			for i := range found {
				item := found[i]
				s.items = append(s.items, &item)
			}
			s.clearSelection()
			s.setBreadcrumbText("Результаты поиска: " + query)
			if len(found) == 0 {
				s.setFolderState(folderEmpty, "Ничего не найдено", "По запросу «"+query+"» в этой папке ничего нет")
			} else {
				s.setFolderState(folderReady, "", "")
			}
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
