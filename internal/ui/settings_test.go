package ui

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
)

func TestGUISettingsRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "tbc-gui.ini")
	s := loadGUISettings(file)
	s.DownloadDir = `C:\Downloads`
	s.LastUploadDir = `C:\Photos`
	when := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	for i := 0; i < 12; i++ {
		s.addRecent(transferDownload, recentTransfer{Time: when, Name: fmt.Sprintf("d%d", i), Status: "Готово", Path: `C:\Downloads`})
	}
	s.addRecent(transferUpload, recentTransfer{Time: when, Name: "a=b\nc", Status: "Ошибка: x", Path: "/remote"})
	if err := s.save(); err != nil {
		t.Fatal(err)
	}

	got := loadGUISettings(file)
	if got.DownloadDir != s.DownloadDir || got.LastUploadDir != s.LastUploadDir {
		t.Errorf("paths = %q, %q", got.DownloadDir, got.LastUploadDir)
	}
	if len(got.RecentDownloads) != recentTransfersLimit {
		t.Fatalf("downloads = %d, want %d", len(got.RecentDownloads), recentTransfersLimit)
	}
	if got.RecentDownloads[0].Name != "d11" || got.RecentDownloads[9].Name != "d2" {
		t.Errorf("download order = %q … %q", got.RecentDownloads[0].Name, got.RecentDownloads[9].Name)
	}
	if !got.RecentDownloads[0].Time.Equal(when) {
		t.Errorf("time = %v, want %v", got.RecentDownloads[0].Time, when)
	}
	if len(got.RecentUploads) != 1 || got.RecentUploads[0].Name != "a=b c" || got.RecentUploads[0].Path != "/remote" {
		t.Errorf("uploads = %+v", got.RecentUploads)
	}
}

func TestUseSettingsRestoresHistory(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := test.NewWindow(nil)
	defer w.Close()

	dir := t.TempDir()
	s := newUIState(a, w, nil)
	s.useSettings(&guiSettings{
		DownloadDir:     dir,
		RecentDownloads: []recentTransfer{{Time: time.Unix(200, 0), Name: "new.bin", Status: "Готово"}},
		RecentUploads:   []recentTransfer{{Time: time.Unix(100, 0), Name: "old.bin", Status: "Готово"}},
	})
	if s.downloadDir != dir {
		t.Errorf("downloadDir = %q, want %q", s.downloadDir, dir)
	}
	if len(s.history) != 2 || s.history[0].fileName != "old.bin" || s.history[1].fileName != "new.bin" {
		t.Errorf("history = %+v", s.history)
	}
}
