package ui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestPathPickerSmoke(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := test.NewWindow(nil)
	defer w.Close()

	dir := t.TempDir()
	first := filepath.Join(dir, "first")
	second := filepath.Join(dir, "second")
	if err := os.Mkdir(first, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(second, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	folders := newPathPicker(w, dir, pickFolders, func([]string, string) {})
	if len(folders.entries) != 2 {
		t.Fatalf("folder picker entries = %d, want 2", len(folders.entries))
	}
	folders.Show()
	folders.toggle(first)
	folders.toggle(second)
	if folders.summary.Text != "Выбрано папок: 2" {
		t.Fatalf("summary = %q", folders.summary.Text)
	}
	folders.dialog.Hide()

	files := newPathPicker(w, dir, pickFiles, func([]string, string) {})
	if len(files.entries) != 3 {
		t.Fatalf("file picker entries = %d, want 3", len(files.entries))
	}
	files.Show()
	files.toggle(filepath.Join(dir, "file.txt"))
	if files.summary.Text != "Выбран 1 файл" {
		t.Fatalf("summary = %q", files.summary.Text)
	}
	files.dialog.Hide()

	download := newPathPicker(w, dir, pickDownloadFolder, func([]string, string) {})
	if len(download.entries) != 2 {
		t.Fatalf("download picker entries = %d, want 2", len(download.entries))
	}
	download.Show()
	download.toggle(first)
	download.toggle(second)
	if len(download.order) != 1 || download.order[0] != second {
		t.Fatalf("download selection = %#v, want only %q", download.order, second)
	}
	if download.summary.Text != "Папка: second" {
		t.Fatalf("summary = %q", download.summary.Text)
	}
	download.dialog.Hide()
}
