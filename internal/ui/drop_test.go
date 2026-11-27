package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

func TestDroppedPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	web, _ := storage.ParseURI("https://example.com/page")
	uris := []fyne.URI{
		storage.NewFileURI(file),
		storage.NewFileURI(dir),
		storage.NewFileURI(file), // duplicate
		storage.NewFileURI(filepath.Join(dir, "missing")),
		web,
	}
	if got, want := droppedPaths(uris), []string{file, dir}; !reflect.DeepEqual(got, want) {
		t.Errorf("droppedPaths = %q, want %q", got, want)
	}
}
