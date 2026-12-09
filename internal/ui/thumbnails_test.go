package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"sync/atomic"
	"testing"
	"time"

	"tbc/assets"
	"tbc/internal/terabox"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func waitLoaded(t *testing.T, ch <-chan uint64) uint64 {
	t.Helper()
	select {
	case id := <-ch:
		return id
	case <-time.After(2 * time.Second):
		t.Fatal("thumbnail was not loaded")
		return 0
	}
}

func TestThumbnailCacheLoadsOnceAndCaches(t *testing.T) {
	data := pngBytes(t)
	var calls int32
	loaded := make(chan uint64, 1)
	cache := newThumbnailCache(func(ctx context.Context, url string) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		if url != "https://thumb.example/1" {
			t.Errorf("url = %q", url)
		}
		return data, nil
	}, func(id uint64) { loaded <- id })

	item := &terabox.Item{FileId: 7, Name: "a.jpg", Thumbs: terabox.Thumbs{URL1: "https://thumb.example/1", URL3: "https://thumb.example/3"}}
	if img := cache.get(item); img != nil {
		t.Fatal("first get should start loading and return nil")
	}
	cache.get(item) // a second request while pending must not fetch again
	if id := waitLoaded(t, loaded); id != 7 {
		t.Fatalf("loaded id = %d", id)
	}
	if img := cache.get(item); img == nil || img.Bounds().Dx() != 2 {
		t.Fatalf("cached image = %v", img)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("fetch calls = %d, want 1", n)
	}
}

func TestThumbnailCacheDoesNotRetryFailures(t *testing.T) {
	var calls int32
	done := make(chan struct{}, 1)
	cache := newThumbnailCache(func(ctx context.Context, url string) ([]byte, error) {
		atomic.AddInt32(&calls, 1)
		defer func() { done <- struct{}{} }()
		return nil, errors.New("boom")
	}, nil)
	item := &terabox.Item{FileId: 1, Thumbs: terabox.Thumbs{Icon: "https://thumb.example/i"}}
	cache.get(item)
	<-done
	// Let load() record the failure after fetch returns.
	deadline := time.Now().Add(time.Second)
	for {
		cache.mu.Lock()
		failed := cache.failed[1]
		cache.mu.Unlock()
		if failed || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if img := cache.get(item); img != nil {
		t.Fatal("failed thumbnail should stay nil")
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("fetch calls = %d, want 1", n)
	}
}

func TestThumbnailCacheSkipsItemsWithoutPreview(t *testing.T) {
	cache := newThumbnailCache(func(ctx context.Context, url string) ([]byte, error) {
		t.Error("fetch must not be called")
		return nil, nil
	}, nil)
	if cache.get(&terabox.Item{Name: "doc.txt"}) != nil {
		t.Fatal("expected nil")
	}
	if cache.get(&terabox.Item{IsDir: 1, Thumbs: terabox.Thumbs{URL1: "https://x/1"}}) != nil {
		t.Fatal("folders have no preview")
	}
}

func TestIconForMediaKinds(t *testing.T) {
	cases := []struct {
		item terabox.Item
		want string
	}{
		{terabox.Item{IsDir: 1, Name: "Photos"}, assets.FileTypeFolder.Name()},
		{terabox.Item{Name: "IMG_1.HEIC"}, assets.FileTypeImg.Name()},
		{terabox.Item{Name: "noext", Category: terabox.CategoryImage}, assets.FileTypeImg.Name()},
		{terabox.Item{Name: "clip.mkv"}, assets.FileTypeVideo.Name()},
		{terabox.Item{Name: "raw", Category: terabox.CategoryVideo}, assets.FileTypeVideo.Name()},
		{terabox.Item{Name: "notes.txt"}, assets.FileTypeTxt.Name()},
		{terabox.Item{Name: "Report.PDF"}, assets.FileTypePdf.Name()},
		{terabox.Item{Name: "song.flac"}, assets.FileTypeMusic.Name()},
		{terabox.Item{Name: "backup.7z"}, assets.FileTypeRar.Name()},
		{terabox.Item{Name: "app.apk"}, assets.FileTypeApk.Name()},
		{terabox.Item{Name: "track", Category: terabox.CategoryAudio}, assets.FileTypeMusic.Name()},
		{terabox.Item{Name: "data.bin"}, assets.FileTypeOther.Name()},
	}
	for _, c := range cases {
		if got := iconFor(&c.item).Name(); got != c.want {
			t.Errorf("iconFor(%q) = %s, want %s", c.item.Name, got, c.want)
		}
	}
}
