//go:build unix && !android && !ios

package single

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSecondCopyAsksFirstToShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.sock")
	first, show := acquireAt(path)
	if !first || show == nil {
		t.Fatal("first copy not accepted")
	}
	if again, _ := acquireAt(path); again {
		t.Fatal("second copy accepted")
	}
	select {
	case <-show:
	case <-time.After(3 * time.Second):
		t.Fatal("no show request")
	}
}
