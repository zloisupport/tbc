package ui

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The GUI keeps its own settings in an INI file, separate from the CLI:
//
//	[paths]
//	download_dir    = C:\Users\me\Downloads
//	last_upload_dir = C:\Users\me\Pictures
//
//	[view]
//	mode = grid        ; list or grid
//
//	[download.1]
//	time  = 2026-11-28 10:15:00
//	name   = video.mp4
//	status = Готово
//	path   = C:\Users\me\Downloads
//
//	[upload.1]
//	...
//
// Sections download.N and upload.N hold the last recentTransfersLimit
// transfers of each kind, newest first.

const (
	settingsFileName     = "tbc-gui.ini"
	recentTransfersLimit = 10
	settingsTimeLayout   = "2006-01-02 15:04:05"
)

type recentTransfer struct {
	Time   time.Time
	Name   string
	Status string
	Path   string
}

type guiSettings struct {
	// file is where the settings are saved; empty keeps them in memory only.
	file string

	DownloadDir     string
	LastUploadDir   string
	ViewMode        string
	RecentDownloads []recentTransfer
	RecentUploads   []recentTransfer
}

// defaultSettingsPath returns <user config dir>/tbc/tbc-gui.ini, or the
// file named by TBC_GUI_CONFIG when it is set.
func defaultSettingsPath() string {
	if custom := strings.TrimSpace(os.Getenv("TBC_GUI_CONFIG")); custom != "" {
		return custom
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return settingsFileName
	}
	return filepath.Join(dir, "tbc", settingsFileName)
}

// loadGUISettings reads the settings at file. A missing or unreadable file
// gives empty settings that will be saved to file later.
func loadGUISettings(file string) *guiSettings {
	s := &guiSettings{file: file}
	if file == "" {
		return s
	}
	f, err := os.Open(file)
	if err != nil {
		return s
	}
	defer f.Close()
	s.parse(bufio.NewScanner(f))
	return s
}

func (s *guiSettings) parse(scanner *bufio.Scanner) {
	type numbered struct {
		n int
		t recentTransfer
	}
	var downloads, uploads []numbered
	section := ""
	var current *recentTransfer

	flush := func() {
		if current == nil {
			return
		}
		kind, num, _ := strings.Cut(section, ".")
		n, err := strconv.Atoi(num)
		if err == nil && current.Name != "" {
			switch kind {
			case "download":
				downloads = append(downloads, numbered{n, *current})
			case "upload":
				uploads = append(uploads, numbered{n, *current})
			}
		}
		current = nil
	}

	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if strings.HasPrefix(section, "download.") || strings.HasPrefix(section, "upload.") {
				current = &recentTransfer{}
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch {
		case section == "paths" && key == "download_dir":
			s.DownloadDir = value
		case section == "paths" && key == "last_upload_dir":
			s.LastUploadDir = value
		case section == "view" && key == "mode":
			s.ViewMode = strings.ToLower(value)
		case current != nil:
			switch key {
			case "time":
				if t, err := time.ParseInLocation(settingsTimeLayout, value, time.Local); err == nil {
					current.Time = t
				}
			case "name":
				current.Name = value
			case "status":
				current.Status = value
			case "path":
				current.Path = value
			}
		}
	}
	flush()

	collect := func(items []numbered) []recentTransfer {
		sort.SliceStable(items, func(i, j int) bool { return items[i].n < items[j].n })
		out := make([]recentTransfer, 0, len(items))
		for _, item := range items {
			out = append(out, item.t)
		}
		return limitRecent(out)
	}
	s.RecentDownloads = collect(downloads)
	s.RecentUploads = collect(uploads)
}

func limitRecent(items []recentTransfer) []recentTransfer {
	if len(items) > recentTransfersLimit {
		return items[:recentTransfersLimit]
	}
	return items
}

// addRecent puts t at the top of the recent list for kind.
func (s *guiSettings) addRecent(kind transferKind, t recentTransfer) {
	if kind == transferUpload {
		s.RecentUploads = limitRecent(append([]recentTransfer{t}, s.RecentUploads...))
	} else {
		s.RecentDownloads = limitRecent(append([]recentTransfer{t}, s.RecentDownloads...))
	}
}

func (s *guiSettings) encode() string {
	var b strings.Builder
	b.WriteString("; Настройки tbc-gui\n\n[paths]\n")
	fmt.Fprintf(&b, "download_dir = %s\n", iniValue(s.DownloadDir))
	fmt.Fprintf(&b, "last_upload_dir = %s\n", iniValue(s.LastUploadDir))
	if s.ViewMode != "" {
		fmt.Fprintf(&b, "\n[view]\nmode = %s\n", iniValue(s.ViewMode))
	}
	write := func(prefix string, items []recentTransfer) {
		for i, t := range items {
			fmt.Fprintf(&b, "\n[%s.%d]\n", prefix, i+1)
			fmt.Fprintf(&b, "time = %s\n", t.Time.Format(settingsTimeLayout))
			fmt.Fprintf(&b, "name = %s\n", iniValue(t.Name))
			fmt.Fprintf(&b, "status = %s\n", iniValue(t.Status))
			fmt.Fprintf(&b, "path = %s\n", iniValue(t.Path))
		}
	}
	write("download", s.RecentDownloads)
	write("upload", s.RecentUploads)
	return b.String()
}

// iniValue keeps a value on one line.
func iniValue(v string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(v)
}

// save writes the settings atomically. It does nothing for in-memory settings.
func (s *guiSettings) save() error {
	if s == nil || s.file == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, []byte(s.encode()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

// useSettings applies saved settings: the download folder and the recent
// transfers, which are shown on the history page.
func (s *uiState) useSettings(settings *guiSettings) {
	if settings == nil {
		settings = &guiSettings{}
	}
	s.settings = settings
	s.viewMode = parseViewMode(settings.ViewMode)
	s.updateFolderViews()
	s.updateViewButtons()
	if settings.DownloadDir != "" {
		if info, err := os.Stat(settings.DownloadDir); err == nil && info.IsDir() {
			s.downloadDir = settings.DownloadDir
		}
	}

	var restored []operation
	add := func(title string, items []recentTransfer) {
		for _, t := range items {
			restored = append(restored, operation{started: t.Time, title: title, fileName: t.Name, status: t.Status})
		}
	}
	add(T("transfer.download"), settings.RecentDownloads)
	add(T("transfer.upload"), settings.RecentUploads)
	sort.SliceStable(restored, func(i, j int) bool { return restored[i].started.Before(restored[j].started) })
	// Restored entries go before this session's history; shift the indexes
	// that point into it.
	for i := range s.transfers {
		s.transfers[i].historyIndex += len(restored)
	}
	s.history = append(restored, s.history...)
	s.refreshOperationLists()
}

func (s *uiState) saveSettings() {
	if err := s.settings.save(); err != nil && s.status != nil {
		s.status.SetText(T("settings.save_failed") + err.Error())
	}
}

// rememberTransfer adds a finished transfer to the recent list in the
// settings file. path is the local folder for downloads and the TeraBox
// folder for uploads.
func (s *uiState) rememberTransfer(kind transferKind, name, status, path string) {
	if name == "" {
		return
	}
	s.settings.addRecent(kind, recentTransfer{Time: time.Now(), Name: name, Status: status, Path: path})
	s.saveSettings()
}
