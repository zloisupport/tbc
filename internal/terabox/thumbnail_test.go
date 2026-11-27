package terabox

import (
	"encoding/json"
	"testing"
)

func TestItemParsesThumbs(t *testing.T) {
	raw := `{"server_filename":"a.jpg","isdir":0,"category":3,"fs_id":5,
		"thumbs":{"icon":"https://t/icon","url1":"https://t/1","url2":"https://t/2","url3":"https://t/3"}}`
	var item Item
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		t.Fatal(err)
	}
	if item.Category != CategoryImage {
		t.Fatalf("category = %d", item.Category)
	}
	if got := item.ThumbnailURL(); got != "https://t/1" {
		t.Fatalf("ThumbnailURL = %q", got)
	}
}

func TestItemThumbnailURLFallbacks(t *testing.T) {
	if got := (&Item{Thumbs: Thumbs{URL3: "https://t/3"}}).ThumbnailURL(); got != "https://t/3" {
		t.Fatalf("got %q", got)
	}
	if got := (&Item{IsDir: 1, Thumbs: Thumbs{URL1: "https://t/1"}}).ThumbnailURL(); got != "" {
		t.Fatalf("folder got %q", got)
	}
	if got := (&Item{}).ThumbnailURL(); got != "" {
		t.Fatalf("empty got %q", got)
	}
	var nilItem *Item
	if nilItem.ThumbnailURL() != "" {
		t.Fatal("nil item")
	}
}

func TestFetchThumbnailRejectsBadURL(t *testing.T) {
	c := &Client{}
	for _, u := range []string{"", "file:///etc/passwd", "/relative/path"} {
		if _, err := c.FetchThumbnail(t.Context(), u); err == nil {
			t.Errorf("expected error for %q", u)
		}
	}
}
