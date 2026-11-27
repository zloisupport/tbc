package ui

import (
	"context"
	"testing"

	"tbc/internal/runner"
	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func newTransfersTestState(t *testing.T) *uiState {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	w := test.NewWindow(nil)
	t.Cleanup(w.Close)
	s := newUIState(a, w, nil)
	w.SetContent(s.build())
	w.Resize(fyne.NewSize(900, 600))
	return s
}

func addTransfer(s *uiState, kind transferKind, name, status string) int {
	s.nextTransferID++
	_, cancel := context.WithCancel(context.Background())
	op := operation{id: s.nextTransferID, kind: kind, fileName: name, status: status,
		cancel: cancel, historyIndex: len(s.history)}
	if kind == transferUpload {
		op.title = "Загрузка"
		op.uploadDestination = "/remote"
		op.uploadPlan = []runner.PlannedUpload{
			{UploadFile: terabox.UploadFile{LocalPath: "C:/" + name, RemoteDir: "/remote", FileName: name}, Size: 4},
		}
		op.uploadSelection = newUploadSelection(op.uploadPlan)
	} else {
		op.title = "Скачивание"
	}
	s.history = append(s.history, op)
	s.transfers = append(s.transfers, op)
	return op.id
}

func TestTransfersAreSplitIntoTabs(t *testing.T) {
	s := newTransfersTestState(t)
	addTransfer(s, transferDownload, "movie.mp4", "Выполняется")
	addTransfer(s, transferUpload, "photo.jpg", "Выполняется")
	addTransfer(s, transferDownload, "doc.pdf", "Ожидает")
	s.showOperations()

	if got := s.downloadsList.Length(); got != 2 {
		t.Fatalf("downloads tab rows = %d, want 2", got)
	}
	if got := s.uploadsList.Length(); got != 1 {
		t.Fatalf("uploads tab rows = %d, want 1", got)
	}
	if task, _ := s.transferAt(transferDownload, 1); task.fileName != "doc.pdf" {
		t.Fatalf("second download = %q", task.fileName)
	}
	if task, _ := s.transferAt(transferUpload, 0); task.fileName != "photo.jpg" {
		t.Fatalf("upload = %q", task.fileName)
	}
	if s.downloadsTab.Text != "Скачивания (1)" || s.uploadsTab.Text != "Загрузки (1)" {
		t.Fatalf("tab titles = %q, %q", s.downloadsTab.Text, s.uploadsTab.Text)
	}
	if s.downloadsButton.Text != "Загрузки (2)" {
		t.Fatalf("header button = %q", s.downloadsButton.Text)
	}
	if s.downloadsEmpty.Visible() || s.uploadsEmpty.Visible() {
		t.Fatal("empty placeholders should be hidden when tabs have rows")
	}
}

func TestEmptyTabsShowPlaceholders(t *testing.T) {
	s := newTransfersTestState(t)
	s.showOperations()
	if !s.downloadsEmpty.Visible() || s.downloadsList.Visible() {
		t.Fatal("downloads tab should show its placeholder")
	}
	if !s.uploadsEmpty.Visible() || s.uploadsList.Visible() {
		t.Fatal("uploads tab should show its placeholder")
	}
	if s.downloadsTab.Text != "Скачивания" || s.uploadsTab.Text != "Загрузки" {
		t.Fatalf("tab titles = %q, %q", s.downloadsTab.Text, s.uploadsTab.Text)
	}
}

func TestShowTransfersOpensMatchingTab(t *testing.T) {
	s := newTransfersTestState(t)
	s.showTransfers(transferUpload)
	if s.transferTabs.Selected() != s.uploadsTab || !s.operationsPage.Visible() || s.drivePage.Visible() {
		t.Fatal("uploads tab should be open")
	}
	s.showTransfers(transferDownload)
	if s.transferTabs.Selected() != s.downloadsTab {
		t.Fatal("downloads tab should be open")
	}
}

func TestCancelQueuedDownloadDoesNotTouchUploads(t *testing.T) {
	s := newTransfersTestState(t)
	upload := addTransfer(s, transferUpload, "photo.jpg", "Выполняется")
	queued := addTransfer(s, transferDownload, "movie.mp4", "Ожидает")
	s.selectTransfer(upload)

	// Row 0 of the downloads tab is transfer index 1; cancelling it must not
	// remove the upload in row 0 of the uploads tab.
	s.cancelTransfer(queued)
	if s.transferIndex(queued) >= 0 {
		t.Fatal("queued download should be removed")
	}
	if s.transferIndex(upload) < 0 {
		t.Fatal("upload must stay")
	}
	if len(s.uploadFiles) != 1 || s.selectedTransferID != upload {
		t.Fatalf("upload pane lost its selection: files=%d selected=%d", len(s.uploadFiles), s.selectedTransferID)
	}
	if s.history[1].status != "Отменено" {
		t.Fatalf("history status = %q", s.history[1].status)
	}
}

func TestUploadPaneFollowsSelectedUploadAfterRowsShift(t *testing.T) {
	s := newTransfersTestState(t)
	first := addTransfer(s, transferUpload, "a.jpg", "Выполняется")
	second := addTransfer(s, transferUpload, "b.jpg", "Выполняется")
	s.refreshOperationLists()
	s.selectTransfer(second)
	if s.uploadFilesIndex != 1 || s.uploadFiles[0].FileName != "b.jpg" {
		t.Fatalf("selected row=%d files=%v", s.uploadFilesIndex, s.uploadFiles)
	}
	// The first upload finishes and its row disappears.
	s.transfers = append(s.transfers[:s.transferIndex(first)], s.transfers[s.transferIndex(first)+1:]...)
	s.refreshOperationLists()
	if s.uploadFilesIndex != 0 || s.selectedTransferID != second || s.uploadFiles[0].FileName != "b.jpg" {
		t.Fatalf("after shift: row=%d id=%d files=%v", s.uploadFilesIndex, s.selectedTransferID, s.uploadFiles)
	}
}

func TestUploadFileRowShowsCheckState(t *testing.T) {
	s := newTransfersTestState(t)
	up := addTransfer(s, transferUpload, "photo.jpg", "Выполняется")
	s.showTransfers(transferUpload)
	s.selectTransfer(up)

	sel := s.transfers[s.transferIndex(up)].uploadSelection
	if !sel.setEnabled("C:/photo.jpg", false) {
		t.Fatal("file should be excludable before it starts")
	}
	s.refreshUploadFiles()
	if enabled, status := sel.snapshot("C:/photo.jpg"); enabled || status != "Пропущен" {
		t.Fatalf("redraw changed the selection: enabled=%v status=%q", enabled, status)
	}
	if s.uploadFilesHeader.Text != "Отмечено к загрузке: 0 из 1 файлов, 0 B" {
		t.Fatalf("header = %q", s.uploadFilesHeader.Text)
	}
}
