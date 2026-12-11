package ui

import (
	"testing"

	"tbc/internal/terabox"
)

func TestCanPreview(t *testing.T) {
	cases := []struct {
		item *terabox.Item
		want bool
	}{
		{&terabox.Item{Name: "a.JPG"}, true},
		{&terabox.Item{Name: "photo", Category: terabox.CategoryImage}, true},
		{&terabox.Item{Name: "b.webp"}, true},
		{&terabox.Item{Name: "c.mp4", Category: terabox.CategoryVideo}, false},
		{&terabox.Item{Name: "d.png", IsDir: 1}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := canPreview(c.item); got != c.want {
			t.Errorf("canPreview(%+v) = %v", c.item, got)
		}
	}
}

func TestWantsOriginal(t *testing.T) {
	if !wantsOriginal(&terabox.Item{Name: "a.jpeg", Size: 1 << 20}) {
		t.Error("small jpeg should load the original")
	}
	if wantsOriginal(&terabox.Item{Name: "a.webp", Size: 1 << 20}) {
		t.Error("webp cannot be decoded")
	}
	if wantsOriginal(&terabox.Item{Name: "a.png", Size: maxPreviewOriginal + 1}) {
		t.Error("too large")
	}
}

func TestLargestThumbnail(t *testing.T) {
	item := &terabox.Item{Thumbs: terabox.Thumbs{URL1: "s", URL2: "m", URL3: "l"}}
	if got := largestThumbnail(item); got != "l" {
		t.Fatalf("got %q", got)
	}
	item.Thumbs.URL3 = ""
	if got := largestThumbnail(item); got != "m" {
		t.Fatalf("got %q", got)
	}
}

func TestOpenButtonOnlyForFoldersAndImages(t *testing.T) {
	s := newUIState(nil, nil, nil)
	s.build()
	s.items = []*terabox.Item{
		{Name: "dir", Path: "/dir", IsDir: 1},
		{Name: "a.png", Path: "/a.png"},
		{Name: "b.zip", Path: "/b.zip"},
	}
	for id, want := range []bool{true, true, false} {
		s.selectOnly(id)
		if got := !s.openButton.Disabled(); got != want {
			t.Errorf("item %d: open enabled = %v, want %v", id, got, want)
		}
	}
}

func TestHasActiveTransfers(t *testing.T) {
	s := newUIState(nil, nil, nil)
	if s.hasActiveTransfers() {
		t.Fatal("idle state reported busy")
	}
	s.transfers = []operation{{status: "Готово"}}
	if s.hasActiveTransfers() {
		t.Fatal("finished transfer reported busy")
	}
	s.transfers = append(s.transfers, operation{status: "Выполняется"})
	if !s.hasActiveTransfers() {
		t.Fatal("running transfer not seen")
	}
}
