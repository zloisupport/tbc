package ui

import (
	"fmt"

	"tbc/assets"
	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// folderState tells what the file area of the drive page shows: the items,
// or a picture while the folder loads, when it is empty or failed to load.
type folderState int

const (
	folderReady folderState = iota
	folderLoading
	folderEmpty
	folderError
)

const maxStateDetail = 200

// buildFolderStatePane creates the picture shown in place of the file list.
func (s *uiState) buildFolderStatePane() fyne.CanvasObject {
	s.stateImage = canvas.NewImageFromResource(assets.Loading)
	s.stateImage.FillMode = canvas.ImageFillContain
	s.stateImage.SetMinSize(fyne.NewSize(180, 130))
	s.stateTitle = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	s.stateDetail = widget.NewLabel("")
	s.stateDetail.Alignment = fyne.TextAlignCenter
	s.stateRetry = widget.NewButtonWithIcon("Повторить", theme.ViewRefreshIcon(), func() {
		if s.retry != nil {
			s.retry()
		}
	})
	s.statePane = container.NewCenter(container.NewVBox(
		container.NewCenter(s.stateImage),
		s.stateTitle,
		s.stateDetail,
		container.NewCenter(s.stateRetry),
	))
	s.statePane.Hide()
	return s.statePane
}

// setFolderState shows the items or the picture for state. detail is an
// extra line under the title, such as the error text.
func (s *uiState) setFolderState(state folderState, title, detail string) {
	s.folderState = state
	if s.statePane == nil {
		return
	}
	if runes := []rune(detail); len(runes) > maxStateDetail {
		detail = string(runes[:maxStateDetail]) + "…"
	}
	switch state {
	case folderLoading:
		s.stateImage.Resource = assets.Loading
	case folderEmpty:
		s.stateImage.Resource = assets.Empty
	case folderError:
		s.stateImage.Resource = assets.Error
	}
	s.stateImage.Refresh()
	s.stateTitle.SetText(title)
	s.stateDetail.SetText(detail)
	setVisible(s.stateDetail, detail != "")
	setVisible(s.stateRetry, state == folderError && s.retry != nil)
	s.updateFolderViews()
}

// updateFolderViews shows either the list or the tiles, as chosen by the
// view mode, or the state picture when there is nothing to list.
func (s *uiState) updateFolderViews() {
	if s.list == nil || s.grid == nil {
		return
	}
	ready := s.folderState == folderReady
	if s.statePane != nil {
		setVisible(s.statePane, !ready)
	}
	showList := ready && s.viewMode == viewList
	setVisible(s.list, showList)
	setVisible(s.listHeader, showList)
	setVisible(s.grid, ready && s.viewMode == viewGrid)
}

func setVisible(o fyne.CanvasObject, visible bool) {
	if o == nil {
		return
	}
	if visible {
		o.Show()
	} else {
		o.Hide()
	}
}

// showFolder lists the items of folder dir, or the empty picture.
func (s *uiState) showFolder(dir string, items []*terabox.Item) {
	s.items = items
	s.setBreadcrumb(dir)
	s.updateHistoryButtons()
	s.clearSelection()
	if len(items) == 0 {
		s.setFolderState(folderEmpty, "Папка пуста", "Перетащите сюда файлы или папки с компьютера, чтобы загрузить их")
	} else {
		s.setFolderState(folderReady, "", "")
	}
	s.status.SetText(fmt.Sprintf("%d объектов", len(items)))
}

// showLoadError replaces the list with the error picture; retry is run by
// the "Повторить" button.
func (s *uiState) showLoadError(title string, err error, retry func()) {
	s.retry = retry
	s.setFolderState(folderError, title, err.Error())
	s.status.SetText(title)
}

// openFolder changes to target and lists it. While it loads, the file area
// shows the loading picture instead of a blocking progress dialog. after,
// if set, runs once the folder is open and gets the previous folder.
func (s *uiState) openFolder(target string, after func(old string)) {
	if s.client == nil || s.busy {
		return
	}
	s.busy = true
	old := s.client.GetCwd()
	s.retry = nil
	s.setFolderState(folderLoading, "Загрузка…", "")
	s.status.SetText("Загрузка списка…")
	go func() {
		err := s.client.ChDir(target)
		dir := s.client.GetCwd()
		var items []*terabox.Item
		if err == nil {
			items, err = s.client.List(terabox.ListOptions{RemoteDir: dir, OrderBy: terabox.OrderByName})
		}
		fyne.Do(func() {
			s.busy = false
			if err != nil {
				s.recordAction("Открытие папки: "+target, "Ошибка: "+err.Error())
				s.showLoadError("Не удалось открыть папку", err, func() { s.openFolder(target, after) })
				return
			}
			if after != nil {
				after(old)
			}
			s.showFolder(dir, items)
		})
	}()
}
