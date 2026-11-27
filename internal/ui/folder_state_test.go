package ui

import (
	"errors"
	"testing"

	"tbc/assets"
	"tbc/internal/terabox"
)

func TestFolderStateShowsPictures(t *testing.T) {
	s := newDriveTestState(t)

	s.setFolderState(folderLoading, "Загрузка…", "")
	if !s.statePane.Visible() || s.list.Visible() || s.grid.Visible() || s.listHeader.Visible() {
		t.Fatal("loading must hide the file views and show the picture")
	}
	if s.stateImage.Resource != assets.Loading || s.stateRetry.Visible() {
		t.Errorf("loading: image %s, retry visible %v", s.stateImage.Resource.Name(), s.stateRetry.Visible())
	}

	// Switching the view while loading must not bring the files back.
	s.setViewMode(viewGrid)
	if s.grid.Visible() || !s.statePane.Visible() {
		t.Error("view switch while loading showed the tiles")
	}
	s.setViewMode(viewList)

	retried := false
	s.showLoadError("Не удалось загрузить список", errors.New("boom"), func() { retried = true })
	if s.stateImage.Resource != assets.Error || !s.stateRetry.Visible() || s.stateDetail.Text != "boom" {
		t.Errorf("error: image %s, retry visible %v, detail %q", s.stateImage.Resource.Name(), s.stateRetry.Visible(), s.stateDetail.Text)
	}
	s.stateRetry.OnTapped()
	if !retried {
		t.Error("retry button did not run retry")
	}

	s.showFolder("/empty", nil)
	if s.stateImage.Resource != assets.Empty || !s.statePane.Visible() || s.list.Visible() {
		t.Error("empty folder must show the empty picture")
	}

	s.showFolder("/", []*terabox.Item{{Name: "a.txt", Path: "/a.txt"}})
	if s.statePane.Visible() || !s.list.Visible() || !s.listHeader.Visible() {
		t.Error("folder with items must show the list")
	}
}
