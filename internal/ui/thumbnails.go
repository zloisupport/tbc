package ui

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strings"
	"sync"
	"time"

	"tbc/assets"
	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
)

// thumbnailSize is the edge of the square preview shown in the file list.
const thumbnailSize = 40

// maxThumbnailFetches limits parallel preview downloads so scrolling a large
// folder does not open dozens of connections at once.
const maxThumbnailFetches = 4

type thumbnailFetcher func(ctx context.Context, url string) ([]byte, error)

// thumbnailCache loads previews of images and videos in the background and
// keeps the decoded images for the lifetime of the window. Keys are fs_id,
// which stays the same when a file is renamed or moved.
type thumbnailCache struct {
	fetch    thumbnailFetcher
	onLoaded func(fileID uint64)
	sem      chan struct{}

	mu      sync.Mutex
	images  map[uint64]image.Image
	pending map[uint64]bool
	failed  map[uint64]bool
}

func newThumbnailCache(fetch thumbnailFetcher, onLoaded func(fileID uint64)) *thumbnailCache {
	return &thumbnailCache{
		fetch:    fetch,
		onLoaded: onLoaded,
		sem:      make(chan struct{}, maxThumbnailFetches),
		images:   make(map[uint64]image.Image),
		pending:  make(map[uint64]bool),
		failed:   make(map[uint64]bool),
	}
}

// get returns the cached preview of item. When none is cached yet it starts
// loading it and returns nil; onLoaded is called once the image is ready.
func (t *thumbnailCache) get(item *terabox.Item) image.Image {
	if t == nil || item == nil {
		return nil
	}
	url := item.ThumbnailURL()
	if url == "" {
		return nil
	}
	id := item.FileId

	t.mu.Lock()
	if img, ok := t.images[id]; ok {
		t.mu.Unlock()
		return img
	}
	if t.pending[id] || t.failed[id] {
		t.mu.Unlock()
		return nil
	}
	t.pending[id] = true
	t.mu.Unlock()

	go t.load(id, url)
	return nil
}

func (t *thumbnailCache) load(id uint64, url string) {
	t.sem <- struct{}{}
	defer func() { <-t.sem }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var img image.Image
	data, err := t.fetch(ctx, url)
	if err == nil {
		img, _, err = image.Decode(bytes.NewReader(data))
	}

	t.mu.Lock()
	delete(t.pending, id)
	if err != nil || img == nil {
		t.failed[id] = true
		t.mu.Unlock()
		return
	}
	t.images[id] = img
	t.mu.Unlock()

	if t.onLoaded != nil {
		t.onLoaded(id)
	}
}

var (
	imageExtensions = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true,
		".webp": true, ".heic": true, ".heif": true, ".tif": true, ".tiff": true,
	}
	videoExtensions = map[string]bool{
		".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true,
		".flv": true, ".webm": true, ".m4v": true, ".3gp": true, ".ts": true,
	}
	// extensionIcons maps file extensions to the icons of their file types.
	extensionIcons = map[string]fyne.Resource{
		".mp3": assets.FileTypeMusic, ".flac": assets.FileTypeMusic, ".wav": assets.FileTypeMusic,
		".ogg": assets.FileTypeMusic, ".m4a": assets.FileTypeMusic, ".aac": assets.FileTypeMusic,
		".wma": assets.FileTypeMusic, ".opus": assets.FileTypeMusic, ".ape": assets.FileTypeMusic,

		".txt": assets.FileTypeTxt, ".md": assets.FileTypeTxt, ".log": assets.FileTypeTxt,
		".ini": assets.FileTypeTxt, ".csv": assets.FileTypeTxt, ".json": assets.FileTypeTxt,
		".xml": assets.FileTypeTxt, ".yaml": assets.FileTypeTxt, ".yml": assets.FileTypeTxt,

		".doc": assets.FileTypeDoc, ".docx": assets.FileTypeDoc, ".rtf": assets.FileTypeDoc,
		".odt": assets.FileTypeDoc, ".wps": assets.FileTypeDoc,
		".xls": assets.FileTypeXls, ".xlsx": assets.FileTypeXls, ".ods": assets.FileTypeXls,
		".et": assets.FileTypeXls,
		".ppt": assets.FileTypePpt, ".pptx": assets.FileTypePpt, ".odp": assets.FileTypePpt,
		".dps": assets.FileTypePpt,
		".pdf": assets.FileTypePdf,
		".vsd": assets.FileTypeVsd, ".vsdx": assets.FileTypeVsd,
		".dwg": assets.FileTypeCAD, ".dxf": assets.FileTypeCAD, ".dwf": assets.FileTypeCAD,

		".zip": assets.FileTypeRar, ".rar": assets.FileTypeRar, ".7z": assets.FileTypeRar,
		".tar": assets.FileTypeRar, ".gz": assets.FileTypeRar, ".tgz": assets.FileTypeRar,
		".bz2": assets.FileTypeRar, ".xz": assets.FileTypeRar, ".zst": assets.FileTypeRar,

		".exe": assets.FileTypeExe, ".msi": assets.FileTypeExe, ".bat": assets.FileTypeExe,
		".cmd": assets.FileTypeExe,
		".apk": assets.FileTypeApk, ".xapk": assets.FileTypeApk, ".apks": assets.FileTypeApk,
		".ipa": assets.FileTypeIpa,
		".torrent": assets.FileTypeTorrent,
	}
	// categoryIcons is used when the extension tells nothing about the file.
	categoryIcons = map[int]fyne.Resource{
		terabox.CategoryVideo:    assets.FileTypeVideo,
		terabox.CategoryAudio:    assets.FileTypeMusic,
		terabox.CategoryImage:    assets.FileTypeImg,
		terabox.CategoryDocument: assets.FileTypeDoc,
		terabox.CategoryApp:      assets.FileTypeExe,
		terabox.CategoryTorrent:  assets.FileTypeTorrent,
	}
)

// iconFor returns the fallback icon shown until (or instead of) a preview.
func iconFor(item *terabox.Item) fyne.Resource {
	if item.IsDir != 0 {
		return assets.FileTypeFolder
	}
	ext := strings.ToLower(path.Ext(item.Name))
	switch {
	case item.Category == terabox.CategoryImage || imageExtensions[ext]:
		return assets.FileTypeImg
	case item.Category == terabox.CategoryVideo || videoExtensions[ext]:
		return assets.FileTypeVideo
	}
	if icon, ok := extensionIcons[ext]; ok {
		return icon
	}
	if icon, ok := categoryIcons[item.Category]; ok {
		return icon
	}
	return assets.FileTypeOther
}
