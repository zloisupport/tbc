package ui

import (
	"testing"

	"tbc/internal/runner"
	"tbc/internal/terabox"

	"fyne.io/fyne/v2/test"
)

func TestUploadRelativePath(t *testing.T) {
	item := runner.PlannedUpload{UploadFile: terabox.UploadFile{
		RemoteDir: "/remote/album/sub",
		FileName:  "b.bin",
	}}
	if got, want := uploadRelativePath(item, "/remote"), "album/sub/b.bin"; got != want {
		t.Errorf("uploadRelativePath = %q, want %q", got, want)
	}

	item = runner.PlannedUpload{UploadFile: terabox.UploadFile{
		RemoteDir: "/album",
		FileName:  "a.txt",
	}}
	if got, want := uploadRelativePath(item, "/"), "album/a.txt"; got != want {
		t.Errorf("uploadRelativePath from root = %q, want %q", got, want)
	}
}

func TestUploadFilesPaneShowsSelectedPlan(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := test.NewWindow(nil)
	defer w.Close()

	s := newUIState(a, w, nil)
	s.buildOperationsPage()

	s.transfers = append(s.transfers, operation{
		id:                7,
		kind:              transferUpload,
		title:             "Загрузка",
		status:            "Выполняется",
		uploadDestination: "/remote",
		uploadPlan: []runner.PlannedUpload{
			{UploadFile: terabox.UploadFile{RemoteDir: "/remote/album", FileName: "a.txt"}, Size: 3},
			{UploadFile: terabox.UploadFile{RemoteDir: "/remote/album/sub", FileName: "b.bin"}, Size: 5},
		},
	})
	s.selectTransfer(7)

	if len(s.uploadFiles) != 2 {
		t.Fatalf("upload files = %d, want 2", len(s.uploadFiles))
	}
	if want := "Отмечено к загрузке: 2 из 2 файлов, 8 B"; s.uploadFilesHeader.Text != want {
		t.Fatalf("header = %q, want %q", s.uploadFilesHeader.Text, want)
	}
	if s.uploadFilesDestLbl.Text != "Куда: /remote" {
		t.Fatalf("destination = %q", s.uploadFilesDestLbl.Text)
	}
	if s.uploadFilesList.Hidden {
		t.Fatal("upload files list is hidden")
	}

	// Removing the selected transfer must clear the file pane.
	s.transfers = nil
	s.uploadsList.UnselectAll()
	s.refreshUploadFiles()
	if len(s.uploadFiles) != 0 {
		t.Fatalf("upload files after removal = %d, want 0", len(s.uploadFiles))
	}
	if !s.uploadFilesList.Hidden {
		t.Fatal("upload files list is visible without a selected transfer")
	}
}
