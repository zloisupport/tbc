package ui

import (
	"fmt"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
)

// droppedPaths turns dropped URIs into local paths of files and folders
// that exist, skipping anything else (links to web pages and so on).
func droppedPaths(uris []fyne.URI) []string {
	var paths []string
	seen := make(map[string]bool)
	for _, uri := range uris {
		if uri == nil || uri.Scheme() != "file" {
			continue
		}
		p := localPath(uri)
		if seen[p] {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		seen[p] = true
		paths = append(paths, p)
	}
	return paths
}

// onDropped uploads files and folders dragged onto the drive page into the
// folder that is open there.
func (s *uiState) onDropped(_ fyne.Position, uris []fyne.URI) {
	if s.client == nil || s.drivePage == nil || !s.drivePage.Visible() {
		return
	}
	paths := droppedPaths(uris)
	if len(paths) == 0 {
		return
	}
	if s.preparingUpload {
		dialog.ShowInformation("Загрузка", "Подождите: готовится предыдущая загрузка.", s.window)
		return
	}
	destination := s.client.GetCwd()
	what := filepath.Base(paths[0])
	if len(paths) > 1 {
		what = fmt.Sprintf("%s и ещё %d", what, len(paths)-1)
	}
	dialog.ShowConfirm("Загрузка на TeraBox",
		fmt.Sprintf("Загрузить «%s» в папку %s?", what, destination),
		func(ok bool) {
			if ok {
				s.startUploadTo(paths, destination)
			}
		}, s.window)
}
