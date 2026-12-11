package ui

import (
	"fmt"

	"tbc/internal/runner"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// The transfers page has two tabs: "Скачивания" lists files coming from
// TeraBox to this computer, "Загрузки" lists files going from this computer
// to TeraBox together with the per-file list of the selected upload.
// Both tabs show rows of s.transfers filtered by operation.kind.

// transferRows returns the indexes in s.transfers of the operations of kind,
// in the order they were started.
func (s *uiState) transferRows(kind transferKind) []int {
	var rows []int
	for i := range s.transfers {
		if s.transfers[i].kind == kind {
			rows = append(rows, i)
		}
	}
	return rows
}

// transferAt returns the operation shown in row of the tab for kind.
func (s *uiState) transferAt(kind transferKind, row int) (operation, bool) {
	rows := s.transferRows(kind)
	if row < 0 || row >= len(rows) {
		return operation{}, false
	}
	return s.transfers[rows[row]], true
}

// transferRow returns the row of transfer id in the tab for kind, or -1.
func (s *uiState) transferRow(kind transferKind, id int) int {
	for row, idx := range s.transferRows(kind) {
		if s.transfers[idx].id == id {
			return row
		}
	}
	return -1
}

func (s *uiState) newTransferList(kind transferKind) *widget.List {
	return widget.NewList(
		func() int { return len(s.transferRows(kind)) },
		func() fyne.CanvasObject {
			label := widget.NewLabel("")
			activity := widget.NewProgressBarInfinite()
			progress := widget.NewProgressBar()
			cancel := widget.NewButton(T("common.cancel"), nil)
			controls := container.NewBorder(nil, nil, nil, cancel, container.NewVBox(activity, progress))
			return container.NewVBox(label, controls, widget.NewSeparator())
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			task, ok := s.transferAt(kind, id)
			if !ok {
				return
			}
			updateTransferRow(obj.(*fyne.Container), task, func() { s.cancelTransfer(task.id) })
		},
	)
}

// updateTransferRow draws one transfer: its title, a progress bar while it
// runs and a cancel button while it can still be stopped.
func updateTransferRow(row *fyne.Container, task operation, onCancel func()) {
	row.Objects[0].(*widget.Label).SetText(formatOperation(task))
	controls := row.Objects[1].(*fyne.Container)
	bars := controls.Objects[0].(*fyne.Container)
	activity := bars.Objects[0].(*widget.ProgressBarInfinite)
	progress := bars.Objects[1].(*widget.ProgressBar)
	cancel := controls.Objects[1].(*widget.Button)
	cancel.OnTapped = onCancel
	running := task.status == T("status.running") || task.status == T("status.cancelling")
	waiting := task.status == T("status.waiting")
	switch {
	case running:
		controls.Show()
		bars.Show()
		if task.cancel != nil && task.status == T("status.running") {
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
	case waiting:
		controls.Show()
		bars.Hide()
		activity.Stop()
		activity.Hide()
		progress.Hide()
		cancel.Show()
		cancel.Enable()
	default:
		controls.Hide()
		cancel.Hide()
		cancel.Disable()
		activity.Stop()
		activity.Hide()
		progress.Hide()
	}
}

func (s *uiState) buildOperationsPage() fyne.CanvasObject {
	s.downloadsList = s.newTransferList(transferDownload)
	s.downloadsEmpty = widget.NewLabel(T("transfers.no_downloads"))
	s.downloadsEmpty.Alignment = fyne.TextAlignCenter

	s.uploadsList = s.newTransferList(transferUpload)
	s.uploadsList.OnSelected = func(id widget.ListItemID) {
		task, ok := s.transferAt(transferUpload, id)
		if !ok {
			return
		}
		s.selectedTransferID = task.id
		s.uploadFilesIndex = id
		s.refreshUploadFiles()
	}
	s.uploadsList.OnUnselected = func(widget.ListItemID) {
		s.selectedTransferID = -1
		s.uploadFilesIndex = -1
		s.refreshUploadFiles()
	}
	s.uploadsEmpty = widget.NewLabel(T("transfers.no_uploads"))
	s.uploadsEmpty.Alignment = fyne.TextAlignCenter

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
	s.historyEmpty = widget.NewLabel(T("history.empty"))
	s.historyEmpty.Alignment = fyne.TextAlignCenter

	uploadFilesPane := s.buildUploadFilesPane()
	uploadsContent := container.NewStack(s.uploadsList, container.NewCenter(s.uploadsEmpty))
	uploadsSplit := container.NewVSplit(uploadsContent, uploadFilesPane)
	uploadsSplit.Offset = 0.55

	downloadsContent := container.NewStack(s.downloadsList, container.NewCenter(s.downloadsEmpty))
	s.downloadsTab = container.NewTabItemWithIcon(T("transfers.tab_downloads"), theme.DownloadIcon(), downloadsContent)
	s.uploadsTab = container.NewTabItemWithIcon(T("transfers.tab_uploads"), theme.UploadIcon(), uploadsSplit)
	s.transferTabs = container.NewAppTabs(s.downloadsTab, s.uploadsTab)

	s.historyPage = container.NewStack(s.historyList, container.NewCenter(s.historyEmpty))
	s.historyPage.Hide()
	s.downloadsList.Hide()
	s.uploadsList.Hide()
	s.historyList.Hide()
	s.uploadFilesList.Hide()
	s.refreshUploadFiles()
	return s.transferTabs
}

// buildUploadFilesPane creates the per-file list of the selected upload,
// where files that have not started yet can be excluded.
func (s *uiState) buildUploadFilesPane() fyne.CanvasObject {
	s.uploadFilesHeader = widget.NewLabelWithStyle(T("upload.files_title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	s.uploadFilesDestLbl = widget.NewLabel("")
	s.uploadFilesDestLbl.Truncation = fyne.TextTruncateEllipsis
	s.uploadFilesEmpty = widget.NewLabel(T("transfers.pick_upload"))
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
			checked, status := true, T("status.waiting")
			if state != nil {
				checked, status = state.snapshot(item.LocalPath)
				if status == "" {
					status = T("status.waiting")
				}
			}
			// Detach the handler while the box is redrawn for this row, so a
			// recycled row does not report a change for the previous file.
			include.OnChanged = nil
			include.SetChecked(checked)
			include.OnChanged = func(checked bool) {
				if state == nil || !state.setEnabled(item.LocalPath, checked) {
					s.uploadFilesList.Refresh()
					return
				}
				s.refreshUploadFiles()
			}
			if status == T("status.uploading") || status == T("status.done") || status == T("status.error") {
				include.Disable()
			} else {
				include.Enable()
			}
			row.Objects[0].(*widget.Label).SetText(uploadRelativePath(item, s.uploadFilesDest))
			statusLabel.SetText(status)
			right.Objects[1].(*widget.Label).SetText(formatSize(uint64(item.Size), false))
			// Status and size change width; lay the row out again so they
			// do not overlap.
			row.Refresh()
		},
	)
	return container.NewBorder(
		container.NewVBox(s.uploadFilesHeader, s.uploadFilesDestLbl, widget.NewSeparator()),
		nil, nil, nil,
		container.NewStack(s.uploadFilesList, container.NewCenter(s.uploadFilesEmpty)),
	)
}

// showOperations opens the transfers page on the tab that was open last.
func (s *uiState) showOperations() {
	s.drivePage.Hide()
	s.historyPage.Hide()
	s.operationsPage.Show()
	s.refreshOperationLists()
}

func (s *uiState) showDownloads() {
	s.showOperations()
}

// showTransfers opens the transfers page on the tab for kind.
func (s *uiState) showTransfers(kind transferKind) {
	if s.transferTabs != nil {
		if kind == transferUpload {
			s.transferTabs.Select(s.uploadsTab)
		} else {
			s.transferTabs.Select(s.downloadsTab)
		}
	}
	s.showOperations()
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

func showListOrEmpty(list *widget.List, empty *widget.Label, count int) {
	if list == nil {
		return
	}
	if count == 0 {
		list.Hide()
		empty.Show()
		return
	}
	empty.Hide()
	list.Show()
	list.Refresh()
}

func (s *uiState) refreshOperationLists() {
	downloads := len(s.transferRows(transferDownload))
	uploads := len(s.transferRows(transferUpload))
	showListOrEmpty(s.downloadsList, s.downloadsEmpty, downloads)
	showListOrEmpty(s.uploadsList, s.uploadsEmpty, uploads)
	showListOrEmpty(s.historyList, s.historyEmpty, len(s.history))
	s.refreshUploadFiles()

	activeDownloads, activeUploads := 0, 0
	for _, transfer := range s.transfers {
		if transfer.status != T("status.running") {
			continue
		}
		if transfer.kind == transferUpload {
			activeUploads++
		} else {
			activeDownloads++
		}
	}
	if s.transferTabs != nil {
		s.downloadsTab.Text = tabTitle(T("transfers.tab_downloads"), activeDownloads)
		s.uploadsTab.Text = tabTitle(T("nav.transfers"), activeUploads)
		s.transferTabs.Refresh()
	}
	if s.downloadsButton != nil {
		s.downloadsButton.SetText(tabTitle(T("nav.transfers"), activeDownloads+activeUploads))
	}
}

func tabTitle(title string, active int) string {
	if active > 0 {
		return fmt.Sprintf("%s (%d)", title, active)
	}
	return title
}

// refreshUploadFiles shows the pending files of the selected upload under
// the uploads list. It is called on every progress tick, so it recomputes
// the list only when the selected upload actually changes.
func (s *uiState) refreshUploadFiles() {
	if s.uploadFilesList == nil {
		return
	}

	row := s.transferRow(transferUpload, s.selectedTransferID)
	if s.selectedTransferID != -1 && row < 0 {
		// The selected upload has finished or was canceled.
		s.selectedTransferID = -1
		s.uploadFilesIndex = -1
		s.uploadsList.UnselectAll()
	}

	if row >= 0 && row != s.uploadFilesIndex {
		// Rows above the selected one were removed; re-select it by row.
		s.uploadFilesIndex = row
		s.uploadsList.Select(row)
		return
	}

	var plan []runner.PlannedUpload
	destination := ""
	var selection *uploadSelection
	if idx := s.transferIndex(s.selectedTransferID); idx >= 0 && row >= 0 {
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
		s.uploadFilesHeader.SetText(T("upload.files_title"))
		s.uploadFilesDestLbl.SetText("")
		return
	}

	s.uploadFilesDestLbl.SetText(T("upload.destination") + destination)
	s.uploadFilesEmpty.Hide()
	s.uploadFilesList.Show()
	s.updateUploadFilesSummary(plan, destination, selection)
	s.uploadFilesList.Refresh()
	s.uploadFilesList.ScrollToTop()
}

// selectTransfer selects an upload so its files are shown in the pane.
func (s *uiState) selectTransfer(id int) {
	if s.uploadsList == nil {
		return
	}
	if row := s.transferRow(transferUpload, id); row >= 0 {
		s.uploadsList.Select(row)
	}
}

// cancelTransfer stops transfer id: a queued download is dropped at once,
// a running transfer is asked to stop and finishes on its own goroutine.
func (s *uiState) cancelTransfer(id int) {
	idx := s.transferIndex(id)
	if idx < 0 {
		return
	}
	task := &s.transfers[idx]
	if task.cancel == nil || (task.status != T("status.running") && task.status != T("status.waiting")) {
		return
	}
	if task.status == T("status.waiting") {
		task.cancel()
		s.history[task.historyIndex].status = T("status.cancelled")
		s.removeDownloadJob(task.id)
		s.transfers = append(s.transfers[:idx], s.transfers[idx+1:]...)
		s.refreshOperationLists()
		return
	}
	task.status = T("status.cancelling")
	task.cancel()
	s.history[task.historyIndex].status = task.status
	s.refreshOperationLists()
}
